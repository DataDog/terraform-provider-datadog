package fwprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	fleetConfigPolicyAPMPrefix       = "datadog-apm"
	fleetConfigPolicyAPMInjectPkg    = "datadog-apm-inject"
	fleetConfigPolicyDefaultStatus   = "active"
	fleetConfigPolicyManagedSecRegex = `\b(?:SEC|RES)\[[^\]]+\]`
)

var fleetConfigPolicyManagedSecretPattern = regexp.MustCompile(fleetConfigPolicyManagedSecRegex)

type fleetConfigPoliciesAPI interface {
	CreateFleetConfigPolicyV2(context.Context, datadogV2.FleetConfigPolicyV2CreateRequest) (datadogV2.FleetConfigPolicyV2WriteResponse, *http.Response, error)
	DeleteFleetConfigPolicyV2(context.Context, string) (*http.Response, error)
	GetFleetConfigPolicyV2(context.Context, string) (datadogV2.FleetConfigPolicyV2Response, *http.Response, error)
	ListFleetConfigPoliciesV2(context.Context) (datadogV2.FleetConfigPoliciesV2Response, *http.Response, error)
	UpdateFleetConfigPolicyV2(context.Context, string, datadogV2.FleetConfigPolicyV2UpdateRequest) (datadogV2.FleetConfigPolicyV2WriteResponse, *http.Response, error)
}

type fleetConfigPolicyTargetPackageModel struct {
	Name    types.String `tfsdk:"name"`
	Version types.String `tfsdk:"version"`
}

func fleetConfigPolicyTargetPackageAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":    types.StringType,
		"version": types.StringType,
	}
}

func fleetConfigPolicyEmptyTargetPackagesList() types.List {
	return types.ListValueMust(types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()}, []attr.Value{})
}

type fleetConfigPolicyResourceModel struct {
	ID                     types.String         `tfsdk:"id"`
	Name                   types.String         `tfsdk:"name"`
	Description            types.String         `tfsdk:"description"`
	Status                 types.String         `tfsdk:"status"`
	Query                  types.String         `tfsdk:"query"`
	Tags                   types.Set            `tfsdk:"tags"`
	ConfigOperations       jsontypes.Normalized `tfsdk:"config_operations"`
	TargetPackages         types.List           `tfsdk:"target_packages"`
	ResolvedTargetPackages types.List           `tfsdk:"resolved_target_packages"`
	Version                types.Int64          `tfsdk:"version"`
}

type fleetConfigPolicyReconciliationModel struct {
	JobID           types.String `tfsdk:"job_id"`
	HighLevelStatus types.String `tfsdk:"high_level_status"`
	StartTimeUnix   types.Int64  `tfsdk:"start_time_unix"`
	EndTimeUnix     types.Int64  `tfsdk:"end_time_unix"`
	CountsPerStatus types.Map    `tfsdk:"counts_per_status"`
}

type fleetConfigPolicyDataSourceModel struct {
	ID                   types.String                          `tfsdk:"id"`
	Name                 types.String                          `tfsdk:"name"`
	Description          types.String                          `tfsdk:"description"`
	Status               types.String                          `tfsdk:"status"`
	Query                types.String                          `tfsdk:"query"`
	Tags                 types.Set                             `tfsdk:"tags"`
	ConfigOperations     jsontypes.Normalized                  `tfsdk:"config_operations"`
	TargetPackages       types.List                            `tfsdk:"target_packages"`
	Version              types.Int64                           `tfsdk:"version"`
	CreatedBy            types.String                          `tfsdk:"created_by"`
	UpdatedBy            types.String                          `tfsdk:"updated_by"`
	CreatedAtUnix        types.Int64                           `tfsdk:"created_at_unix"`
	UpdatedAtUnix        types.Int64                           `tfsdk:"updated_at_unix"`
	LatestReconciliation *fleetConfigPolicyReconciliationModel `tfsdk:"latest_reconciliation"`
}

type fleetConfigPolicyFileOperation struct {
	FileOp    string          `json:"file_op"`
	FilePath  string          `json:"file_path"`
	Patch     json.RawMessage `json:"patch,omitempty"`
	Transform string          `json:"transform,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type fleetConfigPolicyNonBlankValidator struct{}

func (v fleetConfigPolicyNonBlankValidator) Description(_ context.Context) string {
	return "value must not be empty or whitespace-only"
}

func (v fleetConfigPolicyNonBlankValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetConfigPolicyNonBlankValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(request.ConfigValue.ValueString()) == "" {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid Configuration Policy Value",
			"Value must contain at least one non-whitespace character.",
		)
	}
}

type fleetConfigOperationsValidator struct{}

func (v fleetConfigOperationsValidator) Description(_ context.Context) string {
	return "value must be a non-empty JSON array of valid Fleet installer file operations with canonical POSIX file_path values and without SEC[...]/RES[...] references"
}

func (v fleetConfigOperationsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetConfigOperationsValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}

	raw := request.ConfigValue.ValueString()
	var operations []fleetConfigPolicyFileOperation
	if err := json.Unmarshal([]byte(raw), &operations); err != nil || len(operations) == 0 {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid config_operations",
			"`config_operations` must be a non-empty JSON array of installer file operations.",
		)
		return
	}

	for index, operation := range operations {
		if err := validateCanonicalFleetFilePath(operation.FilePath); err != nil {
			response.Diagnostics.AddAttributeError(
				request.Path,
				"Invalid config_operations file_path",
				fmt.Sprintf("config_operations[%d].file_path: %s", index, err),
			)
			continue
		}

		switch operation.FileOp {
		case "delete":
		case "merge-patch":
			if !isJSONObject(operation.Patch) {
				response.Diagnostics.AddAttributeError(
					request.Path,
					"Invalid config_operations merge-patch",
					fmt.Sprintf("config_operations[%d].patch must be a JSON object.", index),
				)
			}
		case "jq":
			if strings.TrimSpace(operation.Transform) == "" || !isJSONObject(operation.Arguments) {
				response.Diagnostics.AddAttributeError(
					request.Path,
					"Invalid config_operations jq",
					fmt.Sprintf("config_operations[%d] with file_op \"jq\" requires a non-empty transform and a JSON object arguments field.", index),
				)
			}
		default:
			response.Diagnostics.AddAttributeError(
				request.Path,
				"Invalid config_operations file_op",
				fmt.Sprintf("config_operations[%d].file_op must be \"delete\", \"merge-patch\", or \"jq\", got %q.", index, operation.FileOp),
			)
		}
	}

	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err == nil {
		if placeholder, ok := findManagedSecretReference(decoded); ok {
			response.Diagnostics.AddAttributeError(
				request.Path,
				"Unsupported Managed Secret Reference in config_operations",
				fmt.Sprintf("Found managed secret reference %q. Terraform v1 supports external ENC[...] secret handles only; SEC[...] and RES[...] references are not supported.", placeholder),
			)
		}
	}
}

func validateCanonicalFleetFilePath(filePath string) error {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return fmt.Errorf("file_path is required")
	}
	if trimmed != filePath {
		return fmt.Errorf("file_path must not have leading or trailing whitespace")
	}
	if strings.Contains(filePath, `\`) {
		return fmt.Errorf("file_path must use forward slashes (\"/\"), not backslashes")
	}
	lower := strings.ToLower(filePath)
	if strings.HasPrefix(lower, "/etc/datadog-agent/") || strings.HasPrefix(lower, "c:/programdata/datadog/") {
		return fmt.Errorf("file_path must be relative to the Agent configuration directory (for example \"/datadog.yaml\"), without the /etc/datadog-agent/ or c:/programdata/datadog/ prefix")
	}
	if !strings.HasPrefix(filePath, "/") {
		return fmt.Errorf("file_path must start with a leading \"/\" (for example \"/datadog.yaml\") to match server normalization")
	}
	return nil
}

func isJSONObject(value json.RawMessage) bool {
	trimmed := bytes.TrimSpace(value)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}

func findManagedSecretReference(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		if match := fleetConfigPolicyManagedSecretPattern.FindString(typed); match != "" {
			return match, true
		}
	case []any:
		for _, item := range typed {
			if match, ok := findManagedSecretReference(item); ok {
				return match, true
			}
		}
	case map[string]any:
		for _, item := range typed {
			if match, ok := findManagedSecretReference(item); ok {
				return match, true
			}
		}
	}
	return "", false
}

type fleetTargetPackageNameValidator struct{}

func (v fleetTargetPackageNameValidator) Description(_ context.Context) string {
	return "value must start with \"datadog-apm\" and must not be \"datadog-apm-inject\""
}

func (v fleetTargetPackageNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetTargetPackageNameValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	name := request.ConfigValue.ValueString()
	if name == fleetConfigPolicyAPMInjectPkg {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid Target Package",
			"`datadog-apm-inject` is managed automatically by Datadog whenever a `datadog-apm-library*` package is configured and cannot be specified in `target_packages`. Inspect `resolved_target_packages` to see the server-selected injector version.",
		)
		return
	}
	if !strings.HasPrefix(name, fleetConfigPolicyAPMPrefix) {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid Target Package",
			fmt.Sprintf("Target package name %q must start with the case-sensitive prefix %q.", name, fleetConfigPolicyAPMPrefix),
		)
	}
}

type fleetTargetPackagesUniqueNamesValidator struct{}

func (v fleetTargetPackagesUniqueNamesValidator) Description(_ context.Context) string {
	return "target_packages entries must have unique package names"
}

func (v fleetTargetPackagesUniqueNamesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetTargetPackagesUniqueNamesValidator) ValidateList(ctx context.Context, request validator.ListRequest, response *validator.ListResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	var packages []fleetConfigPolicyTargetPackageModel
	diags := request.ConfigValue.ElementsAs(ctx, &packages, false)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	seen := make(map[string]struct{}, len(packages))
	for index, pkg := range packages {
		if pkg.Name.IsNull() || pkg.Name.IsUnknown() {
			continue
		}
		name := pkg.Name.ValueString()
		if _, exists := seen[name]; exists {
			response.Diagnostics.AddAttributeError(
				request.Path.AtListIndex(index),
				"Duplicate Target Package",
				fmt.Sprintf("Package %q is specified more than once in `target_packages`.", name),
			)
			continue
		}
		seen[name] = struct{}{}
	}
}

func fleetConfigPolicyTagsFromModel(ctx context.Context, tags types.Set) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	if tags.IsNull() || tags.IsUnknown() {
		return []string{}, diags
	}
	result := make([]string, 0, len(tags.Elements()))
	diags.Append(tags.ElementsAs(ctx, &result, false)...)
	return result, diags
}

func fleetConfigPolicyTargetPackagesFromModel(ctx context.Context, list types.List) ([]datadogV2.FleetConfigPolicyV2TargetPackage, diag.Diagnostics) {
	var diags diag.Diagnostics
	if list.IsNull() || list.IsUnknown() {
		return []datadogV2.FleetConfigPolicyV2TargetPackage{}, diags
	}
	var models []fleetConfigPolicyTargetPackageModel
	diags.Append(list.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil, diags
	}
	packages := make([]datadogV2.FleetConfigPolicyV2TargetPackage, 0, len(models))
	for _, pkg := range models {
		packages = append(packages, datadogV2.FleetConfigPolicyV2TargetPackage{
			Name:    pkg.Name.ValueString(),
			Version: pkg.Version.ValueString(),
		})
	}
	return packages, diags
}

func fleetConfigPolicyTargetPackagesToList(ctx context.Context, packages []datadogV2.FleetConfigPolicyV2TargetPackage, excludeInjector bool) (types.List, diag.Diagnostics) {
	models := make([]fleetConfigPolicyTargetPackageModel, 0, len(packages))
	for _, pkg := range packages {
		if excludeInjector && pkg.GetName() == fleetConfigPolicyAPMInjectPkg {
			continue
		}
		models = append(models, fleetConfigPolicyTargetPackageModel{
			Name:    types.StringValue(pkg.GetName()),
			Version: types.StringValue(pkg.GetVersion()),
		})
	}
	return types.ListValueFrom(ctx, types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()}, models)
}

func buildFleetConfigPolicyCreateRequest(ctx context.Context, model *fleetConfigPolicyResourceModel) (datadogV2.FleetConfigPolicyV2CreateRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	tags, tagDiags := fleetConfigPolicyTagsFromModel(ctx, model.Tags)
	diags.Append(tagDiags...)
	targetPackages, pkgDiags := fleetConfigPolicyTargetPackagesFromModel(ctx, model.TargetPackages)
	diags.Append(pkgDiags...)

	attributes := datadogV2.FleetConfigPolicyV2CreateAttributes{
		Name:             model.Name.ValueString(),
		ConfigOperations: model.ConfigOperations.ValueString(),
		TargetPackages:   targetPackages,
	}
	attributes.SetDescription(model.Description.ValueString())
	attributes.SetQuery(model.Query.ValueString())
	status := fleetConfigPolicyDefaultStatus
	if !model.Status.IsNull() && !model.Status.IsUnknown() {
		status = model.Status.ValueString()
	}
	attributes.SetStatus(datadogV2.FleetConfigPolicyV2Status(status))
	attributes.SetTags(tags)

	return datadogV2.FleetConfigPolicyV2CreateRequest{
		Data: datadogV2.FleetConfigPolicyV2CreateData{
			Type:       datadogV2.FLEETCONFIGPOLICYV2RESOURCETYPE_CONFIG_POLICY,
			Attributes: attributes,
		},
	}, diags
}

func buildFleetConfigPolicyUpdateRequest(ctx context.Context, state, plan *fleetConfigPolicyResourceModel) (datadogV2.FleetConfigPolicyV2UpdateRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	tags, tagDiags := fleetConfigPolicyTagsFromModel(ctx, plan.Tags)
	diags.Append(tagDiags...)
	targetPackages, pkgDiags := fleetConfigPolicyTargetPackagesFromModel(ctx, plan.TargetPackages)
	diags.Append(pkgDiags...)

	attributes := datadogV2.FleetConfigPolicyV2UpdateAttributes{
		Name:             plan.Name.ValueString(),
		ConfigOperations: plan.ConfigOperations.ValueString(),
		TargetPackages:   targetPackages,
	}
	attributes.SetDescription(plan.Description.ValueString())
	attributes.SetQuery(plan.Query.ValueString())
	// Always send status explicitly: omitting status on PUT resets "inactive" to "active".
	status := fleetConfigPolicyDefaultStatus
	if !plan.Status.IsNull() && !plan.Status.IsUnknown() {
		status = plan.Status.ValueString()
	}
	attributes.SetStatus(datadogV2.FleetConfigPolicyV2Status(status))
	attributes.SetTags(tags)

	// Pass optimistic concurrency version when known and positive; omit otherwise
	// because PUT rejects 0 or null with 400.
	if !state.Version.IsNull() && !state.Version.IsUnknown() && state.Version.ValueInt64() > 0 {
		attributes.SetVersion(state.Version.ValueInt64())
	}

	data := datadogV2.FleetConfigPolicyV2UpdateData{
		Type:       datadogV2.FLEETCONFIGPOLICYV2RESOURCETYPE_CONFIG_POLICY,
		Attributes: attributes,
	}
	data.SetId(state.ID.ValueString())

	return datadogV2.FleetConfigPolicyV2UpdateRequest{
		Data: data,
	}, diags
}

func updateFleetConfigPolicyResourceModelFromWrite(ctx context.Context, model *fleetConfigPolicyResourceModel, policy datadogV2.FleetConfigPolicyV2Write) diag.Diagnostics {
	attributes := policy.GetAttributes()
	return updateFleetConfigPolicyResourceModelFields(
		ctx,
		model,
		policy.GetId(),
		attributes.GetName(),
		attributes.GetDescription(),
		string(attributes.GetStatus()),
		attributes.GetQuery(),
		attributes.GetTags(),
		attributes.GetConfigOperations(),
		attributes.GetTargetPackages(),
		attributes.GetVersion(),
	)
}

func updateFleetConfigPolicyResourceModelFromRead(ctx context.Context, model *fleetConfigPolicyResourceModel, policy datadogV2.FleetConfigPolicyV2) diag.Diagnostics {
	attributes := policy.GetAttributes()
	return updateFleetConfigPolicyResourceModelFields(
		ctx,
		model,
		policy.GetId(),
		attributes.GetName(),
		attributes.GetDescription(),
		string(attributes.GetStatus()),
		attributes.GetQuery(),
		attributes.GetTags(),
		attributes.GetConfigOperations(),
		attributes.GetTargetPackages(),
		attributes.GetVersion(),
	)
}

func updateFleetConfigPolicyResourceModelFields(
	ctx context.Context,
	model *fleetConfigPolicyResourceModel,
	id string,
	name string,
	description string,
	status string,
	query string,
	tags []string,
	configOperations string,
	targetPackages []datadogV2.FleetConfigPolicyV2TargetPackage,
	version int64,
) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(id)
	model.Name = types.StringValue(name)
	model.Description = types.StringValue(description)
	model.Status = types.StringValue(status)
	model.Query = types.StringValue(query)
	model.Version = types.Int64Value(version)

	if tags == nil {
		tags = []string{}
	}
	tagSet, tagDiags := types.SetValueFrom(ctx, types.StringType, tags)
	diags.Append(tagDiags...)
	model.Tags = tagSet

	// Keep the existing normalized JSON string when semantically equal so
	// whitespace/key-order differences do not cause inconsistent apply errors.
	serverOps := jsontypes.NewNormalizedValue(canonicalizeFleetConfigOperationsJSON(configOperations))
	if !model.ConfigOperations.IsNull() && !model.ConfigOperations.IsUnknown() {
		equal, eqDiags := model.ConfigOperations.StringSemanticEquals(ctx, serverOps)
		diags.Append(eqDiags...)
		if !equal {
			model.ConfigOperations = serverOps
		}
	} else {
		model.ConfigOperations = serverOps
	}

	userPackages, userPkgDiags := fleetConfigPolicyTargetPackagesToList(ctx, targetPackages, true)
	diags.Append(userPkgDiags...)
	model.TargetPackages = userPackages

	resolvedPackages, resolvedPkgDiags := fleetConfigPolicyTargetPackagesToList(ctx, targetPackages, false)
	diags.Append(resolvedPkgDiags...)
	model.ResolvedTargetPackages = resolvedPackages

	return diags
}

func fleetConfigPolicyDataSourceModelFromAPI(ctx context.Context, policy datadogV2.FleetConfigPolicyV2) (fleetConfigPolicyDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	attributes := policy.GetAttributes()

	tags := attributes.GetTags()
	if tags == nil {
		tags = []string{}
	}
	tagSet, tagDiags := types.SetValueFrom(ctx, types.StringType, tags)
	diags.Append(tagDiags...)

	targetPackages, pkgDiags := fleetConfigPolicyTargetPackagesToList(ctx, attributes.GetTargetPackages(), false)
	diags.Append(pkgDiags...)

	model := fleetConfigPolicyDataSourceModel{
		ID:               types.StringValue(policy.GetId()),
		Name:             types.StringValue(attributes.GetName()),
		Description:      types.StringValue(attributes.GetDescription()),
		Status:           types.StringValue(string(attributes.GetStatus())),
		Query:            types.StringValue(attributes.GetQuery()),
		Tags:             tagSet,
		ConfigOperations: jsontypes.NewNormalizedValue(canonicalizeFleetConfigOperationsJSON(attributes.GetConfigOperations())),
		TargetPackages:   targetPackages,
		Version:          types.Int64Value(attributes.GetVersion()),
		CreatedBy:        stringValueOrNull(attributes.CreatedBy),
		UpdatedBy:        stringValueOrNull(attributes.UpdatedBy),
		CreatedAtUnix:    int64ValueOrNull(attributes.CreatedAtUnix),
		UpdatedAtUnix:    int64ValueOrNull(attributes.UpdatedAtUnix),
	}

	if recon := attributes.LatestReconciliation.Get(); recon != nil {
		counts := recon.GetCountsPerStatus()
		if counts == nil {
			counts = map[string]int64{}
		}
		countsMap, countsDiags := types.MapValueFrom(ctx, types.Int64Type, counts)
		diags.Append(countsDiags...)

		endTime := types.Int64Null()
		if end := recon.EndTimeUnix.Get(); end != nil {
			endTime = types.Int64Value(*end)
		}

		model.LatestReconciliation = &fleetConfigPolicyReconciliationModel{
			JobID:           types.StringValue(recon.GetJobId()),
			HighLevelStatus: types.StringValue(recon.GetHighLevelStatus()),
			StartTimeUnix:   types.Int64Value(recon.GetStartTimeUnix()),
			EndTimeUnix:     endTime,
			CountsPerStatus: countsMap,
		}
	}

	return model, diags
}

func canonicalizeFleetConfigOperationsJSON(raw string) string {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return raw
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(parsed); err != nil {
		return raw
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
