package datadog

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceDatadogLogsArchive() *schema.Resource {
	return &schema.Resource{
		Description:   "Provides a Datadog Logs Archive API resource, which is used to create and manage Datadog logs archives.",
		CreateContext: resourceDatadogLogsArchiveCreate,
		UpdateContext: resourceDatadogLogsArchiveUpdate,
		ReadContext:   resourceDatadogLogsArchiveRead,
		DeleteContext: resourceDatadogLogsArchiveDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceDatadogLogsArchiveImport,
		},
		SchemaFunc: func() map[string]*schema.Schema {
			return map[string]*schema.Schema{
				"name":  {Description: "Your archive name.", Type: schema.TypeString, Required: true},
				"query": {Description: "The archive query/filter. Logs matching this query are included in the archive.", Type: schema.TypeString, Required: true},
				"s3_archive": {
					Description: "Definition of an s3 archive.",
					Type:        schema.TypeList,
					MaxItems:    1,
					Optional:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"bucket": {Description: "Name of your s3 bucket.", Type: schema.TypeString, Required: true},
							"path":   {Description: "Path where the archive is stored.", Type: schema.TypeString, Optional: true},
							"account_id": {
								Description:      "Your AWS account id. Required with `role_name`; mutually exclusive with `access_key_id`.",
								Type:             schema.TypeString,
								Optional:         true,
								ValidateDiagFunc: validators.ValidateAWSAccountID,
								RequiredWith:     []string{"s3_archive.0.role_name"},
								ConflictsWith:    []string{"s3_archive.0.access_key_id"},
								AtLeastOneOf:     []string{"s3_archive.0.account_id", "s3_archive.0.access_key_id"},
							},
							"role_name": {
								Description:   "Your AWS role name. Required with `account_id`; mutually exclusive with `access_key_id`.",
								Type:          schema.TypeString,
								Optional:      true,
								RequiredWith:  []string{"s3_archive.0.account_id"},
								ConflictsWith: []string{"s3_archive.0.access_key_id"},
							},
							"access_key_id": {
								Description:   "Your AWS access key id, used as an alternative to `account_id`/`role_name`.",
								Type:          schema.TypeString,
								Optional:      true,
								ConflictsWith: []string{"s3_archive.0.account_id", "s3_archive.0.role_name"},
								AtLeastOneOf:  []string{"s3_archive.0.account_id", "s3_archive.0.access_key_id"},
							},
							"encryption_type": {Description: "The type of encryption on your archive.",
								Type:             schema.TypeString,
								Optional:         true,
								Default:          datadogV2.LOGSARCHIVEENCRYPTIONS3TYPE_NO_OVERRIDE,
								ValidateDiagFunc: validators.ValidateEnumValue(datadogV2.NewLogsArchiveEncryptionS3TypeFromValue),
							},
							"encryption_key": {Description: "The AWS KMS encryption key.", Type: schema.TypeString, Optional: true},
							"storage_class": {
								Description:      "The AWS S3 storage class used to upload the logs.",
								Type:             schema.TypeString,
								Optional:         true,
								Default:          datadogV2.LOGSARCHIVESTORAGECLASSS3TYPE_STANDARD,
								ValidateDiagFunc: validators.ValidateEnumValue(datadogV2.NewLogsArchiveStorageClassS3TypeFromValue),
							},
						},
					},
				},
				"azure_archive": {
					Description: "Definition of an azure archive.",
					Type:        schema.TypeList,
					MaxItems:    1,
					Optional:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"container":       {Description: "The container where the archive is stored.", Type: schema.TypeString, Required: true},
							"client_id":       {Description: "Your client id.", Type: schema.TypeString, Required: true},
							"tenant_id":       {Description: "Your tenant id.", Type: schema.TypeString, Required: true},
							"storage_account": {Description: "The associated storage account.", Type: schema.TypeString, Required: true},
							"path":            {Description: "The path where the archive is stored.", Type: schema.TypeString, Optional: true},
						},
					},
				},
				"gcs_archive": {
					Description: "Definition of a GCS archive.",
					Type:        schema.TypeList,
					MaxItems:    1,
					Optional:    true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"bucket":       {Description: "Name of your GCS bucket.", Type: schema.TypeString, Required: true},
							"path":         {Description: "Path where the archive is stored.", Type: schema.TypeString, Optional: true},
							"client_email": {Description: "Your client email.", Type: schema.TypeString, Required: true},
							"project_id":   {Description: "Your project id.", Type: schema.TypeString, Optional: true},
						},
					},
				},
				"rehydration_tags": {
					Description: "An array of tags to add to rehydrated logs from an archive.",
					Type:        schema.TypeList,
					Optional:    true,
					Elem: &schema.Schema{
						Type: schema.TypeString,
					},
				},
				"include_tags": {
					Description: "To store the tags in the archive, set the value `true`. If it is set to `false`, the tags will be dropped when the logs are sent to the archive.",
					Type:        schema.TypeBool,
					Optional:    true,
					Default:     false,
				},
				"rehydration_max_scan_size_in_gb": {
					Description: "To limit the rehydration scan size for the archive, set a value in GB.",
					Type:        schema.TypeInt,
					Optional:    true,
				},
				"compression_method": {
					Description:      "The compression method for the archive.",
					Type:             schema.TypeString,
					Optional:         true,
					Default:          string(datadogV2.LOGSARCHIVEATTRIBUTESCOMPRESSIONMETHOD_ZSTD),
					ValidateDiagFunc: validators.ValidateEnumValue(datadogV2.NewLogsArchiveAttributesCompressionMethodFromValue),
				},
				"partitioning_attributes": {
					Description: "An array of attributes to use as partition keys for the archive. The attribute used most frequently for querying should be first.",
					Type:        schema.TypeList,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
				},
				"lookup_attributes": {
					Description: "An array of attributes to use as lookup keys for the archive.",
					Type:        schema.TypeList,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
				},
				"restricted_roles": {
					Description: "The IDs of the roles that can read and rehydrate the archive. You can find them in the `data.id` field of the [Roles API](https://docs.datadoghq.com/api/latest/roles/list-roles/). An archive with no roles is unrestricted: everyone who has permission to read archives can read it. If this attribute is omitted or empty and Terraform has no roles in its state, Terraform ignores the roles of the archive. **If you remove this attribute or set it to `[]` after Terraform applied or imported roles, Terraform removes these roles and the archive becomes unrestricted.** This attribute requires the `logs_read_config` permission in addition to `logs_write_archives`. An import without `logs_read_config` does not include the roles.",
					Type:        schema.TypeSet,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
				},
			}
		},
	}
}

func resourceDatadogLogsArchiveCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	ddArchive, err := buildDatadogArchiveCreateReq(d)
	if err != nil {
		return diag.FromErr(err)
	}
	createdArchive, httpResponse, err := apiInstances.GetLogsArchivesApiV2().CreateLogsArchive(auth, *ddArchive)
	if err != nil {
		return utils.TranslateClientErrorDiag(err, httpResponse, "failed to create logs archive using Datadog API")
	}
	if err := utils.CheckForUnparsed(createdArchive); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(*createdArchive.GetData().Id)
	if _, err := applyLogsArchiveRestrictedRoles(d, providerConf); err != nil {
		return diag.Errorf("logs archive %s was created, but it is not fully restricted yet: %s", d.Id(), err)
	}
	return updateLogsArchiveState(d, &createdArchive)
}

// getLogsArchiveRoles returns the IDs of the roles that the archive is restricted to.
func getLogsArchiveRoles(providerConf *ProviderConfiguration, archiveID string) ([]interface{}, *http.Response, error) {
	response, httpResponse, err := providerConf.DatadogApiInstances.GetLogsArchivesApiV2().ListArchiveReadRoles(providerConf.Auth, archiveID)
	if err == nil {
		err = utils.CheckForUnparsed(response)
	}
	if err != nil {
		return nil, httpResponse, utils.TranslateClientError(err, httpResponse, "error getting the roles of the logs archive")
	}
	roles := make([]interface{}, len(response.Data))
	for i, role := range response.Data {
		roles[i] = role.GetId()
	}
	return roles, httpResponse, nil
}

// applyLogsArchiveRestrictedRoles gives the archive the planned roles. If neither the plan nor the state has roles,
// it does nothing, so that roles managed outside of Terraform stay as they are. added is also set when an error is returned.
func applyLogsArchiveRestrictedRoles(d *schema.ResourceData, providerConf *ProviderConfiguration) (added bool, err error) {
	prior, plan := d.GetChange("restricted_roles")
	planned := plan.(*schema.Set)
	if prior.(*schema.Set).Len() == 0 && planned.Len() == 0 {
		return false, nil
	}
	roles, _, err := getLogsArchiveRoles(providerConf, d.Id())
	if err != nil {
		return false, err
	}
	current := schema.NewSet(planned.F, roles)

	api := providerConf.DatadogApiInstances.GetLogsArchivesApiV2()
	relationship := func(role interface{}) datadogV2.RelationshipToRole {
		data := datadogV2.NewRelationshipToRoleDataWithDefaults()
		data.SetId(role.(string))
		return datadogV2.RelationshipToRole{Data: data}
	}
	// Add before removing: an archive without roles is readable by everyone who can read archives.
	for _, role := range planned.Difference(current).List() {
		if httpResponse, err := api.AddReadRoleToArchive(providerConf.Auth, d.Id(), relationship(role)); err != nil {
			return added, utils.TranslateClientError(err, httpResponse, fmt.Sprintf("error adding role %s to the logs archive", role))
		}
		added = true
	}
	for _, role := range current.Difference(planned).List() {
		if httpResponse, err := api.RemoveRoleFromArchive(providerConf.Auth, d.Id(), relationship(role)); err != nil {
			return added, utils.TranslateClientError(err, httpResponse, fmt.Sprintf("error removing role %s from the logs archive", role))
		}
	}
	return added, nil
}

func resourceDatadogLogsArchiveImport(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	roles, httpResponse, err := getLogsArchiveRoles(meta.(*ProviderConfiguration), d.Id())
	if httpResponse != nil && httpResponse.StatusCode == 403 {
		// Only restricted_roles needs logs_read_config. Without it the roles stay unmanaged, so no plan removes them.
		log.Printf("[WARN] logs archive %s is imported without its restricted_roles: %s", d.Id(), err)
		return []*schema.ResourceData{d}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := d.Set("restricted_roles", roles); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func updateLogsArchiveState(d *schema.ResourceData, ddArchive *datadogV2.LogsArchive) diag.Diagnostics {
	if !ddArchive.HasData() {
		d.SetId("")
		return nil
	}
	if err := d.Set("name", ddArchive.Data.Attributes.Name); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("query", ddArchive.Data.Attributes.Query); err != nil {
		return diag.FromErr(err)
	}
	archiveType, destination, err := buildDestination(ddArchive.Data.Attributes.Destination)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(fmt.Sprintf("%s_archive", archiveType), []interface{}{destination}); err != nil {
		return diag.FromErr(err)
	}

	if err = d.Set("rehydration_tags", ddArchive.Data.Attributes.RehydrationTags); err != nil {
		return diag.FromErr(err)
	}
	if err = d.Set("include_tags", ddArchive.Data.Attributes.IncludeTags); err != nil {
		return diag.FromErr(err)
	}

	rehydrationMaxSizeValue := ddArchive.Data.Attributes.RehydrationMaxScanSizeInGb.Get()
	if rehydrationMaxSizeValue != nil {
		if err = d.Set("rehydration_max_scan_size_in_gb", rehydrationMaxSizeValue); err != nil {
			return diag.FromErr(err)
		}
	}

	if v, ok := ddArchive.Data.Attributes.GetCompressionMethodOk(); ok {
		if err = d.Set("compression_method", *v); err != nil {
			return diag.FromErr(err)
		}
	}

	if err = d.Set("partitioning_attributes", ddArchive.Data.Attributes.GetPartitioningAttributes()); err != nil {
		return diag.FromErr(err)
	}

	if err = d.Set("lookup_attributes", ddArchive.Data.Attributes.GetLookupAttributes()); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceDatadogLogsArchiveRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	ddArchive, httpresp, err := apiInstances.GetLogsArchivesApiV2().GetLogsArchive(auth, d.Id())
	if err != nil {
		if httpresp != nil && httpresp.StatusCode == 404 {
			d.SetId("")
			return nil
		}
		return utils.TranslateClientErrorDiag(err, httpresp, "failed to get logs archive using Datadog API")
	}
	if err := utils.CheckForUnparsed(ddArchive); err != nil {
		return diag.FromErr(err)
	}
	if diags := updateLogsArchiveState(d, &ddArchive); diags.HasError() {
		return diags
	}
	// Roles are in state only if they are configured or imported. Otherwise they are not managed here.
	if d.Id() == "" || d.Get("restricted_roles").(*schema.Set).Len() == 0 {
		return nil
	}
	roles, _, err := getLogsArchiveRoles(providerConf, d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(d.Set("restricted_roles", roles))
}

func resourceDatadogLogsArchiveUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) (diags diag.Diagnostics) {
	keepPriorState := true
	defer func() {
		if diags.HasError() && keepPriorState {
			// Without an ID, Terraform keeps the whole prior state of a failed update. d.Partial(true) does not work for
			// restricted_roles: SDKv2 stores the planned set anyway, and an empty one hides roles that are still there.
			d.SetId("")
		}
	}()
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	ddArchive, err := buildDatadogArchiveCreateReq(d)
	if err != nil {
		return diag.FromErr(err)
	}
	updatedArchive, httpResponse, err := apiInstances.GetLogsArchivesApiV2().UpdateLogsArchive(auth, d.Id(), *ddArchive)
	if err != nil {
		return utils.TranslateClientErrorDiag(err, httpResponse, "error updating logs archive")
	}
	if err := utils.CheckForUnparsed(updatedArchive); err != nil {
		return diag.FromErr(err)
	}
	added, err := applyLogsArchiveRestrictedRoles(d, providerConf)
	// Reads ignore the roles if the state has none, so going back to such a state would leave the added roles unmanaged.
	// Keep the planned roles instead. The next refresh replaces them with the actual ones.
	prior, _ := d.GetChange("restricted_roles")
	keepPriorState = !added || prior.(*schema.Set).Len() > 0
	if err != nil {
		return diag.Errorf("the restricted roles of logs archive %s are not fully updated yet: %s", d.Id(), err)
	}
	return updateLogsArchiveState(d, &updatedArchive)
}

func resourceDatadogLogsArchiveDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	if httpresp, err := apiInstances.GetLogsArchivesApiV2().DeleteLogsArchive(auth, d.Id()); err != nil {
		// API returns 404 when the specific archive id doesn't exist.
		if httpresp != nil && httpresp.StatusCode == 404 {
			return nil
		}
		return utils.TranslateClientErrorDiag(err, httpresp, "error deleting logs archive")
	}
	return nil
}

// Model to map
func buildDestination(archiveDestination datadogV2.NullableLogsArchiveDestination) (string, map[string]interface{}, error) {
	emptyDestination := map[string]interface{}{}
	if archiveDestination.IsSet() && archiveDestination.Get() != nil {
		destination := archiveDestination.Get().GetActualInstance()
		switch d := destination.(type) {
		case *datadogV2.LogsArchiveDestinationAzure:
			return "azure", buildAzureMap(*d), nil
		case *datadogV2.LogsArchiveDestinationGCS:
			return "gcs", buildGCSMap(*d), nil
		case *datadogV2.LogsArchiveDestinationS3:
			return "s3", buildS3Map(*d), nil
		}
	}
	return "", emptyDestination, fmt.Errorf("failed to get archive definition, please make sure the user associated with your application key has Logs Read Archives permission")
}

func buildAzureMap(destination datadogV2.LogsArchiveDestinationAzure) map[string]interface{} {
	result := make(map[string]interface{})
	integration := destination.GetIntegration()
	result["client_id"] = integration.GetClientId()
	result["tenant_id"] = integration.GetTenantId()
	result["container"] = destination.GetContainer()
	result["storage_account"] = destination.GetStorageAccount()
	result["path"] = destination.GetPath()
	return result
}

func buildGCSMap(destination datadogV2.LogsArchiveDestinationGCS) map[string]interface{} {
	result := make(map[string]interface{})
	integration := destination.GetIntegration()
	result["client_email"] = integration.GetClientEmail()
	result["bucket"] = destination.GetBucket()
	result["path"] = destination.GetPath()
	if v, ok := integration.GetProjectIdOk(); ok {
		result["project_id"] = *v
	}
	return result
}

func buildS3Map(destination datadogV2.LogsArchiveDestinationS3) map[string]interface{} {
	result := make(map[string]interface{})
	integration := destination.GetIntegration()
	encryption := destination.GetEncryption()
	switch v := integration.GetActualInstance().(type) {
	case *datadogV2.LogsArchiveIntegrationS3Role:
		result["account_id"] = v.GetAccountId()
		result["role_name"] = v.GetRoleName()
	case *datadogV2.LogsArchiveIntegrationS3AccessKey:
		result["access_key_id"] = v.GetAccessKeyId()
	}
	if encryptionType, ok := encryption.GetTypeOk(); ok {
		result["encryption_type"] = encryptionType
	}
	if encryptionKey, ok := encryption.GetKeyOk(); ok {
		result["encryption_key"] = encryptionKey
	}
	result["bucket"] = destination.GetBucket()
	result["path"] = destination.GetPath()
	if storageClass, ok := destination.GetStorageClassOk(); ok {
		result["storage_class"] = storageClass
	}
	return result
}

// Map to model
func buildDatadogArchiveCreateReq(d *schema.ResourceData) (*datadogV2.LogsArchiveCreateRequest, error) {
	archive := datadogV2.NewLogsArchiveCreateRequest()
	destination, err := buildCreateReqDestination(d)
	if err != nil {
		return archive, err
	}
	attributes := datadogV2.NewLogsArchiveCreateRequestAttributes(
		*destination,
		d.Get("name").(string),
		d.Get("query").(string),
	)
	attributes.SetRehydrationTags(getRehydrationTags(d))
	attributes.SetIncludeTags(d.Get("include_tags").(bool))

	rehydrationMaxSizeValue, isRehydrationMaxSizeSet := d.GetOk("rehydration_max_scan_size_in_gb")
	if isRehydrationMaxSizeSet {
		attributes.SetRehydrationMaxScanSizeInGb(int64(rehydrationMaxSizeValue.(int)))
	} else {
		attributes.SetRehydrationMaxScanSizeInGbNil()
	}

	compressionMethod := d.Get("compression_method").(string)
	attributes.SetCompressionMethod(datadogV2.LogsArchiveAttributesCompressionMethod(compressionMethod))

	if v, ok := d.GetOk("partitioning_attributes"); ok {
		attributes.SetPartitioningAttributes(expandStringList(v.([]interface{})))
	}

	if v, ok := d.GetOk("lookup_attributes"); ok {
		attributes.SetLookupAttributes(expandStringList(v.([]interface{})))
	}

	definition := datadogV2.NewLogsArchiveCreateRequestDefinitionWithDefaults()
	definition.SetAttributes(*attributes)
	archive.SetData(*definition)
	return archive, nil
}

func buildCreateReqDestination(d *schema.ResourceData) (*datadogV2.LogsArchiveCreateRequestDestination, error) {
	defDestinations := definedDestinations(d)
	if len(defDestinations) != 1 {
		return nil, fmt.Errorf("more than one or no destination type defined: %v", defDestinations)
	}
	archiveType := defDestinations[0]
	destinationMap := d.Get(archiveType)
	switch strings.TrimSuffix(archiveType, "_archive") {
	case string(datadogV2.LOGSARCHIVEDESTINATIONAZURETYPE_AZURE):
		destination, err := buildAzureDestination(destinationMap)
		if err != nil {
			return nil, err
		}
		result := datadogV2.LogsArchiveDestinationAzureAsLogsArchiveCreateRequestDestination(destination)
		return &result, nil
	case string(datadogV2.LOGSARCHIVEDESTINATIONGCSTYPE_GCS):
		destination, err := buildGCSDestination(destinationMap)
		if err != nil {
			return nil, err
		}
		result := datadogV2.LogsArchiveDestinationGCSAsLogsArchiveCreateRequestDestination(destination)
		return &result, nil
	case string(datadogV2.LOGSARCHIVEDESTINATIONS3TYPE_S3):
		destination, err := buildS3Destination(destinationMap)
		if err != nil {
			return nil, err
		}
		result := datadogV2.LogsArchiveDestinationS3AsLogsArchiveCreateRequestDestination(destination)
		return &result, nil
	default:
		return nil, fmt.Errorf("archive type '%s' doesn't exist", archiveType)
	}
}

func definedDestinations(d *schema.ResourceData) []string {
	var defined []string
	for _, destination := range []string{"azure_archive", "gcs_archive", "s3_archive"} {
		if _, ok := d.GetOk(destination); ok {
			defined = append(defined, destination)
		}
	}
	return defined
}

func buildAzureDestination(dest interface{}) (*datadogV2.LogsArchiveDestinationAzure, error) {
	d := dest.([]interface{})[0].(map[string]interface{})
	clientID, ok := d["client_id"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationAzure{}, fmt.Errorf("client_id is not defined")
	}
	tenantID, ok := d["tenant_id"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationAzure{}, fmt.Errorf("tenant_id is not defined")
	}
	integration := datadogV2.NewLogsArchiveIntegrationAzure(
		clientID.(string),
		tenantID.(string),
	)
	container, ok := d["container"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationAzure{}, fmt.Errorf("container is not defined")
	}
	storageAccount, ok := d["storage_account"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationAzure{}, fmt.Errorf("storage_account is not defined")
	}
	path, ok := d["path"]
	if !ok {
		path = ""
	}
	destination := datadogV2.NewLogsArchiveDestinationAzure(
		container.(string),
		*integration,
		storageAccount.(string),
		datadogV2.LOGSARCHIVEDESTINATIONAZURETYPE_AZURE,
	)
	destination.Path = datadog.PtrString(path.(string))
	return destination, nil
}

func buildGCSDestination(dest interface{}) (*datadogV2.LogsArchiveDestinationGCS, error) {
	d := dest.([]interface{})[0].(map[string]interface{})
	clientEmail, ok := d["client_email"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationGCS{}, fmt.Errorf("client_email is not defined")
	}
	integration := datadogV2.NewLogsArchiveIntegrationGCS(
		clientEmail.(string),
	)
	bucket, ok := d["bucket"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationGCS{}, fmt.Errorf("bucket is not defined")
	}
	path, ok := d["path"]
	if !ok {
		path = ""
	}
	projectID, ok := d["project_id"]
	if ok && projectID != "" {
		integration.SetProjectId(projectID.(string))
	}

	destination := datadogV2.NewLogsArchiveDestinationGCS(
		bucket.(string),
		*integration,
		datadogV2.LOGSARCHIVEDESTINATIONGCSTYPE_GCS,
	)
	destination.Path = datadog.PtrString(path.(string))
	return destination, nil
}

func buildS3Destination(dest interface{}) (*datadogV2.LogsArchiveDestinationS3, error) {
	d := dest.([]interface{})[0].(map[string]interface{})

	accessKeyID, _ := d["access_key_id"].(string)
	accountID, _ := d["account_id"].(string)
	roleName, _ := d["role_name"].(string)

	var integration datadogV2.LogsArchiveIntegrationS3
	switch {
	case accessKeyID != "":
		integration = datadogV2.LogsArchiveIntegrationS3AccessKeyAsLogsArchiveIntegrationS3(
			datadogV2.NewLogsArchiveIntegrationS3AccessKey(accessKeyID),
		)
	case accountID != "" && roleName != "":
		integration = datadogV2.LogsArchiveIntegrationS3RoleAsLogsArchiveIntegrationS3(
			datadogV2.NewLogsArchiveIntegrationS3Role(accountID, roleName),
		)
	default:
		return &datadogV2.LogsArchiveDestinationS3{}, fmt.Errorf(
			"s3_archive requires either access_key_id, or both account_id and role_name")
	}

	bucket, ok := d["bucket"]
	if !ok {
		return &datadogV2.LogsArchiveDestinationS3{}, fmt.Errorf("bucket is not defined")
	}
	path, ok := d["path"]
	if !ok {
		path = ""
	}
	destination := datadogV2.NewLogsArchiveDestinationS3(
		bucket.(string),
		integration,
		datadogV2.LOGSARCHIVEDESTINATIONS3TYPE_S3,
	)
	encryptionType, ok := d["encryption_type"]
	if ok && encryptionType != "" {
		encryption := datadogV2.NewLogsArchiveEncryptionS3(
			datadogV2.LogsArchiveEncryptionS3Type(encryptionType.(string)),
		)
		encryptionKey, ok := d["encryption_key"]
		if ok && encryptionKey != "" {
			encryption.SetKey(encryptionKey.(string))
		}
		destination.SetEncryption(*encryption)
	}
	storageClass := d["storage_class"]
	destination.SetStorageClass(datadogV2.LogsArchiveStorageClassS3Type(storageClass.(string)))
	destination.Path = datadog.PtrString(path.(string))
	return destination, nil
}

func getRehydrationTags(d *schema.ResourceData) []string {
	tfList := d.Get("rehydration_tags").([]interface{})
	ddList := make([]string, len(tfList))
	for i, tfName := range tfList {
		ddList[i] = tfName.(string)
	}
	return ddList
}
