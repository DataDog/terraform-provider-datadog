---
ddoc:
  confluence_space: "API"
  confluence_parent: "7291274458"
---

# 0008: Explicit resource field exclusions

For generator maintainers reviewing this proposal, this record describes an
opt-in way to leave API-only metadata outside a generated Terraform resource.

- **Date:** 2026-12-16
- **Status:** proposed; annotation spelling and scope need maintainer review.

## Problem

Saved filters expose optional migration metadata used by migration tools. Create
accepts arbitrary JSON; Read leaves the field untyped. Combining those schemas
fails before emission, and aligning both to arbitrary JSON is still unsupported.
Removing the public field would break a real consumer. Automatic dropping of
unsupported properties would silently shrink Terraform schemas.

## Proposed contract

Add resource-only `exclude_fields`, containing exact API body property paths:

```yaml
feature_flag_saved_filter:
  resource:
    exclude_fields:
      - data.attributes.migration_metadata
    # Existing operation group, description and id_parameter remain here.
```

Paths begin with `data.attributes.` and traverse named objects only. Each must
match at least one CRUD request or response; roles may differ. Duplicate,
overlapping and unmatched exclusions fail the artifact. Required/defaulted
request fields and resource identity cannot be excluded. Collection/union
traversal and excluding a `oneOf` node are deliberately unsupported initially.

Project deep copies of the artifact's operation schemas before SDK binding,
lifecycle construction and merging. This keeps shared API operations, sibling artifacts,
SDK models and public API documents intact. Excluded fields have neither
Terraform attributes nor request setters/response state mappings. The report
names each exclusion and its matched roles. The prepared copy consumes its own
exclusion list so later model construction cannot apply it twice. Omitting the
annotation preserves existing output and representability failures.

Spec authors must establish that omitting a field is safe for new and imported
objects. This is not an instruction to send null or an empty object. SDK defaults
can defeat omission, which is why defaulted request fields are rejected. The
metadata runtime probe uses the actual SDK with Terraform against a local HTTP
API, covering create, import, update and archive for saved lists and saved rules.
It verifies outgoing requests omit metadata while API responses can contain it.
This does not prove the deployed backend preserves metadata; a separate live
resource acceptance check remains necessary before shipping saved filters.

## Alternatives and adoption

A hand-written public-SDK resource can omit metadata today but requires manual
lifecycle and state mappings. Arbitrary-JSON Terraform support is a larger change
than leaving a deliberately unmanaged field out. Neither option justifies
narrowing the public metadata schema to strings.

Coordinate the new annotation with openapi-transformer's typed registry,
validation, export/split and change-detection paths. This draft changes tfgen
only; transformer compatibility and supporting versions remain an adoption gate.
Do not add this annotation to the production API spec until both tools can
carry it through the pipeline. Do not merge/publish the saved-filter resource as
part of this generator proposal.

Excluding an attribute from an already released resource is still a Terraform
compatibility change; explicit opt-in is not permission to remove released
attributes without a migration plan.
