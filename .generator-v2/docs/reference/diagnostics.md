---
ddoc:
  confluence_space: "API"
  confluence_parent: "7291536637"
  confluence_id: "7291470939"
---

# Interpreting a failed run

**Who this is for:** your run failed, or produced something you did not expect, and
you want to know why before changing anything.

`tfgen generate --report <path>` writes a JSON report; `-` writes it to stdout. It
carries run metadata (`run_id`, `generator_version`, a SHA-256 `spec_hash`, start and
finish times), one entry per emitted artifact file, a list of `skipped_operations`,
and summary counts. Run IDs and timestamps change every invocation, so a whole report
is never byte-for-byte reproducible; compare fields, not files.

> **There is no generated reference for the report yet,** because the report has no
> machine-readable contract in `internal/contracts/`. The statuses below are
> hand-maintained and may lag the code. When a schema lands, add a generated page
> rather than growing a field table here; see house rule 2 in
> [../README.md](../README.md).

Artifact entries carry a `name`, `kind`, `status`, output `path`, and any
`diagnostics`. Entries for declared artifacts also carry `tag`, the name of the
owning registry's OpenAPI tag. This can differ from the backing endpoint's tag.
Generation scripts use the resolved name and tag from this report for PR service
prefixes. Retired artifacts have no declaration and omit `tag`; their prefix
falls back to `core`. The statuses are `created`, `updated`, `unchanged`, `skipped`,
`failed`, `retired`, `retire_blocked`, and `registration_retired`. Note that each
generated *file* is its own entry, so the summary counts report entries rather than
logical artifacts. One data source producing a source file and an example counts as
two.

The rest of this page is the part that could not be generated from anything: what a
given outcome usually means.

> **This catalogue is partial by construction.** Diagnostic text is built inline
> across `internal/parser/` and `internal/model/` rather than from a central table,
> so there is no complete list to generate from. The entries below are the failures
> people actually hit. If you hit one that is not here, add it.

## First: did the run produce a report at all?

This distinction matters more than the exit code.

| Symptom | Meaning |
|---|---|
| A report was written, some artifacts `failed` | Per-artifact failure. Other artifacts were unaffected. Read their diagnostics. |
| **No report at all**, exit `1` | The run aborted before artifacts were evaluated, almost always spec loading. **Every artifact in the run was lost, including other teams'.** |
| Exit `3` | `--check` only: generated files or wiring would change. Not an error; regenerate and commit. |

## Whole-run aborts

These stop specification loading, so nothing is generated.

**`tag "<tag>": parser: invalid family registry ...`**: a tag registry does not
validate against the schema, or a tag/family is declared more than once. The commonest cause is a field that is not in the
contract, because `additionalProperties` is `false`:

```
- at '': additional properties 'ignore' not allowed
```

`ignore` specifically is documented in older material but was never merged. See the
unsupported table in [scope.md](scope.md). Fix the annotation in the spec; the
accepted fields are in [annotation.md](annotation.md).

**Reference cycle / depth exceeded**: a `$ref` re-enters its own path, or expansion
passed `--max-depth` (default 20). Raising the limit is rarely the answer; a cycle
usually indicates a schema that cannot be projected into a Terraform schema at all.

**Duplicate artifact claim**: two family blocks claim the same
`(artifact_kind, artifact_name)`. Names must be unique within a kind; a resource and
a data source may share one.

## Per-artifact failures

**`group.<role> names operationId "<id>", which the document does not declare`**:
an artifact's primary operation is missing. The diagnostic identifies the tag,
family, and block. Fix the operation ID in that block's group. Other artifacts
continue generating and the failed declaration appears in the report. Any
artifact failure prevents `--reconcile` from retiring orphans in that run.

**`cannot build attribute at "<path>": <kind> kind "<k>" is not representable`**:
a schema shape the model cannot express, at that attribute path. Check it against
the supported-shapes list in [scope.md](scope.md); `anyOf`, a `oneOf` used as a
map value, and a map whose values declare no type (see
[Unconstrained map values](#unconstrained-map-values)) are the usual answers.

**`resource schema merge conflict at "<path>"`**: the create, update, and read
bodies disagree about that path in a way the merge will not reconcile. Most often
one side has the field as an object and another as something incompatible. Fix the
spec; do not work around it in generated code.

**`id_strategy "<s>" is not yet supported (only data.id)`**: exactly what it says.

**`resource "<artifact>": group.<role> operation "<operation>": id_parameter "<parameter>": <reason>`**:
an explicit resource ID mapping cannot be honored. The artifact fails without
positional inference; unrelated artifacts can still generate. Check the exact,
case-sensitive OpenAPI path parameter name in every declared Read, Update, and
Delete. A query parameter with the same name does not satisfy the mapping.
The reason distinguishes a missing path argument, unsupported conversion,
multiple matching arguments, another argument claiming Terraform's `id`, or
Create requiring the selected parameter before response `data.id` exists.
Correct the mapping or lifecycle declaration; preserve an accurate API schema.
See [supported conversions and boundaries](scope.md#explicit-resource-id-path-binding).

Empty or non-string `id_parameter` values, or placement on a data source,
family, or group, fail registry validation before generation. Only resource
blocks accept the field.

**`resource "<artifact>": group.<role> operation "<operation>": inferred id path argument "<parameter>": <reason>`**
(or **`data source "<artifact>": operation "<operation>": inferred id path argument …`**):
without `id_parameter`, the terminal path parameter was inferred as Terraform's
`id`, but another required or optional argument also maps to `id`. Inference and
`id_parameter` share this check, so the artifact fails rather than binding both
arguments to one value. Rename the conflicting parameter in the spec.

**SDK binding failure**: the generated call cannot be resolved against the Go SDK.
Generation can still succeed, because OpenAPI-derived binding is authoritative and
the pinned SDK is only corroboration; the failure then surfaces at `make build`
instead. If the endpoint is newly added, the SDK bump has to land first.

**`refusing to overwrite <file>: it carries no Code generated by tfgen marker`**:
a hand-written artifact already occupies that path. Intentional takeover needs
`overwrites`; see [generating/resources.md](../generating/resources.md).

## Resource field exclusions

`exclude_fields` is an explicit resource-only setting, distinct from the
unsupported `ignore` spelling. See [scope and constraints](scope.md#explicit-resource-field-exclusions).

**Whole-run annotation errors:** an empty/non-array list, a non-string or
malformed path, duplicate entries, or placement on a data source fails registry
validation before a report is written. Correct the declaration using the
[annotation reference](annotation.md); paths must start with `data.attributes.`
and contain only exact named object properties.

**`resource "<artifact>": exclude_fields "<path>": <reason>`:** an otherwise
well-formed exclusion cannot be applied. The artifact fails and unrelated
artifacts can still generate. The reason distinguishes overlapping paths, no
matching CRUD request/response property, excluding identity, a required/defaulted
request property, a direct `oneOf` node, or unsupported collection/union
traversal. When a request/response caused the rejection, the diagnostic includes
its lifecycle role and operation ID. Check the actual body schemas and preserve
fields required by the API; do not remove them from the public spec as a workaround.

**`resource "<artifact>": exclude_fields omitted "<path>" from <roles>; API and shared schemas are unchanged`:**
an informational diagnostic confirming a successful exclusion. Review the matched
request/response roles; a path can legitimately be absent from some roles.
Exclusions run on private schema copies before SDK binding and merging. The
field has no Terraform attribute, request setter or response-to-state mapping,
while the API/SDK and unexcluded sibling artifacts keep their original schemas.
This message does not prove that a live API preserves existing values when the
field is omitted; verify that behavior during resource acceptance testing.

## Diagnostics that are not failures

| Severity | What to do |
|---|---|
| `info` | Read it. Envelope flattening diagnostics are normal, but this is also how the generator tells you a field you may care about is gone. |
| `warning` | Investigate before merging. Generation continued, but something needs a human. An unexamined warning is the most common route for a real problem to reach merge. |
| `error` | The artifact failed. |

Legacy operation declarations and schema-level `sensitive` overrides produce
warnings on stderr and remain ignored. Move declarations to tag families; use
`writeOnly` or `x-secret` for sensitivity. Warnings name the operation or source
line without printing annotation values.

CLI-level warnings, such as the pinned SDK being unavailable for corroboration,
go to stderr rather than attaching to an artifact entry, so check the run log as
well as the report.

## Retirement outcomes

Retirement is fail-closed, so a refusal is the system working.

- `retire_blocked`: the file has no tfgen marker, or a recorded cassette shows the
  artifact was adopted. Nothing is deleted; a human decides.
- `registration_retired`: a stale registration whose implementation files are
  already gone.

## Unconstrained map values

A diagnostic such as `cannot build attribute at
"resource.data.attributes.environments[].allocations"` followed by
`additionalProperties declares unconstrained values` identifies a map declared
with `additionalProperties: {}`, `additionalProperties: true`, or a value of
`type: object` without properties, also when written through a `$ref` or an
`allOf`. tfgen cannot choose a Terraform value type from that schema. When the
value is a `$ref`, the diagnostic names the component at the end of the `$ref`
chain instead, since that is where the type is missing.

For a single-level collection, the diagnostic names the collection attribute
itself, preserving the existing message format. A nested collection failure also
names the failing element, appending `[]` for each list item and `{}` for each map
value. For an attribute `labels`:

| Schema | Failing element path |
| --- | --- |
| `map<map<{}>>` | `labels{}{}` |
| `list<map<{}>>` | `labels[]{}` |
| `map<list<{}>>` | `labels{}[]` |

For example, a list of maps with unconstrained values reports
`model: cannot build attribute at "resource.labels": element at "resource.labels[]{}": collection element kind "unsupported" has no framework element type`
followed by the unconstrained-value explanation. The attribute path stays
unchanged; the additional element path identifies which `items` or
`additionalProperties` declaration needs fixing. Enclosing object collections
remain part of both paths, as in `environments[].labels{}{}`.

Describe the actual API values with a concrete schema or `$ref` under
`additionalProperties`. If the API returns an array, correct the declaration to
`type: array` with typed `items` instead. Do not choose a type merely to make
generation pass: the generated SDK and Terraform mapping must match the response.

## Optional create identity

`optional create data.id is unsupported` means a writable ID is present but
not required by the create schema. tfgen cannot infer caller/server assignment
semantics and refuses to emit an incomplete resource. Omit that artifact until
optional identity semantics are supported; preserve the authoritative API schema.
See [identity support and limitations](scope.md#caller-assigned-resource-identity).

## Caller-assigned identity conflicts

`caller-assigned identity reserves name` means a payload attribute or parent
path parameter already uses the generated create input's name. The generator
cannot safely alias those fields. Omit the artifact until an explicit mapping
is available; do not remove a real API property to bypass the collision.

`caller-assigned identity requires a response data.id` means the read schema
cannot supply API identity. Check the authoritative read schema and correct it
only if the API actually returns that field.

`data.id has an unsupported type or enum` means no safe SDK conversion was
found. Check the request schema's component reference, scalar type, and format.
See [identity support and limitations](scope.md#caller-assigned-resource-identity)
for supported conversions; do not change an accurate API contract to force emission.

## Non-string response identity

`non-string response IDs are unsupported` means response `data.id` would produce
a value incompatible with the string Terraform identity field. Generation stops
instead of emitting an invalid Go assignment. This applies to resource and
singular data-source identity, not ordinary payload attributes or plural result
items. Preserve the authoritative response schema; a generator conversion needs
to be implemented before adopting an API with such an ID. See
[Terraform identity](scope.md#terraform-identity).
