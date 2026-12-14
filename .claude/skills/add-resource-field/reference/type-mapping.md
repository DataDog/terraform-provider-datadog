# OpenAPI field → Terraform attribute

## Contents
- Types (repo-specific choices only)
- Adding a variant to an existing oneOf
- Required / Optional / Computed
- Removal behavior
- Fields not returned by the API
- Validators

## Types (repo-specific choices only)

| OpenAPI | Plugin Framework | SDKv2 |
|---|---|---|
| `string` + `enum` | `StringAttribute` + `validators.NewEnumValidator[validator.String](datadogVx.New<Enum>FromValue)` | `TypeString` + `ValidateDiagFunc: validators.ValidateEnumValue(datadogVx.New<Enum>FromValue)` |
| `integer(int32)` | `Int32Attribute`, matching the client's `int32` | `TypeInt` + `validation.IntBetween`, so narrowing to int32 can't wrap |
| `array<string>` where order doesn't matter (tags, IDs, recipients) | `SetAttribute` | `TypeSet` |
| `string(uuid)` | `StringAttribute` (Go client type is `uuid.UUID`). Reuse the package's uuid validator if one exists. Request builder: `uuid.Parse`; state updater: `.String()`, which lowercases, so keep the prior value when it's equal ignoring case. | `TypeString` + `validation.IsUUID`; same `uuid.Parse` / `.String()` conversion |
| `oneOf` of small objects, as a **new** field | Sibling attributes in one object + `resourcevalidator.ExactlyOneOf` | One `MaxItems: 1` block per variant + `ExactlyOneOf` |

Plugin Framework rules (from `AGENTS.md`):
- Every attribute, nested ones included, has a `Description`.
- Never use `types.ObjectType` / `schema.ObjectAttribute` for user-facing fields; it breaks
  docs generation.
- New top-level nested fields are nested **attributes**, even if the resource's existing fields
  are blocks. Mixing the two in one resource is fine.
- **Exception:** a new variant or child *inside* an existing block structure mirrors its
  siblings exactly, block or attribute. That rule wins.

## Adding a variant to an existing oneOf

This overrides the `oneOf` row above, which is only for a brand-new field. The common case:
the resource already models one variant as a block or object, chosen by a discriminator enum
(`<x>_type`), and the API adds another variant.
- Mirror the existing variant's shape exactly: a sibling block or attribute named like it.
- Mutual exclusion: if the resource already enforces it (a counter in the request builder,
  `Validate()`, `ValidateConfig`, `CustomizeDiff`, a helper), **extend each of those checks**
  with the new variant, and update its error messages listing the allowed variants. Only if nothing exists,
  add `ConflictsWith` (SDKv2) or `objectvalidator.ConflictsWith` / `ConfigValidators()`
  (Plugin Framework). Don't introduce `ExactlyOneOf` or make the existing variant Required:
  that changes validation for existing configs.
- **Read the variant's description in the spec for cross-variant rules** ("only once per rule",
  "can only be combined with X", "can't be used when Y is set"). Implement each one where the
  resource keeps its other validation, and put it in the attribute's Description.
- **Audit every branch on the discriminator.** Grep for the existing enum constant
  (`datadogVx.<TYPE>_<VALUE>`) and the type attribute's name. Request builders that `return nil`
  for unknown types and are dereferenced will panic. Consistency checks, state updaters, data
  sources and import paths all need the new branch.
- In the state updater, set the variant that matches the response and **clear the other
  variants** (`d.Set("<other>", nil)` / typed null). Nil-guard every variant pointer.

## Required / Optional / Computed

| Spec | Terraform |
|---|---|
| `readOnly`, or response-only | Computed (+ `UseStateForUnknown()` if the value is stable). Never sent. |
| Optional, and the server applies a default when it's omitted | **Optional + Computed** (+ `UseStateForUnknown()`). This is the most common case. Without Computed, configs that omit it get a perpetual diff. |
| Optional, and returned only when set | Optional. State stays null when absent. |
| Optional, and the spec doesn't say whether the API returns it when unset | With Record now: Optional. If the API returns a value anyway, recording fails with `inconsistent result after apply` or a non-empty plan; then add Computed + `UseStateForUnknown()`. With Record later: Optional + Computed + `UseStateForUnknown()`, the safe choice nothing will verify. |
| Optional with a known default, and the sibling attributes use a schema default | Mirror the siblings: schema default, and the state updater maps an absent value to the default. |
| Required in the request | Optional, unless the user approves Required. Required breaks existing configs. |
| Only in the create schema, and it describes the object (it can't change afterwards) | `RequiresReplace()` / `ForceNew: true` |
| Only in the create schema, and it's an instruction for the create call (a "create-time" or "on create" flag) | Optional, **no** replace. Never Computed and no schema default, even if the spec has one. Send it on create only, and say in the Description that changing it later has no effect. |
| Secret | `Sensitive: true`. Consider `datadog/internal/fwutils/writeonly_helpers.go`. |
| `nullable: true` | Make sure the request builder can clear it (`Unset<Field>()`). |

**Schema defaults and cassettes.** The cassette matcher compares request bodies exactly. A
schema default puts the field in every request, so every existing cassette for the resource
must be re-recorded, with assertions for the default added to the existing tests. That needs
recording. If the user won't record now and the field is in the response, use Optional +
Computed + `UseStateForUnknown()` without a default, and say in the PR's reviewer notes that
the siblings use a default and why this one doesn't. Raise this at checkpoint 2.

## Removal behavior

Decide what happens when the user deletes the attribute from config, document it in the
Description, and test it. Use the verb the resource effectively uses: a PATCH whose builder
always sends the full object behaves like PUT for the fields it sends. For a field inside a
nested object, the spec rarely says whether PATCH merges the object or replaces it. Record a
removal step to find out, and write the Description from what the recording shows.

| Update verb + schema | Result | Description wording |
|---|---|---|
| PATCH + Optional + Computed + `UseStateForUnknown` | Server value kept, empty plan | "If omitted, the value stored in Datadog is kept." |
| PUT + Optional | Server resets it; state becomes null or the default | none needed |
| PATCH + Optional (not Computed) | Perpetual diff | Not allowed: add Computed, or send an explicit clear on update |
| Required by a discriminator value (oneOf variant) | Validation error | Test the error in a unit test instead of a removal step |
| Removing it leaves a required group empty ("at least one of …"), or the API rejects the rest without it | Validation or API error | In the removal step, remove the whole parent block or swap in another member; test a plan-time error in a unit test |
| Create-time flag, not returned by the API, Optional (not Computed) | One no-op update, then state is null | "Changing it after creation has no effect." |

The removal test step changes whatever else the API needs to stay valid without the field
(a query that references it, a replacement value).

## Fields not returned by the API (`NOT-IN-RESPONSE`)

- Plugin Framework: the state updater keeps the plan/prior value.
- SDKv2: don't `d.Set` it.
- Import can't recover it. Say so in the Description, and if the tests have an import step,
  add the field to `ImportStateVerifyIgnore`.

## Validators

Add a validator only for constraints the spec states:

| Spec | Plugin Framework | SDKv2 |
|---|---|---|
| `minLength`/`maxLength` | `stringvalidator.LengthBetween` | `validation.StringLenBetween` |
| `minimum`/`maximum` | `int64validator.Between` / `int32validator.Between` | `validation.IntBetween` |
| `minimum` only | `int64validator.AtLeast` / `int32validator.AtLeast` | `validation.IntAtLeast` |
| `minItems` | `setvalidator.SizeAtLeast` | `MinItems` |
| "Cannot be used with `x`" | `ConfigValidators()`: `resourcevalidator.Conflicting` / `ExactlyOneOf` | `ConflictsWith` / `ExactlyOneOf` |
| "Requires `x`" | `resourcevalidator.RequiredTogether` | `RequiredWith` |
| `minProperties: 1` on an optional object | `ConfigValidators()`: `resourcevalidator.Any(` one `RequiredTogether(<block>, <block>.<child>)` per child `)`. Not `AtLeastOneOf` on the children: it also fails when the block is absent. | `AtLeastOneOf: []string{"<block>.0.<a>", "<block>.0.<b>"}` on each child |

For mutual exclusion, write "Cannot be used with `x`." in **both** attributes' Descriptions.

Enforce a constraint only when the spec names the attributes involved. Prose without names
("cannot be combined with static thresholds", "only for metric monitors") goes into the
Description only, and the API rejects bad combinations. A plan-time validate call, if the
resource has one, catches them before apply.
