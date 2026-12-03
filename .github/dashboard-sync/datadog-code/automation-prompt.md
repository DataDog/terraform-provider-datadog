# Weekday dashboard spec sync: Datadog Code automation

These are the steps for the Datadog Code automation. Its prompt only says
"Follow .github/dashboard-sync/datadog-code/automation-prompt.md", so the
steps live here and get reviewed like code.

1. Start from `master`. Before changing anything, save the starting commit and
   dump the Terraform schema, so step 5 can compare against it:

   ```
   git rev-parse HEAD > /tmp/base-sha
   go run ./scripts/dashboard-sync/spectree > /tmp/schema-base.json
   ```

   Then run:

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
5. Dump the schema again and compare it with the dump from step 1:

   ```
   go run ./scripts/dashboard-sync/spectree > /tmp/schema-head.json
   git add -A
   git diff --cached --name-only "$(cat /tmp/base-sha)" > /tmp/files.txt
   python3 scripts/schema_diff.py --base /tmp/schema-base.json --head /tmp/schema-head.json \
     --changed-files /tmp/files.txt --json /tmp/schema-diff.json --markdown /tmp/schema-diff.md
   ```

6. Review the diff with `.github/dashboard-sync/prompts/review.md`, with
   `/tmp/schema-diff.json` as the schema diff. Don't change code during the
   review. The label is `needs-review` if the review says so, if `min_level` in
   `/tmp/schema-diff.json` isn't `low`, or if the review's `hcl_changes` don't
   match the paths in its `changes`.
7. Prepare a draft PR to `master`:
   - Title: `[datadog_dashboard] Sync widget fields with the API spec`
   - Body: `/tmp/schema-diff.md` as it is, then `/tmp/report.md`, then
     `/tmp/design-summary.md` if it exists, then the review label and its
     reasons.

   The repository is public, so this session can't push. Leave the change
   ready for the automation owner to open with Create PR.
