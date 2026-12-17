---
subcategory: ""
page_title: "Migrating findings notification rules to datadog_security_findings_notification_rule"
description: |-
    Guide for migrating findings notification rules from datadog_security_notification_rule to datadog_security_findings_notification_rule.
---

### Migrating findings notification rules to `datadog_security_findings_notification_rule`

~> **Do not delete the old resource** Simply removing a `datadog_security_notification_rule` resource from your configuration makes Terraform destroy the notification rule on the server. The rule would be gone, not migrated. Follow one of the migration paths below instead.

The [`datadog_security_findings_notification_rule`](../resources/security_findings_notification_rule.md) resource manages notification rules for security **findings** (vulnerabilities, misconfigurations, etc.) through a dedicated API that follows the findings schema: finding types instead of rule types, severity filters expressed directly in the query, and dynamic routing as a first-class concept. Existing rules were migrated server-side, so no data changes are needed: this guide only hands them over from the legacy resource to the new one.

Signal notification rules (`trigger_source = "security_signals"`) are **not** concerned: they keep using `datadog_security_notification_rule`.

## What's different

| Legacy | New |
| --- | --- |
| `selectors { trigger_source, rule_types, severities, query }` | `rule { finding_types, query }` |
| `targets = [...]` | `routing { mode = "manual", targets = [...] }` (or `routing { mode = "dynamic", fallback = "..." }`) |
| `time_aggregation = 86400` | `aggregation { window = 86400000 }` |
| `severities = ["critical"]` and `query = "env:prod"` as separate attributes | a single `query = "env:prod @severity:critical"`, with severity filters folded into the query |
| query in the legacy findings schema (for example `exploit_available:Available`) | query using the [findings schema](https://docs.datadoghq.com/security/guide/findings-schema/) fields only (for example `@risk.has_exploit_available:true`) |
| rule types (`sast_vulnerability`, `host_vulnerability`, ...) | finding types (`static_code_vulnerability`, `host_and_container_vulnerability`, ...) |
| `version` | gone: the new resource has no `version` attribute and updates never send one, so updates are last write wins |
| `created_by`, `modified_by` | computed only, as nested user objects (`id`, `name`) |

Both resources can coexist in the same configuration, so you can migrate incrementally, one rule at a time.

## Migration path A (recommended): `removed` + `import` with generated configuration

This path requires Terraform 1.7 or later and does not touch the server at any point.

### Step 1: Get the rule ID

```bash
terraform state show datadog_security_notification_rule.my_rule | grep 'id ='
```

### Step 2: Add `removed` and `import` blocks

In your configuration, replace the legacy resource with the following (using the ID from step 1):

```terraform
removed {
  from = datadog_security_notification_rule.my_rule

  lifecycle {
    destroy = false
  }
}

import {
  to = datadog_security_findings_notification_rule.my_rule
  id = "yq9-t9l-bso"
}
```

The `removed` block forgets the legacy resource without destroying it, and the `import` block hands the same rule over to the new resource.

### Generate the blocks for every findings rule at once

With many rules, writing the blocks by hand is tedious. From the workspace holding the
rules, generate them (requires `jq`):

```sh
terraform show -json > state.json
jq -r '
  def base: sub("\\[[^]]*\\]$"; "");
  [ [.. | objects | select(.type? == "datadog_security_notification_rule")]
    | .[]
    | select(.values.selectors.trigger_source == "security_findings")
    | .address as $from
    | ($from | sub("datadog_security_notification_rule"; "datadog_security_findings_notification_rule")) as $to
    | {base: ($from | base), to: $to, id: .values.id} ]
  | group_by(.base)
  | .[]
  | "removed {\n  from = \(.[0].base)\n\n  lifecycle {\n    destroy = false\n  }\n}"
    + (map("\n\nimport {\n  to = \(.to)\n  id = \"\(.id)\"\n}") | join(""))
' state.json > migration.tf
```

The command reads the state, keeps every `datadog_security_notification_rule` notifying on
security findings, and writes one `removed` block per resource and one `import` block per
rule. Terraform rejects instance keys on `removed` targets, so rules declared with `count`
or `for_each` get a single keyless `removed` block covering all their instances, while each
instance keeps its own keyed `import` block. Rules notifying on signals are left untouched.
Resources inside modules keep their module prefix. Review `migration.tf`, remove the old
resource blocks from the configuration, then continue with step 3.

If any of the rules are declared with `count` or `for_each`, step 3 does not work for them:
`terraform plan -generate-config-out` refuses import targets carrying instance keys.
Migrate those rules with the generator in [rules declared with count or for_each](#rules-declared-with-count-or-for_each), and the rest with step 3.

### Step 3: Generate the new configuration

```bash
terraform plan -generate-config-out=generated.tf
```

Terraform generates the `datadog_security_findings_notification_rule.my_rule` configuration **from the migrated server state**: the finding types and the full query (severity filters included, already translated to the findings schema) come straight from the server, so you do not need to map rule types to finding types, fold the severities into the query, or translate legacy query terms yourself. Review `generated.tf` and move it into your configuration. Keep the `import` and `removed` blocks: the apply in the next step needs them to hand the rule over without destroying it.

### Step 4: Apply

```bash
terraform plan
```

Confirm the plan shows no changes to the rule (the `removed` and `import` bookkeeping only), then apply. From now on the rule is managed by the new resource. Once the apply succeeds, remove the `import` and `removed` blocks from your configuration: they are consumed and removing them changes nothing.

### Rules declared with count or for_each

`terraform plan -generate-config-out` cannot generate configuration for import targets
carrying instance keys, so those rules migrate with a generated `locals` block instead.
The `removed` and `import` blocks from the generator above work as-is; keep them in the
root module.

Fetch the migrated rules from the server, then join them with the instance keys from
your state:

```sh
curl -s -H "DD-API-KEY: $DD_API_KEY" -H "DD-APPLICATION-KEY: $DD_APP_KEY" \
  "https://api.datadoghq.com/api/v2/security/findings/notification_rules" > api-rules.json

jq -rn --slurpfile api api-rules.json --slurpfile state state.json '
  def hcl_str: @json;
  ($api[0].data | map({(.id): .attributes}) | add) as $rules
  | [$state[0] | .. | objects | select(.type? == "datadog_security_notification_rule")
    | select(.values.selectors.trigger_source == "security_findings")
    | .address as $from
    | ($from | capture("(?<base>.+?)\\[(?<rawkey>[^]]+)\\]$")) as $m
    | ($m.rawkey | ltrimstr("\\"") | rtrimstr("\\"")) as $key
    | $rules[.values.id] as $r
    | {key: $key, name: $r.name, enabled: $r.enabled, finding_types: $r.rule.finding_types,
       query: $r.rule.query, window: $r.aggregation.window, mode: $r.routing.mode, targets: $r.routing.targets}]
  | "locals {\n  migrated_notification_rules = {\n"
    + (map("    \(.key | hcl_str) = {\n      name           = \(.name | hcl_str)\n      enabled        = \(.enabled)\n      finding_types  = \(.finding_types | map(hcl_str) | join(", ") | \"[\(.)]\")\n      query          = \(.query | hcl_str)\n      window         = \(.window)\n      mode           = \(.mode | hcl_str)\n      targets        = \(.targets | map(hcl_str) | join(", ") | \"[\(.)]\")\n    }") | join(",\n"))
    + "\n  }\n}\n"
' > migrated-rules.tf
```

The values come from the migrated server state: the query already carries the severity
filters, and the rule types are already translated to finding types. Adapt the `https://api.datadoghq.com` host to your site.

Write the destination resource next to the `locals` block, iterating over it:

```hcl
resource "datadog_security_findings_notification_rule" "my_rule" {
  for_each = local.migrated_notification_rules

  name    = each.value.name
  enabled = each.value.enabled

  routing = {
    mode    = each.value.mode
    targets = each.value.targets
  }

  rule = {
    finding_types = each.value.finding_types
    query         = each.value.query
  }

  aggregation = {
    window = each.value.window
  }
}
```

Then plan and apply as in step 4: the plan must show one `import` per rule instance, no
creation, and no destruction. For rules inside a module, keep the `removed` and `import`
blocks in the root module and write the `locals` and destination resource inside the module.

## Migration path B: `removed` + `import` with hand-written configuration

If you prefer authoring the new configuration yourself, write it and add the same `removed` and `import` blocks as in path A. Mind the three mappings that the generated configuration would otherwise do for you:

1. **The query must use the findings schema fields.** The new API only accepts queries on [findings schema](https://docs.datadoghq.com/security/guide/findings-schema/) fields; a query copied verbatim from the legacy resource, where multiple query languages and the legacy findings schema were accepted, is either rejected or silently matches no findings. The server already translated your rule's query during the migration, so take the translated query from the imported state (`terraform state show` after the import, or the generated configuration) instead of your legacy configuration, and rewrite any remaining legacy terms. For example, the legacy term `exploit_available:Available` is now `@risk.has_exploit_available:true`.
2. **Severities must be folded into the query.** The server already migrated the rule to a single query carrying the severity filters, so a configuration that repeats the legacy `severities` attribute as a separate concept produces a diff: the first apply is a full replacement and would silently drop the severity filtering if the query does not include it. For example, `severities = ["critical"]` and `query = "env:prod"` become `query = "env:prod @severity:critical"`.
3. **Rule types become finding types.** Use the reference table below.

Always run `terraform plan` after the import and confirm there is no diff on the rule before applying.

### Rule type to finding type reference

| Legacy rule type | Finding type |
| --- | --- |
| `api_security` | `api_security` |
| `application_code_vulnerability` | `runtime_code_vulnerability` |
| `application_library_vulnerability` | `library_vulnerability` |
| `attack_path` | `attack_path` |
| `container_image_vulnerability` | `host_and_container_vulnerability` |
| `host_vulnerability` | `host_and_container_vulnerability` |
| `iac_misconfiguration` | `iac_misconfiguration` |
| `identity_risk` | `identity_risk` |
| `misconfiguration` | `misconfiguration` |
| `sast_vulnerability` | `static_code_vulnerability` |
| `secret_vulnerability` | `secret` |
| `sensitive_data` | `sensitive_data` |
| `serverless_function_code_vulnerability` | `host_and_container_vulnerability` |
| `workload_activity` | `workload_activity` |

## Migration path C: CLI (Terraform < 1.7)

On older Terraform versions, use the imperative equivalents: `terraform state rm` forgets the resource without destroying it, and `terraform import` adopts the rule into the new resource.

```bash
terraform state rm datadog_security_notification_rule.my_rule
terraform import datadog_security_findings_notification_rule.my_rule yq9-t9l-bso
```

Then write the new configuration by hand as in path B.

## Example migration

Before:

```terraform
resource "datadog_security_notification_rule" "my_rule" {
  name = "My findings notification rule"
  selectors {
    trigger_source = "security_findings"
    rule_types     = ["sast_vulnerability"]
    severities     = ["critical"]
    query          = "env:prod exploit_available:Available"
  }
  time_aggregation = 86400
  enabled          = true
  targets          = ["@slack-test"]
}
```

After:

```terraform
resource "datadog_security_findings_notification_rule" "my_rule" {
  name    = "My findings notification rule"
  enabled = true

  routing = {
    mode    = "manual"
    targets = ["@slack-test"]
  }

  rule = {
    finding_types = ["static_code_vulnerability"]
    query         = "env:prod @risk.has_exploit_available:true @severity:critical"
  }

  aggregation = {
    window = 86400000
  }
}
```

A rule using dynamic routing keeps its fallback target instead of the targets:

```terraform
routing = {
  mode     = "dynamic"
  fallback = "@slack-fallback"
}
```
