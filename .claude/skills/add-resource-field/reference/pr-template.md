# Phase 6: PR template

CI requires:
- **Title:** `[datadog_<name>] Add \`<field>\` to <Resource Display Name>`. Take the display
  name from earlier PR titles for this resource (`git log --format=%s -- <resource file>`).
  Otherwise use the resource name in Title Case (`widget_rule` → Widget Rule), keeping
  acronyms uppercase (`aws_account` → AWS Account) and the product's spelling from the
  resource's Description (`on_call` → On-Call).
  Several fields: ``Add `a` and `b` to …``. A nested field uses its own name, not the path
  (`collect_x`, not `metrics_config.collect_x`).
- **Label:** `changelog/feature`
- **Base:** `master`

Use this body. Delete the `<if …>` lines that don't apply.

```markdown
<if cassettes were NOT recorded and replayed this run:>
> ⚠️ **Acceptance-test cassettes for the new field are not recorded yet.** The change builds
> and the tests compile, but behavior against the Datadog API isn't verified. Record against
> the Frog org before marking this PR ready for review (see "How to test").

## Summary
Adds `<field>` to `datadog_<name>`. <What it does in Datadog, from the spec description.>

- **`<field>`** (`<TF type>`, <Optional | Optional + Computed | Computed>): <behavior>.
  <Removal behavior.> API: `<Schema>.<field>` (<v1|v2>, `<OperationIds>`).

<if the resource has two implementations:>
Implemented in both the SDKv2 and Plugin Framework resources<, and added as Computed to the
data source>. <Any intended difference between the two, and why.>

<if client bumped:>
Bumps `datadog-api-client-go` to `<version>` for `<GoType>`.

## Changes
- `<resource file(s)>`: schema, <model,> request builder, state updater
- `<test file(s)>`: `<TestNames>`
- `datadog/tests/cassettes/<TestName>.{yaml,freeze}` <if recorded>
- `docs/resources/<name>.md`: `make docs` <or "edited by hand; excluded from `make docs`">
- `go.mod`, `go.sum` <if bumped>

## Testing
- `make build`: pass
- `<TestNames>`: <recorded and replayed green | not recorded; skipped in replay via `skipIfNoCassette` until recorded>
- Unit tests: <pass | none>
- Existing `<Resource>` tests, replay: <pass | not run | failure and cause>

## Reviewer notes
- <Optional/Computed choice, if not obvious>
- <Unrelated issues noticed but not changed>

<if not recorded:>
## How to test
<The record command and the replay command for the new tests, filled in, without keys>

🤖 Generated with [Claude Code](https://claude.com/claude-code)
```

Use the PR attribution line from the current system reminder if it differs from the last line.
