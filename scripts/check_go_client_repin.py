#!/usr/bin/env python3
"""Fail-closed verifier for Go API client repin commits on generated branches.

Determines whether HEAD is a single-parent commit that only repins
github.com/DataDog/datadog-api-client-go/v2 in go.mod and go.sum to another
commit with identical upstream api/, auth/, go.mod, and go.sum contents, and
whose parent commit already passed full push CI on the same branch.

Always exits 0 and writes skip=true or skip=false to $GITHUB_OUTPUT so any
verification failure, missing environment variable, or API/git error falls back
to running the full CI suite.
"""

from __future__ import annotations

import json
import os
import re
import subprocess
import urllib.error
import urllib.request
from typing import Any, Callable

UPSTREAM_REPO = "DataDog/datadog-api-client-go"
WORKFLOW_FILE = "test.yml"
REQUIRED_TREE_ENTRIES: dict[str, str] = {
    "api": "tree",
    "auth": "tree",
    "go.mod": "blob",
    "go.sum": "blob",
}
REQUIRED_PARENT_JOBS = (
    "pre-commit",
    "linter-checks",
    "unit-tests",
    "all-checks",
)
MAX_JOB_PAGES = 20

_FULL_SHA_RE = re.compile(r"^[0-9a-f]{40}$")
_REPO_NAME_RE = re.compile(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")
_DIFF_RAW_RE = re.compile(
    r"^:([0-7]{6}) ([0-7]{6}) [0-9a-f]{40} [0-9a-f]{40} ([A-Z])\t(.+)$"
)
_BLOCK_START_RE = re.compile(r"^\s*([a-z]+)\s*\(\s*(?://.*)?$")
_BLOCK_END_RE = re.compile(r"^\s*\)\s*(?://.*)?$")
_GO_MOD_LINE_RE = re.compile(
    r"^\tgithub\.com/DataDog/datadog-api-client-go/v2 "
    r"(v2\.\d+\.\d+-(?:(?:[0-9A-Za-z.-]+\.)?0\.)?\d{14}-([0-9a-f]{12}))$"
)

GitRunner = Callable[[list[str]], str]
ApiGetter = Callable[[str], Any]


def _default_git_runner(repo_root: str | None = None) -> GitRunner:
    def run_git(args: list[str]) -> str:
        proc = subprocess.run(
            ["git", *args],
            cwd=repo_root,
            capture_output=True,
            check=True,
        )
        return proc.stdout.decode("utf-8")

    return run_git


def _http_get_json(url: str, token: str | None, timeout: int) -> Any:
    headers = {
        "Accept": "application/vnd.github+json",
        "User-Agent": "terraform-provider-datadog-check-go-client-repin",
        "X-GitHub-Api-Version": "2022-11-28",
    }
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, headers=headers, method="GET")
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        if resp.status != 200:
            raise RuntimeError(f"unexpected HTTP status {resp.status} for {url}")
        return json.loads(resp.read().decode("utf-8"))


def _default_api_getter(token: str, api_url: str, timeout: int = 30) -> ApiGetter:
    public_upstream_prefixes = (
        f"{api_url}/repos/{UPSTREAM_REPO}/commits/",
        f"{api_url}/repos/{UPSTREAM_REPO}/git/trees/",
    )

    def get_json(url: str) -> Any:
        try:
            return _http_get_json(url, token, timeout)
        except urllib.error.HTTPError as exc:
            status_code = exc.code
            if (
                token
                and status_code in (403, 404)
                and url.startswith(public_upstream_prefixes)
            ):
                exc.close()
                return _http_get_json(url, None, timeout)
            raise

    return get_json


def _split_eol(line: str) -> tuple[str, str]:
    if line.endswith("\r\n"):
        return line[:-2], "\r\n"
    if line.endswith("\n"):
        return line[:-1], "\n"
    if line.endswith("\r"):
        return line[:-1], "\r"
    return line, ""


def verify_single_parent(git: GitRunner) -> tuple[str | None, str]:
    output = git(["show", "--no-patch", "--format=%P", "HEAD"]).strip()
    parents = output.split() if output else []
    if len(parents) != 1:
        return None, f"HEAD must have exactly 1 parent commit (found {len(parents)})"
    parent_sha = parents[0]
    if not _FULL_SHA_RE.match(parent_sha):
        return None, f"invalid parent commit SHA: {parent_sha!r}"
    return parent_sha, ""


def verify_changed_files(git: GitRunner, parent_sha: str) -> tuple[bool, str]:
    raw = git(["diff", "--raw", "--no-abbrev", "--no-renames", "--no-ext-diff", parent_sha, "HEAD"])
    lines = [line for line in raw.splitlines() if line]
    if len(lines) != 2:
        return False, f"expected exactly 2 changed files (go.mod, go.sum), found {len(lines)}"

    seen: set[str] = set()
    for line in lines:
        match = _DIFF_RAW_RE.match(line)
        if not match:
            return False, f"unexpected git diff --raw line: {line!r}"
        old_mode, new_mode, status, path = match.groups()
        if old_mode != "100644" or new_mode != "100644" or status != "M":
            return (
                False,
                f"unexpected mode/status for {path}: {old_mode}->{new_mode} ({status})",
            )
        seen.add(path)

    if seen != {"go.mod", "go.sum"}:
        return False, f"changed files must be exactly go.mod and go.sum (found {sorted(seen)})"
    return True, ""


def verify_go_mod_repin(
    old_content: str, new_content: str
) -> tuple[tuple[str, str, str, str] | None, str]:
    old_lines = old_content.splitlines(keepends=True)
    new_lines = new_content.splitlines(keepends=True)
    if len(old_lines) != len(new_lines):
        return None, "go.mod line count changed"

    diff_indices = [
        idx for idx, (old_line, new_line) in enumerate(zip(old_lines, new_lines))
        if old_line != new_line
    ]
    if len(diff_indices) != 1:
        return None, f"go.mod must have exactly 1 changed line (found {len(diff_indices)})"

    idx = diff_indices[0]
    old_body, old_eol = _split_eol(old_lines[idx])
    new_body, new_eol = _split_eol(new_lines[idx])
    if old_eol != new_eol:
        return None, "go.mod line ending changed on modified line"

    current_block: str | None = None
    in_require_at_idx = False
    block_closed_after_idx = False
    for line_idx, raw_line in enumerate(old_lines):
        body, _ = _split_eol(raw_line)
        if line_idx == idx:
            in_require_at_idx = current_block == "require"
            continue
        if current_block is None:
            start_match = _BLOCK_START_RE.match(body)
            if start_match:
                current_block = start_match.group(1)
        elif _BLOCK_END_RE.match(body):
            if line_idx > idx and in_require_at_idx and not block_closed_after_idx:
                block_closed_after_idx = True
            current_block = None

    if not in_require_at_idx or not block_closed_after_idx:
        return None, "go.mod changed line is not inside a require ( ... ) block"

    old_match = _GO_MOD_LINE_RE.match(old_body)
    new_match = _GO_MOD_LINE_RE.match(new_body)
    if not old_match or not new_match:
        return None, "go.mod changed line is not a datadog-api-client-go/v2 pseudo-version repin"

    old_version, old_sha = old_match.groups()
    new_version, new_sha = new_match.groups()
    if old_version == new_version:
        return None, "go.mod datadog-api-client-go/v2 version did not change"

    return (old_version, old_sha, new_version, new_sha), ""


def verify_go_sum_repin(
    old_content: str,
    new_content: str,
    old_version: str,
    new_version: str,
) -> tuple[bool, str]:
    old_lines = old_content.splitlines(keepends=True)
    new_lines = new_content.splitlines(keepends=True)

    expected_eol = "\r\n" if old_lines and old_lines[0].endswith("\r\n") else "\n"
    eol_pattern = re.escape(expected_eol)

    old_sum_re = re.compile(
        rf"^github\.com/DataDog/datadog-api-client-go/v2 "
        rf"{re.escape(old_version)}(?:/go\.mod)? h1:[A-Za-z0-9+/]+=*{eol_pattern}$"
    )
    new_sum_re = re.compile(
        rf"^github\.com/DataDog/datadog-api-client-go/v2 "
        rf"{re.escape(new_version)}(?:/go\.mod)? h1:[A-Za-z0-9+/]+=*{eol_pattern}$"
    )
    new_zip_re = re.compile(
        rf"^github\.com/DataDog/datadog-api-client-go/v2 "
        rf"{re.escape(new_version)} h1:[A-Za-z0-9+/]+=*{eol_pattern}$"
    )
    new_mod_re = re.compile(
        rf"^github\.com/DataDog/datadog-api-client-go/v2 "
        rf"{re.escape(new_version)}/go\.mod h1:[A-Za-z0-9+/]+=*{eol_pattern}$"
    )

    old_entries_kept = {line for line in new_lines if old_sum_re.match(line)}
    new_entries_preexisting = {line for line in old_lines if new_sum_re.match(line)}

    removed: list[str] = []
    added: list[str] = []
    i = 0
    j = 0
    while i < len(old_lines) or j < len(new_lines):
        if i < len(old_lines) and j < len(new_lines) and old_lines[i] == new_lines[j]:
            i += 1
            j += 1
        elif (
            i < len(old_lines)
            and old_sum_re.match(old_lines[i])
            and old_lines[i] not in old_entries_kept
        ):
            removed.append(old_lines[i])
            i += 1
        elif (
            j < len(new_lines)
            and new_sum_re.match(new_lines[j])
            and new_lines[j] not in new_entries_preexisting
        ):
            added.append(new_lines[j])
            j += 1
        else:
            return False, "go.sum has changes outside the expected Go client repin"

    if len(removed) > 2 or len(set(removed)) != len(removed):
        return False, f"unexpected number of removed go.sum lines: {len(removed)}"
    if not (1 <= len(added) <= 2) or len(set(added)) != len(added):
        return False, f"unexpected number of added go.sum lines: {len(added)}"

    has_new_zip = any(new_zip_re.match(line) for line in new_lines)
    has_new_mod = any(new_mod_re.match(line) for line in new_lines)
    if not (has_new_zip and has_new_mod):
        return (
            False,
            f"HEAD:go.sum missing required entries for {new_version} and {new_version}/go.mod",
        )

    return True, ""


def _resolve_upstream_tree_sha(
    api_get: ApiGetter, api_url: str, short_sha: str
) -> tuple[str | None, str]:
    commit_url = f"{api_url}/repos/{UPSTREAM_REPO}/commits/{short_sha}"
    data = api_get(commit_url)
    if not isinstance(data, dict):
        return None, f"unexpected commit response for {short_sha}"
    full_sha = data.get("sha")
    if not isinstance(full_sha, str) or not _FULL_SHA_RE.match(full_sha):
        return None, f"invalid commit sha in upstream response for {short_sha}"
    if not full_sha.startswith(short_sha):
        return None, f"upstream commit {full_sha} does not match expected prefix {short_sha}"

    commit_obj = data.get("commit")
    tree_obj = commit_obj.get("tree") if isinstance(commit_obj, dict) else None
    tree_sha = tree_obj.get("sha") if isinstance(tree_obj, dict) else None
    if not isinstance(tree_sha, str) or not _FULL_SHA_RE.match(tree_sha):
        return None, f"invalid tree sha in upstream commit {full_sha}"
    return tree_sha, ""


def _extract_required_tree_entries(
    api_get: ApiGetter, api_url: str, tree_sha: str
) -> tuple[dict[str, tuple[str, str, str]] | None, str]:
    tree_url = f"{api_url}/repos/{UPSTREAM_REPO}/git/trees/{tree_sha}"
    data = api_get(tree_url)
    if not isinstance(data, dict):
        return None, f"unexpected tree response for {tree_sha}"
    if data.get("truncated"):
        return None, f"upstream git tree {tree_sha} is truncated"
    entries = data.get("tree")
    if not isinstance(entries, list):
        return None, f"missing tree entries for {tree_sha}"

    found: dict[str, tuple[str, str, str]] = {}
    for entry in entries:
        if not isinstance(entry, dict):
            continue
        path = entry.get("path")
        if path not in REQUIRED_TREE_ENTRIES:
            continue
        if path in found:
            return None, f"duplicate tree entry {path!r} in {tree_sha}"
        entry_type = entry.get("type")
        mode = entry.get("mode")
        sha = entry.get("sha")
        if entry_type != REQUIRED_TREE_ENTRIES[path]:
            return (
                None,
                f"unexpected type for {path!r} in {tree_sha}: {entry_type!r}",
            )
        if not isinstance(mode, str) or not mode:
            return None, f"missing mode for {path!r} in {tree_sha}"
        if not isinstance(sha, str) or not _FULL_SHA_RE.match(sha):
            return None, f"invalid sha for {path!r} in {tree_sha}"
        found[path] = (entry_type, mode, sha)

    missing = sorted(set(REQUIRED_TREE_ENTRIES) - set(found))
    if missing:
        return None, f"upstream tree {tree_sha} missing entries: {missing}"
    return found, ""


def verify_upstream_go_client_trees(
    api_get: ApiGetter, api_url: str, old_sha: str, new_sha: str
) -> tuple[bool, str]:
    old_tree_sha, err = _resolve_upstream_tree_sha(api_get, api_url, old_sha)
    if not old_tree_sha:
        return False, err
    new_tree_sha, err = _resolve_upstream_tree_sha(api_get, api_url, new_sha)
    if not new_tree_sha:
        return False, err

    old_entries, err = _extract_required_tree_entries(api_get, api_url, old_tree_sha)
    if not old_entries:
        return False, err
    new_entries, err = _extract_required_tree_entries(api_get, api_url, new_tree_sha)
    if not new_entries:
        return False, err

    for path in sorted(REQUIRED_TREE_ENTRIES):
        if old_entries[path] != new_entries[path]:
            return (
                False,
                f"upstream {UPSTREAM_REPO} entry {path!r} changed between {old_sha} and {new_sha}",
            )
    return True, ""


def _fetch_all_run_jobs(
    api_get: ApiGetter, api_url: str, github_repository: str, run_id: int
) -> tuple[list[dict[str, Any]] | None, str]:
    all_jobs: list[dict[str, Any]] = []
    total_count: int | None = None

    for page in range(1, MAX_JOB_PAGES + 1):
        if page == 1:
            url = (
                f"{api_url}/repos/{github_repository}/actions/runs/{run_id}/jobs"
                f"?per_page=100"
            )
        else:
            url = (
                f"{api_url}/repos/{github_repository}/actions/runs/{run_id}/jobs"
                f"?per_page=100&page={page}"
            )
        data = api_get(url)
        if not isinstance(data, dict):
            return None, f"unexpected jobs response for run {run_id}"
        jobs = data.get("jobs")
        if not isinstance(jobs, list):
            return None, f"missing jobs list for run {run_id}"
        if total_count is None and "total_count" in data:
            raw_total = data.get("total_count")
            if not isinstance(raw_total, int) or raw_total < 0:
                return None, f"invalid total_count in jobs response for run {run_id}"
            total_count = raw_total

        for job in jobs:
            if not isinstance(job, dict):
                return None, f"invalid job object in run {run_id}"
            all_jobs.append(job)

        if total_count is None:
            if len(jobs) < 100:
                break
        elif len(all_jobs) >= total_count:
            break
        elif not jobs:
            return (
                None,
                f"incomplete jobs pagination for run {run_id}: got {len(all_jobs)} of {total_count}",
            )

    if total_count is not None and len(all_jobs) < total_count:
        return (
            None,
            f"exceeded max job pages for run {run_id}: got {len(all_jobs)} of {total_count}",
        )
    return all_jobs, ""


def verify_parent_push_ci(
    api_get: ApiGetter,
    api_url: str,
    github_repository: str,
    head_branch: str,
    parent_sha: str,
) -> tuple[bool, str]:
    if not _REPO_NAME_RE.match(github_repository):
        return False, f"invalid GITHUB_REPOSITORY: {github_repository!r}"
    if not head_branch:
        return False, "HEAD_BRANCH is required"

    runs_url = (
        f"{api_url}/repos/{github_repository}/actions/workflows/{WORKFLOW_FILE}/runs"
        f"?event=push&head_sha={parent_sha}&per_page=100"
    )
    runs_data = api_get(runs_url)
    if not isinstance(runs_data, dict):
        return False, "unexpected workflow runs response"
    workflow_runs = runs_data.get("workflow_runs")
    if not isinstance(workflow_runs, list):
        return False, "missing workflow_runs in response"

    matching_runs = [
        run
        for run in workflow_runs
        if isinstance(run, dict)
        and isinstance(run.get("id"), int)
        and run.get("head_branch") == head_branch
        and (run.get("head_sha") in (None, parent_sha))
        and (run.get("event") in (None, "push"))
    ]
    if not matching_runs:
        return (
            False,
            f"no push {WORKFLOW_FILE} workflow run found for parent {parent_sha} on {head_branch}",
        )

    latest_run = max(matching_runs, key=lambda run: run["id"])
    run_id = latest_run["id"]

    all_jobs, err = _fetch_all_run_jobs(api_get, api_url, github_repository, run_id)
    if all_jobs is None:
        return False, err

    latest_jobs: dict[str, dict[str, Any]] = {}
    for job in all_jobs:
        name = job.get("name")
        job_id = job.get("id")
        if not isinstance(name, str) or not isinstance(job_id, int):
            return False, f"invalid job metadata in parent run {run_id}"
        prev = latest_jobs.get(name)
        if prev is None or job_id > prev["id"]:
            latest_jobs[name] = job

    for required_name in REQUIRED_PARENT_JOBS:
        job = latest_jobs.get(required_name)
        if job is None:
            return False, f"parent run {run_id} missing required job {required_name!r}"
        if job.get("status") != "completed" or job.get("conclusion") != "success":
            return (
                False,
                f"parent run {run_id} job {required_name!r} did not succeed "
                f"(status={job.get('status')!r}, conclusion={job.get('conclusion')!r})",
            )

    for skipped_candidate in ("test", "test-tofu"):
        job = latest_jobs.get(skipped_candidate)
        if job is not None:
            return (
                False,
                f"parent run {run_id} has non-matrix {skipped_candidate!r} job "
                f"(status={job.get('status')!r}, conclusion={job.get('conclusion')!r})",
            )

    test_jobs = [job for name, job in latest_jobs.items() if name.startswith("test (")]
    test_tofu_jobs = [
        job for name, job in latest_jobs.items() if name.startswith("test-tofu (")
    ]
    if not test_jobs:
        return False, f"parent run {run_id} has no 'test (' matrix jobs"
    if not test_tofu_jobs:
        return False, f"parent run {run_id} has no 'test-tofu (' matrix jobs"

    for job in (*test_jobs, *test_tofu_jobs):
        if job.get("status") != "completed" or job.get("conclusion") != "success":
            return (
                False,
                f"parent run {run_id} matrix job {job.get('name')!r} did not succeed "
                f"(status={job.get('status')!r}, conclusion={job.get('conclusion')!r})",
            )

    return True, f"parent run {run_id} passed full push CI"


def verify_repin(
    *,
    github_repository: str,
    head_branch: str,
    github_token: str,
    github_api_url: str = "https://api.github.com",
    repo_root: str | None = None,
    git_runner: GitRunner | None = None,
    api_get: ApiGetter | None = None,
) -> tuple[bool, str]:
    if not github_repository:
        return False, "GITHUB_REPOSITORY is required"
    if not head_branch:
        return False, "HEAD_BRANCH is required"
    if not github_token:
        return False, "GH_TOKEN is required"

    api_url = github_api_url.rstrip("/")
    if not api_url:
        return False, "GITHUB_API_URL is empty"

    git = git_runner if git_runner is not None else _default_git_runner(repo_root)
    getter = (
        api_get
        if api_get is not None
        else _default_api_getter(github_token, api_url)
    )

    try:
        parent_sha, err = verify_single_parent(git)
        if not parent_sha:
            return False, err

        ok, err = verify_changed_files(git, parent_sha)
        if not ok:
            return False, err

        old_mod = git(["show", f"{parent_sha}:go.mod"])
        new_mod = git(["show", "HEAD:go.mod"])
        mod_info, err = verify_go_mod_repin(old_mod, new_mod)
        if not mod_info:
            return False, err
        old_version, old_sha, new_version, new_sha = mod_info

        old_sum = git(["show", f"{parent_sha}:go.sum"])
        new_sum = git(["show", "HEAD:go.sum"])
        ok, err = verify_go_sum_repin(old_sum, new_sum, old_version, new_version)
        if not ok:
            return False, err

        ok, err = verify_upstream_go_client_trees(getter, api_url, old_sha, new_sha)
        if not ok:
            return False, err

        ok, msg = verify_parent_push_ci(
            getter, api_url, github_repository, head_branch, parent_sha
        )
        if not ok:
            return False, msg

        return (
            True,
            f"verified Go client repin {old_version} -> {new_version} "
            f"(upstream api/, auth/, go.mod, go.sum identical; {msg})",
        )
    except (
        subprocess.SubprocessError,
        urllib.error.URLError,
        UnicodeDecodeError,
        json.JSONDecodeError,
        OSError,
        ValueError,
        RuntimeError,
    ) as exc:
        return False, f"verification error: {exc}"


def _write_github_output(github_output: str, skip: bool) -> None:
    if not github_output:
        return
    with open(github_output, "a", encoding="utf-8") as fh:
        fh.write(f"skip={'true' if skip else 'false'}\n")


def main() -> int:
    github_output = os.environ.get("GITHUB_OUTPUT", "")
    try:
        skip, reason = verify_repin(
            github_repository=os.environ.get("GITHUB_REPOSITORY", ""),
            head_branch=os.environ.get("HEAD_BRANCH", ""),
            github_token=os.environ.get("GH_TOKEN", ""),
            github_api_url=os.environ.get("GITHUB_API_URL") or "https://api.github.com",
        )
    except Exception as exc:  # pragma: no cover - defensive fail-closed guard
        skip = False
        reason = f"unexpected error: {exc}"

    print(f"check-go-client-repin: skip={'true' if skip else 'false'} ({reason})")
    try:
        _write_github_output(github_output, skip)
    except OSError as exc:
        print(f"check-go-client-repin: failed writing GITHUB_OUTPUT: {exc}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
