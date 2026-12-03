# Weekday dashboard spec sync: Datadog Code session

These are the steps for one Datadog Code session. A Workflow Automation starts
one session per PR and names the PR in the session's prompt, for example
"Follow .github/dashboard-sync/datadog-code/automation-prompt.md for PR
`scatterplot`." The steps live here, so they get reviewed like code.

1. Start from `master`. Run this, with the PR id from your prompt:

   ```
   go run ./scripts/dashboard-sync -pr <id> -apply -json /tmp/gaps.json -report /tmp/report.md
   ```

   `/tmp/gaps.json` then holds only that PR: its `kind`, its `title` and its
   gaps.
2. If the PR's kind is `script` and the script wrote nothing, stop and reply
   "No dashboard gaps for <id> today."
3. If the PR's kind is `design`, follow
   `.github/dashboard-sync/prompts/design-choice.md` for its one gap, with
   `/tmp/gaps.json` as the gap report. Download the spec it names to
   `/tmp/openapi.yaml` first. Write your summary to `/tmp/design-summary.md`.
4. Run `go build ./...`, `go test ./datadog/dashboardmapping/...` and
   `make docs`. Fix failures in this run's changes only.
5. Commit, and prepare the PR:
   - Title: the PR's `title` in `/tmp/gaps.json`, as it is.
   - Labels: `dashboard-sync` and `changelog/improvement`.
   - Description: `/tmp/report.md`, then `/tmp/design-summary.md` if it
     exists.

   The repository is public, so this session can't push. The workflow opens
   the draft PR when you finish. The `dashboard-sync` label makes the review
   workflow write the schema diagram at the top of the description and post
   its review, so don't review the change yourself.
