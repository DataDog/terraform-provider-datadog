//go:build integration

package emit

import (
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/providermod"
	testinfra "github.com/terraform-providers/terraform-provider-datadog/generator/internal/testdata"
)

func collectionProbeResourceOperation() *model.Operation {
	attrs := func(required []string, refName string) *model.Schema {
		return &model.Schema{
			Kind:     model.SchemaKindObject,
			RefName:  refName,
			Required: required,
			Properties: map[string]*model.Schema{
				"name":           prim("string", "Resource name."),
				"required_ops":   arrSchema(stringEnum("CollectionOperation", "read", "write")),
				"list_int32":     arrSchema(formatted("integer", "int32")),
				"list_float":     arrSchema(formatted("number", "float")),
				"list_time":      arrSchema(formatted("string", "date-time")),
				"list_uuid":      arrSchema(formatted("string", "uuid")),
				"operation_list": arrSchema(stringEnum("CollectionOperation", "read", "write")),
				"set_int32":      uniqueArr(formatted("integer", "int32")),
				"set_float":      uniqueArr(formatted("number", "float")),
				"set_time":       uniqueArr(formatted("string", "date-time")),
				"set_uuid":       uniqueArr(formatted("string", "uuid")),
				"operation_set":  uniqueArr(stringEnum("CollectionOperation", "read", "write")),
				"plain_set":      uniqueArr(formatted("string", "")),
				"map_int32":      mapOf(formatted("integer", "int32")),
				"map_float":      mapOf(formatted("number", "float")),
				"map_time":       mapOf(formatted("string", "date-time")),
				"map_uuid":       mapOf(formatted("string", "uuid")),
				"operation_map":  mapOf(stringEnum("CollectionOperation", "read", "write")),
				"priority_list":  arrSchema(integerEnum("CollectionPriority", "int32", "1", "2", "3")),
				"priority_set":   uniqueArr(integerEnum("CollectionPriority", "int32", "1", "2", "3")),
				"window_map":     mapOf(integerEnum("CollectionWindow", "int64", "60", "3600")),
			},
		}
	}
	body := func(attrsRefName, dataRefName string, required []string, includeID bool) *model.Schema {
		dataProps := map[string]*model.Schema{
			"attributes": attrs(required, attrsRefName),
		}
		if includeID {
			dataProps["id"] = prim("string", "Resource ID.")
		}
		return &model.Schema{
			Kind: model.SchemaKindObject,
			Properties: map[string]*model.Schema{
				"data": {
					Kind:       model.SchemaKindObject,
					RefName:    dataRefName,
					Properties: dataProps,
				},
			},
		}
	}
	idBinding := func() *model.SDKOperationBinding {
		return &model.SDKOperationBinding{Required: []model.SDKArgument{
			{Name: "widget_id", GoName: "widgetId", GoType: "string", Location: "path", Schema: prim("string", "")},
		}}
	}

	create := &model.Operation{
		Path:            "/api/v2/collection-widgets",
		Method:          "POST",
		OperationId:     "CreateCollectionWidget",
		Tag:             "CollectionWidgets",
		RequestRefName:  "CollectionWidgetCreateRequest",
		ResponseRefName: "CollectionWidgetResponse",
		RequestSchema:   body("CollectionWidgetCreateAttributes", "CollectionWidgetCreateData", []string{"name", "required_ops"}, false),
	}
	read := &model.Operation{
		Path:            "/api/v2/collection-widgets/{widget_id}",
		Method:          "GET",
		OperationId:     "GetCollectionWidget",
		Tag:             "CollectionWidgets",
		ResponseRefName: "CollectionWidgetResponse",
		ResponseSchema:  body("CollectionWidgetAttributes", "CollectionWidgetData", nil, true),
		SDKBinding:      idBinding(),
	}
	create.ResponseSchema = read.ResponseSchema
	update := &model.Operation{
		Path:            "/api/v2/collection-widgets/{widget_id}",
		Method:          "PATCH",
		OperationId:     "UpdateCollectionWidget",
		Tag:             "CollectionWidgets",
		RequestRefName:  "CollectionWidgetUpdateRequest",
		ResponseRefName: "CollectionWidgetResponse",
		RequestSchema:   body("CollectionWidgetUpdateAttributes", "CollectionWidgetUpdateData", nil, false),
		ResponseSchema:  read.ResponseSchema,
		SDKBinding:      idBinding(),
	}
	del := &model.Operation{
		Path:        "/api/v2/collection-widgets/{widget_id}",
		Method:      "DELETE",
		OperationId: "DeleteCollectionWidget",
		Tag:         "CollectionWidgets",
		SDKBinding:  idBinding(),
	}
	create.Tracking = &model.TrackingFieldMetadata{
		ArtifactKind:  model.ArtifactKindResource,
		ArtifactName:  "collection_widget",
		TfDescription: "Integration probe for formatted, enum and set collections.",
		IdStrategy:    model.IdStrategyDataID,
	}
	create.ResolvedGroup = &model.ResolvedGroup{Create: create, Read: read, Update: update, Delete: del}
	return create
}

func collectionProbeSingularDSOperation() *model.Operation {
	return &model.Operation{
		Path:            "/api/v2/collection-widgets/{widget_id}",
		Method:          "GET",
		OperationId:     "GetCollectionWidget",
		Tag:             "CollectionWidgets",
		ResponseRefName: "CollectionWidgetResponse",
		SDKBinding: &model.SDKOperationBinding{Required: []model.SDKArgument{
			{Name: "widget_id", GoName: "widgetId", GoType: "string", Location: "path", Schema: prim("string", "")},
		}},
		Tracking: &model.TrackingFieldMetadata{
			ArtifactKind:  model.ArtifactKindDataSource,
			ArtifactName:  "collection_widget_lookup",
			Cardinality:   model.CardinalitySingular,
			TfDescription: "Singular data source integration probe for collections.",
			IdStrategy:    model.IdStrategyDataID,
		},
		ResponseSchema: &model.Schema{
			Kind: model.SchemaKindObject,
			Properties: map[string]*model.Schema{
				"data": {
					Kind: model.SchemaKindObject,
					Properties: map[string]*model.Schema{
						"id": prim("string", "Resource ID."),
						"attributes": obj(map[string]*model.Schema{
							"list_float":     arrSchema(formatted("number", "float")),
							"list_uuid":      arrSchema(formatted("string", "uuid")),
							"set_int32":      uniqueArr(formatted("integer", "int32")),
							"set_time":       uniqueArr(formatted("string", "date-time")),
							"operation_set":  uniqueArr(stringEnum("CollectionOperation", "read", "write")),
							"map_float":      mapOf(formatted("number", "float")),
							"map_uuid":       mapOf(formatted("string", "uuid")),
							"operation_map":  mapOf(stringEnum("CollectionOperation", "read", "write")),
							"operation_list": arrSchema(stringEnum("CollectionOperation", "read", "write")),
							"priority_set":   uniqueArr(integerEnum("CollectionPriority", "int32", "1", "2", "3")),
							"window_map":     mapOf(integerEnum("CollectionWindow", "int64", "60", "3600")),
						}),
					},
				},
			},
		},
	}
}

func collectionProbePluralDSOperation() *model.Operation {
	return &model.Operation{
		Path:            "/api/v2/collection-widgets",
		Method:          "GET",
		OperationId:     "ListCollectionWidgets",
		Tag:             "CollectionWidgets",
		ResponseRefName: "CollectionWidgetsListResponse",
		ItemRefName:     "CollectionWidgetData",
		Tracking: &model.TrackingFieldMetadata{
			ArtifactKind:  model.ArtifactKindDataSource,
			ArtifactName:  "collection_widgets",
			Cardinality:   model.CardinalityPlural,
			TfDescription: "Plural data source integration probe for collections.",
			IdStrategy:    model.IdStrategyDataID,
			Group:         &model.OperationGroup{Read: "ListCollectionWidgets"},
		},
		ResponseSchema: obj(map[string]*model.Schema{
			"data": {
				Kind:        model.SchemaKindArray,
				Description: "List of collection widgets.",
				Items: obj(map[string]*model.Schema{
					"id":   prim("string", "Widget ID."),
					"type": prim("string", "Resource type."),
					"attributes": obj(map[string]*model.Schema{
						"list_float":    arrSchema(formatted("number", "float")),
						"list_uuid":     arrSchema(formatted("string", "uuid")),
						"set_int32":     uniqueArr(formatted("integer", "int32")),
						"set_time":      uniqueArr(formatted("string", "date-time")),
						"operation_set": uniqueArr(stringEnum("CollectionOperation", "read", "write")),
						"map_float":     mapOf(formatted("number", "float")),
						"map_uuid":      mapOf(formatted("string", "uuid")),
						"operation_map": mapOf(stringEnum("CollectionOperation", "read", "write")),
					}),
				}),
			},
		}),
	}
}

func realOrgConnectionsPluralDSOperation() *model.Operation {
	return &model.Operation{
		Path:            "/api/v2/org_connections",
		Method:          "GET",
		OperationId:     "ListOrgConnections",
		Tag:             "OrgConnections",
		ResponseRefName: "OrgConnectionListResponse",
		ItemRefName:     "OrgConnection",
		Tracking: &model.TrackingFieldMetadata{
			ArtifactKind:  model.ArtifactKindDataSource,
			ArtifactName:  "tfgen_org_connections_probe",
			Cardinality:   model.CardinalityPlural,
			TfDescription: "Real SDK compilation probe for enum set collections.",
			IdStrategy:    model.IdStrategyDataID,
			Group:         &model.OperationGroup{Read: "ListOrgConnections"},
		},
		ResponseSchema: obj(map[string]*model.Schema{
			"data": {
				Kind:        model.SchemaKindArray,
				Description: "List of org connections.",
				Items: obj(map[string]*model.Schema{
					"id":   formatted("string", "uuid"),
					"type": stringEnum("OrgConnectionType", "org_connection"),
					"attributes": obj(map[string]*model.Schema{
						"connection_types": uniqueArr(stringEnum("OrgConnectionTypeEnum", "logs", "metrics", "audit", "ci_pipelines", "ci_tests")),
						"created_at":       formatted("string", "date-time"),
					}),
				}),
			},
		}),
	}
}

var _ = ginkgo.Describe("generated collection schemas and lifecycle", func() {
	ginkgo.It("compiles a real pinned datadogV2 enum set collection data source via testinfra.Compile", func() {
		art, err := model.BuildArtifact(realOrgConnectionsPluralDSOperation())
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		view, err := BuildDataSourceView(art)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		src, err := RenderDataSource(view)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		_, err = format.Source(src)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		stagedPath := filepath.Join(ginkgo.GinkgoT().TempDir(), "data_source_datadog_tfgen_org_connections_probe.go")
		gomega.Expect(os.WriteFile(stagedPath, src, 0o644)).To(gomega.Succeed())
		result, err := testinfra.Compile([]testinfra.StagedFile{{
			ProviderPath: filepath.Join("datadog", "fwprovider", "data_source_datadog_tfgen_org_connections_probe.go"),
			SourcePath:   stagedPath,
		}})
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		gomega.Expect(result.OK()).To(gomega.BeTrue(), result.Diagnostics)
	})

	ginkgo.It("compiles and runs framework schema validation and CRUD lifecycle checks for all collection shapes", func() {
		resArt, err := model.BuildArtifact(collectionProbeResourceOperation())
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		resView, err := BuildResourceView(resArt)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		gomega.Expect(resView.RootModel).To(gomega.Equal("resourceDatadogCollectionWidget_Model"))
		resView.APIAccessor = ""
		resView.APIConstructor = "NewCollectionWidgetsApi"
		resSrc, err := RenderResource(resView)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		_, err = format.Source(resSrc)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		singularArt, err := model.BuildArtifact(collectionProbeSingularDSOperation())
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		singularView, err := BuildDataSourceView(singularArt)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		singularView.APIAccessor = ""
		singularView.APIConstructor = "NewCollectionWidgetsApi"
		singularSrc, err := RenderDataSource(singularView)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		_, err = format.Source(singularSrc)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		pluralArt, err := model.BuildArtifact(collectionProbePluralDSOperation())
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		pluralView, err := BuildDataSourceView(pluralArt)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		pluralView.APIAccessor = ""
		pluralView.APIConstructor = "NewCollectionWidgetsApi"
		pluralSrc, err := RenderDataSource(pluralView)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		_, err = format.Source(pluralSrc)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		root, err := providermod.Root("")
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		tmpDir := ginkgo.GinkgoT().TempDir()
		const sdkImport = `"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"`
		const stubImport = `"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider/zz_tfgen_collection_stub"`

		rewriteSDKImport := func(src []byte) []byte {
			text := string(src)
			gomega.Expect(strings.Count(text, sdkImport)).To(gomega.Equal(1))
			return []byte(strings.Replace(text, sdkImport, stubImport, 1))
		}

		writeTemp := func(name string, data []byte) string {
			p := filepath.Join(tmpDir, name)
			gomega.Expect(os.WriteFile(p, data, 0o644)).To(gomega.Succeed())
			return p
		}

		overlayBytes, err := json.Marshal(struct {
			Replace map[string]string
		}{
			Replace: map[string]string{
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_collection_stub", "sdk_stub.go"): writeTemp("sdk_stub.go", []byte(collectionSDKStubSource)),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_collection_resource.go"):         writeTemp("resource.go", rewriteSDKImport(resSrc)),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_collection_ds_singular.go"):      writeTemp("ds_singular.go", rewriteSDKImport(singularSrc)),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_collection_ds_plural.go"):        writeTemp("ds_plural.go", rewriteSDKImport(pluralSrc)),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_collection_lifecycle_test.go"):   writeTemp("lifecycle_test.go", []byte(collectionLifecycleTestSource)),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_collection_acceptance_test.go"):  writeTemp("acceptance_test.go", []byte(collectionAcceptanceTestSource)),
			},
		})
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		overlayPath := writeTemp("overlay.json", overlayBytes)

		cmd := exec.Command("go", "test", "-vet=off", "-overlay", overlayPath, "-run", "^TestCollection", "-count=1", "./datadog/fwprovider")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOPROXY=off")
		out, err := cmd.CombinedOutput()
		gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(out))
	})
})

const collectionSDKStubSource = `package datadogV2

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/google/uuid"
)

type CollectionOperation string

const (
	COLLECTIONOPERATION_READ  CollectionOperation = "read"
	COLLECTIONOPERATION_WRITE CollectionOperation = "write"
)

func NewCollectionOperationFromValue(v string) (*CollectionOperation, error) {
	ev := CollectionOperation(v)
	switch ev {
	case COLLECTIONOPERATION_READ, COLLECTIONOPERATION_WRITE:
		return &ev, nil
	default:
		return nil, fmt.Errorf("invalid value '%v' for CollectionOperation: valid values are [read write]", v)
	}
}

type CollectionPriority int32

const (
	COLLECTIONPRIORITY_LOW    CollectionPriority = 1
	COLLECTIONPRIORITY_MEDIUM CollectionPriority = 2
	COLLECTIONPRIORITY_HIGH   CollectionPriority = 3
)

func NewCollectionPriorityFromValue(v int32) (*CollectionPriority, error) {
	ev := CollectionPriority(v)
	switch ev {
	case COLLECTIONPRIORITY_LOW, COLLECTIONPRIORITY_MEDIUM, COLLECTIONPRIORITY_HIGH:
		return &ev, nil
	default:
		return nil, fmt.Errorf("invalid value '%v' for CollectionPriority: valid values are [1 2 3]", v)
	}
}

type CollectionWindow int64

const (
	COLLECTIONWINDOW_MINUTE CollectionWindow = 60
	COLLECTIONWINDOW_HOUR   CollectionWindow = 3600
)

func NewCollectionWindowFromValue(v int64) (*CollectionWindow, error) {
	ev := CollectionWindow(v)
	switch ev {
	case COLLECTIONWINDOW_MINUTE, COLLECTIONWINDOW_HOUR:
		return &ev, nil
	default:
		return nil, fmt.Errorf("invalid value '%v' for CollectionWindow: valid values are [60 3600]", v)
	}
}

type CollectionWidgetAttributes struct {
	Name          *string
	RequiredOps   *[]CollectionOperation
	ListInt32     *[]int32
	ListFloat     *[]float32
	ListTime      *[]time.Time
	ListUuid      *[]uuid.UUID
	OperationList *[]CollectionOperation
	SetInt32      *[]int32
	SetFloat      *[]float32
	SetTime       *[]time.Time
	SetUuid       *[]uuid.UUID
	OperationSet  *[]CollectionOperation
	PlainSet      *[]string
	MapInt32      *map[string]int32
	MapFloat      *map[string]float32
	MapTime       *map[string]time.Time
	MapUuid       *map[string]uuid.UUID
	OperationMap  *map[string]CollectionOperation
	PriorityList  *[]CollectionPriority
	PrioritySet   *[]CollectionPriority
	WindowMap     *map[string]CollectionWindow
}

func NewCollectionWidgetAttributesWithDefaults() *CollectionWidgetAttributes {
	return &CollectionWidgetAttributes{}
}

func (a *CollectionWidgetAttributes) SetName(v string)                           { a.Name = &v }
func (a *CollectionWidgetAttributes) GetNameOk() (*string, bool)                 { return a.Name, a.Name != nil }
func (a *CollectionWidgetAttributes) SetRequiredOps(v []CollectionOperation)     { a.RequiredOps = &v }
func (a *CollectionWidgetAttributes) GetRequiredOpsOk() (*[]CollectionOperation, bool) {
	return a.RequiredOps, a.RequiredOps != nil
}
func (a *CollectionWidgetAttributes) SetListInt32(v []int32)               { a.ListInt32 = &v }
func (a *CollectionWidgetAttributes) GetListInt32Ok() (*[]int32, bool)     { return a.ListInt32, a.ListInt32 != nil }
func (a *CollectionWidgetAttributes) SetListFloat(v []float32)             { a.ListFloat = &v }
func (a *CollectionWidgetAttributes) GetListFloatOk() (*[]float32, bool)   { return a.ListFloat, a.ListFloat != nil }
func (a *CollectionWidgetAttributes) SetListTime(v []time.Time)            { a.ListTime = &v }
func (a *CollectionWidgetAttributes) GetListTimeOk() (*[]time.Time, bool)  { return a.ListTime, a.ListTime != nil }
func (a *CollectionWidgetAttributes) SetListUuid(v []uuid.UUID)            { a.ListUuid = &v }
func (a *CollectionWidgetAttributes) GetListUuidOk() (*[]uuid.UUID, bool)  { return a.ListUuid, a.ListUuid != nil }
func (a *CollectionWidgetAttributes) SetOperationList(v []CollectionOperation) {
	a.OperationList = &v
}
func (a *CollectionWidgetAttributes) GetOperationListOk() (*[]CollectionOperation, bool) {
	return a.OperationList, a.OperationList != nil
}
func (a *CollectionWidgetAttributes) SetSetInt32(v []int32)               { a.SetInt32 = &v }
func (a *CollectionWidgetAttributes) GetSetInt32Ok() (*[]int32, bool)     { return a.SetInt32, a.SetInt32 != nil }
func (a *CollectionWidgetAttributes) SetSetFloat(v []float32)             { a.SetFloat = &v }
func (a *CollectionWidgetAttributes) GetSetFloatOk() (*[]float32, bool)   { return a.SetFloat, a.SetFloat != nil }
func (a *CollectionWidgetAttributes) SetSetTime(v []time.Time)            { a.SetTime = &v }
func (a *CollectionWidgetAttributes) GetSetTimeOk() (*[]time.Time, bool)  { return a.SetTime, a.SetTime != nil }
func (a *CollectionWidgetAttributes) SetSetUuid(v []uuid.UUID)            { a.SetUuid = &v }
func (a *CollectionWidgetAttributes) GetSetUuidOk() (*[]uuid.UUID, bool)  { return a.SetUuid, a.SetUuid != nil }
func (a *CollectionWidgetAttributes) SetOperationSet(v []CollectionOperation) {
	a.OperationSet = &v
}
func (a *CollectionWidgetAttributes) GetOperationSetOk() (*[]CollectionOperation, bool) {
	return a.OperationSet, a.OperationSet != nil
}
func (a *CollectionWidgetAttributes) SetPlainSet(v []string)              { a.PlainSet = &v }
func (a *CollectionWidgetAttributes) GetPlainSetOk() (*[]string, bool)    { return a.PlainSet, a.PlainSet != nil }
func (a *CollectionWidgetAttributes) SetMapInt32(v map[string]int32)      { a.MapInt32 = &v }
func (a *CollectionWidgetAttributes) GetMapInt32Ok() (*map[string]int32, bool) {
	return a.MapInt32, a.MapInt32 != nil
}
func (a *CollectionWidgetAttributes) SetMapFloat(v map[string]float32)    { a.MapFloat = &v }
func (a *CollectionWidgetAttributes) GetMapFloatOk() (*map[string]float32, bool) {
	return a.MapFloat, a.MapFloat != nil
}
func (a *CollectionWidgetAttributes) SetMapTime(v map[string]time.Time)   { a.MapTime = &v }
func (a *CollectionWidgetAttributes) GetMapTimeOk() (*map[string]time.Time, bool) {
	return a.MapTime, a.MapTime != nil
}
func (a *CollectionWidgetAttributes) SetMapUuid(v map[string]uuid.UUID)   { a.MapUuid = &v }
func (a *CollectionWidgetAttributes) GetMapUuidOk() (*map[string]uuid.UUID, bool) {
	return a.MapUuid, a.MapUuid != nil
}
func (a *CollectionWidgetAttributes) SetOperationMap(v map[string]CollectionOperation) {
	a.OperationMap = &v
}
func (a *CollectionWidgetAttributes) GetOperationMapOk() (*map[string]CollectionOperation, bool) {
	return a.OperationMap, a.OperationMap != nil
}
func (a *CollectionWidgetAttributes) SetPriorityList(v []CollectionPriority) { a.PriorityList = &v }
func (a *CollectionWidgetAttributes) GetPriorityListOk() (*[]CollectionPriority, bool) {
	return a.PriorityList, a.PriorityList != nil
}
func (a *CollectionWidgetAttributes) SetPrioritySet(v []CollectionPriority) { a.PrioritySet = &v }
func (a *CollectionWidgetAttributes) GetPrioritySetOk() (*[]CollectionPriority, bool) {
	return a.PrioritySet, a.PrioritySet != nil
}
func (a *CollectionWidgetAttributes) SetWindowMap(v map[string]CollectionWindow) { a.WindowMap = &v }
func (a *CollectionWidgetAttributes) GetWindowMapOk() (*map[string]CollectionWindow, bool) {
	return a.WindowMap, a.WindowMap != nil
}

type CollectionWidgetCreateAttributes = CollectionWidgetAttributes
type CollectionWidgetUpdateAttributes = CollectionWidgetAttributes

func NewCollectionWidgetCreateAttributesWithDefaults() *CollectionWidgetCreateAttributes {
	return &CollectionWidgetCreateAttributes{}
}
func NewCollectionWidgetUpdateAttributesWithDefaults() *CollectionWidgetUpdateAttributes {
	return &CollectionWidgetUpdateAttributes{}
}

type CollectionWidgetData struct {
	Id         *string
	Attributes *CollectionWidgetAttributes
}

func (d *CollectionWidgetData) GetId() string {
	if d.Id == nil {
		return ""
	}
	return *d.Id
}
func (d *CollectionWidgetData) GetIdOk() (*string, bool) { return d.Id, d.Id != nil }
func (d *CollectionWidgetData) GetAttributes() CollectionWidgetAttributes {
	if d.Attributes == nil {
		return CollectionWidgetAttributes{}
	}
	return *d.Attributes
}
func (d *CollectionWidgetData) GetAttributesOk() (*CollectionWidgetAttributes, bool) {
	return d.Attributes, d.Attributes != nil
}

type CollectionWidgetCreateData struct {
	Attributes *CollectionWidgetCreateAttributes
}

func NewCollectionWidgetCreateDataWithDefaults() *CollectionWidgetCreateData {
	return &CollectionWidgetCreateData{}
}
func (d *CollectionWidgetCreateData) SetAttributes(v CollectionWidgetCreateAttributes) {
	d.Attributes = &v
}

type CollectionWidgetUpdateData struct {
	Id         *string
	Attributes *CollectionWidgetUpdateAttributes
}

func NewCollectionWidgetUpdateDataWithDefaults() *CollectionWidgetUpdateData {
	return &CollectionWidgetUpdateData{}
}
func (d *CollectionWidgetUpdateData) SetId(v string) { d.Id = &v }
func (d *CollectionWidgetUpdateData) SetAttributes(v CollectionWidgetUpdateAttributes) {
	d.Attributes = &v
}

type CollectionWidgetCreateRequest struct {
	Data CollectionWidgetCreateData
}

func NewCollectionWidgetCreateRequestWithDefaults() *CollectionWidgetCreateRequest {
	return &CollectionWidgetCreateRequest{}
}
func (r *CollectionWidgetCreateRequest) SetData(v CollectionWidgetCreateData) { r.Data = v }

type CollectionWidgetUpdateRequest struct {
	Data CollectionWidgetUpdateData
}

func NewCollectionWidgetUpdateRequestWithDefaults() *CollectionWidgetUpdateRequest {
	return &CollectionWidgetUpdateRequest{}
}
func (r *CollectionWidgetUpdateRequest) SetData(v CollectionWidgetUpdateData) { r.Data = v }

type CollectionWidgetResponse struct {
	Data *CollectionWidgetData
}

func (r *CollectionWidgetResponse) GetData() CollectionWidgetData {
	if r.Data == nil {
		return CollectionWidgetData{}
	}
	return *r.Data
}
func (r *CollectionWidgetResponse) GetDataOk() (*CollectionWidgetData, bool) {
	return r.Data, r.Data != nil
}

type CollectionWidgetsListResponse struct {
	Data []CollectionWidgetData
}

type CollectionWidgetsApi struct {
	OnCreate func(context.Context, CollectionWidgetCreateRequest) (CollectionWidgetResponse, *http.Response, error)
	OnGet    func(context.Context, string) (CollectionWidgetResponse, *http.Response, error)
	OnUpdate func(context.Context, string, CollectionWidgetUpdateRequest) (CollectionWidgetResponse, *http.Response, error)
	OnDelete func(context.Context, string) (*http.Response, error)
	OnList   func(context.Context) (CollectionWidgetsListResponse, *http.Response, error)
}

// FakeCollectionWidgetsApi, when set, is what NewCollectionWidgetsApi returns,
// so a resource configured through the provider (as the Terraform CLI does)
// reaches the test's in-memory API.
var FakeCollectionWidgetsApi *CollectionWidgetsApi

func NewCollectionWidgetsApi(_ *datadog.APIClient) *CollectionWidgetsApi {
	if FakeCollectionWidgetsApi != nil {
		return FakeCollectionWidgetsApi
	}
	return &CollectionWidgetsApi{}
}

func (a *CollectionWidgetsApi) CreateCollectionWidget(ctx context.Context, body CollectionWidgetCreateRequest) (CollectionWidgetResponse, *http.Response, error) {
	return a.OnCreate(ctx, body)
}
func (a *CollectionWidgetsApi) GetCollectionWidget(ctx context.Context, widgetId string) (CollectionWidgetResponse, *http.Response, error) {
	return a.OnGet(ctx, widgetId)
}
func (a *CollectionWidgetsApi) UpdateCollectionWidget(ctx context.Context, widgetId string, body CollectionWidgetUpdateRequest) (CollectionWidgetResponse, *http.Response, error) {
	return a.OnUpdate(ctx, widgetId, body)
}
func (a *CollectionWidgetsApi) DeleteCollectionWidget(ctx context.Context, widgetId string) (*http.Response, error) {
	return a.OnDelete(ctx, widgetId)
}
func (a *CollectionWidgetsApi) ListCollectionWidgets(ctx context.Context) (CollectionWidgetsListResponse, *http.Response, error) {
	return a.OnList(ctx)
}
`

const collectionLifecycleTestSource = `package fwprovider

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider/zz_tfgen_collection_stub"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type collectionProbeProvider struct{}

func (p *collectionProbeProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName = "datadog"
}
func (p *collectionProbeProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {
}
func (p *collectionProbeProvider) Configure(ctx context.Context, _ provider.ConfigureRequest, r *provider.ConfigureResponse) {
	fp := &FrameworkProvider{
		DatadogApiInstances: &utils.ApiInstances{},
		Auth:                ctx,
	}
	r.ResourceData = fp
	r.DataSourceData = fp
}
func (p *collectionProbeProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{NewDatadogCollectionWidgetResource}
}
func (p *collectionProbeProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewDatadogCollectionWidgetLookupDataSource,
		NewDatadogCollectionWidgetsDataSource,
	}
}

func TestCollectionSchemasAndValidation(t *testing.T) {
	ctx := context.Background()
	server := providerserver.NewProtocol6(&collectionProbeProvider{})()

	schemaResp, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema failed: %v", err)
	}
	for _, d := range schemaResp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("GetProviderSchema returned error diagnostic: %v - %v", d.Summary, d.Detail)
		}
	}
	cfgResp, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{})
	if err != nil {
		t.Fatalf("ConfigureProvider failed: %v", err)
	}
	for _, d := range cfgResp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("ConfigureProvider returned error diagnostic: %v - %v", d.Summary, d.Detail)
		}
	}

	r := NewDatadogCollectionWidgetResource()
	var resSchemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &resSchemaResp)
	if resSchemaResp.Diagnostics.HasError() {
		t.Fatalf("resource Schema errors: %v", resSchemaResp.Diagnostics)
	}
	if diags := resSchemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("resource ValidateImplementation errors: %v", diags)
	}

	ds1 := NewDatadogCollectionWidgetLookupDataSource()
	var ds1SchemaResp datasource.SchemaResponse
	ds1.Schema(ctx, datasource.SchemaRequest{}, &ds1SchemaResp)
	if diags := ds1SchemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("singular DS ValidateImplementation errors: %v", diags)
	}

	ds2 := NewDatadogCollectionWidgetsDataSource()
	var ds2SchemaResp datasource.SchemaResponse
	ds2.Schema(ctx, datasource.SchemaRequest{}, &ds2SchemaResp)
	if diags := ds2SchemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("plural DS ValidateImplementation errors: %v", diags)
	}

	objType := resSchemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	makeConfig := func(opList []string, opSet []string, opMap map[string]string) tfprotov6.DynamicValue {
		t.Helper()
		vals := map[string]tftypes.Value{}
		for name, attrType := range objType.AttributeTypes {
			vals[name] = tftypes.NewValue(attrType, nil)
		}
		vals["name"] = tftypes.NewValue(tftypes.String, "probe")
		vals["required_ops"] = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{
			tftypes.NewValue(tftypes.String, "read"),
		})
		if opList != nil {
			elems := make([]tftypes.Value, len(opList))
			for i, v := range opList {
				elems[i] = tftypes.NewValue(tftypes.String, v)
			}
			vals["operation_list"] = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, elems)
		}
		if opSet != nil {
			elems := make([]tftypes.Value, len(opSet))
			for i, v := range opSet {
				elems[i] = tftypes.NewValue(tftypes.String, v)
			}
			vals["operation_set"] = tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, elems)
		}
		if opMap != nil {
			elems := make(map[string]tftypes.Value, len(opMap))
			for k, v := range opMap {
				elems[k] = tftypes.NewValue(tftypes.String, v)
			}
			vals["operation_map"] = tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, elems)
		}
		dv, err := tfprotov6.NewDynamicValue(objType, tftypes.NewValue(objType, vals))
		if err != nil {
			t.Fatalf("NewDynamicValue: %v", err)
		}
		return dv
	}

	t.Run("valid enum config passes ValidateResourceConfig", func(t *testing.T) {
		cfg := makeConfig([]string{"read", "write"}, []string{"write"}, map[string]string{"us": "read"})
		resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
			TypeName: "collection_widget",
			Config:   &cfg,
		})
		if err != nil {
			t.Fatalf("ValidateResourceConfig error: %v", err)
		}
		for _, d := range resp.Diagnostics {
			if d.Severity == tfprotov6.DiagnosticSeverityError {
				t.Fatalf("unexpected validation error: %s: %s", d.Summary, d.Detail)
			}
		}
	})

	for _, tc := range []struct {
		name      string
		wantPath  *tftypes.AttributePath
		opList    []string
		opSet     []string
		opMap     map[string]string
		wantInMsg string
	}{
		{name: "invalid list enum element", wantPath: tftypes.NewAttributePath().WithAttributeName("operation_list").WithElementKeyInt(1), opList: []string{"read", "bogus"}, wantInMsg: "bogus"},
		{name: "invalid set enum element", wantPath: tftypes.NewAttributePath().WithAttributeName("operation_set").WithElementKeyValue(tftypes.NewValue(tftypes.String, "bogus")), opSet: []string{"bogus"}, wantInMsg: "bogus"},
		{name: "invalid map enum element", wantPath: tftypes.NewAttributePath().WithAttributeName("operation_map").WithElementKeyString("eu"), opMap: map[string]string{"eu": "bogus"}, wantInMsg: "bogus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := makeConfig(tc.opList, tc.opSet, tc.opMap)
			resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
				TypeName: "collection_widget",
				Config:   &cfg,
			})
			if err != nil {
				t.Fatalf("ValidateResourceConfig error: %v", err)
			}
			var found bool
			for _, d := range resp.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError &&
					strings.Contains(d.Detail, tc.wantInMsg) &&
					d.Attribute != nil && d.Attribute.Equal(tc.wantPath) {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected invalid enum diagnostic on %s mentioning %q, got %#v", tc.wantPath, tc.wantInMsg, resp.Diagnostics)
			}
		})
	}

	for _, tc := range []struct {
		name     string
		field    string
		elemType tftypes.Type
		isSet    bool
		val      any
		wantPath *tftypes.AttributePath
	}{
		{
			name:     "non-canonical uppercase uuid in list",
			field:    "list_uuid",
			elemType: tftypes.String,
			val:      "550E8400-E29B-41D4-A716-446655440000",
			wantPath: tftypes.NewAttributePath().WithAttributeName("list_uuid").WithElementKeyInt(0),
		},
		{
			name:     "non-canonical RFC3339 timestamp in list",
			field:    "list_time",
			elemType: tftypes.String,
			val:      "2025-01-02T03:04:05.000Z",
			wantPath: tftypes.NewAttributePath().WithAttributeName("list_time").WithElementKeyInt(0),
		},
		{
			name:     "precision-losing float32 in list",
			field:    "list_float",
			elemType: tftypes.Number,
			val:      0.123456789,
			wantPath: tftypes.NewAttributePath().WithAttributeName("list_float").WithElementKeyInt(0),
		},
		{
			name:     "overflowing float32 in set",
			field:    "set_float",
			elemType: tftypes.Number,
			isSet:    true,
			val:      1e300,
			wantPath: tftypes.NewAttributePath().WithAttributeName("set_float"),
		},
		{
			name:     "overflowing int32 in list",
			field:    "list_int32",
			elemType: tftypes.Number,
			val:      2147483648,
			wantPath: tftypes.NewAttributePath().WithAttributeName("list_int32").WithElementKeyInt(0),
		},
		{
			name:     "non-member integer enum in list",
			field:    "priority_list",
			elemType: tftypes.Number,
			val:      4,
			wantPath: tftypes.NewAttributePath().WithAttributeName("priority_list").WithElementKeyInt(0),
		},
		{
			// int32(4294967297) would wrap to the member 1; the int64
			// validator must reject it before the narrowing cast.
			name:     "integer enum that would wrap onto a member after the int32 cast",
			field:    "priority_list",
			elemType: tftypes.Number,
			val:      4294967297,
			wantPath: tftypes.NewAttributePath().WithAttributeName("priority_list").WithElementKeyInt(0),
		},
		{
			name:     "non-member integer enum in set",
			field:    "priority_set",
			elemType: tftypes.Number,
			isSet:    true,
			val:      0,
			wantPath: tftypes.NewAttributePath().WithAttributeName("priority_set"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vals := map[string]tftypes.Value{}
			for name, attrType := range objType.AttributeTypes {
				vals[name] = tftypes.NewValue(attrType, nil)
			}
			vals["name"] = tftypes.NewValue(tftypes.String, "probe")
			vals["required_ops"] = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{tftypes.NewValue(tftypes.String, "read")})
			if tc.isSet {
				vals[tc.field] = tftypes.NewValue(tftypes.Set{ElementType: tc.elemType}, []tftypes.Value{tftypes.NewValue(tc.elemType, tc.val)})
			} else {
				vals[tc.field] = tftypes.NewValue(tftypes.List{ElementType: tc.elemType}, []tftypes.Value{tftypes.NewValue(tc.elemType, tc.val)})
			}
			cfg, err := tfprotov6.NewDynamicValue(objType, tftypes.NewValue(objType, vals))
			if err != nil {
				t.Fatalf("NewDynamicValue: %v", err)
			}
			resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
				TypeName: "collection_widget",
				Config:   &cfg,
			})
			if err != nil {
				t.Fatalf("ValidateResourceConfig error: %v", err)
			}
			var found bool
			for _, d := range resp.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError && d.Attribute != nil &&
					(d.Attribute.Equal(tc.wantPath) || (tc.isSet && len(d.Attribute.Steps()) > 0 && d.Attribute.Steps()[0] == tftypes.AttributeName(tc.field))) {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected validation error on %s, got %#v", tc.wantPath, resp.Diagnostics)
			}
		})
	}
}

func nullResourceModel() resourceDatadogCollectionWidget_Model {
	return resourceDatadogCollectionWidget_Model{
		ID:            types.StringUnknown(),
		Name:          types.StringValue("probe"),
		RequiredOps:   types.ListValueMust(types.StringType, []attr.Value{types.StringValue("read")}),
		ListInt32:     types.ListNull(types.Int64Type),
		ListFloat:     types.ListNull(types.Float64Type),
		ListTime:      types.ListNull(types.StringType),
		ListUuid:      types.ListNull(types.StringType),
		OperationList: types.ListNull(types.StringType),
		SetInt32:      types.SetNull(types.Int64Type),
		SetFloat:      types.SetNull(types.Float64Type),
		SetTime:       types.SetNull(types.StringType),
		SetUuid:       types.SetNull(types.StringType),
		OperationSet:  types.SetNull(types.StringType),
		PlainSet:      types.SetNull(types.StringType),
		MapInt32:      types.MapNull(types.Int64Type),
		MapFloat:      types.MapNull(types.Float64Type),
		MapTime:       types.MapNull(types.StringType),
		MapUuid:       types.MapNull(types.StringType),
		OperationMap:  types.MapNull(types.StringType),
		PriorityList:  types.ListNull(types.Int64Type),
		PrioritySet:   types.SetNull(types.Int64Type),
		WindowMap:     types.MapNull(types.Int64Type),
	}
}

func TestCollectionResourceLifecycleAndConversions(t *testing.T) {
	ctx := context.Background()
	const widgetID = "w-123"
	u1Str := "550e8400-e29b-41d4-a716-446655440000"
	u2Str := "550e8400-e29b-41d4-a716-446655440001"
	u1 := uuid.MustParse(u1Str)
	u2 := uuid.MustParse(u2Str)
	t1 := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	t2 := time.Date(2025, 6, 7, 8, 9, 10, 123456000, time.UTC)

	var lastCreateReq *datadogV2.CollectionWidgetCreateRequest
	var lastUpdateReq *datadogV2.CollectionWidgetUpdateRequest
	var stored datadogV2.CollectionWidgetAttributes
	createCalls := 0
	updateCalls := 0

	api := &datadogV2.CollectionWidgetsApi{
		OnCreate: func(_ context.Context, req datadogV2.CollectionWidgetCreateRequest) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			createCalls++
			lastCreateReq = &req
			stored = *req.Data.Attributes
			id := widgetID
			return datadogV2.CollectionWidgetResponse{Data: &datadogV2.CollectionWidgetData{Id: &id, Attributes: &stored}}, nil, nil
		},
		OnGet: func(_ context.Context, id string) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			return datadogV2.CollectionWidgetResponse{Data: &datadogV2.CollectionWidgetData{Id: &id, Attributes: &stored}}, nil, nil
		},
		OnUpdate: func(_ context.Context, id string, req datadogV2.CollectionWidgetUpdateRequest) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			updateCalls++
			lastUpdateReq = &req
			stored = *req.Data.Attributes
			return datadogV2.CollectionWidgetResponse{Data: &datadogV2.CollectionWidgetData{Id: &id, Attributes: &stored}}, nil, nil
		},
		OnDelete: func(context.Context, string) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusNoContent}, nil
		},
	}

	r := &datadogCollectionWidgetResource{Api: api, Auth: ctx}
	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)
	resSchema := sr.Schema

	t.Run("populated lists, sets and maps convert cleanly in both directions", func(t *testing.T) {
		m := nullResourceModel()
		m.ListInt32 = types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Value(1), types.Int64Value(42)})
		m.ListFloat = types.ListValueMust(types.Float64Type, []attr.Value{types.Float64Value(0.1), types.Float64Value(1.25)})
		m.ListTime = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("2025-01-02T03:04:05Z"), types.StringValue("2025-06-07T08:09:10.123456Z")})
		m.ListUuid = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(strings.ToUpper(u1Str)), types.StringValue(u2Str)})
		m.OperationList = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("read"), types.StringValue("write")})

		m.SetInt32 = types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(7), types.Int64Value(8)})
		m.SetFloat = types.SetValueMust(types.Float64Type, []attr.Value{types.Float64Value(0.1), types.Float64Value(2.5)})
		m.SetTime = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("2025-01-02T03:04:05Z")})
		m.SetUuid = types.SetValueMust(types.StringType, []attr.Value{types.StringValue(strings.ToUpper(u1Str))})
		m.OperationSet = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("write")})
		m.PlainSet = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("alpha"), types.StringValue("beta")})

		m.MapInt32 = types.MapValueMust(types.Int64Type, map[string]attr.Value{"k1": types.Int64Value(9)})
		m.MapFloat = types.MapValueMust(types.Float64Type, map[string]attr.Value{"k1": types.Float64Value(0.1)})
		m.MapTime = types.MapValueMust(types.StringType, map[string]attr.Value{"k1": types.StringValue("2025-01-02T03:04:05Z")})
		m.MapUuid = types.MapValueMust(types.StringType, map[string]attr.Value{"k1": types.StringValue(strings.ToUpper(u1Str))})
		m.OperationMap = types.MapValueMust(types.StringType, map[string]attr.Value{"us": types.StringValue("read")})
		m.PriorityList = types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Value(3), types.Int64Value(1)})
		m.PrioritySet = types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(2)})
		m.WindowMap = types.MapValueMust(types.Int64Type, map[string]attr.Value{"short": types.Int64Value(60), "long": types.Int64Value(3600)})

		plan := tfsdk.Plan{Schema: resSchema}
		if diags := plan.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
		resp := resource.CreateResponse{State: tfsdk.State{Schema: resSchema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Create errors: %v", resp.Diagnostics)
		}

		reqAttrs := lastCreateReq.Data.Attributes
		if !reflect.DeepEqual(*reqAttrs.ListInt32, []int32{1, 42}) {
			t.Fatalf("ListInt32 = %v", *reqAttrs.ListInt32)
		}
		if !reflect.DeepEqual(*reqAttrs.ListFloat, []float32{0.1, 1.25}) {
			t.Fatalf("ListFloat = %v", *reqAttrs.ListFloat)
		}
		if len(*reqAttrs.ListTime) != 2 || !(*reqAttrs.ListTime)[0].Equal(t1) || !(*reqAttrs.ListTime)[1].Equal(t2) {
			t.Fatalf("ListTime = %v", *reqAttrs.ListTime)
		}
		if !reflect.DeepEqual(*reqAttrs.ListUuid, []uuid.UUID{u1, u2}) {
			t.Fatalf("ListUuid = %v", *reqAttrs.ListUuid)
		}
		if !reflect.DeepEqual(*reqAttrs.OperationList, []datadogV2.CollectionOperation{"read", "write"}) {
			t.Fatalf("OperationList = %v", *reqAttrs.OperationList)
		}
		if !reflect.DeepEqual(*reqAttrs.SetUuid, []uuid.UUID{u1}) {
			t.Fatalf("SetUuid = %v", *reqAttrs.SetUuid)
		}
		if !reflect.DeepEqual(*reqAttrs.MapInt32, map[string]int32{"k1": 9}) {
			t.Fatalf("MapInt32 = %v", *reqAttrs.MapInt32)
		}
		if !reflect.DeepEqual(*reqAttrs.MapFloat, map[string]float32{"k1": 0.1}) {
			t.Fatalf("MapFloat = %v", *reqAttrs.MapFloat)
		}
		if !(*reqAttrs.MapTime)["k1"].Equal(t1) {
			t.Fatalf("MapTime = %v", *reqAttrs.MapTime)
		}
		if !reflect.DeepEqual(*reqAttrs.MapUuid, map[string]uuid.UUID{"k1": u1}) {
			t.Fatalf("MapUuid = %v", *reqAttrs.MapUuid)
		}
		if !reflect.DeepEqual(*reqAttrs.OperationMap, map[string]datadogV2.CollectionOperation{"us": "read"}) {
			t.Fatalf("OperationMap = %v", *reqAttrs.OperationMap)
		}
		if !reflect.DeepEqual(*reqAttrs.PriorityList, []datadogV2.CollectionPriority{datadogV2.COLLECTIONPRIORITY_HIGH, datadogV2.COLLECTIONPRIORITY_LOW}) {
			t.Fatalf("PriorityList = %v", *reqAttrs.PriorityList)
		}
		if !reflect.DeepEqual(*reqAttrs.PrioritySet, []datadogV2.CollectionPriority{datadogV2.COLLECTIONPRIORITY_MEDIUM}) {
			t.Fatalf("PrioritySet = %v", *reqAttrs.PrioritySet)
		}
		if !reflect.DeepEqual(*reqAttrs.WindowMap, map[string]datadogV2.CollectionWindow{"short": datadogV2.COLLECTIONWINDOW_MINUTE, "long": datadogV2.COLLECTIONWINDOW_HOUR}) {
			t.Fatalf("WindowMap = %v", *reqAttrs.WindowMap)
		}

		var got resourceDatadogCollectionWidget_Model
		if diags := resp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		var gotFloats []float64
		got.ListFloat.ElementsAs(ctx, &gotFloats, false)
		if !reflect.DeepEqual(gotFloats, []float64{0.1, 1.25}) {
			t.Fatalf("float32 shortest decimal round-trip failed: %v", gotFloats)
		}
		var gotUUIDs []string
		got.ListUuid.ElementsAs(ctx, &gotUUIDs, false)
		if !reflect.DeepEqual(gotUUIDs, []string{u1Str, u2Str}) {
			t.Fatalf("uuid canonical lowercase round-trip failed: %v", gotUUIDs)
		}
		var gotMapFloats map[string]float64
		got.MapFloat.ElementsAs(ctx, &gotMapFloats, false)
		if !reflect.DeepEqual(gotMapFloats, map[string]float64{"k1": 0.1}) {
			t.Fatalf("map float32 round-trip failed: %v", gotMapFloats)
		}
		if !got.PriorityList.Equal(m.PriorityList) || !got.PrioritySet.Equal(m.PrioritySet) || !got.WindowMap.Equal(m.WindowMap) {
			t.Fatalf("integer enum round-trip failed: list=%v set=%v map=%v", got.PriorityList, got.PrioritySet, got.WindowMap)
		}

		t.Run("update clearing nulls removed collections", func(t *testing.T) {
			cleared := nullResourceModel()
			cleared.ID = types.StringValue(widgetID)
			clearedPlan := tfsdk.Plan{Schema: resSchema}
			if diags := clearedPlan.Set(ctx, &cleared); diags.HasError() {
				t.Fatal(diags)
			}
			updResp := resource.UpdateResponse{State: resp.State}
			r.Update(ctx, resource.UpdateRequest{Plan: clearedPlan, State: resp.State}, &updResp)
			if updResp.Diagnostics.HasError() {
				t.Fatalf("Update errors: %v", updResp.Diagnostics)
			}
			updAttrs := lastUpdateReq.Data.Attributes
			if updAttrs.ListInt32 != nil || updAttrs.SetInt32 != nil || updAttrs.MapInt32 != nil || updAttrs.OperationSet != nil || updAttrs.OperationMap != nil {
				t.Fatalf("cleared null collections must not be sent on update: %+v", updAttrs)
			}
			var clearedState resourceDatadogCollectionWidget_Model
			if diags := updResp.State.Get(ctx, &clearedState); diags.HasError() {
				t.Fatal(diags)
			}
			if !clearedState.ListInt32.IsNull() || !clearedState.ListFloat.IsNull() || !clearedState.ListTime.IsNull() || !clearedState.ListUuid.IsNull() {
				t.Fatalf("expected ListNull after update clearing, got %+v", clearedState)
			}
			if !clearedState.SetInt32.IsNull() || !clearedState.SetFloat.IsNull() || !clearedState.SetTime.IsNull() || !clearedState.SetUuid.IsNull() || !clearedState.OperationSet.IsNull() {
				t.Fatalf("expected SetNull after update clearing, got %+v", clearedState)
			}
			if !clearedState.MapInt32.IsNull() || !clearedState.MapFloat.IsNull() || !clearedState.MapTime.IsNull() || !clearedState.MapUuid.IsNull() || !clearedState.OperationMap.IsNull() {
				t.Fatalf("expected MapNull after update clearing, got %+v", clearedState)
			}

			delResp := resource.DeleteResponse{State: updResp.State}
			r.Delete(ctx, resource.DeleteRequest{State: updResp.State}, &delResp)
			if delResp.Diagnostics.HasError() {
				t.Fatalf("Delete errors: %v", delResp.Diagnostics)
			}
		})
	})

	t.Run("empty collections round-trip as non-null empty", func(t *testing.T) {
		m := nullResourceModel()
		m.ListInt32 = types.ListValueMust(types.Int64Type, []attr.Value{})
		m.SetUuid = types.SetValueMust(types.StringType, []attr.Value{})
		m.MapFloat = types.MapValueMust(types.Float64Type, map[string]attr.Value{})
		plan := tfsdk.Plan{Schema: resSchema}
		if diags := plan.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
		resp := resource.CreateResponse{State: tfsdk.State{Schema: resSchema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Create errors: %v", resp.Diagnostics)
		}
		reqAttrs := lastCreateReq.Data.Attributes
		if reqAttrs.ListInt32 == nil || len(*reqAttrs.ListInt32) != 0 {
			t.Fatalf("empty ListInt32 = %v, want non-nil empty", reqAttrs.ListInt32)
		}
		if reqAttrs.SetUuid == nil || len(*reqAttrs.SetUuid) != 0 {
			t.Fatalf("empty SetUuid = %v, want non-nil empty", reqAttrs.SetUuid)
		}
		if reqAttrs.MapFloat == nil || len(*reqAttrs.MapFloat) != 0 {
			t.Fatalf("empty MapFloat = %v, want non-nil empty", reqAttrs.MapFloat)
		}
		var got resourceDatadogCollectionWidget_Model
		if diags := resp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		if got.ListInt32.IsNull() || len(got.ListInt32.Elements()) != 0 {
			t.Fatalf("expected empty non-null ListInt32, got %v", got.ListInt32)
		}
		if got.SetUuid.IsNull() || len(got.SetUuid.Elements()) != 0 {
			t.Fatalf("expected empty non-null SetUuid, got %v", got.SetUuid)
		}
		if got.MapFloat.IsNull() || len(got.MapFloat.Elements()) != 0 {
			t.Fatalf("expected empty non-null MapFloat, got %v", got.MapFloat)
		}
	})

	t.Run("null and unknown collections are omitted from request and unknown normalizes to null", func(t *testing.T) {
		m := nullResourceModel()
		m.ListInt32 = types.ListUnknown(types.Int64Type)
		m.SetUuid = types.SetUnknown(types.StringType)
		m.MapFloat = types.MapUnknown(types.Float64Type)
		plan := tfsdk.Plan{Schema: resSchema}
		if diags := plan.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
		resp := resource.CreateResponse{State: tfsdk.State{Schema: resSchema}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Create errors: %v", resp.Diagnostics)
		}
		reqAttrs := lastCreateReq.Data.Attributes
		if reqAttrs.ListInt32 != nil || reqAttrs.SetUuid != nil || reqAttrs.MapFloat != nil || reqAttrs.MapInt32 != nil {
			t.Fatalf("null/unknown collections must not be set on request: %+v", reqAttrs)
		}
		var got resourceDatadogCollectionWidget_Model
		if diags := resp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		if !got.ListInt32.IsNull() || !got.SetUuid.IsNull() || !got.MapFloat.IsNull() {
			t.Fatalf("expected unknown collections to normalize to null, got list=%v set=%v map=%v", got.ListInt32, got.SetUuid, got.MapFloat)
		}
	})

	t.Run("parse errors report element index for lists/sets and element key for maps", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			mutate  func(*resourceDatadogCollectionWidget_Model)
			summary string
			detail  string
		}{
			{
				name: "list date-time element index",
				mutate: func(m *resourceDatadogCollectionWidget_Model) {
					m.ListTime = types.ListValueMust(types.StringType, []attr.Value{
						types.StringValue("2025-01-02T03:04:05Z"),
						types.StringValue("not-a-timestamp"),
					})
				},
				summary: "Invalid list_time",
				detail:  "element 1: ",
			},
			{
				name: "set uuid element index",
				mutate: func(m *resourceDatadogCollectionWidget_Model) {
					m.SetUuid = types.SetValueMust(types.StringType, []attr.Value{
						types.StringValue(u1Str),
						types.StringValue("not-a-uuid"),
					})
				},
				summary: "Invalid set_uuid",
				detail:  "element 1: ",
			},
			{
				name: "map date-time element key",
				mutate: func(m *resourceDatadogCollectionWidget_Model) {
					m.MapTime = types.MapValueMust(types.StringType, map[string]attr.Value{
						"bad_key": types.StringValue("not-a-timestamp"),
					})
				},
				summary: "Invalid map_time",
				detail:  "element \"bad_key\": ",
			},
			{
				name: "map uuid element key",
				mutate: func(m *resourceDatadogCollectionWidget_Model) {
					m.MapUuid = types.MapValueMust(types.StringType, map[string]attr.Value{
						"bad_uuid": types.StringValue("not-a-uuid"),
					})
				},
				summary: "Invalid map_uuid",
				detail:  "element \"bad_uuid\": ",
			},
			{
				name: "list int32 enum element index",
				mutate: func(m *resourceDatadogCollectionWidget_Model) {
					m.PriorityList = types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Value(1), types.Int64Value(9)})
				},
				summary: "Invalid priority_list",
				detail:  "element 1: invalid value '9' for CollectionPriority",
			},
			{
				name: "map int64 enum element key",
				mutate: func(m *resourceDatadogCollectionWidget_Model) {
					m.WindowMap = types.MapValueMust(types.Int64Type, map[string]attr.Value{"bad_window": types.Int64Value(61)})
				},
				summary: "Invalid window_map",
				detail:  "element \"bad_window\": invalid value '61' for CollectionWindow",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				beforeCreate := createCalls
				beforeUpdate := updateCalls
				m := nullResourceModel()
				tc.mutate(&m)
				plan := tfsdk.Plan{Schema: resSchema}
				if diags := plan.Set(ctx, &m); diags.HasError() {
					t.Fatal(diags)
				}
				cResp := resource.CreateResponse{State: tfsdk.State{Schema: resSchema}}
				r.Create(ctx, resource.CreateRequest{Plan: plan}, &cResp)
				if !cResp.Diagnostics.HasError() {
					t.Fatal("expected Create error diagnostic")
				}
				if createCalls != beforeCreate {
					t.Fatal("Create API must not be called when collection conversion fails")
				}
				d := cResp.Diagnostics.Errors()[0]
				if d.Summary() != tc.summary || !strings.Contains(d.Detail(), tc.detail) {
					t.Fatalf("Create diag = (%q, %q), want (%q, contains %q)", d.Summary(), d.Detail(), tc.summary, tc.detail)
				}

				m.ID = types.StringValue(widgetID)
				uPlan := tfsdk.Plan{Schema: resSchema}
				if diags := uPlan.Set(ctx, &m); diags.HasError() {
					t.Fatal(diags)
				}
				uResp := resource.UpdateResponse{State: tfsdk.State{Schema: resSchema}}
				r.Update(ctx, resource.UpdateRequest{Plan: uPlan, State: tfsdk.State{Schema: resSchema}}, &uResp)
				if !uResp.Diagnostics.HasError() || updateCalls != beforeUpdate {
					t.Fatalf("expected Update error without API call, got diags=%v calls=%d", uResp.Diagnostics, updateCalls)
				}
			})
		}
	})

	t.Run("read normalizes non-UTC date-time elements to canonical UTC", func(t *testing.T) {
		plus2 := time.FixedZone("+02:00", 2*60*60)
		stored = datadogV2.CollectionWidgetAttributes{
			ListTime: &[]time.Time{t1.In(plus2), t2.In(plus2)},
			SetTime:  &[]time.Time{t1.In(plus2)},
			MapTime:  &map[string]time.Time{"k1": t1.In(plus2)},
		}
		m := nullResourceModel()
		m.ID = types.StringValue(widgetID)
		state := tfsdk.State{Schema: resSchema}
		if diags := state.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
		readResp := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("Read errors: %v", readResp.Diagnostics)
		}
		var got resourceDatadogCollectionWidget_Model
		if diags := readResp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		var listTimes, setTimes []string
		var mapTimes map[string]string
		got.ListTime.ElementsAs(ctx, &listTimes, false)
		got.SetTime.ElementsAs(ctx, &setTimes, false)
		got.MapTime.ElementsAs(ctx, &mapTimes, false)
		if !reflect.DeepEqual(listTimes, []string{"2025-01-02T03:04:05Z", "2025-06-07T08:09:10.123456Z"}) {
			t.Fatalf("ListTime state = %v, want canonical UTC", listTimes)
		}
		if !reflect.DeepEqual(setTimes, []string{"2025-01-02T03:04:05Z"}) {
			t.Fatalf("SetTime state = %v, want canonical UTC", setTimes)
		}
		if !reflect.DeepEqual(mapTimes, map[string]string{"k1": "2025-01-02T03:04:05Z"}) {
			t.Fatalf("MapTime state = %v, want canonical UTC", mapTimes)
		}
	})

	t.Run("read clears omitted collections to null", func(t *testing.T) {
		stored = datadogV2.CollectionWidgetAttributes{}
		m := nullResourceModel()
		m.ID = types.StringValue(widgetID)
		m.ListFloat = types.ListValueMust(types.Float64Type, []attr.Value{types.Float64Value(1.5)})
		m.SetInt32 = types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(3)})
		m.MapUuid = types.MapValueMust(types.StringType, map[string]attr.Value{"k": types.StringValue(u1Str)})
		state := tfsdk.State{Schema: resSchema}
		if diags := state.Set(ctx, &m); diags.HasError() {
			t.Fatal(diags)
		}
		readResp := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("Read errors: %v", readResp.Diagnostics)
		}
		var got resourceDatadogCollectionWidget_Model
		if diags := readResp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		if !got.ListFloat.IsNull() || !got.SetInt32.IsNull() || !got.MapUuid.IsNull() {
			t.Fatalf("expected Read to null omitted collections, got list=%v set=%v map=%v", got.ListFloat, got.SetInt32, got.MapUuid)
		}
	})
}

func TestCollectionDataSourceReadsAndConversions(t *testing.T) {
	ctx := context.Background()
	u1Str := "550e8400-e29b-41d4-a716-446655440000"
	u1 := uuid.MustParse(u1Str)
	t1 := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	id := "w-1"

	attrs := &datadogV2.CollectionWidgetAttributes{
		ListFloat:     &[]float32{0.1},
		ListUuid:      &[]uuid.UUID{u1},
		SetInt32:      &[]int32{7},
		SetTime:       &[]time.Time{t1},
		OperationSet:  &[]datadogV2.CollectionOperation{datadogV2.COLLECTIONOPERATION_WRITE},
		MapFloat:      &map[string]float32{"ratio": 0.1},
		MapUuid:       &map[string]uuid.UUID{"owner": u1},
		OperationMap:  &map[string]datadogV2.CollectionOperation{"us": datadogV2.COLLECTIONOPERATION_READ},
		OperationList: &[]datadogV2.CollectionOperation{datadogV2.COLLECTIONOPERATION_READ},
		PrioritySet:   &[]datadogV2.CollectionPriority{datadogV2.COLLECTIONPRIORITY_HIGH},
		WindowMap:     &map[string]datadogV2.CollectionWindow{"hourly": datadogV2.COLLECTIONWINDOW_HOUR},
	}

	api := &datadogV2.CollectionWidgetsApi{
		OnGet: func(_ context.Context, gotID string) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			return datadogV2.CollectionWidgetResponse{Data: &datadogV2.CollectionWidgetData{Id: &gotID, Attributes: attrs}}, nil, nil
		},
		OnList: func(_ context.Context) (datadogV2.CollectionWidgetsListResponse, *http.Response, error) {
			return datadogV2.CollectionWidgetsListResponse{Data: []datadogV2.CollectionWidgetData{
				{Id: &id, Attributes: attrs},
				{Id: &id, Attributes: &datadogV2.CollectionWidgetAttributes{}},
			}}, nil, nil
		},
	}

	t.Run("singular data source", func(t *testing.T) {
		ds := &datadogCollectionWidgetLookupDataSource{Api: api, Auth: ctx}
		var sr datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &sr)
		cfgVal := tftypes.NewValue(sr.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
			"id":             tftypes.NewValue(tftypes.String, id),
			"list_float":     tftypes.NewValue(tftypes.List{ElementType: tftypes.Number}, nil),
			"list_uuid":      tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil),
			"set_int32":      tftypes.NewValue(tftypes.Set{ElementType: tftypes.Number}, nil),
			"set_time":       tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, nil),
			"operation_set":  tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, nil),
			"map_float":      tftypes.NewValue(tftypes.Map{ElementType: tftypes.Number}, nil),
			"map_uuid":       tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
			"operation_map":  tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
			"operation_list": tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil),
			"priority_set":   tftypes.NewValue(tftypes.Set{ElementType: tftypes.Number}, nil),
			"window_map":     tftypes.NewValue(tftypes.Map{ElementType: tftypes.Number}, nil),
		})
		resp := datasource.ReadResponse{State: tfsdk.State{Schema: sr.Schema}}
		ds.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: sr.Schema, Raw: cfgVal}}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("singular Read errors: %v", resp.Diagnostics)
		}
		var got datadogCollectionWidgetLookup_Model
		if diags := resp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		var mapFloats map[string]float64
		got.MapFloat.ElementsAs(ctx, &mapFloats, false)
		if !reflect.DeepEqual(mapFloats, map[string]float64{"ratio": 0.1}) {
			t.Fatalf("singular MapFloat = %v", mapFloats)
		}
		var setInt32 []int64
		got.SetInt32.ElementsAs(ctx, &setInt32, false)
		if !reflect.DeepEqual(setInt32, []int64{7}) {
			t.Fatalf("singular SetInt32 = %v", setInt32)
		}
		var priorities []int64
		got.PrioritySet.ElementsAs(ctx, &priorities, false)
		if !reflect.DeepEqual(priorities, []int64{3}) {
			t.Fatalf("singular PrioritySet = %v", priorities)
		}
		var windows map[string]int64
		got.WindowMap.ElementsAs(ctx, &windows, false)
		if !reflect.DeepEqual(windows, map[string]int64{"hourly": 3600}) {
			t.Fatalf("singular WindowMap = %v", windows)
		}
	})

	t.Run("plural data source", func(t *testing.T) {
		ds := &datadogCollectionWidgetsDataSource{Api: api, Auth: ctx}
		var sr datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &sr)
		objType := sr.Schema.Type().TerraformType(ctx).(tftypes.Object)
		cfgVal := tftypes.NewValue(objType, map[string]tftypes.Value{
			"id":                 tftypes.NewValue(tftypes.String, nil),
			"collection_widgets": tftypes.NewValue(objType.AttributeTypes["collection_widgets"], nil),
		})
		resp := datasource.ReadResponse{State: tfsdk.State{Schema: sr.Schema}}
		ds.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: sr.Schema, Raw: cfgVal}}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("plural Read errors: %v", resp.Diagnostics)
		}
		var got datadogCollectionWidgets_Model
		if diags := resp.State.Get(ctx, &got); diags.HasError() {
			t.Fatal(diags)
		}
		if len(got.CollectionWidgets) != 2 {
			t.Fatalf("plural items = %d, want 2", len(got.CollectionWidgets))
		}
		first := got.CollectionWidgets[0]
		var mapFloats map[string]float64
		first.MapFloat.ElementsAs(ctx, &mapFloats, false)
		if !reflect.DeepEqual(mapFloats, map[string]float64{"ratio": 0.1}) {
			t.Fatalf("plural MapFloat = %v", mapFloats)
		}
		var listUUIDs []string
		first.ListUuid.ElementsAs(ctx, &listUUIDs, false)
		if !reflect.DeepEqual(listUUIDs, []string{u1Str}) {
			t.Fatalf("plural ListUuid = %v", listUUIDs)
		}
		second := got.CollectionWidgets[1]
		if !second.ListFloat.IsNull() || !second.SetInt32.IsNull() || !second.MapFloat.IsNull() {
			t.Fatalf("expected omitted plural item collections to be null, got %+v", second)
		}
	})
}
`
