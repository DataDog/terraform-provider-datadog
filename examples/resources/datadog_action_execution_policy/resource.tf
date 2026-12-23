# Kubernetes: allow read-only actions against prod namespaces, on agents/PARs
# matching either target tag set below.
resource "datadog_action_execution_policy" "kubernetes_prod_read" {
  name   = "allow-kubernetes-prod-read"
  effect = "allow"

  action_pattern {
    integration = "INTEGRATION_KUBERNETES"
    action_fqns = ["com.datadoghq.kubernetes.core.getPod", "com.datadoghq.kubernetes.core.listPod"]
  }

  scope {
    kubernetes {
      rule {
        target_namespaces = ["prod", "prod-system"]
      }
    }
  }

  target {
    name       = "prod-us"
    agent_tags = ["env:prod", "region:us-east-1"]
  }

  target {
    name       = "prod-eu"
    agent_tags = ["env:prod", "region:eu-west-1"]
  }
}

# Remote action (rshell): allow command execution restricted to a read-only path on staging agents.
resource "datadog_action_execution_policy" "rshell_staging_readonly" {
  name   = "rshell-staging-readonly"
  effect = "allow"

  action_pattern {
    integration = "INTEGRATION_REMOTE_ACTION"
    action_fqns = ["com.datadoghq.remoteaction.rshell.runCommand"]
  }

  scope {
    remote_action_rshell {
      rule {
        target_paths = ["/etc/datadog-agent/"]
        access       = "read_only"
      }
    }
  }

  target {
    name       = "staging"
    agent_tags = ["env:staging"]
  }
}

# Scripts: deny a specific shell script action everywhere, regardless of agent tags
# (no `target` block means the policy applies fleet-wide).
resource "datadog_action_execution_policy" "deny_dangerous_script" {
  name   = "deny-dangerous-cleanup-script"
  effect = "deny"

  action_pattern {
    integration = "INTEGRATION_SCRIPT"
    action_fqns = ["com.datadoghq.script.runShellScript"]
  }

  scope {
    scripts {
      rule {
        target_script_names = ["dangerous-cleanup.sh"]
      }
    }
  }
}

# Slack: allow posting messages to incident channels in one Slack workspace.
resource "datadog_action_execution_policy" "slack_incident_channels" {
  name   = "slack-incident-channels"
  effect = "allow"

  action_pattern {
    integration = "INTEGRATION_SLACK"
    action_fqns = ["com.datadoghq.slack.send_simple_message"]
  }

  scope {
    slack {
      rule {
        channel_name_selectors = ["incident-*"]
      }
    }
  }

  target {
    name       = "main-workspace"
    agent_tags = ["slack_workspace_id:T0123456789"]
  }
}

variable "aws_integration_id" {
  type        = string
  description = "The UUID of the Datadog AWS account integration, not the AWS account ID."
}

# AWS: allow listing S3 buckets in one region for a specific AWS account integration.
resource "datadog_action_execution_policy" "aws_allow_list_buckets" {
  name   = "aws-allow-list-buckets"
  effect = "allow"

  action_pattern {
    integration = "INTEGRATION_AWS"
    action_fqns = ["com.datadoghq.aws.s3.listS3Buckets"]
  }

  scope {
    aws = {
      rule = [{ target_regions = ["us-east-1"] }]
    }
  }

  target {
    name       = "aws-account"
    agent_tags = ["aws_integration_id:${var.aws_integration_id}"]
  }
}

# Azure: deny actions in one subscription for a specific Azure tenant and client.
resource "datadog_action_execution_policy" "azure_deny_subscription" {
  name   = "azure-deny-subscription"
  effect = "deny"

  action_pattern {
    integration = "INTEGRATION_AZURE"
    action_fqns = ["com.datadoghq.azure.*"]
  }

  scope {
    azure = {
      rule = [{ target_subscriptions = ["11111111-1111-1111-1111-111111111111"] }]
    }
  }

  target {
    name = "azure-account"
    agent_tags = [
      "azure_tenant_id:22222222-2222-2222-2222-222222222222",
      "azure_client_id:33333333-3333-3333-3333-333333333333",
    ]
  }
}

# Access to a policy is managed separately via datadog_restriction_policy,
# keyed by "execution-policy:<id>".
resource "datadog_restriction_policy" "kubernetes_prod_perms" {
  resource_id = "execution-policy:${datadog_action_execution_policy.kubernetes_prod_read.id}"

  bindings {
    relation   = "editor"
    principals = ["role:sre-oncall"]
  }
}
