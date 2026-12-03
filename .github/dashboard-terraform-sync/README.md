# Dashboard spec sync

When the public Datadog API spec adds a dashboard field, enum value or widget,
the Terraform provider should follow. `.github/workflows/dashboard-terraform-sync.yml`
does that every weekday and opens small draft PRs for a person to review.

## Pieces

| Piece | Path | Uses AI? |
| --- | --- | --- |
| Gap finder and writer | `scripts/dashboard-terraform-sync/` | No |
| Paths to skip, with reasons | `scripts/dashboard-terraform-sync/known_differences.yaml` | No |
| Instructions for gaps that need a design choice | `.github/dashboard-terraform-sync/prompts/design-choice.md` | Claude |
| Token policy for opening PRs | `.github/chainguard/self.dashboard-terraform-sync.open-pr.sts.yaml` | No |

The script compares the dashboard part of the spec (`WidgetDefinition` in the
v1 spec of `datadog-api-client-go`) with what the FieldSpec engine maps. It
writes the simple gaps itself: new enum values; new string, bool, number and
string-list fields; and widget-level blocks the engine already maps on other
widgets, such as `custom_link`. It lists the rest for Claude (new widgets,
nested blocks, either/or unions) or for a person (fields the spec dropped, or
required fields that aren't mapped). With no gap, nothing happens.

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

## The workflow

Four jobs, each with only what it needs:

1. `find` runs the script and lists the PRs to open. It skips a PR whose
   branch already has an open PR, so a run never overwrites commits a person
   added. No AI, no secrets.
2. `design` runs Claude on one design-choice gap, with a read-only token and
   the Anthropic key only. Its output is a patch. Skipped when no gap needs it.
3. `verify`, one job per PR, writes the widget's changes or applies Claude's
   patch, regenerates docs and runs the tests. No AI, no secrets.
4. `open-pr`, one job per PR, checks the patch only touches allowed paths,
   then opens a draft PR with a dd-octo-sts token. It never runs Claude.

Before it can run:

- an `ANTHROPIC_API_KEY` secret on the repository, used only by `design`;
- approval of the dd-octo-sts policy;
- the workflow on `master`. GitHub only runs a schedule, or offers "Run
  workflow", for workflows on the default branch.

## Try the script locally

```
go run ./scripts/dashboard-terraform-sync                          # report only, with the PR list
go run ./scripts/dashboard-terraform-sync -apply                   # also writes every simple change
go run ./scripts/dashboard-terraform-sync -pr scatterplot -apply   # writes one PR's changes
go run ./scripts/dashboard-terraform-sync -spec path/to/openapi.yaml -apply -json gaps.json -report report.md
```

## Not done yet

- The script doesn't write tests for the fields it adds. A person adds them,
  and records cassettes with test-org keys.
- The baseline entries in `known_differences.yaml` haven't been reviewed.
- Top-level dashboard fields aren't compared yet, only widgets.
- The workflow hasn't run in CI yet.
