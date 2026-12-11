# Phase 2: OpenAPI lookup

## Contents
- Download the spec
- Resolve the attribute schemas
- List missing fields
- Check the Go client
- Write the Description

## Download the spec

Use `$DATADOG_OPENAPI_V1_SPEC` / `$DATADOG_OPENAPI_V2_SPEC` if set. Otherwise download the
spec **at the client commit pinned in `go.mod`**, so the fields and constraints match the Go
types you'll compile against:

```bash
SPECDIR="$(mktemp -d)"
V=v2   # or v1
REF=$(go list -m -f '{{.Version}}' github.com/DataDog/datadog-api-client-go/v2 | sed -E 's/.*-([0-9a-f]{12})$/\1/')
# REF is a commit hash for pseudo-versions (v2.x.y-0.<date>-<hash>); for a tagged release it's the tag itself
curl -fsSL "https://raw.githubusercontent.com/DataDog/datadog-api-client-go/$REF/.generator/schemas/$V/openapi.yaml" -o "$SPECDIR/$V.yaml"
```

If the field isn't in that spec, it needs a client bump. Download the `master` spec instead
(replace `$REF` with `refs/heads/master`), use it for the rest of the run, and plan the bump.

For a broad request ("which fields are missing?"), also run `fields` on the `master` spec, since
new fields usually land there first. Report fields only on `master` as "In pinned client: no".
If you will bump, diff the flags of fields the resource already has between the two specs: a
`required` that was dropped or a changed constraint can change an existing validator. Offer
those as checkpoint 2 decisions; don't change them silently.

## Resolve the attribute schemas

Run the script for the create, update and get operations:

```bash
S=.claude/skills/add-resource-field/scripts/inspect_fields.py
python3 $S --spec "$SPECDIR/$V.yaml" op <OperationId>
```

Output shape for a v2 (JSON:API) operation:

```
CreateWidget: POST /api/v2/widget
request:  WidgetCreateRequest .data -> WidgetCreateData .attributes -> WidgetCreateAttributes
response 200: WidgetResponse .data -> WidgetData .attributes -> WidgetAttributes
```

- v2: the fields are in the last schema of the chain. Relationship fields are in `*Relationships`.
- v1: the body is usually the object itself.
- If create and update use different schemas, inspect both, and note fields that only appear
  in the create schema: their shape depends on what the spec description says.
- If an operationId is misspelled, the script prints the closest matches.
- If the user named a field inside a nested object, run `fields` on that object's schema
  directly instead of on a large top-level schema.
- If the response chain stops at `*Data` with no `.attributes`, the fields are in a sideloaded
  `included` schema. Look at the response schema's `included` items and run `fields` on them.

## List missing fields

```bash
python3 $S --spec "$SPECDIR/$V.yaml" fields <RequestSchema> \
  --response-schema <ResponseSchema> --resource-file <resource file(s)>
```

```
present name: string [required]
MISSING new_option: object -> WidgetNewOption []
    desc: Additional options for the widget.
    MISSING enabled: boolean [required]
# Response-only fields (Terraform: Computed only):
MISSING created_at: string(date-time)
```

Flags: `required`, `nullable`, `readOnly`, `deprecated`, `default=…`, `NOT-IN-RESPONSE`, plus
spec constraints (`minimum=…`, `maxLength=…`, `minItems=…`, `minProperties=…`, `pattern=…`) to
turn into validators. `NOT-IN-RESPONSE` and the response-only list compare top-level fields
only; check nested fields with `fields` on the nested response schema.

A `oneOf` field, or a schema that is itself a `oneOf`, lists each `variant <Schema>:` with its own
fields. Expansion stops at `--depth` (default 2) and prints `… not expanded (… run: fields <Schema>)`.
Run that command to go deeper, or start with `--depth 4` for deeply nested resources. For a
new variant, run `fields <OneOfSchema>` directly. When the user asks for a new "type" or
"kind" of something, the answer is usually a variant whose fields are MISSING. Its
discriminator enum (often `<x>_type`) shows up as present, with the new value in its `enum`.

The present/MISSING mark only checks whether the quoted field name appears in the files.
Verify each result before showing the list to the user:
- **False present:** common names (`name`, `type`, `tags`, `query`) appear for unrelated
  reasons; a variant's `type` discriminator matches the resource's other uses of `"type"`; the
  only match is a code comment, or the same name in another branch of the schema (a sibling
  block's `queries`). Check that each hit is code for this field.
- **False MISSING (renamed):** the Terraform attribute name differs from the API field name.
  This is common for lists: plural API arrays are often singular repeated blocks (`actions` →
  `action`), and vice versa. Grep for the Go getter (`Get<PascalField>`) to confirm. The script
  already tries the snake_case and singular forms (`isEnabled` → `is_enabled`, `queries` →
  `query`) and prints `present(<name>)` when one matches; check those rows the same way.
- **False MISSING (flattened wrapper):** the resource exposes a nested API object's fields at
  the top level, so the wrapper looks missing. Run `fields` on the inner schema instead.
- `readOnly` fields in a request schema are response-only, and `deprecated` fields are not
  offered unless the user asks.

Descriptions are cut at 110 characters. Before deciding a field's shape, re-run `fields` with
`--full-desc` on the schema that holds it. The full text often states defaults ("Defaults to
`false`"), cross-field requirements and create-time behavior that the flags don't show.

## Check the Go client

The `-> <Name>` in the output is the Go type:

```bash
go doc github.com/DataDog/datadog-api-client-go/v2/api/datadogV2.<RequestType>.Set<PascalField>
go doc github.com/DataDog/datadog-api-client-go/v2/api/datadogV2.<ResponseType>.Get<PascalField>Ok
```

Use `datadogV1` for v1. If `go doc` fails, the field needs a client bump (Phase 4).

## Write the Description

For each chosen field, start from the spec text and add any constraints the spec states in
prose (mutual exclusion, preview status). A server-side default with no schema default reads
"Datadog sets it to `false` when it isn't set." Don't write "Defaults to `false`.", which
reads like a schema default. Never write "Valid values are …": the provider
generates that from enum validators.
