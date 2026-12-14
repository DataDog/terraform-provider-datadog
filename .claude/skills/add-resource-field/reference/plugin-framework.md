# Plugin Framework guide (`datadog/fwprovider/`)

## Contents
- Model and schema
- Request builder
- State updater
- Checklist

Before writing anything, find an existing attribute of the same kind in the file, and the
precedent from Phase 1. Copy their helpers and layout.

## Model and schema

- A **Computed** nested object must be `types.Object` (or `types.List`), not a struct
  pointer. Its planned value is unknown on create, and a pointer can't hold unknown, which
  causes a "Value Conversion Error". Declare its attribute types once at package level:
  `var newObjectAttrTypes = map[string]attr.Type{"child": types.StringType}`. An
  Optional-only nested object can be `*Struct` if the file already uses that style.
- Before writing a validator, look for one in the package: `grep -n "Validator\s*=" datadog/fwprovider/*.go`.
- Preview fields: end the Description with the preview note the resource or its neighbors
  already use.
- Cross-field rules go in `ConfigValidators()` if the resource has it.

## Request builder

Find the function that turns the plan into the API request. Check whether create and update
share it. If they don't, change both. If create and update use **different request types**,
set the field on each one.

For a Computed attribute, skip both null **and unknown**: on create its plan value is
unknown, and a sibling-style `if !x.IsNull()` guard would send the zero value. The `SetOpt*`
helpers skip both. This overrides the file's style.

```go
fwutils.SetOptString(plan.NewScalar, req.SetNewScalar)
fwutils.SetOptBool(plan.Flag, req.SetFlag)
fwutils.SetOptInt32(plan.Count, req.SetCount)        // also SetOptInt64, SetOptFloat64
fwutils.SetOptStringList(plan.Tags, req.SetTags, ctx) // types.Set or types.List of strings
if !plan.Kind.IsNull() && !plan.Kind.IsUnknown() {
    req.SetKind(datadogV2.<Enum>(plan.Kind.ValueString()))
}
```

`New<X>WithDefaults()` pre-fills the spec's defaults. If the file sets fields to nil after
calling it, keep doing that, so unset attributes stay unset in the request. A field already
nil-ed there exists in the client: set it after the nil line, only when known.

If `fwutils` has no helper for the type, add one to `datadog/internal/fwutils/types_utils.go`
next to its siblings rather than inlining a one-off.

## State updater

Find the function that copies the API response into state. Read uses it, and Create and
Update usually do too.

```go
state.NewScalar = fwutils.ToTerraformStr(resp.GetNewScalarOk())
state.Flag      = fwutils.ToTerraformBool(resp.GetFlagOk())
state.Count     = fwutils.ToTerraformInt32(resp.GetCountOk())
state.Tags      = fwutils.ToTerraformSetString(ctx, resp.GetTagsOk)
```

**Enums: don't use `ToTerraformStr`.** An enum getter returns a named pointer type
(`*datadogV2.<Enum>`). `ToTerraformStr` doesn't match it, so it silently returns null and
causes a permanent diff. Convert with `types.StringValue(string(*v))`, and
`types.StringNull()` when absent.

**Always set a known, typed value, even when the field is absent:** `types.ObjectNull(attrTypes)`,
`types.ListNull(elemType)`, `types.SetNull(elemType)`. A zero-value `types.List{}` has no
element type, and the framework rejects it. Don't `return` early and leave the old value in
state: that hides server-side removal and breaks import.

## Checklist

```
- [ ] Model, schema, request builder (create and update), state updater: all changed
- [ ] Every attribute, nested ones included, has a Description
- [ ] Computed attributes are set to a known value on every path (else "unknown value after apply")
- [ ] Computed attribute: request builder skips unknown as well as null
- [ ] Enum read-back uses string(*v), not ToTerraformStr
- [ ] Absent values are typed nulls (ObjectNull / ListNull / SetNull with types)
- [ ] API returns ""/0/false/[] when unset → Optional + Computed, or map the zero value to null
- [ ] Set vs List matches whether the API preserves order
- [ ] Different create/update request types → field set on each
- [ ] Same-named data source that shares the model or state updater still compiles
```
