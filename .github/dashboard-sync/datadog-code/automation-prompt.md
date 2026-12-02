# Weekday dashboard spec sync: Datadog Code automation

These are the steps for the Datadog Code automation. Its prompt only says
"Follow .github/dashboard-sync/datadog-code/automation-prompt.md", so the
steps live here and get reviewed like code.

1. Start from `master` and run:

   ```
   go run ./scripts/dashboard-sync -apply -json /tmp/gaps.json -report /tmp/report.md
   ```

2. If the script wrote no changes and no gap needs a design choice, stop and
   reply "No dashboard gaps today."
3. If a gap needs a design choice, take the first one and follow
   `.github/dashboard-sync/prompts/design-choice.md` for it, with
   `/tmp/gaps.json` as the gap report. Download the spec it names to
   `/tmp/openapi.yaml` first. Write your summary to `/tmp/design-summary.md`.
   Handle one gap per run.
4. Run `go build ./...`, `go test ./datadog/dashboardmapping/...` and
   `make docs`. Fix failures in this run's changes only.
5. Review the diff with `.github/dashboard-sync/prompts/review.md`. Don't
   change code during the review.
6. Prepare a draft PR to `master`:
   - Title: `[datadog_dashboard] Sync widget fields with the API spec`
   - Body: `/tmp/report.md`, then `/tmp/design-summary.md` if it exists, then
     the review label and its reasons.

   The repository is public, so this session can't push. Leave the change
   ready for the automation owner to open with Create PR.
