# Phase 1: Inputs

Output: resource name, implementation, files, API version, operationIds, precedent.
Nothing is edited in this phase.

## Contents
- Confirm the resource exists
- Pick the implementation
- Find the API operations
- Find a precedent
- Data sources and examples that mirror the resource
- Hand-off

## Confirm the resource exists

```bash
N=<name without datadog_ prefix>
ls datadog/fwprovider/resource_datadog_$N.go datadog/resource_datadog_$N.go 2>/dev/null
```

If neither file exists, stop. Adding a new resource is a different task.

## Pick the implementation

| Where the file is | Implementation |
|---|---|
| `datadog/fwprovider/` | Plugin Framework |
| `datadog/` | SDKv2 |
| Both, with one registered conditionally (see below) | Both: apply both guides |
| A resource generated from `FieldSpec` entries (see `AGENTS.md`) | Stop using this skill and follow `AGENTS.md` |

A resource normally has exactly one implementation. A resource that is being migrated can
temporarily have both, with an environment-variable switch choosing which one is registered:

```bash
grep -n "delete(utils.DatadogProvider.ResourcesMap" datadog/provider.go
```

If the resource appears there, add the field to both implementations with identical behavior.
If it has files in both directories but no switch, ask the user which one is registered.

Logic is sometimes split across files. List every file that uses the resource's API types:

```bash
grep -rln 'datadogV[12]\.<ApiTypePrefix>' datadog/ --include='*.go' | grep -v _test
```

## Find the API operations

```bash
grep -noE "(ApiV[12]\(\)|\.Api)\.[A-Z][A-Za-z]*\(" <resource file> | sort -u -t: -k2
```

- `datadogV1` means the v1 spec. `datadogV2` means the v2 spec.
- The Go client method name is the operationId.
- Note whether update is PUT or PATCH, and whether the request builder sends the full object
  anyway. Together they decide what happens when an attribute is removed from config.

## Find a precedent

A merged PR that added a similar field to the same resource, or to a resource in the same
API area, is the best template:

```bash
git log --oneline -30 -- <resource file> | grep -iE "add|support"
git show <sha> -- . ':(exclude)datadog/tests/cassettes'
```

Prefer the most recent precedent of the same shape (scalar, enum, nested object, list) that
touched the same set of files you will (both implementations, the data source). From
it, copy which helpers are used, where code is placed, how tests are structured, and any
reasoning in its PR description. Don't copy patterns the Plugin Framework or SDKv2 guide marks as traps.

If the resource has no field-adding history, search resources in the same API area:

```bash
git log --oneline -30 -- 'datadog/*<area>*' 'datadog/fwprovider/*<area>*' | grep -iE "add|support"
```

If that finds nothing either, the template is the existing attribute in the same file that is
closest in shape (for a new oneOf variant, the existing variant).

## Data sources and examples that mirror the resource

Find every place that already exposes the template attribute (the sibling you're copying):

```bash
grep -rln '"<sibling_attribute>"' datadog/ --include='*.go'
grep -rlnw '<sibling_attribute>' examples/   # HCL names aren't quoted
```

- A **data source** (singular or plural) whose own schema has the sibling gets the new
  attribute too, as Computed, with a flatten line. Mirror the sibling's data-source entry
  (Description or not).
- A data source that doesn't expose the sibling stays unchanged. Mention it as a possible
  follow-up in the PR.
- **`examples/resources/datadog_<name>/resource.tf`:** if it shows the sibling, add an example
  of the new attribute. Show a value that changes behavior, not the server default. If that
  value changes what the resource is for (an opt-out or create-time flag), add a separate
  resource block with a one-line comment instead of editing the main example.

## Hand-off

```
resource:   datadog_<name>
impl:       plugin-framework | sdkv2 | both
files:      <resource file(s)>, <helper files>, <mirroring data source / example>
api:        v1 | v2
operations: create=<OpId> get=<OpId> update=<OpId> (PUT|PATCH), other=<validate etc.>
precedent:  <sha, or none>
fields:     <named by user, or pick from MISSING list>
```
