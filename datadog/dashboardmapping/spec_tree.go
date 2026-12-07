package dashboardmapping

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
)

// SpecTreeRecord is one HCL path in the dashboard schema, with every exported
// FieldSpec attribute except Children, which becomes the path. Description is
// kept as a hash so that wording changes show up without filling the diff.
type SpecTreeRecord struct {
	Path  string            `json:"path"`
	Attrs map[string]string `json:"attrs"`
}

// SpecTree returns the FieldSpec declarations behind the dashboard schema as
// one record per HCL path, sorted by path. scripts/dashboard-terraform-sync/spectree
// prints it so that two commits can be compared.
//
// It reads FieldSpec with reflection, so it also lists attributes added after
// it was written, and it keeps compiling when copied into older commits.
// Nested widget lists (group_definition.widget and
// split_graph_definition.source_widget_definition) repeat other widgets, so
// they are recorded as references and not expanded.
func SpecTree() []SpecTreeRecord {
	var out []SpecTreeRecord
	walkSpecTree(&out, "dashboard", DashboardTopLevelFields)

	out = append(out, SpecTreeRecord{Path: "widget.id", Attrs: map[string]string{"Type": "int", "Computed": "true"}})
	out = append(out, SpecTreeRecord{Path: "widget.widget_layout", Attrs: map[string]string{"Type": "block"}})
	walkSpecTree(&out, "widget.widget_layout", widgetLayoutFieldSpecs)

	for _, spec := range allWidgetSpecs {
		path := "widget." + spec.HCLKey
		out = append(out, SpecTreeRecord{Path: path, Attrs: map[string]string{
			"Type":        "widget",
			"JSONType":    spec.JSONType,
			"Description": hashText(spec.Description),
		}})
		walkSpecTree(&out, path, CommonWidgetFields)
		walkSpecTree(&out, path, spec.Fields)
		switch spec.HCLKey {
		case "group_definition":
			out = append(out, SpecTreeRecord{Path: path + ".widget", Attrs: map[string]string{"Ref": "widget"}})
		case "split_graph_definition":
			out = append(out, SpecTreeRecord{Path: path + ".source_widget_definition", Attrs: map[string]string{"Ref": "widget"}})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func walkSpecTree(out *[]SpecTreeRecord, parent string, fields []FieldSpec) {
	for _, f := range fields {
		path := parent + "." + f.HCLKey
		*out = append(*out, SpecTreeRecord{Path: path, Attrs: fieldSpecAttrs(f)})
		walkSpecTree(out, path, f.Children)
	}
}

// fieldSpecAttrs lists every exported FieldSpec field that isn't its zero value.
func fieldSpecAttrs(f FieldSpec) map[string]string {
	attrs := map[string]string{}
	v := reflect.ValueOf(f)
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() || sf.Name == "Children" || sf.Name == "HCLKey" {
			continue
		}
		fv := v.Field(i)
		if fv.IsZero() {
			continue
		}
		switch {
		case sf.Name == "Description":
			// The hash is what the diff compares; Doc is the text the PR
			// description shows next to each field.
			attrs[sf.Name] = hashText(fv.String())
			attrs["Doc"] = fv.String()
		case sf.Name == "Type":
			attrs[sf.Name] = fieldTypeName(fv.Int())
		case fv.Kind() == reflect.Pointer:
			attrs[sf.Name] = jsonText(fv.Elem().Interface())
		default:
			attrs[sf.Name] = jsonText(fv.Interface())
		}
	}
	if _, ok := attrs["Type"]; !ok {
		attrs["Type"] = fieldTypeName(int64(f.Type)) // TypeString is the zero value
	}
	return attrs
}

// fieldTypeName names FieldType values without depending on the constants'
// order beyond what the type declaration documents.
func fieldTypeName(t int64) string {
	names := []string{"string", "bool", "int", "float", "string_list", "int_list", "block", "block_list", "one_of", "json"}
	if t >= 0 && int(t) < len(names) {
		return names[t]
	}
	return "type_" + jsonText(t)
}

func jsonText(v interface{}) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "unprintable"
	}
	return strings.TrimSpace(string(data))
}

func hashText(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}
