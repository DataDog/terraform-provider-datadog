# fwutils

Shared utilities for Terraform Plugin Framework resources.

## UUID state values (`uuid.go`)

`UUIDStringValue(prior, returned)` preserves the prior string when it parses to
the UUID returned by the API. This keeps uppercase or otherwise equivalent
configured spelling consistent with Terraform's plan. A different returned UUID
uses its canonical spelling; a nil UUID becomes null. Null or unknown prior state
also uses the returned canonical value, including during import.

## Write-Only Secret Helpers (`writeonly_helpers.go`)

Helpers for adding write-only attributes (Terraform 1.11+) to resources while maintaining backwards compatibility with plaintext attributes.

### Schema

`CreateWriteOnlySecretAttributes` generates the three-attribute pattern (`<attr>`, `<attr>_wo`, `<attr>_wo_version`) with proper validators (ExactlyOneOf, AlsoRequires, PreferWriteOnlyAttribute). Use `MergeAttributes` to combine with your other attributes:

```go
var secretConfig = fwutils.WriteOnlySecretConfig{
    OriginalAttr:         "value",
    WriteOnlyAttr:        "value_wo",
    TriggerAttr:          "value_wo_version",
    OriginalDescription:  "The secret value.",
    WriteOnlyDescription: "Write-only secret value (not stored in state).",
    TriggerDescription:   "Version trigger for value_wo rotation.",
}

Attributes: fwutils.MergeAttributes(
    fwutils.CreateWriteOnlySecretAttributes(secretConfig),
    map[string]schema.Attribute{
        "id":   schema.StringAttribute{Computed: true},
        "name": schema.StringAttribute{Required: true},
    },
)
```

For a create-only secret, set `WriteOnlySecretConfig.RequiresReplace` to `true`.
This adds replacement modifiers to the plaintext fallback and version trigger;
the write-only value itself is never stored or compared. Read the secret in
Create and omit it from Update. tfgen sets this option from request-schema
provenance; see its [secret lifecycle rules](../../../.generator-v2/docs/reference/scope.md#schema-shapes).
The default is `false`, preserving existing callers' update behavior.

### Secrets in Nested Blocks

The three attributes live at the resource root by default. Set `ParentBlocks` to scope them under static nested blocks, so that both the generated validators and the handler lookups target the right paths:

```go
var secretConfig = fwutils.WriteOnlySecretConfig{
    OriginalAttr:  "password",
    WriteOnlyAttr: "password_wo",
    TriggerAttr:   "password_wo_version",
    ParentBlocks:  []string{"authentication", "basic"},
    // ...descriptions
}
```

The attributes are then addressed as `authentication.basic.password`. Only single-nested blocks are supported: attributes inside list- or set-nested blocks need index-aware paths, which a list of block names cannot express.

### CRUD Operations

`WriteOnlySecretHandler` retrieves the secret from whichever mode the user chose:

```go
var secretHandler = &fwutils.WriteOnlySecretHandler{
    Config:                 secretConfig,
    SecretRequiredOnUpdate: false, // true if API requires secret on every update
}

// In Create:
result := secretHandler.GetSecretForCreate(ctx, &req.Config)

// In Update (checks version trigger to detect rotation):
result := secretHandler.GetSecretForUpdate(ctx, &req.Config, &req)

if result.ShouldSetValue {
    body.SetValue(result.Value)
}
```

See `resource_datadog_synthetics_global_variable.go` for a complete working example.
