---
ddoc:
  confluence_space: "API"
  confluence_parent: "7291274458"
---

# 0007: Clear nullable UUID associations and validate canonical UUID input

For generator maintainers, this record explains null clearing and UUID state
consistency for configurable associations.

- **Date:** 2026-12-11 (revised 2026-12-14 after maintainer review)
- **Status:** proposed; the environment resource must be regenerated after this
  generator change is merged.

## Context

Feature Flags environments accept a nullable
`subject_authorization_oidc_provider_id` in both Create and Update. Omitting it
from Update preserves the association; sending JSON `null` clears it when
subject authorization is disabled. The API returns canonical lowercase UUIDs.

Previously, the generator made the association Optional+Computed. Removing it
from HCL adopted the existing ID instead of planning a clear. Even when another
field caused an update, the request builder omitted null values. Separately,
canonicalizing a configured uppercase UUID in state violated Terraform's rule
that known planned values must be preserved.

## Decision

An optional scalar UUID that is nullable in **both** Create and Update, has no
static default, and is not a write-only secret is configuration-owned:

- Its Terraform schema is Optional, without Computed or UseStateForUnknown.
- A known null in the plan calls the SDK's `Set<Field>Nil()` in Create and Update.
  An unknown value never means clear.
- An explicit null in the SDK response clears state. An omitted response field
  keeps the existing sparse-response behavior.

Thus removing the ID from HCL clears the association. To disable authorization
while retaining its provider, keep the ID configured and change only
`subject_authorization_state` to `disabled`. API validation still governs which
combinations are allowed; the generator does not add product-specific rules.

Configurable scalar UUIDs use the existing
`validators.CanonicalUUIDValidator()`, matching UUID collection elements. A known
value must be a canonical lowercase UUID; uppercase, braced and other equivalent
spellings are rejected during validation/planning, not silently converted.
Null/unknown inputs are left to the existing presence and resolution rules.
Enum fields keep their allowed-value validation and write-only secrets keep their
secret handling. Responses keep the existing canonical UUID mapping; no separate
spelling-preservation helper is needed.

Required, defaulted, response-only, partly nullable, and non-UUID fields keep
their existing presence rules. No new OpenAPI annotation is introduced. These
rules deliberately do not generalize null clearing to every nullable type.

## Compatibility and release order

Regenerating an existing nullable UUID association changes its omission behavior:
configuration must include an association that should be retained. Review that
schema change before applying this generator to an already released resource.
Regenerated configurable scalar UUIDs also reject previously accepted
noncanonical known input: customers must use the lowercase hyphenated form.
Review that stricter validation for existing resources before regeneration.
The Feature Flags environment resource is still being introduced in
[API-spec PR #8078](https://github.com/ddoghq/datadog-api-spec/pull/8078).

1. Merge this provider generator change.
2. Regenerate the environment resource using an SDK containing its response
   fields, including `GetTerraformManagedOk()`.
3. Review the generated schema, SDK null setters, and state mapping.
4. Complete live acceptance in a sandbox organization before shipping.

## Validation

The emitter tests cover request-role nullability, required/defaulted exceptions,
explicit null setters, and response null handling. Schema/emitter tests cover
canonical validation and import tracking, while preserving enum, secret and
computed-only behavior. The existing UUID validator tests cover valid, uppercase,
invalid, null and unknown inputs.

`TestEnvironmentNullableUUIDRuntime` generates the real environment API shapes,
compiles them with the provider's pinned SDK, and uses the Terraform testing
framework against a local HTTP server. It rejects uppercase, braced and invalid
IDs before creation, creates a lowercase association, disables authorization while
retaining it, removes only the ID and verifies JSON null, imports the cleared
environment, attaches a different provider, and deletes the environment. This
validates actual Terraform planning and SDK serialization, but is not evidence of
a live Datadog deployment.
