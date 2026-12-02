# Dashboard spec sync (proof of concept)

When the public Datadog API spec adds a dashboard field, enum value or widget,
the Terraform provider should follow. This folder sketches two ways to do that
automatically, so we can compare them. Both use the same pieces.

## Shared pieces

| Piece | Path | Uses AI? |
| --- | --- | --- |
| Gap finder and writer | `scripts/dashboard-sync/` | No |
| Paths to skip, with reasons | `scripts/dashboard-sync/known_differences.yaml` | No |
| Instructions for gaps that need a design choice | `.github/dashboard-sync/prompts/design-choice.md` | Claude |
| Instructions for the review | `.github/dashboard-sync/prompts/review.md` | Claude |

The script compares the dashboard part of the spec with what the FieldSpec
engine maps. It writes the simple gaps itself: new enum values; new string,
bool, number and string-list fields; and widget-level blocks the engine already
maps on other widgets, such as `custom_link`. It lists the rest for Claude
(new widgets, nested blocks, either/or unions) or for a person (fields the
spec dropped, or required fields that aren't mapped). With no gap, nothing
happens.

## Option A: GitHub Actions

`.github/workflows/dashboard-sync.yml` runs every weekday. Four jobs, each with
only what it needs:

1. `find` runs the script. No AI, no secrets.
2. `design` runs Claude on one design-choice gap, with a read-only token and
   the Anthropic key only. Its output is a patch.
3. `verify` applies the patch, regenerates docs and runs the tests. No AI, no
   secrets.
4. `open-pr` checks the patch only touches allowed paths, then opens a draft
   PR with a dd-octo-sts token (`.github/chainguard/self.dashboard-sync.open-pr.sts.yaml`).
   It never runs Claude.

Before it can run: an `ANTHROPIC_API_KEY` secret on the repository, approval
of the token policy, and the workflow merged to `master`. GitHub only runs a
schedule, or offers "Run workflow", for workflows on the default branch.

## Option B: Datadog Code automation

A Datadog Code automation runs on a schedule and follows
`.github/dashboard-sync/datadog-code/automation-prompt.md`. Setup steps are in
`.github/dashboard-sync/datadog-code/setup.md`. The session does the same steps
as option A in Datadog's sandbox. Datadog Code can't push to public
repositories, so the automation owner opens each PR with Create PR.

Before it can run: someone creates the automation, and the script and prompt
files are on the branch the automation reads.

## Comparison

| | A: GitHub Actions | B: Datadog Code automation |
| --- | --- | --- |
| Where Claude runs | GitHub runner, in a job with a read-only token | Datadog's sandbox |
| Who can write to the repo | Only `open-pr`, which never runs Claude | Nobody automatically; the owner clicks Create PR |
| Asks to other teams | Anthropic key secret, token policy | None |
| Who the PR is from | The dd-octo-sts GitHub App | The automation owner's GitHub account |
| Who can approve | Any code owner | Any code owner except the owner |
| Where the review shows | A PR comment and label on every push (review workflow) | The PR description, once |
| Schedule | `cron` in the workflow; runs only from `master` | The automation's schedule |
| If the owner leaves | Keeps running | Stops until someone recreates it |
| Model billing | The repository's Anthropic key | Datadog Code |
| To run it once | Merge the workflow, add the secret, approve the policy | Push the branch, create the automation |

Both options still need a person to record cassettes, approve and merge.

## Schema diagram in the review

The review comment starts with the Terraform schema changes the PR makes,
drawn from the FieldSpec declarations with no AI:

1. `go run ./scripts/dashboard-sync/spectree` dumps `SpecTree()` (in
   `datadog/dashboardmapping/spec_tree.go`): one record per HCL path.
2. The review workflow dumps the PR's base and head. When the base predates the
   dump code, it copies the code in first.
3. `scripts/schema_diff.py` compares the dumps, labels each change Breaking,
   Check, Additive or Docs, shows a change shared by several widgets once, and
   writes a Mermaid diagram plus a table (`schema-diff.md`) and a summary
   (`schema-diff.json`).

Any Breaking or Check change, or a change to `engine.go`, `schema_gen.go` or
the hand-written resource code, sets the review to `ai-review/needs-review`.
Above 40 diagram nodes, only the table is shown.

In option B, no workflow runs before the PR opens, so the Datadog Code session
makes the diagram itself. It dumps the schema before and after its changes,
runs `schema_diff.py`, and starts the PR description with `schema-diff.md`.
The label rules above are in its prompt instead of a script, and the
description isn't updated after later commits.

## Try the script locally

```
go run ./scripts/dashboard-sync            # report only
go run ./scripts/dashboard-sync -apply     # also writes the simple changes
go run ./scripts/dashboard-sync -spec path/to/openapi.yaml -apply -json gaps.json -report report.md
```

## Not done yet

- Docs aren't regenerated by the local run; `make docs` needs Terraform.
- Cassettes for new fields need a person with test-org keys.
- The baseline entries in `known_differences.yaml` haven't been reviewed.
- Top-level dashboard fields aren't compared yet, only widgets.
- Neither option has run for real.
