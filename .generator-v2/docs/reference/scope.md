---
ddoc:
  confluence_space: "API"
  confluence_parent: "7291536637"
  confluence_id: "7291536545"
---

# Scope: what tfgen supports today

**Who this is for:** anyone asking "can tfgen generate this?", before annotating,
before reviewing, before filing a bug.

This is the only page that states what the generator can and cannot do. Other pages
link here rather than summarising, so there is exactly one place to change when
support changes, and exactly one place to check.

> **Changing what tfgen supports? Edit this page in the same pull request.** The
> previous documentation set stated the supported artifact kinds on seven separate
> pages, so when resource generation landed, all seven became wrong at once.

## Artifact kinds

| Kind | Status |
|---|---|
| **Resource** (full CRUD) | **Supported and shipping.** Generation landed in #4227. Four generated resources are in the provider today: the Databricks, Elastic Cloud, Snowflake, and Twilio integration-account resources. |
| **Data source**, singular | **Supported by the generator; none currently shipped.** tfgen emits them and the golden snapshots cover them, but `generatedDatasources` in the provider is an empty slice; no generated data source has been adopted yet. |
| **Data source**, plural | Same: emitted and covered, none shipped. |

If you are generating a data source, you are the first. That is workable. See
[generating/data-sources.md](../generating/data-sources.md), but expect to be the
one who discovers the rough edges, and budget time for the acceptance test.

## API surface

- **Datadog v2 only.** There is no V1 spec slice and no V1 support.
- The endpoint and its models must exist in the **Go SDK version pinned by the
  provider**. OpenAPI-derived binding is authoritative and generation can succeed
  before the SDK catches up, but the provider will not compile. SDK update and
  provider build are separate gates.
- Resource Create, Read, and Update may return different response wrappers when
  their JSON:API `data` members reference the same named object component. The
  generated state mapper accepts that shared SDK data type. Different, inline,
  or non-object data shapes across distinct wrappers remain unsupported.
- Create, Read, and any supported Update require named response bodies to
  populate resource state. Bodyless responses are supported only for Delete.

## Terraform identity

Only `data.id` is supported for data-source identity. The annotation schema accepts
all four `id_strategy` values, and the parser carries them, but emission rejects the
others with `id_strategy %q is not yet supported (only data.id)`.

Resource and singular data-source IDs are Terraform strings. Response `data.id`
fields that map to integer, floating-point, or boolean values fail generation;
ordinary numeric attributes and IDs inside plural result items retain their own
types. Existing string, named string-enum, and UUID response mappings are retained.
Request-body ID conversion is separate from this response restriction; it does
not relax the existing schema-merge checks between lifecycle operations.

### Explicit resource ID path binding

Resource blocks may set `id_parameter` to an exact, nonempty OpenAPI path
parameter name. `id_strategy` selects where the Terraform ID comes from
(emission currently supports response `data.id`); `id_parameter` selects which
path argument receives that computed ID. It does not change extraction. For
example:

```yaml
x-datadog-tf-generator:
  feature_flag:
    resource:
      id_parameter: feature_flag_id
      group:
        create: CreateFeatureFlag
        read: GetFeatureFlag
        update: UpdateFeatureFlag
        delete: ArchiveFeatureFlag
```

Every declared Read, Update, and Delete must accept that same named path
parameter. Its URL position does not matter: both
`/feature-flags/{feature_flag_id}/archive` and
`/feature-flags/{feature_flag_id}/environments/{environment_id}` bind
`feature_flag_id` to computed `id`. Other parameters remain required inputs;
they retain their SDK order and conversions, and import retains those parent
components followed by the API ID. A resource without other path inputs imports
with the API ID alone. The selected parameter contributes no separate input or
extra import component. Omitting the annotation preserves existing positional
inference, including for sibling artifacts sharing the same operations.

Supported path conversions are Go strings, UUIDs, integers (`int`, `int32`,
`int64`), floating-point values (`float32`, `float64`), booleans, and named SDK
string enums with a validating constructor. UUIDs and numeric/boolean values
are parsed from Terraform's string ID. Collections, objects, date-time values,
and other unsupported conversions fail the artifact. Invalid selection never
falls back to inference: a missing parameter, a competing argument named `id`,
or a Create operation requiring the selected parameter fails with the artifact,
lifecycle role, operation ID, and parameter name. Positional inference shares the
ambiguity and competing-`id` checks; an inferred argument of an unsupported type
is still reported per argument by the emitter, from the same conversion table.

The annotation is resource-only. Different names per lifecycle, new extraction
strategies, and a response-derived ID required during Create are unsupported.
The author asserts that response `data.id` is semantically valid for this path
parameter; the generator cannot verify that relationship. Local mock-API tests
verify routing and conversion, and do not establish live-API behavior. Release
both the generator and OpenAPI transformer with annotation support before adding
it to a source spec; see the [rollout record](../decisions/0006-explicit-resource-id-parameter.md).

## Explicit resource field exclusions

A resource block may set `exclude_fields` to a nonempty list of exact API body
property paths, such as `data.attributes.migration_metadata`. This is an explicit
choice to leave API-only properties outside one Terraform resource, not an
automatic fallback for unsupported schema shapes. The public API and SDK retain
the fields.

The generator removes matches from artifact-local copies of all declared CRUD
request and response schemas **before SDK binding**, lifecycle construction and
schema merging. An excluded object or map removes its whole subtree, so an
unbindable inline `oneOf` inside that subtree cannot fail SDK binding. Shared
operations and sibling artifacts are unchanged. Omitting the setting preserves
existing behavior, including SDK-binding and representability failures for
included fields.

Paths must start with `data.attributes.` and traverse named object properties.
Each path must match at least one CRUD request or response; it need not occur in
every role. Wildcards, array indexes and traversal through arrays, maps or unions
are unsupported. Directly excluding a `oneOf` node is also unsupported; excluding
an optional enclosing object/map is supported. Unmatched or overlapping paths,
identity fields, required request properties and defaulted request properties fail
the artifact. The default guard prevents the SDK from silently filling a field
Terraform intended to omit. Required response properties may be excluded.

The setting is resource-only. Malformed lists/paths, duplicate entries and
placement on a data source fail annotation validation. Successful exclusions are
reported with their paths and matched roles; see
[exclusion diagnostics](diagnostics.md#resource-field-exclusions).

Spec authors must verify that omitting the fields preserves the API behavior they
need for both new and imported objects. Exclusion sends neither null nor an empty
object as a substitute, and removing a previously released Terraform attribute
still needs a compatibility plan. Confirm the source-spec transformer carries
and validates the annotation before adoption; the generator change alone does
not establish end-to-end pipeline support.

## Shared PUT resources

When Create and Update use the same PUT, a GET on the same path can look up
the record by its parent inputs. Both operations must require only the same
path parameters, with no `id_parameter` or required request `data.id`. Import
takes those inputs in GET argument order, e.g. `<project_id>:<region_id>`.
GET must return a non-null `data.id`; do not append it to the import string.
Create omits an optional writable `data.id` (which must have no default).
Update sends the ID from prior state.

For required, non-null object lists on a shared PUT, an explicit empty list
stays `[]` in requests and state. Within the list, optional computed fields
without defaults do not inherit values by position, and omitting an optional
nested object removes it. The API must reconcile child identity on reorder.
On refresh, GET replaces the list, including nested fields. The response must
return configurable values such as key aliases because old list positions
cannot reliably identify an item after an external edit.

## Mutation options and delete actions

Create, Update and Delete send `creation_source=TF` only when the operation
declares an optional query parameter with a named string enum containing `TF`.
When a Delete POST declares both completion (200 or 204) and creation or
acceptance (201 or 202), only 200 or 204 confirms completion; 404 means
already absent. A pending response is an error and retains state.

## Schema shapes

The nullable UUID association behavior proposed in
[decision 0007](../decisions/0007-nullable-uuid-associations.md) makes an optional
scalar UUID configuration-owned when both Create and Update accept null and no
static default applies. Removing it from configuration sends explicit JSON null;
unknown values do not clear it. Configurable scalar UUIDs use the existing
`validators.CanonicalUUIDValidator()` to require canonical lowercase input,
matching UUID collection elements and the response mapping. Required/defaulted
fields keep their existing presence rules; computed-only UUIDs and UUID collection
elements keep their existing behavior. Review the decision's compatibility and
release order before regenerating a released resource.

Resource fields writable in Create but absent or `readOnly: true` in the Update
request require replacement when changed. This is inferred from request properties;
no field annotation is needed. Mutable siblings continue to update in place,
and response-only fields remain computed. The rule also applies to nested
objects and collections. Without an Update operation, all configurable inputs
require replacement.

For immutable nested objects and object lists, parent modifiers check presence
and list structure while writable descendants check their own values. Computed
descendants becoming unknown during planning do not force replacement when a
mutable sibling changes.

For a create-only write-only secret, replacement is triggered by changing the
plaintext fallback or the write-only version attribute. The write-only value
itself is never stored or compared. Update-only write-only secrets remain
unsupported because Create cannot configure them.

Known, non-null configured top-level fields accepted only by Update are initialized
through an Update call after Create. Response-backed fields skip initialization
only when the Create response returns the configured value. An omitted response
field still requires initialization; request-only controls are sent when configured.
If initialization fails, the created resource ID is
retained in state so it can be refreshed or destroyed.
Update-only descendants inside a shared Create/Update object or collection
remain unsupported and fail generation with their schema path.

An explicit `null` returned for a nullable scalar response field (the SDK
`Get<Field>Ok()` getter reports `ok == true` with a `nil` pointer) is mapped to
Terraform `null` for computed-only attributes, clearing any prior non-null
value. Response mapping is shared by `Create`, `Read`, and `Update`, so this
applies on every lifecycle call. Required and optional+computed attributes keep
their current value on an explicit `null`, because `Create` and `Update` start
from the plan and Terraform requires a known planned value to survive apply.
The configuration-owned nullable UUID associations described above also map an
explicit null to Terraform null, so refresh observes a cleared association.
The resource or singular data source `id` is never cleared by a response.
Omitted scalar fields (`ok == false`), non-nullable fields, and request-only
fields are left untouched by response mapping. `Create` and `Update` normalize
any computed value still `Unknown` after mapping to `null` before saving state.

**Supported:**

- scalars, nested objects, lists, and sets
- object maps, via `additionalProperties`
- primitive collections (lists, sets and maps) whose elements carry a format or
  are a named string enum; see [Primitive collections](#primitive-collections)
- `allOf`: compatible branches are merged during normalization; conflicting
  intersections are recorded as unsupported at the affected node
- `oneOf`: discriminated unions, at their own position or inside a list

**Not supported:**

- `anyOf`: retained as an explicit unsupported node with a reason, never guessed at
- a `oneOf` used as a **map value**
- reference cycles, and expansion deeper than `--max-depth` (default 20): both stop
  specification loading rather than failing a single artifact

An unsupported shape fails its artifact with a diagnostic instead of emitting a
partial schema. Independent artifacts in the same run are unaffected, unless the
failure prevented the spec from loading at all.

## Object collections

An array of objects becomes a `schema.ListNestedAttribute` by default. With
`uniqueItems: true`, tfgen emits a `schema.SetNestedAttribute` instead. For
resources every body declaring the array must agree, just as for primitive
sets. Arrays of `oneOf` envelopes still use lists.

Use this mapping only when order is immaterial. OpenAPI checks uniqueness of
whole objects, not their logical keys. Terraform may collapse identical entries
before sending them, and set elements cannot be indexed. For example, targeting
weights are a set, but rules and rollout steps remain ordered lists.

The provider rebuilds set elements from the response, never from the previous
element at the same index. A response-backed set with a request-only descendant
fails generation: there is no safe position at which to restore that value.
Inside a configurable set, read-only objects and collections are typed values
so Terraform can match elements without comparing their nested server fields.
For sets in a shared PUT's replacement list, updates also recompute omitted
fields: two list entries may have identical configured sets but different IDs.

## Primitive collections

An array whose element is a primitive becomes a `schema.ListAttribute`, or a
`schema.SetAttribute` when the array declares `uniqueItems: true`.
`additionalProperties` with a primitive value becomes a `schema.MapAttribute`.
This applies to resources and data sources alike. Nested primitive collections
(such as a list of lists or a map of lists ending in an identity-format
primitive, `int32`, or `float`) are supported on data sources and response-only
resource attributes; they are currently unsupported on resource requests, even
for identity formats.

For a resource, a set is emitted only when every body that declares the array
(Create request, Update request, Read response) also declares
`uniqueItems: true`. A disagreement keeps a list and records an info
diagnostic naming the path: a response that may contain duplicates cannot be
stored in a Terraform set. The generator does not compare against a
hand-written resource: when it models an attribute as a set and the spec array
does not declare `uniqueItems: true`, the generated list is a breaking schema
change. Do not take that resource over until the spec declares `uniqueItems` or
the change is accepted explicitly.

An element format should be declared on every body or on none. When some
bodies declare one and others do not (for example, Create and Update send plain
strings while Read returns `format: uuid`), generation records a warning naming
the path and the bodies on each side. It still uses the declared format for
every body, which may not match the SDK type for the bodies without it.

Supported element formats, converted on the request and back into state:

| Element | Terraform element | SDK element | Conversion |
|---|---|---|---|
| `integer`, unformatted or `int64` | `types.Int64Type` | `int64` | none |
| `integer`, `int32` | `types.Int64Type` | `int32` | cast each element; configured values must fit in an `int32` |
| `number`, unformatted or `double` | `types.Float64Type` | `float64` | none |
| `number`, `float` | `types.Float64Type` | `float32` | cast; state reads back the shortest float32 decimal; configured values must round-trip through `float32` |
| `string`, `date-time` | `types.StringType` | `time.Time` | RFC 3339 parse; state converts to UTC and formats with `time.RFC3339Nano`; configured values must already be in that canonical UTC form |
| `string`, `uuid` | `types.StringType` | `uuid.UUID` | `uuid.Parse`; state writes the canonical lower-case form; configured values must already be canonical |
| `string`, any other format the SDK keeps as a Go string (`email`, `uri`, ...) | `types.StringType` | `string` | none |
| named string enum | `types.StringType` | the SDK enum | `New<Enum>FromValue` on the request; `string(...)` in state |
| named integer enum, unformatted, `int32` or `int64` | `types.Int64Type` | the SDK enum (a named `int32` for unformatted and `int32`, `int64` for `int64`) | `New<Enum>FromValue` on the request, casting to `int32` first for an `int32` enum; `int64(...)` in state; every member must fit the SDK enum's type |
| `boolean` | `types.BoolType` | `bool` | none |

A configurable enum collection also gets a per-element validator, e.g.
`listvalidator.ValueStringsAre(stringvalidator.OneOf(...))` or
`setvalidator.ValueInt64sAre(int64validator.OneOf(...))`, so an invalid
member is reported at its own element path during validation. For an `int32`
integer enum the validator checks the configured `int64` before the narrowing
cast, so a value that would wrap onto a member is rejected; the enum elements
get no separate format validator.

A configurable collection whose elements are narrowed or canonicalized on the
way into state gets a per-element validator from
`datadog/internal/validators`, so a value Terraform would read back differently
is rejected at plan time instead of failing apply with an inconsistent result:

| Element | Validator | Rejects |
|---|---|---|
| `integer`, `int32` | `ValueInt64sAre(validators.Int32RangeValidator())` | values outside `[-2147483648, 2147483647]`, which the cast would wrap |
| `number`, `float` | `ValueFloat64sAre(validators.Float32RoundTripValidator())` | values that overflow or lose precision as a `float32`, e.g. `0.123456789` |
| `string`, `date-time` | `ValueStringsAre(validators.CanonicalRFC3339Validator())` | anything other than canonical UTC `time.RFC3339Nano`, e.g. `+02:00` or `+00:00` offsets and `.000Z` |
| `string`, `uuid` | `ValueStringsAre(validators.CanonicalUUIDValidator())` | upper-case, braced or otherwise non-canonical forms |

These validators are only added to configurable resource attributes; data
sources and response-only attributes have no configured values to check. A
value that still fails conversion during apply (an unparsable date-time or
uuid) fails the request with an error naming the attribute and the element
index or key.

**Not supported**, each failing its artifact with a diagnostic naming the format
and the element's schema path:

- `date`, `binary` and any other format without a conversion above. The SDK
  spells a `date` element as `time.Time`, which serializes as a full RFC 3339
  timestamp and fails to decode a date-only value, so it cannot round-trip
  until the SDK gains a date type; a `binary` element is an `io.Reader`
- a `number` or `boolean` enum element, an integer enum with a member outside
  its SDK type, an enum with a `date-time` or `uuid` format, and an inline enum
  element on a resource request (the SDK has no named type for it)
- a nested primitive collection (such as a list of lists or a map of lists) on a
  resource request, even for identity formats
- a formatted (non-identity) or enum element inside a nested collection on a
  resource request, or `date-time`, `uuid`, or enum elements inside a nested
  collection on a data source or response-only resource attribute (`int32`,
  `float`, and identity formats are accepted there via framework reflection)

Enum values the API returns that the pinned SDK does not declare are decoded by
the SDK as it decides; the generator adds no handling for them.

## Secrets and sensitivity

- An OpenAPI property marked `writeOnly: true` becomes Terraform write-only
  handling: the generated schema replaces it with three attributes — `<attr>_wo`
  and `<attr>_wo_version` for Terraform 1.11+, plus a stateful plaintext
  `<attr>` as the fallback for older Terraform. The two halves are mutually
  exclusive, and the plaintext one carries `PreferWriteOnlyAttribute`, so a
  1.11+ user is steered to the write-only path while a pre-1.11 user can still
  apply the resource.
- Requiredness lands on the pair, not on either half: a secret the API requires
  on create becomes `ExactlyOneOf(<attr>, <attr>_wo)`, and an optional one
  becomes `ConflictsWith`. Neither attribute is ever `Required` on its own,
  since either one alone satisfies the API — and keeping `Required` off
  `<attr>_wo` is also what lets older Terraform plan the resource. Older
  Terraform loads a write-only attribute's schema without complaint, but the
  framework rejects a non-null write-only value against a pre-1.11 client while
  accepting an unset one, so a `Required` `<attr>_wo` can be satisfied from
  neither side: omitting it fails the required-argument check and setting it
  fails the version check.
- `x-secret: true` or `writeOnly: true` marks an attribute Terraform-sensitive.
  Legacy `x-datadog-tf-generator.sensitive` overrides are ignored.
- Sensitive and `x-secret` redact from display; they do **not** keep values out of
  Terraform state. Only write-only handling does that.

Generated and hand-written resources share the same three-attribute pattern via
`datadog/internal/fwutils`. Generated resources pass
`WriteOnlySecretModeDual`, which differs from hand-written
`WriteOnlySecretModeLegacy` only in honouring `Required`: Legacy predates it and
always forces `ExactlyOneOf`.

## What a green run does not prove

A successful `tfgen generate` means the operation was representable and the code was
written. It does not mean:

- the provider compiles; that is `make build`
- the generated call works against the API; that is a recorded cassette
- the acceptance test is meaningful; the generated test is a **scaffold** with TODOs
- the API still behaves as recorded; that is live validation

See [shipping/](../shipping/README.md).

## Not supported, and sometimes assumed to be

Two of these are listed because earlier documentation described them as working.

| Thing | Reality |
|---|---|
| `ignore` annotation spelling | **Does not exist.** It was never merged to the default branch. Use the resource-only [`exclude_fields`](#explicit-resource-field-exclusions) contract for explicit property exclusion. Passing `ignore` still fails annotation validation because `additionalProperties` is `false`, aborting the run before a report is written. Upstream transformer acceptance of `ignore` does not make it a supported tfgen setting. |
| `tfgen verify` | Registered, performs no checks, returns success. A passing `verify` is evidence of nothing. |
| Go hooks / `--hooks-root` | Accepted and ignored. Hook discovery is not implemented. |
| `--quiet` | Accepted and ignored. |
| Resource retirement via `overwrites` | Retiring a generated artifact that replaced a hand-written one does not resurrect the original. |

## Known gaps worth knowing before you start

- Generated acceptance tests are scaffolds requiring human completion. This is
  currently the main cost of adopting a generated artifact.
- Array `minItems` is not emitted as a Terraform list-length validator. For
  example, a required `queries` list can still pass `terraform validate` when
  empty even if the API requires at least one query. Check API constraints as
  part of acceptance testing; requiredness alone does not enforce list length.
- Artifact processing in the delivery pipeline is sequential.
- Retirement is fail-closed: a file without the tfgen marker, or one with a recorded
  cassette, is never deleted automatically.

## Caller-assigned resource identity

When the create request requires a writable JSON:API `data.id`, tfgen exposes
required nonempty `name` with replacement-on-change semantics. Create sends that
value as `data.id`; computed `id` comes from the API response. Read, update
(including its body ID), and delete use the API ID, including when it differs
from the configured name. Refresh preserves the configured name. Import accepts
the API ID. With an update API, import leaves `name` unset; the first apply
adopts the configured name through an update using the canonical ID, without
recreating the resource. Later name changes require replacement. Without an
update API, refresh initializes an absent name from the API ID; configure that
canonical name to avoid replacement.

The generator reserves `name` for this input and rejects collisions with an
existing top-level attribute or path parameter. A response `data.id` is required.
Named enums backed by a Go string use the SDK's validating constructor before
sending the request. Anonymous enums and enums whose format maps to another Go
type (including numeric and UUID enums) fail generation. Scalar conversions are
shared with update-body handling.

An absent or read-only create ID retains computed-only identity. Optional writable
create IDs fail generation outside the [shared PUT lookup](#shared-put-resources)
because assignment semantics cannot be inferred.
Preserve the authoritative API schema instead of bypassing these diagnostics.
Lifecycle acceptance coverage is still required before adopting a generated
resource. The HTTP fixture tests canonical-ID routing, not the live API's
normalization rules. See the [identity decision](../decisions/0005-separate-create-name-from-api-id.md).
