# Dashboard spec sync (proof of concept)

When the public Datadog API spec adds a dashboard field, enum value or widget,
the Terraform provider should follow. This folder sketches two ways to do that
automatically, so we can compare them. Both use the same pieces.

## Shared pieces

| Piece | Path | Uses AI? |
| --- | --- | --- |
| Gap finder and writer | `scripts/dashboard-terraform-sync/` | No |
| Paths to skip, with reasons | `scripts/dashboard-terraform-sync/known_differences.yaml` | No |
| Instructions for gaps that need a design choice | `.github/dashboard-terraform-sync/prompts/design-choice.md` | Claude |
| Review workflow, for both options | `.github/workflows/dashboard-terraform-sync-review.yml` | Claude, in one job |
| Instructions for the review | `.github/dashboard-terraform-sync/prompts/review.md` | Claude |

The script compares the dashboard part of the spec with what the FieldSpec
engine maps. It writes the simple gaps itself: new enum values; new string,
bool, number and string-list fields; and widget-level blocks the engine already
maps on other widgets, such as `custom_link`. It lists the rest for Claude
(new widgets, nested blocks, either/or unions) or for a person (fields the
spec dropped, or required fields that aren't mapped). With no gap, nothing
happens.

## Small PRs

The script splits the work into draft PRs and lists them under `prs` in its
JSON report:

- One PR per widget for the changes the script writes. Widgets whose changes
  edit the same shared FieldSpec list share a PR, so two PRs never edit the
  same lines.
- One PR per gap that needs a design choice. Each run handles one.

Each PR has an id (the widget, or `design-<widget>-<path>`), a branch
(`dashboard-terraform-sync/<id>`) and a title, such as
``[datadog_dashboard_v2] Add `palette` to the scatterplot widget``. Titles start
with `[datadog_dashboard_v2]`, which also covers `datadog_dashboard`: both
resources run on the same engine. With `-pr <id>`, the script applies and
reports only that PR.

## Option A: GitHub Actions

`.github/workflows/dashboard-terraform-sync.yml` runs every weekday. Four jobs, each with
only what it needs:

1. `find` runs the script and lists the PRs to open. It skips a PR whose
   branch already has an open PR, so a run never overwrites commits a person
   added. No AI, no secrets.
2. `design` runs Claude on one design-choice gap, with a read-only token and
   the Anthropic key only. Its output is a patch.
3. `verify`, one job per PR, writes the widget's changes or applies Claude's
   patch, regenerates docs and runs the tests. No AI, no secrets.
4. `open-pr`, one job per PR, checks the patch only touches allowed paths,
   then opens a draft PR with a dd-octo-sts token (`.github/chainguard/self.dashboard-terraform-sync.open-pr.sts.yaml`).
   It never runs Claude.

Before it can run: an `ANTHROPIC_API_KEY` secret on the repository, approval
of the token policy, and the workflow merged to `master`. GitHub only runs a
schedule, or offers "Run workflow", for workflows on the default branch.

## Option B: Datadog Code

A Workflow Automation in Datadog starts one Datadog Code session per PR. Each
session follows `.github/dashboard-terraform-sync/datadog-code/automation-prompt.md` in
Datadog's sandbox. A session can't push to a public repository, so the
workflow's Create pull request step opens the draft PR, as the workflow owner,
with the session's final message as the description.
Setup steps are in `.github/dashboard-terraform-sync/datadog-code/setup.md`.

Before it can run: someone creates the workflow, and the script and prompt
files are on the branch the sessions start from.

## Comparison

| | A: GitHub Actions | B: Datadog Code |
| --- | --- | --- |
| Where Claude runs | GitHub runner, in a job with a read-only token | Datadog's sandbox |
| Who can write to the repo | Only `open-pr`, which never runs Claude | The workflow's Create pull request step, as the workflow owner |
| Paths checked before the PR is public | Yes, in `open-pr` | No; the review workflow flags them afterwards |
| Asks to other teams | Anthropic key secret, token policy | None, but confirm that publishing with no person deciding each PR is intended |
| Who the PR is from | The dd-octo-sts GitHub App | The workflow owner's GitHub account |
| Who can approve | Any code owner | Any code owner except the owner |
| One PR per widget | One job per PR, from the script's list | One session per PR; the workflow needs the list up front |
| Schema tree and review | Review workflow: tree at the top of the description and one comment, updated on every push | The same, once the PR has the `dashboard-terraform-sync` label |
| Rest of the description | The script's report | The session's final message, which the prompt makes the script's report |
| Tests for script-written fields | None; the review flags DTF-006 | The session writes a unit test and an acceptance test per PR |
| Schedule | `cron` in the workflow; runs only from `master` | A schedule on the published workflow |
| If the owner leaves | Keeps running | Stops until someone recreates it |
| Model billing | The repository's Anthropic key | Datadog Code |
| To run it once | Merge the workflow, add the secret, approve the policy | Push the branch, run the workflow |

Both options still need a person to approve and merge. Cassettes are recorded in
CI when a PR gets the `ci/record-cassettes` label (demo: DataDog/terraform-provider-datadog#4716;
later: #4715).

## Schema tree in the review

The review workflow writes the Terraform schema changes the PR makes at the
top of the PR description, drawn from the FieldSpec declarations with no AI:

1. `go run ./scripts/dashboard-terraform-sync/spectree` dumps `SpecTree()` (in
   `datadog/dashboardmapping/spec_tree.go`): one record per HCL path, with
   the field's description text.
2. The review workflow dumps the PR's base and head. When the base predates the
   dump code, it copies the code in first.
3. `scripts/schema_diff.py` compares the dumps, labels each change Breaking,
   Check, Additive or Docs, and writes `schema-diff.md` and a summary
   (`schema-diff.json`).

`schema-diff.md` has one text tree per changed block. The tree lists the
block's existing fields with what each is for, then the new or changed ones,
grouped by the data source their description ties them to (for example "only
with `issue_stream`"). Blocks that get the same change, because they share a
FieldSpec list or the change is in several widgets, are drawn once with the
others listed. Breaking and Check changes are marked in the tree and listed
under it, and the full table is in a collapsed section.

Each push replaces the tree. The agent's notes and the label go in one PR
comment.

Any Breaking or Check change, or a change to `engine.go`, `schema_gen.go` or
the hand-written resource code, sets the review to `ai-review/needs-review`.
Above 150 tree lines, only the table is shown.

GitHub runs the review workflow from the PR's base branch, so it also covers
PRs into a branch that has it, before it reaches `master`. In option B, the
session's final message becomes the description, and the review workflow adds
the tree on top, so the tree never passes through the AI.

## How the review calls Claude

No model key is stored in the repository. Two reviewers can run:

- **Review workflow (GitHub Actions).** It triggers on `pull_request_target`,
  so a PR can't change the workflow that gets the credential, and it skips
  forks. The review job swaps its GitHub OIDC token for a one-hour Datadog key
  through dd-sts (policy `terraform-provider-datadog-ai-gateway`, scope
  `ai_gateway_usage`), then runs `claude-code-action` against the Frontier AI
  Gateway (`ANTHROPIC_BASE_URL=https://ai-gateway.datadoghq.com/ai`). The
  gateway adds the real Anthropic key. Until the policy is merged in
  dd-source, the review job fails and the post job writes the tree and the
  scripted notes with no label.
- **Option B's Datadog workflow.** After it opens a draft PR, a second Bits
  Code session reviews it with `prompts/review.md` from the base branch, then
  the workflow posts its verdict as a comment and adds the `ai-review/*` label.
  This one needs no GitHub credential for the model.

## Try the script locally

```
go run ./scripts/dashboard-terraform-sync                          # report only, with the PR list
go run ./scripts/dashboard-terraform-sync -apply                   # also writes every simple change
go run ./scripts/dashboard-terraform-sync -pr scatterplot -apply   # writes one PR's changes
go run ./scripts/dashboard-terraform-sync -spec path/to/openapi.yaml -apply -json gaps.json -report report.md
```

## Not done yet

- Docs aren't regenerated by the local run; `make docs` needs Terraform.
- Option A's script-written PRs have no acceptance test yet, so nothing to record.
- The baseline entries in `known_differences.yaml` haven't been reviewed.
- Top-level dashboard fields aren't compared yet, only widgets.
- Option A hasn't run. Option B ran once as a trial, before PRs were split by
  widget.
