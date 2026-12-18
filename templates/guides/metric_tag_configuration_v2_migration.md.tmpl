---
page_title: "Metric tag configuration v2 migration"
description: |-
    Choose the right metric configuration Terraform resource, understand required RBAC permissions, and migrate from the deprecated datadog_metric_tag_configuration resource without recreating tag configurations.
---

# Metric tag configuration v2 migration

`datadog_metric_tag_configuration` is **deprecated**. Replace it with dedicated, single-purpose metric configuration resources:

- **`datadog_metric_tag_configuration_v2`** — manages queryable tags and `exclude_tags_mode` **only**. Never enables, disables, or reads distribution percentile aggregations.
- **`datadog_metric_percentile_configuration`** — manages percentile aggregations (`p50`, `p75`, `p90`, `p95`, `p99`) on a distribution metric **only** (`enabled = true | false`). Never modifies tag configurations.
- **`datadog_historical_metrics_configuration`** — enables historical metrics ingestion on a custom metric. Incompatible with an explicit tag configuration on the same metric.

For all of these resources, the metric must already exist in Datadog; creating a Terraform configuration resource does not submit metric data.

## Which resource should I use?

| Goal | Resource(s) to use | Required write permission | Notes |
| --- | --- | --- | --- |
| Configure metric tags only (gauge, count, rate, or distribution) | `datadog_metric_tag_configuration_v2` | `metric_tags_write` | Leaves distribution percentiles untouched. |
| Enable or disable percentiles only (distribution metric, with or without tags) | `datadog_metric_percentile_configuration` | `metric_percentiles_write` *(recommended)* **or** `metric_tags_write` | Use `metric_percentiles_write` alone for least-privilege percentile management without tag write access. |
| Manage **both** tags and percentiles on the same distribution metric | `datadog_metric_tag_configuration_v2` **+** `datadog_metric_percentile_configuration` | `metric_tags_write` (tags) + `metric_percentiles_write` or `metric_tags_write` (percentiles) | Safe to pair on the same `metric_name` — even across separate roles or Terraform workspaces. |
| Enable historical metrics ingestion (custom non-distribution metric) | `datadog_historical_metrics_configuration` | `late_metrics_config_write` | Cannot be combined with a tag configuration on the same metric. |
| Legacy combined tag + percentile config | `datadog_metric_tag_configuration` *(deprecated)* | `metric_tags_write` | Always sends `include_percentiles` on distribution metrics even when omitted from HCL. Migrate away using the steps below. |

## Permissions reference

| Permission | Scope |
| --- | --- |
| `metrics_read` | Read access for all metric configuration resources and data sources. |
| `metric_tags_write` | Manages custom metric tag configurations **and** percentile aggregations. Existing roles, API keys, and Terraform configurations with `metric_tags_write` continue to work for both tags and percentiles without changes. |
| `metric_percentiles_write` | Least-privilege subset that manages **only** percentile aggregations on distribution metrics (`datadog_metric_percentile_configuration`). Does **not** grant tag configuration or other metric write access. |
| `late_metrics_config_write` | Manages historical metrics ingestion (`datadog_historical_metrics_configuration`). |

## Rules to avoid conflicts

Terraform cannot enforce exclusive remote ownership across different resource types. Follow these rules strictly:

- **Never manage the same metric with `datadog_metric_tag_configuration` (deprecated) and `datadog_metric_tag_configuration_v2` at the same time.** Remove the deprecated resource from state with `destroy = false` before importing into `_v2`.
- **Never manage the same distribution metric with `datadog_metric_tag_configuration` (deprecated) and `datadog_metric_percentile_configuration` at the same time.** The deprecated resource always sends `include_percentiles` (even when omitted from HCL or wrapped in `ignore_changes`) and will overwrite or cause perpetual diffs against `datadog_metric_percentile_configuration`.
- **Never combine `datadog_historical_metrics_configuration` with a tag configuration on the same metric.** The Datadog API rejects tag configurations and historical metrics ingestion on the same metric.
- **Do not manage the same metric setting from two Terraform states.** Different metrics can migrate incrementally one at a time.

## Migrate a gauge, count, or rate metric (tags only)

Replace the deprecated resource with `datadog_metric_tag_configuration_v2` without destroying the remote tag configuration.

1. Back up Terraform state securely and record the current tag configuration (and, for a distribution, its percentile setting). State backups may contain secrets; do not commit them.
2. Replace the `datadog_metric_tag_configuration` block with `datadog_metric_tag_configuration_v2`, preserving `metric_name`, `metric_type`, `tags`, and `exclude_tags_mode`.
3. Add a `removed` block (`destroy = false`) for the old address and an `import` block for the new address (requires Terraform 1.7+).
4. Run `terraform plan` and verify it only forgets the old address and imports the existing remote tag configuration — with **no** remote updates, deletes, or replacements.
5. Apply once, then run `terraform plan` again to confirm zero drift. Remove the transitional `removed` and `import` blocks afterward.

Before:

```terraform
resource "datadog_metric_tag_configuration" "queue" {
  metric_name       = "app.queue.depth"
  metric_type       = "gauge"
  tags              = ["env", "service"]
  exclude_tags_mode = false
}
```

After:

```terraform
removed {
  from = datadog_metric_tag_configuration.queue

  lifecycle {
    destroy = false
  }
}

resource "datadog_metric_tag_configuration_v2" "queue" {
  metric_name       = "app.queue.depth"
  metric_type       = "gauge"
  tags              = ["env", "service"]
  exclude_tags_mode = false
}

import {
  to = datadog_metric_tag_configuration_v2.queue
  id = "app.queue.depth"
}
```

## Migrate a distribution metric (tags + percentiles)

To keep managing both tags and percentiles after leaving the deprecated resource, pair `datadog_metric_tag_configuration_v2` with `datadog_metric_percentile_configuration` on the same `metric_name`.

Before:

```terraform
resource "datadog_metric_tag_configuration" "request_duration" {
  metric_name         = "app.request.duration"
  metric_type         = "distribution"
  tags                = ["env", "service"]
  include_percentiles = true
}
```

After:

```terraform
removed {
  from = datadog_metric_tag_configuration.request_duration

  lifecycle {
    destroy = false
  }
}

resource "datadog_metric_tag_configuration_v2" "request_duration" {
  metric_name = "app.request.duration"
  metric_type = "distribution"
  tags        = ["env", "service"]
}

import {
  to = datadog_metric_tag_configuration_v2.request_duration
  id = "app.request.duration"
}

resource "datadog_metric_percentile_configuration" "request_duration" {
  metric_name = "app.request.duration"
  enabled     = true
}

import {
  to = datadog_metric_percentile_configuration.request_duration
  id = "app.request.duration:app.request.duration"
}
```

If you only want to manage tags on a distribution metric and leave percentiles unmanaged by Terraform, omit the `datadog_metric_percentile_configuration` block — migrating to `datadog_metric_tag_configuration_v2` alone preserves the existing remote percentile setting.

Do not apply an intermediate configuration that simply deletes the old `datadog_metric_tag_configuration` block: Terraform would destroy the remote tag configuration. A bare resource-type rename is also insufficient (there is no automatic cross-type `moved` support). On Terraform versions earlier than 1.7, run a backed-up `terraform state rm` followed immediately by `terraform import`, without applying in between.

## Read-after-write behavior

Metric configuration reads can be eventually consistent. Creates and updates retain acknowledged state and wait up to one minute for tag settings to become visible. Deletes wait for the tag configuration to become absent. A verification timeout does not necessarily mean the acknowledged remote write failed; inspect the remote configuration and rerun Terraform to reconcile. Ordinary refresh reports external tag drift instead of waiting for the desired state to reappear.

Destroying a `datadog_metric_tag_configuration_v2` resource restores default tag behavior for the metric; it does not delete the metric or change distribution percentiles.

## Scope and compatibility

`datadog_metric_tag_configuration_v2` intentionally omits the legacy `include_percentiles` and deprecated `aggregations` arguments. Use `tags = []` with `exclude_tags_mode = false` to configure no queryable tag keys. `exclude_tags_mode = true` requires at least one tag. Changing `metric_name` or `metric_type` replaces the resource; changing `tags` or `exclude_tags_mode` updates it in place.
