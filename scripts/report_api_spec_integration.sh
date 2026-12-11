#!/usr/bin/env bash
# Match the SDK status reporting contract for generated spec branches.
# Run with an api-spec-scoped GH_TOKEN.
set -euo pipefail

if [[ ! "${HEAD_BRANCH}" =~ ^datadog-api-spec/generated/([1-9][0-9]*)$ ]]; then
  echo "Expected a generated branch containing the source spec PR number" >&2
  exit 1
fi
spec_pr="${BASH_REMATCH[1]}"

status_conclusion="${STATUS_CONCLUSION:-${INTEGRATION_CONCLUSION:-}}"
status_context="${STATUS_CONTEXT:-integration}"

case "${status_conclusion}" in
  success) state=success ;;
  pending|cancelled) state=pending ;;
  failure) state=failure ;;
  *) echo "Unexpected status conclusion: ${status_conclusion}" >&2; exit 1 ;;
esac

# Like the SDK action, report against the source PR's current head.
spec_sha=$(gh api "repos/ddoghq/datadog-api-spec/pulls/${spec_pr}" --jq .head.sha)
gh api --method POST "repos/ddoghq/datadog-api-spec/statuses/${spec_sha}" \
  -f "state=${state}" \
  -f "context=${GITHUB_REPOSITORY#*/}/${status_context}" \
  -f "description=${GITHUB_WORKFLOW}" \
  -f "target_url=${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}"
