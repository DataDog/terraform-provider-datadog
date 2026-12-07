# Setting up the Datadog Code runner

A Datadog Code session can't push to a public repository. A Workflow
Automation in Datadog starts the sessions and opens their PRs instead.

1. Create a workflow with an input `prs`: the ids of the PRs to open, such as
   `["scatterplot", "list_stream"]`. `go run ./scripts/dashboard-terraform-sync -json
   gaps.json` lists them under `prs`. The workflow can't run the script, so
   someone gives it the list.
2. Loop over `prs` with these steps:
   1. Create code session. Repository
      `github.com/DataDog/terraform-provider-datadog`, branch `master`, prompt
      `Follow .github/dashboard-terraform-sync/datadog-code/automation-prompt.md for PR <id>.`
   2. Get code session, retried every minute until the session finishes
      (completed, error, canceled or archived).
   3. If the session wrote code, Create pull request as a draft, with Body
      set to the session's summary. That's the session's final message,
      which the prompt makes the PR description.
3. Run it by hand. A schedule needs the workflow published; read the limits
   below first.

## What happens on each run

- Each session handles one PR: one widget's script changes, or one gap that
  needs a design choice. It runs the checks in Datadog's sandbox and commits.
- The Create pull request step pushes the session's branch and opens a draft
  PR as the workflow owner, into the branch the session started from.
- The PR gets the session's title and labels. Its description is the
  session's final message: the script's report. With Body left empty,
  Datadog Code writes only its own footer.
- The `dashboard-terraform-sync` label makes the review workflow write the schema
  schema tree at the top of the description and post its review.

## Limits as of December 2026

- The PR and the push are under the workflow owner's GitHub account, so the
  owner can't approve the PR. If the owner leaves, the workflow stops.
- A service account can't start a session.
- The workflow needs the PR ids up front.
- Nothing checks the changed paths before the PR is public. The review
  workflow flags them afterwards.
- Datadog Code's footer, when it adds one, links to Datadog pages.
- Datadog Code blocks a session's own push to a public repository, but this
  workflow publishes with no person deciding each PR. Check with the Datadog
  Code team that this is intended before you schedule it.
