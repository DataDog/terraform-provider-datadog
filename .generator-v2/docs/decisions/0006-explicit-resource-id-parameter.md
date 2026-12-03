---
ddoc:
  confluence_space: "API"
  confluence_parent: "7291274458"
---

# 0006: Bind the resource ID to an explicit path parameter

For generator maintainers, this record explains why resource ID path binding is a
separate `id_parameter` annotation and the order in which it can be adopted.

- **Date:** 2026-11-23
- **Status:** proposed in #4594, with the companion transformer change in
  [ddoghq/openapi-transformer#624](https://github.com/ddoghq/openapi-transformer/pull/624);
  no source spec has adopted the annotation. Tracking:
  [TF-459](https://datadoghq.atlassian.net/browse/TF-459).

## Context

The generator infers which path argument receives Terraform's computed `id` by
position: a Read, Update, or Delete path parameter ending the URL is bound to
`id`. Feature flags archive at `/feature-flags/{feature_flag_id}/archive`, so the
ID is not terminal. Inference leaves `feature_flag_id` as a required input, which
the user cannot know before Create returns it.

## Decision

Add an optional, resource-only `id_parameter` naming the exact OpenAPI path
parameter that receives the computed ID in every declared Read, Update, and
Delete, regardless of its URL position. `id_strategy` keeps selecting where the
ID comes from; `id_parameter` only selects where it goes. Setting it is an author
assertion that response `data.id` is valid for that parameter, which the
generator cannot verify.

Binding happens on artifact-local SDK calls before schema and import
construction, so the selected parameter adds neither a required input nor an
import component. Invalid selections fail the artifact and never fall back to
inference. Omitting the annotation preserves positional inference, including for
sibling artifacts sharing the same operations. Supported conversions and
diagnostics are in [reference/scope.md](../reference/scope.md).

## One selection path, one conversion table

Inference and `id_parameter` are two modes of the same selection step, which
runs as each SDK call is bound, rather than inference followed by a second
explicit pass. Both modes reject an ambiguous selection and a second argument
claiming Terraform's `id`, so the checks cannot drift between them. Before this
change an inferred collision silently bound both arguments to one value; it now
fails the artifact. No path in the public v1 or v2 spec places `{id}` before
another parameter, so no existing operation is affected.

Some checks stay explicit-only on purpose. A missing parameter fails only under
`id_parameter`, because an inferred call with no terminal path parameter is
valid. The Create check also applies only there: under inference, a Create path
parameter is an ordinary input. An unsupported type fails `id_parameter`
immediately, while an inferred one remains an unsupported node reported by the
emitter, so existing generation results do not change.

The supported ID types live in one table, `model.SDKIDConversion`. The model
reads it to accept a binding and the emitter reads it to spell the conversion,
so a type cannot be accepted by one and not the other. Named enums qualify only
when their validating constructor takes a string (`model.IsSDKStringEnum`), the
same predicate the request-body ID uses.

## Alternatives

- **A new `id_strategy` value.** `id_strategy` describes extraction from the
  response. Folding the destination into it would couple two independent choices
  and multiply strategy values by destination shapes.
- **Changing positional inference.** Any new inference rule applies to every
  existing generated resource and can silently change its schema or import
  format. An explicit opt-in leaves existing output unchanged.

## Release order

1. Merge the generator change and the transformer change.
2. Release both components and record the supporting versions in TF-459.
3. Only then add `id_parameter` to the authoritative feature flag source
   annotation and compile it with the released transformer.
4. Regenerate the resource with the intended SDK version, review schema, import,
   and Archive routing, and complete live acceptance before shipping.

Step 3 waits for both releases because each component would otherwise reject or
lose the field. The family-registry schema declares the resource block with
`additionalProperties: false`, so a tfgen release without this change fails
validation on any spec carrying `id_parameter`. The transformer must likewise
accept the field and preserve it through compilation, which #624 adds.

## Validation

The feature flag fixture in `internal/testdata/fixtures/resource_feature_flag/`
generates and compiles the resource against a local HTTP server. It verifies that
the UUID returned by Create reaches Get, Update, and Archive without a configured
`feature_flag_id`, and that a single UUID imports. This is mock evidence only;
live feature flag acceptance is part of step 4.

Unit tests in `internal/model/id_selection_test.go` cover inferred collisions on
resources and data sources, and that the conversion table accepts and rejects
the same types the emitter does; `internal/emit/id_conversion_test.go` checks
the emitter against that table. Existing fixture goldens are unchanged.
