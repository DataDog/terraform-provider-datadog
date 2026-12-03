# Setting up the Datadog Code automation

1. In Datadog, open Code > Automations (`app.datadoghq.com/code/automations`)
   and create an automation.
2. Repository: `DataDog/terraform-provider-datadog`. Branch: `master`.
3. Trigger: a schedule, weekdays at 07:00 UTC.
4. Prompt: `Follow .github/dashboard-sync/datadog-code/automation-prompt.md.`
5. In your Datadog Code personal settings, turn on draft pull requests, so
   Create PR opens a draft.

## What happens on each run

- The session runs the script, Claude for at most one design-choice gap, the
  checks, the schema diagram and the review, all in Datadog's sandbox.
- It can't push, because the repository is public. The owner opens the
  session's recap and clicks Create PR.
- The PR opens as a draft under the owner's GitHub account, so someone else
  approves it.

## Limits as of December 2026

- Datadog Code doesn't push to public repositories, so every PR needs the
  Create PR click.
- PRs open under the automation owner's account. If the owner leaves, the
  automation stops.
- A service account can't start the session.
- The session can't comment on the PR, so the schema diagram and the review go
  in the PR description, and a new commit doesn't get new ones.
