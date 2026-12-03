# Dashboard spec sync

When the public Datadog API spec adds a dashboard field, enum value or widget, the Terraform provider should follow. `.github/workflows/dashboard-terraform-sync.yml` does that every weekday and opens small draft PRs for a person to review.

## Pieces

| Piece | Path | Uses AI? |
| --- | --- | --- |
| Gap finder and writer | `scripts/dashboard-terraform-sync/` | No |
| Paths to skip, with reasons | `scripts/dashboard-terraform-sync/known_differences.yaml` | No |
| Updated sync skill (approved installation required) | `.claude/skills/dashboard-terraform-openapi-sync/` | Claude |
| Skill invocation and result collection | `scripts/dashboard-terraform-sync/skill_handoff.py` | No |
| Token policy for opening PRs | `.github/chainguard/self.dashboard-terraform-sync.open-pr.sts.yaml` | No |

The script compares the dashboard part of the spec (`WidgetDefinition` in the v1 spec of `datadog-api-client-go`) with what the FieldSpec engine maps. It writes the simple gaps itself: new enum values; new string, bool, number and string-list fields; and widget-level blocks the engine already maps on other widgets, such as `custom_link`. It lists the rest for Claude (new widgets, nested blocks, either/or unions) or for a person (fields the spec dropped, or required fields that aren't mapped). With no gap, nothing happens.

## Small PRs

The script splits the work into draft PRs and lists them under `prs` in its JSON report:

-   One PR per widget for the changes the script writes. Widgets whose changes edit the same shared FieldSpec list share a PR, so two PRs never edit the same lines.
-   One PR per gap that needs a design choice. Each run handles one.

Each PR has an id (the widget, or `design-<widget>-<path>`), a branch (`dashboard-terraform-sync/<id>`) and a title, such as `` [datadog_dashboard_v2] Add `palette` to the scatterplot widget ``. Titles start with `[datadog_dashboard_v2]`, which also covers `datadog_dashboard`: both resources run on the same engine. With `-pr <id>`, the script applies and reports only that PR.

## The workflow

Four jobs, each with only what it needs:

1. `find` runs the script and lists the PRs to open. It skips a PR whose branch already has an open PR, so a run never overwrites commits a person added. No AI, no secrets.
2. `design` invokes the updated sync skill in unattended mode on one design gap, with a read-only token and the Anthropic key only. It collects the skill's PR body and JSON report into a patch artifact. Skipped when no gap needs it; a stopped gap produces no publishable artifact.
3. `verify`, one job per PR, writes the widget's changes or applies Claude's patch, regenerates docs and runs the tests. No AI, no secrets.
4. `open-pr`, one job per PR, checks the patch only touches allowed paths, then opens a draft PR with a dd-octo-sts token. It never runs Claude.

Before it can run:

-   install an approved copy of the updated skill at the path above, including `references/unattended.md`. Private skill content is not included in this change. Preflight fails before calling Claude when the dependency is absent;
-   an `ANTHROPIC_API_KEY` secret on the repository, used only by `design`;
-   approval of the dd-octo-sts policy;
-   the workflow on `master`. GitHub only runs a schedule, or offers "Run workflow", for workflows on the default branch.

## PR checks

`dashboard-terraform-sync-check.yml` runs on pull requests that change the sync scripts, workflow or dashboard mappings, including stacked PRs. It tests the Go detector and Python handoff with synthetic skill fixtures, then reports gaps against public client commit `4adb1143224a14be48241d2481d29e07f4d6def8`. The report is attached to the Actions run. This check needs no private skill, model credential or GitHub write token. It does not call the generation or PR-opening jobs; those remain gated on the dependencies above.

## Skill handoff

The source spec is resolved to a public client commit before downloading it. The invocation passes the actual unattended arguments:

```
/dashboard-terraform-openapi-sync unattended spec=<local file> spec_commit=client=<sha>,spec=<sha or unknown> scope=<one PR id> out=<output directory>
```

`skill_handoff.py prepare` stages the complete skill under `out/skill/runtime/` and emits that prompt. Claude loads the staged skill through `--add-dir`. It writes `pr-body.md` and `sync-report.json`, including stopped/deferred gaps and tests to record later. The collector rejects missing outputs, a mismatched source, engine changes, disallowed paths and empty patches. It includes newly created test files while excluding `out/`, including the staged skill, from the generated patch. The model job has no GitHub write access and never records cassettes or opens the PR.

For a local handoff check, supply the skill directory explicitly:

```sh
python3 scripts/dashboard-terraform-sync/skill_handoff.py prepare \
  --skill-dir /path/to/approved/dashboard-terraform-openapi-sync \
  --spec out/openapi.yaml --source out/spec-source.json \
  --gap-report out/design-gap.json --out out/skill
```

`out/spec-source.json` is the public GitHub commit response used to fetch the spec. The printed prompt and `out/skill/prompt.md` are identical. This command prepares the handoff only; a live model run still requires Claude and model authentication. Test the handoff without either:

```sh
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p 'test_dashboard_sync_skill.py' -v
```

## Try the script locally

```
go run ./scripts/dashboard-terraform-sync                          # report only, with the PR list
go run ./scripts/dashboard-terraform-sync -apply                   # also writes every simple change
go run ./scripts/dashboard-terraform-sync -pr scatterplot -apply   # writes one PR's changes
go run ./scripts/dashboard-terraform-sync -spec path/to/openapi.yaml -apply -json gaps.json -report report.md
```

## Not done yet

-   The script doesn't write tests for the fields it adds. A person adds them, and records cassettes with test-org keys.
-   The baseline entries in `known_differences.yaml` haven't been reviewed.
-   Top-level dashboard fields aren't compared yet, only widgets.
-   The workflow hasn't run in CI yet.
