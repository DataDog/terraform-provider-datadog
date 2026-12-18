package emit

import (
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

func TestRenderResourceWithOpenAPIValidatorsAndRegexp(t *testing.T) {
	art := &model.Artifact{
		Name:        "validated_widget",
		Kind:        model.ArtifactKindResource,
		Description: "Widget with OpenAPI validators.",
		Schema: &model.AttributeTree{
			Attributes: []*model.Attribute{
				{
					Path:                "resource.data",
					TfType:              "schema.SingleNestedAttribute",
					GoType:              "types.Object",
					RequestModelRefName: "WidgetCreateData",
					Children: []*model.Attribute{
						{Path: "resource.data.id", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true, InResponse: true},
						{
							Path:                "resource.data.attributes",
							TfType:              "schema.SingleNestedAttribute",
							GoType:              "types.Object",
							RequestModelRefName: "WidgetCreateAttributes",
							Children: []*model.Attribute{
								{
									Path:        "resource.data.attributes.name",
									TfType:      "schema.StringAttribute",
									GoType:      "types.String",
									Required:    true,
									InResponse:  true,
									Description: "Widget name.",
									Validators: []model.ValidatorSpec{
										{Name: "stringvalidator.UTF8LengthBetween", Args: []string{"1", "64"}},
										{Name: "stringvalidator.RegexMatches", Args: []string{`regexp.MustCompile("^[a-z]+$")`, `""`}},
									},
								},
								{
									Path:        "resource.data.attributes.count",
									TfType:      "schema.Int64Attribute",
									GoType:      "types.Int64",
									Optional:    true,
									Computed:    true,
									InResponse:  true,
									Description: "Widget count.",
									Validators: []model.ValidatorSpec{
										{Name: "int64validator.Between", Args: []string{"1", "100"}},
									},
								},
								{
									Path:        "resource.data.attributes.ratio",
									TfType:      "schema.Float64Attribute",
									GoType:      "types.Float64",
									Optional:    true,
									Computed:    true,
									InResponse:  true,
									Description: "Widget ratio.",
									Validators: []model.ValidatorSpec{
										{Name: "validators.Float64GreaterThan", Args: []string{"0"}},
										{Name: "float64validator.AtMost", Args: []string{"1"}},
									},
								},
								{
									Path:        "resource.data.attributes.tags",
									TfType:      "schema.ListAttribute",
									GoType:      "types.List",
									ElementType: "types.StringType",
									Optional:    true,
									Computed:    true,
									InResponse:  true,
									Description: "Widget tags.",
									Validators: []model.ValidatorSpec{
										{Name: "listvalidator.SizeAtLeast", Args: []string{"1"}},
										{Name: "listvalidator.ValueStringsAre", Args: []string{`stringvalidator.UTF8LengthAtMost(32)`}},
									},
								},
							},
						},
					},
				},
			},
		},
		Lifecycle: &model.LifecycleBindings{
			Create: &model.SDKCall{
				GoPackage:               "datadogV2",
				GoApiStruct:             "WidgetsApi",
				GoMethod:                "CreateWidget",
				GoRequestType:           "WidgetCreateRequest",
				GoRequestDataType:       "WidgetCreateData",
				GoRequestAttributesType: "WidgetCreateAttributes",
				GoResponseType:          "WidgetResponse",
				GoResponseDataType:      "WidgetData",
				HasResponseBody:         true,
			},
			Read: &model.SDKCall{
				GoPackage:          "datadogV2",
				GoApiStruct:        "WidgetsApi",
				GoMethod:           "GetWidget",
				GoResponseType:     "WidgetResponse",
				GoResponseDataType: "WidgetData",
				HasResponseBody:    true,
				Arguments: []model.SDKArgument{{
					Name: "id", GoName: "id", GoType: "string", Location: "path", TFName: "id",
					Schema: &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string"},
				}},
			},
			Delete: &model.SDKCall{
				GoPackage:   "datadogV2",
				GoApiStruct: "WidgetsApi",
				GoMethod:    "DeleteWidget",
				Arguments: []model.SDKArgument{{
					Name: "id", GoName: "id", GoType: "string", Location: "path", TFName: "id",
					Schema: &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string"},
				}},
			},
			UpdateUnsupported: true,
			IdStrategy:        model.IdStrategyDataID,
		},
	}

	view, err := BuildResourceView(art)
	if err != nil {
		t.Fatalf("BuildResourceView: %v", err)
	}
	if !view.UsesRegexp {
		t.Errorf("expected UsesRegexp = true")
	}
	if !view.UsesValidators || !view.UsesStringValidators || !view.UsesCustomValidators {
		t.Errorf("expected UsesValidators/UsesStringValidators/UsesCustomValidators = true, got %+v", view)
	}

	rendered, err := RenderResource(view)
	if err != nil {
		t.Fatalf("RenderResource: %v", err)
	}
	src := string(rendered)
	for _, want := range []string{
		`"regexp"`,
		`"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"`,
		`"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"`,
		`"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"`,
		`"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"`,
		`"github.com/hashicorp/terraform-plugin-framework/schema/validator"`,
		`"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"`,
		`stringvalidator.UTF8LengthBetween(1, 64)`,
		`stringvalidator.RegexMatches(regexp.MustCompile("^[a-z]+$"), "")`,
		`int64validator.Between(1, 100)`,
		`validators.Float64GreaterThan(0)`,
		`float64validator.AtMost(1)`,
		`listvalidator.SizeAtLeast(1)`,
		`listvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(32))`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("rendered resource missing %q", want)
		}
	}
}

func TestRenderPluralAndSingularDataSourcesWithInputValidators(t *testing.T) {
	t.Run("plural data source filter validators", func(t *testing.T) {
		art := &model.Artifact{
			Name:        "validated_widgets",
			Kind:        model.ArtifactKindDataSource,
			Cardinality: model.CardinalityPlural,
			Description: "List validated widgets.",
			Schema: &model.AttributeTree{
				Attributes: []*model.Attribute{
					{
						Path:        "filter_name",
						TfType:      "schema.StringAttribute",
						GoType:      "types.String",
						Optional:    true,
						Description: "Filter by name.",
						Validators: []model.ValidatorSpec{
							{Name: "stringvalidator.RegexMatches", Args: []string{`regexp.MustCompile("^[a-z]+$")`, `""`}},
						},
					},
					{
						Path:        "filter_limit",
						TfType:      "schema.Int64Attribute",
						GoType:      "types.Int64",
						Optional:    true,
						Description: "Limit.",
						Validators: []model.ValidatorSpec{
							{Name: "int64validator.AtLeast", Args: []string{"1"}},
						},
					},
					{
						Path:        "response.data",
						TfType:      "schema.ListNestedAttribute",
						GoType:      "types.List",
						Computed:    true,
						Description: "Results.",
						Children: []*model.Attribute{
							{Path: "response.data[].id", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true},
						},
					},
				},
			},
			Lifecycle: &model.LifecycleBindings{
				Read: &model.SDKCall{
					GoPackage:          "datadogV2",
					GoApiStruct:        "WidgetsApi",
					GoMethod:           "ListWidgets",
					ItemType:           "Widget",
					OptionalParamsType: "ListWidgetsOptionalParameters",
				},
			},
		}

		view, err := BuildDataSourceView(art)
		if err != nil {
			t.Fatalf("BuildDataSourceView: %v", err)
		}
		if !view.UsesRegexp || !view.UsesValidators || !view.UsesStringValidators {
			t.Errorf("expected UsesRegexp/UsesValidators/UsesStringValidators = true")
		}
		rendered, err := RenderDataSource(view)
		if err != nil {
			t.Fatalf("RenderDataSource: %v", err)
		}
		src := string(rendered)
		for _, want := range []string{
			`"regexp"`,
			`"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"`,
			`"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"`,
			`"github.com/hashicorp/terraform-plugin-framework/schema/validator"`,
			`stringvalidator.RegexMatches(regexp.MustCompile("^[a-z]+$"), "")`,
			`int64validator.AtLeast(1)`,
		} {
			if !strings.Contains(src, want) {
				t.Errorf("rendered plural data source missing %q", want)
			}
		}
	})

	t.Run("singular data source filter regex validator", func(t *testing.T) {
		art := &model.Artifact{
			Name:        "validated_widget",
			Kind:        model.ArtifactKindDataSource,
			Cardinality: model.CardinalitySingular,
			Description: "Get validated widget.",
			Schema: &model.AttributeTree{
				Attributes: []*model.Attribute{
					{
						Path:        "filter_name",
						TfType:      "schema.StringAttribute",
						GoType:      "types.String",
						Optional:    true,
						Description: "Filter by name.",
						Validators: []model.ValidatorSpec{
							{Name: "stringvalidator.RegexMatches", Args: []string{`regexp.MustCompile("^[a-z]+$")`, `""`}},
						},
					},
					{
						Path:     "response.data",
						TfType:   "schema.SingleNestedAttribute",
						GoType:   "types.Object",
						Computed: true,
						Children: []*model.Attribute{
							{Path: "response.data.id", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true},
							{
								Path:     "response.data.attributes",
								TfType:   "schema.SingleNestedAttribute",
								GoType:   "types.Object",
								Computed: true,
								Children: []*model.Attribute{
									{Path: "response.data.attributes.name", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true},
								},
							},
						},
					},
				},
			},
			Lifecycle: &model.LifecycleBindings{
				IdStrategy: model.IdStrategyDataID,
				Search: &model.SDKCall{
					GoPackage:          "datadogV2",
					GoApiStruct:        "WidgetsApi",
					GoMethod:           "ListWidgets",
					ItemType:           "Widget",
					OptionalParamsType: "ListWidgetsOptionalParameters",
				},
			},
		}

		view, err := BuildDataSourceView(art)
		if err != nil {
			t.Fatalf("BuildDataSourceView: %v", err)
		}
		if !view.UsesRegexp || !view.UsesValidators || !view.UsesStringValidators {
			t.Errorf("expected UsesRegexp/UsesValidators/UsesStringValidators = true")
		}
		rendered, err := RenderDataSource(view)
		if err != nil {
			t.Fatalf("RenderDataSource: %v", err)
		}
		src := string(rendered)
		if !strings.Contains(src, `"regexp"`) || !strings.Contains(src, `stringvalidator.RegexMatches(regexp.MustCompile("^[a-z]+$"), "")`) {
			t.Errorf("rendered singular data source missing regexp import or RegexMatches validator")
		}
	})
}
