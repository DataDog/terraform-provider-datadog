# SDKv2 guide (`datadog/`)

## Contents
- Schema
- Request builder
- State updater
- Checklist

SDKv2 files vary in style. Before writing anything, find an existing attribute of the same
kind, and the precedent from Phase 1. Copy how it's built and flattened, and how `d.Set`
errors are handled.

## Schema

- The schema may be built in a helper function. Add the attribute there.
- int32 client field: add `ValidateFunc: validation.IntBetween(<min>, math.MaxInt32)`, or the
  spec's range, so a large `int` isn't wrapped when narrowed. int64 client field: `TypeInt`,
  converted with `int64(v.(int))`.
- Data source copy of a block: Computed only, so drop `MaxItems` and `Optional` (SDKv2 rejects
  `MaxItems` on a Computed-only attribute).

## Request builder

- If create and update use different request types, set the field on each.
- A request builder that switches on a discriminator and returns nil for unknown values must
  get a branch for the new value. Check callers that dereference its result.
- Enums: `req.SetKind(datadogV1.<Enum>(v.(string)))`. Lists of strings:
  `utils.GetStringSlice(d, "<attr>")`.
- **`GetOk` returns false for zero values** (`false`, `0`, `""`). When the zero value is
  meaningful, read it with `d.GetRawConfigAt(cty.GetAttrPath("x"))`. That also works when the
  request builder takes `utils.Resource` (shared with `CustomizeDiff`), which has no
  `GetOkExists`. Use a schema `Default` instead only when the default is the correct value.

## State updater

- `GetX()` returns the zero value when the field is absent. For an Optional (not Computed)
  attribute, guard with `GetXOk()` so state stays empty, and `d.Set("<attr>", nil)` when it's
  absent.
- If the file builds a nested block as a `map[string]interface{}` and sets it once, add a key
  to that map instead of a separate `d.Set`.

## Checklist

```
- [ ] Schema, request builder (create and update), state updater: all changed
- [ ] Zero-value bools/numbers are sent when set (GetOk trap)
- [ ] int32 client fields are range-validated
- [ ] TypeSet vs TypeList matches whether the API preserves order
- [ ] Server-side default → Computed: true
- [ ] Different create/update request types → field set on each
- [ ] CustomizeDiff that inspects related attributes: does it need the new one?
- [ ] Same-named data source that shares the state updater still compiles
```
