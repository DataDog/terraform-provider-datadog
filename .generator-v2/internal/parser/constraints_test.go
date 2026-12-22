package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

func loadInlineSpec(t *testing.T, yamlContent string) *model.Spec {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(path, []byte(yamlContent), 0o600); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	spec, err := LoadSpec(path)
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	return spec
}

func TestNormalizeSchemasCapturesValidationConstraints(t *testing.T) {
	spec := loadInlineSpec(t, `openapi: 3.0.0
info:
  title: Constraints
  version: "1.0"
tags:
  - name: Widgets
    x-datadog-tf-generator:
      widget:
        resource:
          artifact_name: widget
          group:
            create: CreateWidget
            read: GetWidget
            delete: DeleteWidget
paths:
  /api/v2/widgets:
    post:
      operationId: CreateWidget
      tags: [Widgets]
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/WidgetRequest'
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/WidgetResponse'
  /api/v2/widgets/{id}:
    get:
      operationId: GetWidget
      tags: [Widgets]
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/WidgetResponse'
    delete:
      operationId: DeleteWidget
      tags: [Widgets]
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "204":
          description: deleted
components:
  schemas:
    BaseName:
      type: string
      minLength: 2
      maxLength: 50
    StringTags:
      type: array
      items:
        type: string
    IntTags:
      type: array
      minItems: 4
      items:
        type: integer
    WidgetRequest:
      type: object
      properties:
        name:
          type: string
          minLength: 1
          maxLength: 64
          pattern: '^[a-z0-9-]+$'
        count:
          type: integer
          minimum: 1
          maximum: 100
        ratio:
          type: number
          minimum: 0
          exclusiveMinimum: true
          maximum: 1
          exclusiveMaximum: true
        inclusive_ratio:
          type: number
          minimum: 0
          exclusiveMinimum: false
          maximum: 100
          exclusiveMaximum: false
        tags:
          type: array
          minItems: 1
          maxItems: 10
          items:
            type: string
            minLength: 1
            maxLength: 32
        labels:
          type: object
          minProperties: 1
          maxProperties: 5
          additionalProperties:
            type: string
            pattern: '^[a-z]+$'
        tightened_name:
          allOf:
            - $ref: '#/components/schemas/BaseName'
          minLength: 5
          maxLength: 20
          pattern: '^[a-z]+$'
        composed_patterns:
          allOf:
            - type: string
              pattern: '^a'
          pattern: 'z$'
        union_patterns:
          pattern: 'z$'
          oneOf:
            - type: string
              pattern: '^a'
            - type: integer
        union_tags:
          minItems: 2
          oneOf:
            - $ref: '#/components/schemas/StringTags'
            - $ref: '#/components/schemas/IntTags'
    WidgetResponse:
      type: object
      properties:
        id:
          type: string
`)

	var createOp *model.Operation
	for _, op := range spec.Operations {
		if op.OperationId == "CreateWidget" && !op.Synthetic {
			createOp = op
			break
		}
	}
	if createOp == nil || createOp.RequestSchema == nil {
		t.Fatalf("CreateWidget request schema not normalized")
	}
	props := createOp.RequestSchema.Properties

	name := props["name"]
	if name.MinLength == nil || *name.MinLength != 1 || name.MaxLength == nil || *name.MaxLength != 64 || name.Pattern != "^[a-z0-9-]+$" {
		t.Errorf("name constraints = (min=%v max=%v pattern=%q), want (1, 64, ^[a-z0-9-]+$)", name.MinLength, name.MaxLength, name.Pattern)
	}

	count := props["count"]
	if count.Minimum == nil || *count.Minimum != 1 || count.Maximum == nil || *count.Maximum != 100 {
		t.Errorf("count bounds = (min=%v max=%v), want (1, 100)", count.Minimum, count.Maximum)
	}

	ratio := props["ratio"]
	if ratio.Minimum != nil || ratio.Maximum != nil {
		t.Errorf("OAS 3.0 exclusive ratio should clear inclusive bounds, got min=%v max=%v", ratio.Minimum, ratio.Maximum)
	}
	if ratio.ExclusiveMinimum == nil || *ratio.ExclusiveMinimum != 0 || ratio.ExclusiveMaximum == nil || *ratio.ExclusiveMaximum != 1 {
		t.Errorf("ratio exclusive bounds = (exMin=%v exMax=%v), want (0, 1)", ratio.ExclusiveMinimum, ratio.ExclusiveMaximum)
	}

	incRatio := props["inclusive_ratio"]
	if incRatio.ExclusiveMinimum != nil || incRatio.ExclusiveMaximum != nil {
		t.Errorf("exclusiveMinimum/Maximum: false should not set exclusive bounds")
	}
	if incRatio.Minimum == nil || *incRatio.Minimum != 0 || incRatio.Maximum == nil || *incRatio.Maximum != 100 {
		t.Errorf("inclusive_ratio bounds = (min=%v max=%v), want (0, 100)", incRatio.Minimum, incRatio.Maximum)
	}

	tags := props["tags"]
	if tags.MinItems == nil || *tags.MinItems != 1 || tags.MaxItems == nil || *tags.MaxItems != 10 {
		t.Errorf("tags size = (min=%v max=%v), want (1, 10)", tags.MinItems, tags.MaxItems)
	}
	if tags.Items == nil || tags.Items.MinLength == nil || *tags.Items.MinLength != 1 || tags.Items.MaxLength == nil || *tags.Items.MaxLength != 32 {
		t.Errorf("tags.Items length = (min=%v max=%v), want (1, 32)", tags.Items.MinLength, tags.Items.MaxLength)
	}

	labels := props["labels"]
	if labels.MinProperties == nil || *labels.MinProperties != 1 || labels.MaxProperties == nil || *labels.MaxProperties != 5 {
		t.Errorf("labels size = (min=%v max=%v), want (1, 5)", labels.MinProperties, labels.MaxProperties)
	}
	if labels.Items == nil || labels.Items.Pattern != "^[a-z]+$" {
		t.Errorf("labels.Items pattern = %q, want ^[a-z]+$", labels.Items.Pattern)
	}

	tight := props["tightened_name"]
	if tight.MinLength == nil || *tight.MinLength != 5 || tight.MaxLength == nil || *tight.MaxLength != 20 || tight.Pattern != "^[a-z]+$" {
		t.Errorf("allOf tightened_name = (min=%v max=%v pattern=%q), want (5, 20, ^[a-z]+$)", tight.MinLength, tight.MaxLength, tight.Pattern)
	}

	checkPatterns := func(s *model.Schema) {
		t.Helper()
		specs, diags := model.BuildPrimitiveValidators(s, "request.name")
		if len(specs) != 2 || len(diags) != 0 || specs[0].Args[0] != `regexp.MustCompile("^a")` || specs[1].Args[0] != `regexp.MustCompile("z$")` {
			t.Fatalf("composed pattern validators=%+v diagnostics=%+v", specs, diags)
		}
	}
	checkPatterns(props["composed_patterns"])
	unionPatterns := props["union_patterns"]
	if unionPatterns.OneOf == nil {
		t.Fatal("union_patterns was not normalized")
	}
	foundString := false
	for _, variant := range unionPatterns.OneOf.Variants {
		if variant.Schema.Type == "string" {
			foundString = true
			checkPatterns(variant.Schema)
		}
	}
	if !foundString {
		t.Fatal("union_patterns lost string alternative")
	}

	unionTags := props["union_tags"]
	if unionTags.Kind != model.SchemaKindOneOf || unionTags.OneOf == nil || len(unionTags.OneOf.Variants) != 2 {
		t.Fatalf("union_tags expected 2 oneOf variants, got %+v", unionTags)
	}
	for _, v := range unionTags.OneOf.Variants {
		if v.Schema.MinItems == nil {
			t.Errorf("variant %q missing propagated minItems", v.TFName)
			continue
		}
		if v.Schema.Items.Type == "string" && *v.Schema.MinItems != 2 {
			t.Errorf("string-array variant minItems = %d, want 2", *v.Schema.MinItems)
		}
		if v.Schema.Items.Type == "integer" && *v.Schema.MinItems != 4 {
			t.Errorf("int-array variant minItems = %d, want 4 (tightened from 2 and 4)", *v.Schema.MinItems)
		}
	}
}

func TestNormalizeSchemasOAS31NumericExclusiveBounds(t *testing.T) {
	spec := loadInlineSpec(t, `openapi: 3.1.0
info:
  title: OAS31
  version: "1.0"
tags:
  - name: Widgets
    x-datadog-tf-generator:
      widget:
        resource:
          artifact_name: widget
          group:
            create: CreateWidget
            read: GetWidget
            delete: DeleteWidget
paths:
  /api/v2/widgets:
    post:
      operationId: CreateWidget
      tags: [Widgets]
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                score:
                  type: number
                  exclusiveMinimum: 0.5
                  exclusiveMaximum: 9.5
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: object
                properties:
                  id:
                    type: string
  /api/v2/widgets/{id}:
    get:
      operationId: GetWidget
      tags: [Widgets]
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: object
                properties:
                  id:
                    type: string
    delete:
      operationId: DeleteWidget
      tags: [Widgets]
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "204":
          description: deleted
`)

	var createOp *model.Operation
	for _, op := range spec.Operations {
		if op.OperationId == "CreateWidget" && !op.Synthetic {
			createOp = op
			break
		}
	}
	score := createOp.RequestSchema.Properties["score"]
	if score.ExclusiveMinimum == nil || *score.ExclusiveMinimum != 0.5 {
		t.Errorf("OAS 3.1 ExclusiveMinimum = %v, want 0.5", score.ExclusiveMinimum)
	}
	if score.ExclusiveMaximum == nil || *score.ExclusiveMaximum != 9.5 {
		t.Errorf("OAS 3.1 ExclusiveMaximum = %v, want 9.5", score.ExclusiveMaximum)
	}
}
