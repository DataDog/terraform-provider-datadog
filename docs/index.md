---
layout: ""
page_title: "Provider: Datadog"
description: |-
  The Datadog provider allows you to interact with the Datadog API.
---

# Datadog Provider

The [Datadog](https://www.datadoghq.com) provider is used to interact with the resources supported by Datadog. The provider needs to be configured with the proper credentials before it can be used. It requires Terraform 1.1.5 or later.

Try the [hands-on tutorial](https://developer.hashicorp.com/terraform/tutorials/use-case/datadog-provider) on the Datadog provider on the HashiCorp Learn site.

Use the navigation to the left to read about the available resources.

## Example Usage

```terraform
terraform {
  required_providers {
    datadog = {
      source = "DataDog/datadog"
    }
  }
  required_version = ">= 1.1.5"
}

# Configure the Datadog provider
provider "datadog" {
  api_key = var.datadog_api_key
  app_key = var.datadog_app_key
}
```

## AWS Workload Identity Federation

Organizations configured for AWS Workload Identity Federation can authenticate
without Datadog API or application keys and without passing AWS credentials to
Terraform:

```terraform
provider "datadog" {
  org_uuid            = var.datadog_org_uuid
  cloud_provider_type = "aws"
}
```

The provider uses the AWS SDK default credential chain. This includes standard
sources such as environment credentials, shared configuration and credential
files, IAM Identity Center (SSO), web identity, ECS task roles, EC2 instance
roles, and assume-role profiles. For example, after logging in locally with
`aws sso login --profile sandbox`, run Terraform with `AWS_PROFILE=sandbox`.

Explicit `aws_access_key_id`, `aws_secret_access_key`, and `aws_session_token`
values remain supported but are not required. Workload Identity Federation must
be enabled for the Datadog organization, and its identity or intake mapping must
match the AWS identity resolved by the credential chain.

## GitHub Actions Workload Identity Federation

In a GitHub Actions job, the provider can authenticate with the job's GitHub
OIDC token, so no Datadog credential needs to be stored as a repository secret:

```terraform
provider "datadog" {
  org_uuid            = var.datadog_org_uuid
  cloud_provider_type = "github"
}
```

The job needs the `id-token: write` permission, which lets it request OIDC
tokens:

```yaml
jobs:
  apply:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      id-token: write
    steps:
      - uses: actions/checkout@v4
      - uses: hashicorp/setup-terraform@v3
      - run: terraform init && terraform apply -auto-approve
```

Instead of the provider block, you can set the `DD_ORG_UUID` and
`DD_CLOUD_PROVIDER_TYPE` environment variables in the job.

The provider requests a GitHub OIDC token with the audience `datadog/<org_uuid>`
and exchanges it for a Datadog access token. When that token expires, the
provider requests a new GitHub OIDC token and exchanges it again, so long-running
applies stay authenticated.

In Datadog, Workload Identity Federation must be enabled for the organization,
and a GitHub identity mapping must match the job's token claims, such as its
repository, branch, or environment. Manage these mappings with the
[`datadog_github_oidc_identity_mapping`](resources/github_oidc_identity_mapping.md)
resource. Create the first mapping with API and application keys: a provider
that authenticates through federation can't create the mapping it depends on.

## Custom OIDC Workload Identity Federation

Where a platform issues OIDC workload identity tokens into a file, such as a
Kubernetes projected service account token or an SPIFFE or OIDC sidecar, the
provider can authenticate with that token through Datadog's Custom OIDC
integration:

```terraform
provider "datadog" {
  org_uuid            = var.datadog_org_uuid
  cloud_provider_type = "oidc"
  oidc_token_file     = "/var/run/secrets/datadog/token"
}
```

Instead of the provider block, you can set the `DD_ORG_UUID`,
`DD_CLOUD_PROVIDER_TYPE`, and `DD_OIDC_TOKEN_FILE` environment variables.

The token's `aud` claim must be exactly `datadog/<org_uuid>`, and the token must
not be expired; otherwise the provider refuses it without sending it to Datadog.
The provider reads the file every time it exchanges the token for a Datadog
access token, including when that access token expires. It never writes or
renews the file itself: whatever writes the file must keep a valid token in it
for as long as Terraform runs.

For example, a Kubernetes pod running Terraform can mount a projected service
account token with the Datadog audience. The kubelet replaces the token before
it expires. Mount the volume's directory, not the file with `subPath`: a file
mounted with `subPath` is not updated.

```yaml
spec:
  serviceAccountName: terraform
  containers:
    - name: terraform
      image: hashicorp/terraform:latest
      env:
        - name: DD_ORG_UUID
          value: 00000000-0000-0000-0000-000000000000
        - name: DD_CLOUD_PROVIDER_TYPE
          value: oidc
        - name: DD_OIDC_TOKEN_FILE
          value: /var/run/secrets/datadog/token
      volumeMounts:
        - name: datadog-token
          mountPath: /var/run/secrets/datadog
          readOnly: true
  volumes:
    - name: datadog-token
      projected:
        sources:
          - serviceAccountToken:
              path: token
              audience: datadog/00000000-0000-0000-0000-000000000000
              expirationSeconds: 3600
```

In Datadog, Custom OIDC must be enabled for the organization. It is in Preview;
to enable it, contact [support](https://docs.datadoghq.com/help/). Register the
token's issuer with the [`datadog_oidc_provider`](resources/oidc_provider.md)
resource, with `org_uuid_source` set to `aud` and `datadog/<org_uuid>` among its
`audiences`. Its `issuer_url` must match the token's `iss` claim, and Datadog
must be able to reach the issuer's signing keys. Then map the token's claims,
such as its exact `sub`, to a Datadog service account with the
[`datadog_oidc_identity_mapping`](resources/oidc_identity_mapping.md) resource.
Create the first provider and mapping with API and application keys: a provider
that authenticates through federation can't create the mapping it depends on.

## Terraform Dynamic Provider Credentials

For HCP Terraform, the provider discovers Terraform-issued workload identity tokens and exchanges them through Datadog Workload Identity Federation when authentication is not explicitly configured in the provider block. Use `workload_identity_token_tag` to select a distinct token for each provider configuration. Configure the WIF persona mapping and workspace audience as described in the [Dynamic Provider Credentials guide](guides/dynamic_provider_credentials.md).

## Authenticate with pup

For local development, the provider can use the OAuth session from the [pup](https://github.com/DataDog/pup) CLI, so you don't need to create or store an API key, application key, or access token.

**Prerequisites**: Install pup, make sure it's on your `PATH`, and run `pup auth login`.

To turn it on, set `use_pup = true` in the provider block, or set the `DD_USE_PUP` environment variable to `true`. Also set `org_uuid`, which is required with pup, so every token must belong to that organization:

```terraform
provider "datadog" {
  use_pup  = true
  org_uuid = "00000000-0000-0000-0000-000000000000"
}
```

The provider gets a token by running `pup auth token`, and requests a new one when it expires, so long-running applies stay authenticated.

The provider uses pup only when no other credentials are configured. API and application keys, `bearer_token`, cloud provider authentication, and HCP Terraform dynamic provider credentials all take precedence, whether they're set in the provider block or in environment variables.

- **Changing pup accounts during a run**: If pup is logged in as a different user partway through a run, the provider fails at the next token request instead of continuing as that user. Because `org_uuid` is required, a token for a different organization also stops the run.
- **Site matching**: Set `api_url` to the same Datadog site that pup is logged in to.
- **Parallel runs**: Each Terraform run calls `pup auth token` on its own. If several runs try to refresh an expired session at the same time, the provider retries a failed `pup auth token` call up to three times before returning an error.

<!-- schema generated by tfplugindocs -->
## Schema

### Optional

- `api_key` (String, Sensitive) Datadog API key. Required when `validate` is true unless authentication uses AWS WIF, a bearer token, or Terraform Dynamic Provider Credentials. This can also be set via the `DD_API_KEY` environment variable.
- `api_url` (String) The API URL. This can also be set via the DD_HOST environment variable, and defaults to `https://api.datadoghq.com`. Note that this URL must not end with the `/api/` path. For example, `https://api.datadoghq.com/` is a correct value, while `https://api.datadoghq.com/api/` is not. And if you're working with "EU" version of Datadog, use `https://api.datadoghq.eu/`. Other Datadog region examples: `https://api.us5.datadoghq.com/`, `https://api.us3.datadoghq.com/` and `https://api.ddog-gov.com/`. See https://docs.datadoghq.com/getting_started/site/ for all available regions.
- `app_key` (String, Sensitive) Datadog application key. Required when `validate` is true unless authentication uses AWS WIF, a bearer token, or Terraform Dynamic Provider Credentials. This can also be set via the `DD_APP_KEY` environment variable.
- `aws_access_key_id` (String, Sensitive) An optional explicit AWS access key ID used for cloud-provider-based authentication. This can also be set using the `AWS_ACCESS_KEY_ID` environment variable. When explicit credentials are omitted, the AWS SDK default credential chain is used.
- `aws_secret_access_key` (String, Sensitive) An optional explicit AWS secret access key used for cloud-provider-based authentication. This can also be set using the `AWS_SECRET_ACCESS_KEY` environment variable. It must be provided together with `aws_access_key_id`. Omit both fields to use the AWS SDK default credential chain.
- `aws_session_token` (String, Sensitive) An optional AWS session token used with explicit temporary credentials for cloud-provider-based authentication. This can also be set using the `AWS_SESSION_TOKEN` environment variable.
- `bearer_token` (String, Sensitive) Datadog credential sent in the `Authorization: Bearer <token>` header. Accepts personal access tokens (`ddpat_*`) and service-account access tokens (`ddsat_*`). When set, the provider authenticates with `Authorization: Bearer <token>` instead of the `DD-API-KEY` / `DD-APPLICATION-KEY` headers. This can also be set via the `DD_BEARER_TOKEN` or `DATADOG_BEARER_TOKEN` environment variable.
- `cloud_provider_region` (String) The cloud provider region specifier; used for cloud-provider-based authentication. For example, `us-east-1` for AWS. When omitted for AWS, the region is loaded from the AWS SDK default configuration chain.
- `cloud_provider_type` (String) Specifies the cloud provider used for cloud-provider-based authentication, enabling keyless access without API or app keys. Valid values are [`aws`, `github`, `oidc`]; `github` authenticates from a GitHub Actions job, and `oidc` exchanges a workload identity token read from `oidc_token_file` through Custom OIDC. This can also be set using the `DD_CLOUD_PROVIDER_TYPE` environment variable. This feature is in Preview. If you'd like to enable it for your organization, contact [support](https://docs.datadoghq.com/help/).
- `default_tags` (Block List, Max: 1) [Experimental - Action Connections, Logs Indexes, Logs Pipelines, Monitors, Security Monitoring Rules, and Service Level Objectives only] Configuration block containing settings to apply default resource tags across all resources. (see [below for nested schema](#nestedblock--default_tags))
- `http_client_retry_backoff_base` (Number) The HTTP request retry back off base. Defaults to 2.
- `http_client_retry_backoff_multiplier` (Number) The HTTP request retry back off multiplier. Defaults to 2.
- `http_client_retry_enabled` (String) Enables request retries on HTTP status codes 429 and 5xx. Valid values are [`true`, `false`]. Defaults to `true`.
- `http_client_retry_jitter` (Number) The maximum random delay added to each HTTP request retry. Defaults to 0 seconds.
- `http_client_retry_max_retries` (Number) The HTTP request maximum retry number. Defaults to 3.
- `http_client_retry_timeout` (Number) The HTTP request retry timeout period. Defaults to 60 seconds.
- `ignore_tag_keys` (Set of String) [Experimental - Monitors and Service Level Objectives only] Tag keys whose drift Terraform should ignore across all resources that support `ignore_tag_keys`. A resource's own `ignore_tag_keys` is merged with this list for that resource. Any `:value` suffix is ignored.
- `oidc_token_file` (String) Path to a file holding a workload identity token for Custom OIDC workload identity federation. Required when `cloud_provider_type` is `oidc`, and ignored otherwise. The token's audience must be `datadog/<org_uuid>`. The provider reads the file again on every token exchange, so a file that its writer keeps fresh, such as a Kubernetes projected service account token, keeps the provider authenticated for as long as the run lasts. This can also be set using the `DD_OIDC_TOKEN_FILE` environment variable.
- `org_uuid` (String) The organization UUID; required for AWS WIF, GitHub Actions WIF, Custom OIDC WIF, and `use_pup`. Optional for Terraform Dynamic Provider Credentials, but when configured it must match the organization UUID in the token audience. This can also be set using the `DD_ORG_UUID` environment variable. See the [Datadog API documentation](https://docs.datadoghq.com/api/v1/organizations/) for more information.
- `use_pup` (Boolean) Get a bearer token from the pup CLI (pup auth token) after you run pup auth login, so you don't need to store an API key, application key, or access token. Used only when api_key, app_key, bearer_token, cloud provider authentication, and HCP Terraform dynamic provider credentials are all absent. The provider requests a new token when the current one expires, and fails if pup is then logged in as a different user. Requires org_uuid, and every token must belong to that organization. You can also set this with the `DD_USE_PUP` environment variable.
- `validate` (String) Enables credential validation during provider initialization. Valid values are [`true`, `false`]. Default is true. When false, initial credential validation is skipped.
- `workload_identity_token_tag` (String) Selects the HCP Terraform workload identity token tag for this provider configuration, for example DATADOG_ORG_A selects TFC_WORKLOAD_IDENTITY_TOKEN_DATADOG_ORG_A. When set, that token must be present and have a valid Datadog audience; no other token or environment authentication is used as fallback. Explicit API/application keys, bearer_token, or cloud_provider_type take precedence. When unset or empty, automatically tries the DATADOG tag and then the untagged token. Tags may contain only letters, numbers, and underscores; TYPE is reserved.

<a id="nestedblock--default_tags"></a>
### Nested Schema for `default_tags`

Optional:

- `tags` (Map of String) [Experimental - Action Connections, Logs Indexes, Logs Pipelines, Monitors, Security Monitoring Rules, and Service Level Objectives only] Resource tags to be applied by default across all resources.
