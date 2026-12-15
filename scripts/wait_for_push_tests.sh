#!/usr/bin/env bash
# Wait for the push-triggered Run Tests workflow run for HEAD_SHA and mirror the
# verdict of its required jobs (all-checks and pre-commit) so generated-branch
# PRs cannot pass merge protection while the push run is missing, running, or
# failed, without coupling the PR verdict to report-job outages.
set -euo pipefail

: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"
: "${HEAD_SHA:?HEAD_SHA is required}"

workflow_file="${WORKFLOW_FILE:-test.yml}"
head_branch="${HEAD_BRANCH:-}"
poll_interval="${POLL_INTERVAL:-30}"
fast_poll_interval="${FAST_POLL_INTERVAL:-5}"
fast_poll_window_seconds="${FAST_POLL_WINDOW_SECONDS:-90}"
missing_grace_seconds="${MISSING_GRACE_SECONDS:-120}"
max_wait_seconds="${MAX_WAIT_SECONDS:-3600}"

if (( poll_interval <= 0 )); then
  echo "POLL_INTERVAL must be a positive integer" >&2
  exit 1
fi
if (( fast_poll_interval <= 0 )); then
  echo "FAST_POLL_INTERVAL must be a positive integer" >&2
  exit 1
fi
if (( fast_poll_window_seconds < 0 )); then
  echo "FAST_POLL_WINDOW_SECONDS must be a non-negative integer" >&2
  exit 1
fi

start_time=$(date +%s)
fast_poll_deadline=$((start_time + fast_poll_window_seconds))
missing_deadline=$((start_time + missing_grace_seconds))
max_deadline=$((start_time + max_wait_seconds))
found_run=0

compute_sleep_for() {
  local now_ts="$1"
  local remaining="$2"
  local interval="$poll_interval"
  if (( now_ts < fast_poll_deadline )); then
    interval=$(( fast_poll_interval < poll_interval ? fast_poll_interval : poll_interval ))
  fi
  echo $(( interval < remaining ? interval : remaining ))
}

while true; do
  now=$(date +%s)
  if (( now >= max_deadline )); then
    echo "Timed out after $((now - start_time))s waiting for push ${workflow_file} workflow run for ${HEAD_SHA}" >&2
    exit 1
  fi
  if (( found_run == 0 && now >= missing_deadline )); then
    echo "No push ${workflow_file} workflow run found for ${HEAD_SHA} after $((now - start_time))s" >&2
    exit 1
  fi

  response=$(gh api "repos/${GITHUB_REPOSITORY}/actions/workflows/${workflow_file}/runs?event=push&head_sha=${HEAD_SHA}&per_page=100")

  run_json=$(jq -c --arg branch "${head_branch}" '
    (.workflow_runs // [])
    | map(select($branch == "" or .head_branch == $branch))
    | if length == 0 then empty else max_by(.id) end
  ' <<<"${response}")

  if [[ -z "${run_json}" ]]; then
    now=$(date +%s)
    if (( now >= missing_deadline )); then
      echo "No push ${workflow_file} workflow run found for ${HEAD_SHA} after $((now - start_time))s" >&2
      exit 1
    fi
    if (( now >= max_deadline )); then
      echo "Timed out after $((now - start_time))s waiting for push ${workflow_file} workflow run for ${HEAD_SHA}" >&2
      exit 1
    fi
    limit_deadline=$(( missing_deadline < max_deadline ? missing_deadline : max_deadline ))
    remaining=$((limit_deadline - now))
    sleep_for=$(compute_sleep_for "$now" "$remaining")
    echo "No push ${workflow_file} workflow run found yet for ${HEAD_SHA}; waiting ${sleep_for}s..."
    sleep "${sleep_for}"
    continue
  fi

  found_run=1
  run_id=$(jq -r '.id' <<<"${run_json}")
  run_status=$(jq -r '.status // ""' <<<"${run_json}")
  html_url=$(jq -r '.html_url // ""' <<<"${run_json}")

  now=$(date +%s)
  if (( now >= max_deadline )); then
    echo "Timed out after $((now - start_time))s waiting for push ${workflow_file} workflow run ${run_id} (run=${run_status}, ${html_url})" >&2
    exit 1
  fi

  jobs_response=$(gh api "repos/${GITHUB_REPOSITORY}/actions/runs/${run_id}/jobs?per_page=100")

  read -r all_checks_status all_checks_conclusion pre_commit_status pre_commit_conclusion repin_fast_path < <(
    jq -r '
      def non_empty(v; fallback): if (v // "") == "" then fallback else v end;
      def job(n):
        ((.jobs // []) | map(select(.name == n)) | if length == 0 then null else max_by(.id) end);
      def verified_fast_path:
        job("check-go-client-repin") as $repin
        | ($repin != null)
          and ($repin.status == "completed")
          and ($repin.conclusion == "success")
          and (
            ($repin.steps // [])
            | any(
                .name == "Mark verified Go client repin fast path"
                and .status == "completed"
                and .conclusion == "success"
              )
          );
      [
        (job("all-checks") | non_empty(.status; "missing")),
        (job("all-checks") | non_empty(.conclusion; "none")),
        (job("pre-commit") | non_empty(.status; "missing")),
        (job("pre-commit") | non_empty(.conclusion; "none")),
        (if verified_fast_path then "true" else "false" end)
      ] | @tsv
    ' <<<"${jobs_response}"
  )

  if [[ "${all_checks_status}" == "completed" && "${pre_commit_status}" == "completed" ]]; then
    if [[ "${all_checks_conclusion}" == "success" && "${pre_commit_conclusion}" == "success" ]]; then
      echo "Push ${workflow_file} workflow run ${run_id} passed required jobs: all-checks=success, pre-commit=success (${html_url})"
      exit 0
    fi
    if [[ "${all_checks_conclusion}" == "success" && "${pre_commit_conclusion}" == "skipped" && "${repin_fast_path}" == "true" ]]; then
      echo "Push ${workflow_file} workflow run ${run_id} passed verified Go client repin fast path: all-checks=success, pre-commit=skipped (${html_url})"
      exit 0
    fi
    echo "Push ${workflow_file} workflow run ${run_id} failed required jobs: all-checks=${all_checks_conclusion}, pre-commit=${pre_commit_conclusion}, repin-fast-path=${repin_fast_path} (${html_url})" >&2
    exit 1
  fi

  if [[ "${run_status}" == "completed" ]]; then
    echo "Push ${workflow_file} workflow run ${run_id} completed without both required jobs completing: all-checks=${all_checks_status}/${all_checks_conclusion}, pre-commit=${pre_commit_status}/${pre_commit_conclusion} (${html_url})" >&2
    exit 1
  fi

  now=$(date +%s)
  if (( now >= max_deadline )); then
    echo "Timed out after $((now - start_time))s waiting for push ${workflow_file} workflow run ${run_id} (run=${run_status}, all-checks=${all_checks_status}/${all_checks_conclusion}, pre-commit=${pre_commit_status}/${pre_commit_conclusion}, ${html_url})" >&2
    exit 1
  fi

  remaining=$((max_deadline - now))
  sleep_for=$(compute_sleep_for "$now" "$remaining")
  echo "Push ${workflow_file} workflow run ${run_id} is ${run_status} (all-checks=${all_checks_status}, pre-commit=${pre_commit_status}, ${html_url}); waiting ${sleep_for}s..."
  sleep "${sleep_for}"
done
