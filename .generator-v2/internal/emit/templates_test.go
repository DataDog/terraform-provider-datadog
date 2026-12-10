package emit

import (
	"flag"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

// updateGolden rewrites the snapshots/*.golden files from the current template
// output. Run `go test ./internal/emit/... -update` after an intentional
// template change, then review the diff.
var updateGolden = flag.Bool("update", false, "update golden files")

var _ = Describe("data-source templates", func() {
	// Golden coverage: the views mirror the hand-written
	// datadog/fwprovider/data_source_datadog_{incident_type,teams}.go so each
	// golden is reviewable against a known artifact.
	DescribeTable("render to gofmt-canonical golden output",
		func(golden string, fixture func() DataSourceView) {
			got, err := RenderDataSource(fixture())
			Expect(err).NotTo(HaveOccurred())
			matchGolden(golden, got)
		},
		Entry("singular (incident_type)", "data_source_singular.golden", incidentTypeView),
		Entry("singular list-of-string (team)", "data_source_singular_list.golden", teamSingularView),
		Entry("singular nested object arrays (cost_budget)", "data_source_singular_nested.golden", costBudgetView),
		Entry("singular search (powerpack)", "data_source_singular_search.golden", powerpackSearchView),
		Entry("singular both (datastore)", "data_source_singular_both.golden", datastoreBothView),
		Entry("plural (teams)", "data_source_plural.golden", pluralFixture),
		Entry("plural nested object arrays (widgets)", "data_source_plural_nested.golden", pluralNestedView),
		Entry("plural no-params (datastores)", "data_source_plural_no_params.golden", datastoresView),
		Entry("singular nested object (apm_retention_filter)", "data_source_singular_object.golden", retentionFilterView),
		Entry("plural nested object (gizmos)", "data_source_plural_object.golden", pluralObjectView),
		// The oneOf goldens pin the envelope's nested attributes and model structs. Their
		// updateState is deliberately still mapping-free: the mapper lands next, and the diff
		// this golden produces then is the review surface for that change.
		Entry("singular oneOf envelope", "data_source_singular_oneof.golden", oneOfEnvelopeView),
		Entry("singular oneOf in a list", "data_source_singular_oneof_list.golden", oneOfEnvelopeListView),
		Entry("singular SDK constructor fallback (case)", "data_source_singular_constructor.golden", caseConstructorView),
	)

	It("renders deterministically across runs", func() {
		for _, v := range []DataSourceView{incidentTypeView(), teamSingularView(), costBudgetView(), powerpackSearchView(), datastoreBothView(), pluralFixture(), pluralNestedView(), datastoresView(), retentionFilterView(), pluralObjectView(), oneOfEnvelopeView(), oneOfEnvelopeListView(), caseConstructorView()} {
			first, err := RenderDataSource(v)
			Expect(err).NotTo(HaveOccurred())
			second, err := RenderDataSource(v)
			Expect(err).NotTo(HaveOccurred())
			Expect(first).To(Equal(second), "render of %q is non-deterministic", v.TypeName)
		}
	})

	DescribeTable("rejects a RootModel the templates cannot type state with",
		func(rootModel, wantErr string) {
			v := caseConstructorView()
			v.RootModel = rootModel
			_, err := RenderDataSource(v)
			Expect(err).To(MatchError(ContainSubstring(wantErr)))

			_, err = RenderResource(ResourceView{TypeName: "case", RootModel: rootModel, Models: v.Models})
			Expect(err).To(MatchError(ContainSubstring(wantErr)))
		},
		Entry("empty", "", "RootModel is empty"),
		Entry("not a declared model", "datadogCase_OtherModel", "RootModel datadogCase_OtherModel is not among the declared models"),
	)
})

var _ = Describe("data-source acceptance-test scaffolds", func() {
	// The scaffolds are built from the same views as the data sources above, so
	// each golden pairs with a data_source_*.golden and proves the by-id,
	// search, and plural test shapes render the framework-mux harness the
	// hand-written datadog/tests/data_source_datadog_*_test.go files use.
	DescribeTable("render to gofmt-canonical golden output",
		func(golden string, fixture func() DataSourceView) {
			got, err := RenderDataSourceTest(fixture())
			Expect(err).NotTo(HaveOccurred())
			matchGolden(golden, got)
		},
		Entry("singular by-id (team)", "data_source_test_singular.golden", teamSingularView),
		Entry("singular search (powerpack)", "data_source_test_singular_search.golden", powerpackSearchView),
		Entry("plural (teams)", "data_source_test_plural.golden", pluralFixture),
	)

	It("renders deterministically across runs", func() {
		for _, v := range []DataSourceView{teamSingularView(), powerpackSearchView(), pluralFixture()} {
			first, err := RenderDataSourceTest(v)
			Expect(err).NotTo(HaveOccurred())
			second, err := RenderDataSourceTest(v)
			Expect(err).NotTo(HaveOccurred())
			Expect(first).To(Equal(second), "test render of %q is non-deterministic", v.TypeName)
		}
	})
})

// matchGolden compares got against snapshots/<name>, or rewrites it under -update.
func matchGolden(name string, got []byte) {
	GinkgoHelper()
	path := filepath.Join("../snapshots", name)

	if *updateGolden {
		Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
		Expect(os.WriteFile(path, got, 0o644)).To(Succeed())
		return
	}

	want, err := os.ReadFile(path)
	Expect(err).NotTo(HaveOccurred(), "reading golden %s (run with -update to create it)", path)
	Expect(string(got)).To(Equal(string(want)), "rendered output does not match %s", path)
}

// incidentTypeView is the incident_type data source built end-to-end through the
// emit builder, so the golden proves BuildArtifact + BuildDataSourceView rather
// than a hand-written view. The shared incident_type fixture lives in builder_test.go.
func incidentTypeView() DataSourceView {
	GinkgoHelper()
	view, err := BuildDataSourceView(incidentTypeArtifact())
	Expect(err).NotTo(HaveOccurred())
	return view
}

// teamSingularView is the team singular data source built end-to-end through the
// emit builder; its golden proves collection-of-primitive hoisting — two string
// arrays rendered as schema.ListAttribute and mapped via types.ListValueFrom. The
// shared team fixture lives in builder_test.go.
func teamSingularView() DataSourceView {
	GinkgoHelper()
	return mustView(teamSingularOperation())
}

// costBudgetView is the cost_budget singular data source built end-to-end through
// the emit builder; its golden proves recursive array-of-object hoisting — entries
// rendered as a schema.ListNestedAttribute holding a nested tag_filters ListNestedAttribute,
// mapped through nested guarded loops. The shared fixture lives in builder_test.go.
func costBudgetView() DataSourceView {
	GinkgoHelper()
	return mustView(costBudgetOperation())
}

// pluralNestedView is the synthetic widgets plural data source built end-to-end;
// its golden proves an object array inside a list item renders as a nested
// ListNestedAttribute and maps through a per-element loop after the item literal. The
// shared fixture lives in builder_test.go.
func pluralNestedView() DataSourceView {
	GinkgoHelper()
	return mustView(pluralNestedOperation())
}

// retentionFilterView is the apm retention filter singular data source built
// end-to-end; its golden proves a bare object under attributes renders as a
// schema.SingleNestedAttribute with a guarded, recursive object_single state mapping.
func retentionFilterView() DataSourceView {
	GinkgoHelper()
	return mustView(retentionFilterOperation())
}

// pluralObjectView is the synthetic gizmos plural data source built end-to-end; its
// golden proves a bare object inside a list item renders as a SingleNestedAttribute and
// maps via an object_single ItemList after the item literal.
func pluralObjectView() DataSourceView {
	GinkgoHelper()
	return mustView(pluralObjectOperation())
}

// datastoresView is the datastores data source built end-to-end through the
// emit builder; its golden proves the no-optional-params, non-paginated,
// zero-filter render path. The shared datastores fixture lives in builder_test.go.
func datastoresView() DataSourceView {
	GinkgoHelper()
	art, err := model.BuildArtifact(datastoresOperation())
	Expect(err).NotTo(HaveOccurred())
	view, err := BuildDataSourceView(art)
	Expect(err).NotTo(HaveOccurred())
	return view
}

// powerpackSearchView is the search-only powerpack data source built end-to-end;
// its golden proves the list→guard→pick render with a paginated, filtered search.
func powerpackSearchView() DataSourceView {
	GinkgoHelper()
	return mustView(powerpackSearchOperation())
}

// datastoreBothView is the id-optional datastore data source built end-to-end; its
// golden proves the by-id-else-search render and is reviewable against the
// hand-written data_source_datadog_datastore.go.
func datastoreBothView() DataSourceView {
	GinkgoHelper()
	return mustView(datastoreBothOperation())
}

// caseConstructorView exercises the missing-ApiInstances path end to end through
// API client resolution and the shared Configure template.
func caseConstructorView() DataSourceView {
	GinkgoHelper()
	view := DataSourceView{
		Cardinality: Singular,
		TypeName:    "case",
		UsesFmt:     true,
		GoName:      "datadogCase",
		RootModel:   "datadogCase_Model",
		Description: "Use this data source to retrieve a case.",
		SDKPackage:  "datadogV2",
		APIStruct:   "CaseManagementApi",
		APIAccessor: "GetCaseManagementApiV2",
		ByID:        true,
		Read: SDKReadView{
			Method:       "GetCase",
			ResponseType: "CaseResponse",
		},
		Models: []ModelStructView{{
			Name: "datadogCase_Model",
			Fields: []ModelFieldView{{
				GoField: "ID",
				GoType:  "types.String",
				TFName:  "id",
			}},
		}},
		State: StateView{
			ParamName: "resp",
			ParamType: "*datadogV2.CaseResponse",
		},
	}
	Expect(ApplyAPIAccessor(&view, nil)).To(Succeed())
	return view
}

// pluralFixture is the teams data source as a view.
func pluralFixture() DataSourceView {
	return DataSourceView{
		Cardinality: Plural,
		TypeName:    "teams",
		// Hand-built views must set UsesFmt themselves; the builder computes it for
		// every view it produces. This fixture's filter hash reaches fmt.Sprintf.
		UsesFmt:     true,
		GoName:      "datadogTeams",
		RootModel:   "datadogTeams_Model",
		Description: "Use this data source to retrieve information about existing teams for use in other resources.",
		SDKPackage:  "datadogV2",
		APIStruct:   "TeamsApi",
		APIAccessor: "GetTeamsApiV2",
		Read: SDKReadView{
			Method:             "ListTeams",
			Paginated:          true,
			ItemType:           "Team",
			OptionalParamsType: "ListTeamsOptionalParameters",
			Filters: []FilterParamView{
				{StateField: "FilterKeyword", ParamField: "FilterKeyword", ValueExpr: "ValueStringPointer()"},
				{StateField: "FilterMe", ParamField: "FilterMe", ValueExpr: "ValueBoolPointer()"},
			},
			HashInputs: []FilterParamView{
				{StateField: "FilterKeyword", ValueExpr: "ValueStringPointer()"},
				{StateField: "FilterMe", ValueExpr: "ValueBoolPointer()"},
			},
		},
		Models: []ModelStructView{
			{
				Name: "datadogTeams_Model",
				Fields: []ModelFieldView{
					{Comment: "Query Parameters", GoField: "FilterKeyword", GoType: "types.String", TFName: "filter_keyword"},
					{GoField: "FilterMe", GoType: "types.Bool", TFName: "filter_me"},
					{Comment: "Results", GoField: "ID", GoType: "types.String", TFName: "id"},
					{GoField: "Teams", GoType: "[]*datadogTeams_TeamModel", TFName: "teams"},
				},
			},
			{
				Name: "datadogTeams_TeamModel",
				Fields: []ModelFieldView{
					{GoField: "Description", GoType: "types.String", TFName: "description"},
					{GoField: "Handle", GoType: "types.String", TFName: "handle"},
					{GoField: "ID", GoType: "types.String", TFName: "id"},
					{GoField: "LinkCount", GoType: "types.Int64", TFName: "link_count"},
					{GoField: "Name", GoType: "types.String", TFName: "name"},
					{GoField: "Summary", GoType: "types.String", TFName: "summary"},
					{GoField: "UserCount", GoType: "types.Int64", TFName: "user_count"},
					{GoField: "HiddenModules", GoType: "types.List", TFName: "hidden_modules"},
					{GoField: "VisibleModules", GoType: "types.List", TFName: "visible_modules"},
				},
			},
		},
		Schema: SchemaView{
			Attributes: []AttrView{
				{TFName: "filter_keyword", TFType: "schema.StringAttribute", Description: "Search query. Can be team name, team handle, or email of team member.", Optional: true},
				{TFName: "filter_me", TFType: "schema.BoolAttribute", Description: "When true, only returns teams the current user belongs to.", Optional: true},
			},
			Blocks: []AttrView{
				{
					TFName:      "teams",
					Description: "List of teams",
					Computed:    true,
					IsBlock:     true,
					ListBlock:   true,
					Attributes: []AttrView{
						{TFName: "description", TFType: "schema.StringAttribute", Description: "Free-form markdown description/content for the team's homepage.", Computed: true},
						{TFName: "handle", TFType: "schema.StringAttribute", Description: "The team's handle.", Computed: true},
						{TFName: "id", TFType: "schema.StringAttribute", Description: "The team's identifier.", Computed: true},
						{TFName: "link_count", TFType: "schema.Int64Attribute", Description: "The number of links belonging to the team.", Computed: true},
						{TFName: "name", TFType: "schema.StringAttribute", Description: "The name of the team.", Computed: true},
						{TFName: "summary", TFType: "schema.StringAttribute", Description: "A brief summary of the team, derived from the `description`.", Computed: true},
						{TFName: "user_count", TFType: "schema.Int64Attribute", Description: "The number of users belonging to the team.", Computed: true},
						{TFName: "hidden_modules", TFType: "schema.ListAttribute", ElementType: "types.StringType", Description: "Collection of hidden modules for the team.", Computed: true},
						{TFName: "visible_modules", TFType: "schema.ListAttribute", ElementType: "types.StringType", Description: "Collection of visible modules for the team.", Computed: true},
					},
				},
			},
		},
		State: StateView{
			ItemStruct: "datadogTeams_TeamModel",
			ItemField:  "Teams",
			// Required, non-nullable fields are bare SDK values read in the
			// literal; optional ones are pointers, guarded so omission stays null.
			ItemFields: []StateAssignment{
				{LHS: "Handle", RHS: "types.StringValue(item.Attributes.GetHandle())"},
				{LHS: "ID", RHS: "types.StringValue(item.GetId())"},
				{LHS: "Name", RHS: "types.StringValue(item.Attributes.GetName())"},
			},
			ItemScalars: []StateAssignment{
				{Var: "description", GetterOk: "item.Attributes.GetDescriptionOk()", LHS: "r.Description", RHS: "types.StringValue(*description)"},
				{Var: "linkCount", GetterOk: "item.Attributes.GetLinkCountOk()", LHS: "r.LinkCount", RHS: "types.Int64Value(int64(*linkCount))"},
				{Var: "summary", GetterOk: "item.Attributes.GetSummaryOk()", LHS: "r.Summary", RHS: "types.StringValue(*summary)"},
				{Var: "userCount", GetterOk: "item.Attributes.GetUserCountOk()", LHS: "r.UserCount", RHS: "types.Int64Value(int64(*userCount))"},
			},
			ItemLists: []ListAssignment{
				{Kind: "primitive", ContainerKind: "list", LHS: "r.HiddenModules", GetterOk: "item.Attributes.GetHiddenModulesOk()", Var: "hiddenModules", ElementType: "types.StringType"},
				{Kind: "primitive", ContainerKind: "list", LHS: "r.VisibleModules", GetterOk: "item.Attributes.GetVisibleModulesOk()", Var: "visibleModules", ElementType: "types.StringType"},
			},
		},
	}
}

var _ = Describe("resource templates", func() {
	// Golden coverage for primitive collections whose elements need conversion or
	// validation: one of each element shape on a list, set and map, so a change to
	// the schema validators, request conversions or state conversions surfaces as a
	// reviewable diff.
	It("renders formatted, enum and set collections to gofmt-canonical golden output", func() {
		props := formattedCollectionProps()
		_, first := collectionWidgetView(props)
		_, second := collectionWidgetView(formattedCollectionProps())
		Expect(first).To(Equal(second), "render of formatted collections is non-deterministic")
		matchGolden("resource_formatted_collections.golden", []byte(first))
	})
})

// formattedCollectionProps declares one collection per supported element shape:
// cast (int32, float), parsed (uuid, date-time), SDK enum, and identity (int64,
// plain string), spread across list, set and map containers.
func formattedCollectionProps() map[string]*model.Schema {
	return map[string]*model.Schema{
		"small_ids":     arrSchema(formatted("integer", "int32")),
		"ratios":        arrSchema(formatted("number", "float")),
		"owner_ids":     uniqueArr(formatted("string", "uuid")),
		"windows":       mapOf(formatted("string", "date-time")),
		"operations":    arrSchema(stringEnum("WidgetOperation", "read", "write")),
		"operation_set": uniqueArr(stringEnum("WidgetOperation", "read", "write")),
		"by_region":     mapOf(stringEnum("WidgetOperation", "read", "write")),
		"member_ids":    uniqueArr(formatted("integer", "int64")),
		"tags":          arrSchema(formatted("string", "")),
	}
}
