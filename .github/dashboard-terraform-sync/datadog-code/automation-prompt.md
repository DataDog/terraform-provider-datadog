# Weekday dashboard spec sync: Datadog Code session

These are the steps for one Datadog Code session. A Workflow Automation starts
one session per PR and names the PR in the session's prompt, for example
"Follow .github/dashboard-terraform-sync/datadog-code/automation-prompt.md for PR
`scatterplot`." The steps live here, so they get reviewed like code.

1. Start from `master`. Before changing anything, dump the Terraform schema
   as it is now:

   ```
   git rev-parse HEAD > /tmp/base-sha
   go run ./scripts/dashboard-terraform-sync/spectree > /tmp/schema-base.json
   ```

   Then run this, with the PR id from your prompt:

   ```
   go run ./scripts/dashboard-terraform-sync -pr <id> -apply -json /tmp/gaps.json -report /tmp/report.md
   ```

   `/tmp/gaps.json` then holds only that PR: its `kind`, its `title` and its
   gaps.
2. If the PR's kind is `script` and the script wrote nothing, stop and reply
   "No dashboard gaps for <id> today."
3. If the PR's kind is `design`, follow
   `.github/dashboard-terraform-sync/prompts/design-choice.md` for its one gap, with
   `/tmp/gaps.json` as the gap report. Copy the spec it names (a URL, or a
   local file when the download failed) to
   `/tmp/openapi.yaml` first. Write your summary to `/tmp/design-summary.md`.
4. If the PR's kind is `script`, add tests for each field the script added
   (DTF-006):
   - A unit test in `datadog/dashboardmapping/` that builds and flattens a
     config using the field. One table-driven test for the PR is enough.
   - An acceptance test that sets the field. Add it to the widget's existing
     test in `datadog/tests/`, for example the config and asserts behind
     `TestAccDatadogDashboardScatterplot`, or add a new `TestAcc` function
     next to it when the widget has none. Set a value that isn't the default,
     and add an assert for it.

   Don't record cassettes: you have no test-org keys. The
   `ci/record-cassettes` label records them in CI after the PR opens. Until
   then, the changed acceptance test fails in replay, which is expected.
5. Run `go build ./...`, `go test ./datadog/dashboardmapping/...` and
   `make docs`. Fix failures in this run's changes only.
6. Commit, and set the PR title and labels:
   - Title: the PR's `title` in `/tmp/gaps.json`, as it is.
   - Labels: `dashboard-terraform-sync` and `changelog/improvement`.

   The repository is public, so this session can't push. The workflow opens
   the draft PR when you finish, and a separate session reviews it, so don't
   review the change yourself.
7. Write the schema tree for the PR description. It's made by a script, not
   by you, so reviewers can trust it:

   ```
   go run ./scripts/dashboard-terraform-sync/spectree > /tmp/schema-head.json
   python3 scripts/schema_diff.py --base /tmp/schema-base.json --head /tmp/schema-head.json \
     --base-sha "$(cat /tmp/base-sha)" --head-sha "$(git rev-parse HEAD)" \
     --json /tmp/schema-diff.json --markdown /tmp/schema-diff.md
   ```

   If either command fails, write one line saying so to `/tmp/schema-diff.md`
   instead, with the error, and carry on.
8. Make your final message the PR description and nothing else, in this
   order, without changing any of it:
   1. the line `<!-- dashboard-terraform-sync-diagram:start -->`, the contents
      of `/tmp/schema-diff.md`, then the line
      `<!-- dashboard-terraform-sync-diagram:end -->`;
   2. the contents of `/tmp/report.md`;
   3. the contents of `/tmp/design-summary.md`, if it exists.

   The workflow uses your final message as the PR description. The markers
   let the review workflow replace the tree if the PR changes later.
