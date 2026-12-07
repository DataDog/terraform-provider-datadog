# Design-choice gaps: instructions for Claude

You're adding one dashboard feature that `scripts/dashboard-terraform-sync` couldn't add
by itself. A person reviews your change before it merges.

## Input

- The gap report is the JSON file the runner names. Gaps of kind `new-widget`,
  `nested-field`, `either-or` and `free-form` need you. So do simple gaps with
  `"applied": false`, which the script couldn't place.
- Handle one gap per run: the one the runner names, or else the first one in
  the report.
- Read the gap's `schema` in the spec copy the runner names.

## Rules

Follow the FieldSpec section of `AGENTS.md`. In short:

- Change only `datadog/dashboardmapping/` and the dashboard tests. Don't edit
  `engine.go` or `schema_gen.go`. If the gap needs an engine change, stop and
  say why in your summary.
- One `[]FieldSpec` var per OpenAPI schema, named after the schema, with the
  comment `// xFields corresponds to OpenAPI X.` (DTF-004)
- HCL block names are singular. Set `JSONKey` for plural JSON keys. Don't
  rename existing fields. (DTF-002)
- Use `TypeOneOf` for oneOf unions, like `widgetNumberFormatFields.unit`.
- Use `OmitEmpty: true` for optional fields. For bools and numbers where
  `false` or `0` means something, follow `AGENTS.md` and say what you chose.
  (DTF-001)
- Enum values must match the spec exactly. (DTF-007)
- Copy descriptions from the spec.
- For a new widget, add a `WidgetSpec` next to similar widgets and register it
  in `allWidgetSpecs`. Reuse shared fields such as `widgetCustomLinkField`.
- Don't add a `SchemaOnly` field with custom build code where a plain
  FieldSpec works. (DTF-005)
- Add a unit test in `datadog/dashboardmapping/` that builds and flattens a
  config using the new field. Add or extend an acceptance test config that sets
  it. (DTF-006) Don't record the cassette: the `ci/record-cassettes` label
  records it in CI after the PR opens.

## Before you finish

- Run `go build ./...` and `go test ./datadog/dashboardmapping/...`. Fix what
  fails in your change.
- Write a short summary for the PR description to the file the runner names:
  the gap, the HCL you chose and why, and anything you weren't sure about.
- Don't commit or push. The runner does that.
