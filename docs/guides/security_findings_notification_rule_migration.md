---
subcategory: ""
page_title: "Migrating findings notification rules to datadog_security_findings_notification_rule"
description: |-
    Guide for migrating findings notification rules from datadog_security_notification_rule to datadog_security_findings_notification_rule.
---

### Migrating findings notification rules to `datadog_security_findings_notification_rule`

~> **Do not delete the old resource** Removing a `datadog_security_notification_rule` resource from your configuration makes Terraform destroy the notification rule on the server. The rule would be gone, not migrated. Follow one of the migration paths below instead.

The [`datadog_security_findings_notification_rule`](../resources/security_findings_notification_rule.md) resource manages notification rules for security **findings** (vulnerabilities, misconfigurations, etc.) through a dedicated API that follows the findings schema: finding types instead of rule types, severity filters expressed directly in the query, and dynamic routing support. Existing rules were migrated server-side, so no data changes are needed: this guide only hands them over from the legacy resource to the new one.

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

## Migration path A (recommended): the migration script

Requires Terraform 1.7 or later, `jq`, `curl`, and the `DD_API_KEY` and `DD_APP_KEY` environment variables. On sites other than the default, set `DD_SITE` as well, for example `datadoghq.eu` for the EU site. The script reads your state and the rules API. Without `--module` it creates two files in the current directory:

- `findings-migration.tf`: `removed` and `import` blocks. Delete it after the apply.
- `findings-notification-rules.tf`: the new rules. Keep it.

It never changes anything on the server, never runs apply, and never modifies existing files. Rules declared with `count` or `for_each`, and rules inside modules, are handled. Signal rules are not migrated.

From the terraform workspace holding the rules:

```sh
curl -O https://github.com/DataDog/terraform-provider-datadog/releases/latest/download/migrate-findings-notification-rules.sh
chmod +x migrate-findings-notification-rules.sh
./migrate-findings-notification-rules.sh
```

The script ships with every provider release. To verify what you downloaded before running it, fetch the `SHA256SUMS` file from the release page (its file name includes the provider version, so take it from the same release you downloaded the script from) and check the `migrate-findings-notification-rules.sh` line against the output of `shasum -a 256 migrate-findings-notification-rules.sh`.

Then follow the steps the script prints:

1. Remove only the migrated findings rules blocks from the config.
2. `terraform plan` (expect imports only, nothing destroyed)
3. `terraform apply`
4. After a successful apply, delete `findings-migration.tf`

The generated configuration comes from the migrated server state: the finding types and the full query (severity filters included, already translated to the findings schema) are taken from the server, so you do not need to map rule types to finding types, fold the severities into the query, or translate legacy query terms yourself.

### Rules inside modules

By default the new resources are written to the root module, with names derived from the module path (for example `security_mod_rule`). To write a module's rules inside the module itself, pass its address and directory:

```sh
./migrate-findings-notification-rules.sh --module module.security=./security
```

When `--module` is used, every module that has findings rules must be mapped. Modules instantiated with `count` or `for_each` cannot be migrated in place: leave them unmapped and their rules go to the root module.

The script refuses to run in situations it cannot handle safely: a legacy resource mixing findings and signal rules, a rule missing from the API, or a name collision with an existing `datadog_security_findings_notification_rule`. In those cases migrate the rule by hand as in path B.

## Migration path B: `removed` + `import` with hand-written configuration

If you prefer authoring the new configuration yourself, first get the rule ID:

```bash
terraform state show datadog_security_notification_rule.my_rule | grep 'id ='
```

Then replace the legacy resource in your configuration with the following (using the ID):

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

The `removed` block forgets the legacy resource without destroying it, and the `import` block hands the same rule over to the new resource. Write the new resource block next to them. Keep both blocks through the apply: removing them before it makes Terraform destroy the legacy rule and create a new one with a new ID. Once the apply succeeds, remove the `import` and `removed` blocks: they are consumed and removing them changes nothing.

Mind the three mappings that the script would otherwise do for you:

1. **The query must use the findings schema fields.** The new API only accepts queries on [findings schema](https://docs.datadoghq.com/security/guide/findings-schema/) fields; a query copied verbatim from the legacy resource, where multiple query languages and the legacy findings schema were accepted, is either rejected or silently matches no findings. The server already translated your rule's query during the migration, so take the translated query from the imported state (`terraform state show` after the import) instead of your legacy configuration, and rewrite any remaining legacy terms. For example, the legacy term `exploit_available:Available` is now `@risk.has_exploit_available:true`.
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

First write the new configuration by hand as in path B (the import needs the resource to exist in the configuration), then:

```bash
terraform state rm datadog_security_notification_rule.my_rule
terraform import datadog_security_findings_notification_rule.my_rule yq9-t9l-bso
```

Keep this order. Running the `state rm` before the new configuration is written leaves the rule tracked by neither resource, and swapping the two commands makes the import fail.

Always run `terraform plan` after the import and confirm there is no diff on the rule before applying.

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
