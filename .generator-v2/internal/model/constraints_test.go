package model

import (
	"slices"
	"strings"
	"testing"
)

func i64(v int64) *int64     { return &v }
func f64(v float64) *float64 { return &v }

func TestCloneSchemaDeepCopiesValidationConstraints(t *testing.T) {
	orig := &Schema{
		Kind:               SchemaKindPrimitive,
		Type:               "string",
		MinLength:          i64(1),
		MaxLength:          i64(10),
		Pattern:            "^[a-z]+$",
		AdditionalPatterns: []string{"z$"},
		MinItems:           i64(2),
		MaxItems:           i64(8),
		MinProperties:      i64(3),
		MaxProperties:      i64(9),
		Minimum:            f64(0),
		Maximum:            f64(100),
		ExclusiveMinimum:   f64(1),
		ExclusiveMaximum:   f64(99),
	}
	cloned := CloneSchema(orig)
	cloned.AdditionalPatterns[0] = "changed"
	*cloned.MinLength = 99
	*cloned.MaxLength = 99
	*cloned.MinItems = 99
	*cloned.MaxItems = 99
	*cloned.MinProperties = 99
	*cloned.MaxProperties = 99
	*cloned.Minimum = 99
	*cloned.Maximum = 99
	*cloned.ExclusiveMinimum = 99
	*cloned.ExclusiveMaximum = 99

	if orig.AdditionalPatterns[0] != "z$" {
		t.Fatal("mutating CloneSchema mutated original patterns")
	}
	if *orig.MinLength != 1 || *orig.MaxLength != 10 || *orig.MinItems != 2 || *orig.MaxItems != 8 ||
		*orig.MinProperties != 3 || *orig.MaxProperties != 9 || *orig.Minimum != 0 || *orig.Maximum != 100 ||
		*orig.ExclusiveMinimum != 1 || *orig.ExclusiveMaximum != 99 {
		t.Fatalf("mutating CloneSchema mutated original pointer fields")
	}
}

func TestMergeResourceSchemaReconcilesValidationConstraints(t *testing.T) {
	group := &ResolvedGroup{
		Create: &Operation{
			Tracking: &TrackingFieldMetadata{ArtifactName: "widget"},
			RequestSchema: &Schema{
				Kind: SchemaKindObject,
				Properties: map[string]*Schema{
					"agreed": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(2),
						MaxLength: i64(20),
						Pattern:   "^[a-z]+$",
					},
					"widened_str": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(3),
						MaxLength: i64(10),
						Pattern:   "^[a-z]+$",
					},
					"widened_num": {
						Kind:             SchemaKindPrimitive,
						Type:             "number",
						ExclusiveMinimum: f64(0),
						Maximum:          f64(50),
					},
					"widened_list": {
						Kind:     SchemaKindArray,
						MinItems: i64(2),
						MaxItems: i64(5),
						Items:    &Schema{Kind: SchemaKindPrimitive, Type: "string"},
					},
					"widened_map": {
						Kind:          SchemaKindMap,
						MinProperties: i64(1),
						Items:         &Schema{Kind: SchemaKindPrimitive, Type: "string"},
					},
					"create_only": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(4),
					},
				},
			},
		},
		Update: &Operation{
			RequestSchema: &Schema{
				Kind: SchemaKindObject,
				Properties: map[string]*Schema{
					"agreed": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(2),
						MaxLength: i64(20),
						Pattern:   "^[a-z]+$",
					},
					"widened_str": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(1),
						MaxLength: i64(30),
						Pattern:   "^[a-z0-9]+$",
					},
					"widened_num": {
						Kind:    SchemaKindPrimitive,
						Type:    "number",
						Minimum: f64(0),
						Maximum: f64(100),
					},
					"widened_list": {
						Kind:     SchemaKindArray,
						MinItems: i64(1),
						// MaxItems omitted on update -> widens to nil (unbounded)
						Items: &Schema{Kind: SchemaKindPrimitive, Type: "string"},
					},
					"widened_map": {
						Kind: SchemaKindMap,
						// MinProperties omitted on update -> widens to nil (unbounded)
						Items: &Schema{Kind: SchemaKindPrimitive, Type: "string"},
					},
				},
			},
		},
		Read: &Operation{
			ResponseSchema: &Schema{
				Kind: SchemaKindObject,
				Properties: map[string]*Schema{
					"agreed": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(99), // Read constraint must be ignored
					},
					"read_only": {
						Kind:      SchemaKindPrimitive,
						Type:      "string",
						MinLength: i64(5),
						Pattern:   "^[0-9]+$",
					},
				},
			},
		},
	}

	merged, diags, err := MergeResourceSchema(group)
	if err != nil {
		t.Fatalf("MergeResourceSchema: %v", err)
	}

	agreed := merged.Properties["agreed"]
	if *agreed.MinLength != 2 || *agreed.MaxLength != 20 || agreed.Pattern != "^[a-z]+$" {
		t.Errorf("agreed = (%v, %v, %q), want (2, 20, ^[a-z]+$)", agreed.MinLength, agreed.MaxLength, agreed.Pattern)
	}

	readOnly := merged.Properties["read_only"]
	if readOnly.MinLength != nil || readOnly.MaxLength != nil || readOnly.Pattern != "" {
		t.Errorf("read_only should ignore Read constraints, got (%v, %v, %q)", readOnly.MinLength, readOnly.MaxLength, readOnly.Pattern)
	}

	createOnly := merged.Properties["create_only"]
	if createOnly.MinLength == nil || *createOnly.MinLength != 4 {
		t.Errorf("create_only.MinLength = %v, want 4", createOnly.MinLength)
	}

	wStr := merged.Properties["widened_str"]
	if *wStr.MinLength != 1 || *wStr.MaxLength != 30 || wStr.Pattern != "" {
		t.Errorf("widened_str = (%v, %v, %q), want (1, 30, \"\")", wStr.MinLength, wStr.MaxLength, wStr.Pattern)
	}

	wNum := merged.Properties["widened_num"]
	if wNum.ExclusiveMinimum != nil || wNum.Minimum == nil || *wNum.Minimum != 0 || wNum.Maximum == nil || *wNum.Maximum != 100 {
		t.Errorf("widened_num = (min=%v exMin=%v max=%v), want (min=0, exMin=nil, max=100)", wNum.Minimum, wNum.ExclusiveMinimum, wNum.Maximum)
	}

	wList := merged.Properties["widened_list"]
	if wList.MinItems == nil || *wList.MinItems != 1 || wList.MaxItems != nil {
		t.Errorf("widened_list = (min=%v max=%v), want (1, nil)", wList.MinItems, wList.MaxItems)
	}

	wMap := merged.Properties["widened_map"]
	if wMap.MinProperties != nil {
		t.Errorf("widened_map.MinProperties = %v, want nil", wMap.MinProperties)
	}

	// Expect one info diagnostic for each of the 4 disagreed paths, and none for agreed/read_only/create_only.
	var constraintDiags []string
	for _, d := range diags {
		if strings.Contains(d.Message, "validation constraint difference") {
			if d.Severity != SeverityInfo {
				t.Errorf("expected SeverityInfo diagnostic, got %v: %s", d.Severity, d.Message)
			}
			constraintDiags = append(constraintDiags, d.Message)
		}
	}
	if len(constraintDiags) != 4 {
		t.Errorf("got %d constraint diagnostics %v, want 4", len(constraintDiags), constraintDiags)
	}
}

func TestBuildPrimitiveValidators(t *testing.T) {
	t.Run("string UTF8Length and valid RE2 pattern", func(t *testing.T) {
		specs, diags := BuildPrimitiveValidators(&Schema{
			Kind:      SchemaKindPrimitive,
			Type:      "string",
			MinLength: i64(1),
			MaxLength: i64(64),
			Pattern:   `^[a-z0-9-]+$`,
		}, "resource.name")
		if len(diags) != 0 {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		want := []ValidatorSpec{
			{Name: "stringvalidator.UTF8LengthBetween", Args: []string{"1", "64"}},
			{Name: "stringvalidator.RegexMatches", Args: []string{`regexp.MustCompile("^[a-z0-9-]+$")`, `""`}},
		}
		if !slices.EqualFunc(specs, want, validatorSpecEqual) {
			t.Errorf("specs = %+v, want %+v", specs, want)
		}
	})

	t.Run("string non-RE2 pattern skipped with warning", func(t *testing.T) {
		specs, diags := BuildPrimitiveValidators(&Schema{
			Kind:      SchemaKindPrimitive,
			Type:      "string",
			MinLength: i64(3),
			Pattern:   `^(?=.*[A-Z]).+$`, // lookahead not supported by RE2
		}, "resource.password")
		if len(specs) != 1 || specs[0].Name != "stringvalidator.UTF8LengthAtLeast" {
			t.Errorf("expected only UTF8LengthAtLeast, got %+v", specs)
		}
		if len(diags) != 1 || diags[0].Severity != SeverityWarning || !strings.Contains(diags[0].Message, "not valid RE2") {
			t.Errorf("expected 1 RE2 warning diagnostic, got %+v", diags)
		}
	})

	t.Run("skips redundant checks on enum, uuid, and date-time", func(t *testing.T) {
		for _, tc := range []*Schema{
			{Kind: SchemaKindPrimitive, Type: "string", Enum: []string{"a", "b"}, MinLength: i64(1), Pattern: "^[a-z]$"},
			{Kind: SchemaKindPrimitive, Type: "string", Format: "uuid", MinLength: i64(36), MaxLength: i64(36)},
			{Kind: SchemaKindPrimitive, Type: "string", Format: "date-time", MinLength: i64(20)},
			{Kind: SchemaKindPrimitive, Type: "integer", Enum: []string{"1", "2"}, Minimum: f64(1), Maximum: f64(2)},
		} {
			specs, diags := BuildPrimitiveValidators(tc, "resource.x")
			if len(specs) != 0 || len(diags) != 0 {
				t.Errorf("expected no validators for %+v, got specs=%+v diags=%+v", tc, specs, diags)
			}
		}
	})

	t.Run("integer inclusive and exclusive bounds", func(t *testing.T) {
		specs, diags := BuildPrimitiveValidators(&Schema{
			Kind:             SchemaKindPrimitive,
			Type:             "integer",
			ExclusiveMinimum: f64(0),
			ExclusiveMaximum: f64(10),
		}, "resource.count")
		if len(diags) != 0 {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		want := []ValidatorSpec{{Name: "int64validator.Between", Args: []string{"1", "9"}}}
		if !slices.EqualFunc(specs, want, validatorSpecEqual) {
			t.Errorf("specs = %+v, want %+v", specs, want)
		}
	})

	t.Run("float64 inclusive and exclusive bounds", func(t *testing.T) {
		specs, diags := BuildPrimitiveValidators(&Schema{
			Kind:             SchemaKindPrimitive,
			Type:             "number",
			ExclusiveMinimum: f64(0),
			Maximum:          f64(100),
		}, "resource.ratio")
		if len(diags) != 0 {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		want := []ValidatorSpec{
			{Name: "validators.Float64GreaterThan", Args: []string{"0"}},
			{Name: "float64validator.AtMost", Args: []string{"100"}},
		}
		if !slices.EqualFunc(specs, want, validatorSpecEqual) {
			t.Errorf("specs = %+v, want %+v", specs, want)
		}

		specs2, diags2 := BuildPrimitiveValidators(&Schema{
			Kind:    SchemaKindPrimitive,
			Type:    "number",
			Minimum: f64(0.5),
			Maximum: f64(9.5),
		}, "resource.score")
		if len(diags2) != 0 {
			t.Fatalf("unexpected diagnostics: %v", diags2)
		}
		want2 := []ValidatorSpec{{Name: "float64validator.Between", Args: []string{"0.5", "9.5"}}}
		if !slices.EqualFunc(specs2, want2, validatorSpecEqual) {
			t.Errorf("specs2 = %+v, want %+v", specs2, want2)
		}
	})

	t.Run("contradictory bounds emit warning and skip", func(t *testing.T) {
		specs, diags := BuildPrimitiveValidators(&Schema{
			Kind:      SchemaKindPrimitive,
			Type:      "string",
			MinLength: i64(10),
			MaxLength: i64(5),
		}, "resource.bad")
		if len(specs) != 0 || len(diags) != 1 || diags[0].Severity != SeverityWarning {
			t.Errorf("expected empty specs and 1 warning, got specs=%+v diags=%+v", specs, diags)
		}
	})
}

func TestBuildResourceTreeEmitsCollectionAndElementValidatorsAndSkipsComputedOnly(t *testing.T) {
	reqProv := &SchemaProvenance{InRequest: true, InResponse: true}
	respOnlyProv := &SchemaProvenance{InResponse: true}

	merged := &Schema{
		Kind:       SchemaKindObject,
		Provenance: reqProv,
		Properties: map[string]*Schema{
			"tags": {
				Kind:        SchemaKindArray,
				UniqueItems: true,
				MinItems:    i64(1),
				MaxItems:    i64(5),
				Provenance:  reqProv,
				Items: &Schema{
					Kind:       SchemaKindPrimitive,
					Type:       "string",
					MinLength:  i64(2),
					Pattern:    `^[a-z]+$`,
					Provenance: reqProv,
				},
			},
			"scores": {
				Kind:          SchemaKindMap,
				MinProperties: i64(1),
				Provenance:    reqProv,
				Items: &Schema{
					Kind:             SchemaKindPrimitive,
					Type:             "number",
					ExclusiveMinimum: f64(0),
					ExclusiveMaximum: f64(1),
					Provenance:       reqProv,
				},
			},
			"computed_only": {
				Kind:       SchemaKindPrimitive,
				Type:       "string",
				MinLength:  i64(5),
				Pattern:    `^[a-z]+$`,
				Provenance: respOnlyProv,
			},
		},
	}

	tree, diags, err := BuildResourceTree(merged, false)
	if err != nil {
		t.Fatalf("BuildResourceTree: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	byPath := map[string]*Attribute{}
	for _, a := range tree.Attributes {
		byPath[a.Path] = a
	}

	if got := byPath["resource.computed_only"].Validators; len(got) != 0 {
		t.Errorf("computed_only must have no validators, got %+v", got)
	}

	tagsWant := []ValidatorSpec{
		{Name: "setvalidator.SizeBetween", Args: []string{"1", "5"}},
		{Name: "setvalidator.ValueStringsAre", Args: []string{
			"stringvalidator.UTF8LengthAtLeast(2)",
			`stringvalidator.RegexMatches(regexp.MustCompile("^[a-z]+$"), "")`,
		}},
	}
	if !slices.EqualFunc(byPath["resource.tags"].Validators, tagsWant, validatorSpecEqual) {
		t.Errorf("tags validators = %+v, want %+v", byPath["resource.tags"].Validators, tagsWant)
	}

	scoresWant := []ValidatorSpec{
		{Name: "mapvalidator.SizeAtLeast", Args: []string{"1"}},
		{Name: "mapvalidator.ValueFloat64sAre", Args: []string{
			"validators.Float64GreaterThan(0)",
			"validators.Float64LessThan(1)",
		}},
	}
	if !slices.EqualFunc(byPath["resource.scores"].Validators, scoresWant, validatorSpecEqual) {
		t.Errorf("scores validators = %+v, want %+v", byPath["resource.scores"].Validators, scoresWant)
	}
}

func TestIntersectValidationPatterns(t *testing.T) {
	branch := &Schema{Kind: SchemaKindPrimitive, Type: "string", Pattern: "^a"}
	outer := &Schema{Kind: SchemaKindPrimitive, Type: "string", Pattern: "z$"}
	merged := MergeNormalizedSchemas(CloneSchema(branch), outer)
	// Repeating a restriction must not add duplicate validators.
	IntersectValidationConstraints(merged, branch)
	want := []ValidatorSpec{
		{Name: "stringvalidator.RegexMatches", Args: []string{`regexp.MustCompile("^a")`, `""`}},
		{Name: "stringvalidator.RegexMatches", Args: []string{`regexp.MustCompile("z$")`, `""`}},
	}
	got, diags := BuildPrimitiveValidators(merged, "request.name")
	if !slices.EqualFunc(got, want, validatorSpecEqual) || len(diags) != 0 {
		t.Fatalf("validators=%+v diagnostics=%+v, want %+v", got, diags, want)
	}
	if branch.Pattern != "^a" || len(branch.AdditionalPatterns) != 0 || outer.Pattern != "z$" {
		t.Fatal("intersection mutated an independent input")
	}
	clone := CloneSchema(merged)
	clone.AdditionalPatterns[0] = "changed"
	if merged.AdditionalPatterns[0] != "z$" {
		t.Fatal("composed patterns share storage with their clone")
	}
}

func TestReconcileComposedValidationPatterns(t *testing.T) {
	for _, tc := range []struct {
		name           string
		create, update *Schema
		want           []string
		info           bool
	}{
		{"same constraints in different order",
			&Schema{Pattern: "^a", AdditionalPatterns: []string{"z$"}},
			&Schema{Pattern: "z$", AdditionalPatterns: []string{"^a"}}, []string{"^a", "z$"}, false},
		{"retain common constraints when widening",
			&Schema{Pattern: "^a", AdditionalPatterns: []string{"z$"}},
			&Schema{Pattern: "^a", AdditionalPatterns: []string{"b$"}}, []string{"^a"}, true},
		{"different constraints widen to unbounded",
			&Schema{Pattern: "^a"}, &Schema{Pattern: "z$"}, nil, true},
		{"one unconstrained writable role",
			&Schema{Pattern: "^a", AdditionalPatterns: []string{"z$"}}, &Schema{}, nil, true},
		{"create only preserves all constraints",
			&Schema{Pattern: "^a", AdditionalPatterns: []string{"z$"}}, nil, []string{"^a", "z$"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := &Schema{Kind: SchemaKindPrimitive, Type: "string"}
			m := &resourceMerger{}
			m.reconcileValidationConstraints(out, tc.create, tc.update, "name")
			if got := validationPatterns(out); !slices.Equal(got, tc.want) {
				t.Fatalf("patterns=%v, want %v", got, tc.want)
			}
			if (len(m.diagnostics) > 0) != tc.info {
				t.Fatalf("diagnostics=%+v, want info=%v", m.diagnostics, tc.info)
			}
			if len(out.AdditionalPatterns) > 0 {
				out.AdditionalPatterns[0] = "changed"
				if tc.create.AdditionalPatterns[0] != "z$" {
					t.Fatal("copied patterns alias create schema")
				}
			}
		})
	}
}

func TestComposedValidationPatternsSkipUnsupportedIndividually(t *testing.T) {
	s := &Schema{Kind: SchemaKindPrimitive, Type: "string", Pattern: "^a", AdditionalPatterns: []string{"(?=z)", "z$"}}
	specs, diags := BuildPrimitiveValidators(s, "request.name")
	if len(specs) != 2 || len(diags) != 1 || diags[0].Severity != SeverityWarning || !strings.Contains(diags[0].Message, "request.name") {
		t.Fatalf("validators=%+v diagnostics=%+v", specs, diags)
	}
}

func validatorSpecEqual(a, b ValidatorSpec) bool {
	return a.Name == b.Name && slices.Equal(a.Args, b.Args)
}
