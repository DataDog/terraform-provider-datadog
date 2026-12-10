// Command dashboard-terraform-sync compares the dashboard widget schemas in the Datadog
// v1 OpenAPI spec with the FieldSpec engine in datadog/dashboardmapping.
//
// It sorts every gap by kind. With -apply it writes the simple ones itself:
// new enum values; new string, bool, number and string-list fields; and nested
// blocks that the engine already maps elsewhere with a shared FieldSpec. It
// lists everything else for Claude (design choices) or for a person (breaking
// or unclear changes). It never calls an LLM.
//
// It also splits the work into small PRs, listed under "prs" in the JSON
// report: one per widget for the changes it writes, and one per gap that needs
// a design choice. With -pr, it applies and reports only that PR.
//
// Usage:
//
//	go run ./scripts/dashboard-terraform-sync [-spec <path or URL>] [-pr <id>] [-apply] [-json gaps.json] [-report report.md]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	dm "github.com/terraform-providers/terraform-provider-datadog/datadog/dashboardmapping"
)

// defaultSpecURL is the public v1 spec on the API client's master branch. When
// it can't be downloaded (Bits Code sessions can't reach
// raw.githubusercontent.com), the script tries specFallbacks in order: the same
// file from a git clone of master, then from the API client version pinned in
// go.mod. Vars so tests can swap them.
var (
	defaultSpecURL = "https://raw.githubusercontent.com/DataDog/datadog-api-client-go/master/.generator/schemas/v1/openapi.yaml"
	specFallbacks  = []func() (path, from string, err error){gitMasterSpec, pinnedModuleSpec}
)

const (
	apiClientModule = "github.com/DataDog/datadog-api-client-go/v2"
	apiClientRepo   = "https://github.com/DataDog/datadog-api-client-go"
	specPathInRepo  = ".generator/schemas/v1/openapi.yaml"
)

// Gap kinds. The script writes the first three, Claude handles the next four,
// a person handles needs-person, and notes need no action.
const (
	kindSimpleField = "simple-field"
	kindEnumValue   = "enum-value"
	kindSharedBlock = "shared-block"
	kindNewWidget   = "new-widget"
	kindNestedField = "nested-field"
	kindEitherOr    = "either-or"
	kindFreeForm    = "free-form"
	kindNeedsPerson = "needs-person"
	kindNote        = "note"
)

var scriptKinds = map[string]bool{kindSimpleField: true, kindEnumValue: true, kindSharedBlock: true}
var claudeKinds = map[string]bool{kindNewWidget: true, kindNestedField: true, kindEitherOr: true, kindFreeForm: true}

// Gap is one difference between the spec and the engine.
type Gap struct {
	Kind      string   `json:"kind"`
	Widget    string   `json:"widget"`
	Path      string   `json:"path"`
	Schema    string   `json:"schema"`
	Detail    string   `json:"detail"`
	Values    []string `json:"values,omitempty"`
	Flags     []string `json:"flags,omitempty"`
	Applied   bool     `json:"applied"`
	Placement string   `json:"placement,omitempty"`
	PR        string   `json:"pr,omitempty"` // id of the PR that handles the gap

	loc         *location // simple gaps: where the script writes it; nil when it can't
	dup         bool      // the same edit as another widget's gap, so it's written once
	fieldText   string    // simple fields: the FieldSpec literal to insert
	parentKeys  []string  // HCL keys next to the missing field, used to find its source
	widgetHCL   string    // widget definition block, e.g. "scatterplot_definition"
	widgetLevel bool      // the field belongs directly to the widget definition
	fieldHCLKey string    // enum gaps: the field whose ValidValues change
	oldValues   []string  // enum gaps: the current ValidValues
	propSchema  string    // nested gaps: the schema of the missing block
	jsonKey     string    // nested gaps: the missing JSON key
	reuseHCLKey string    // shared blocks: HCL key of the FieldSpec to reuse
}

// Report is what -json writes. The runners read it to decide what to do next.
// With -pr, Gaps and PRs hold only that PR.
type Report struct {
	Spec    string         `json:"spec"`
	PR      string         `json:"pr,omitempty"`
	Gaps    []*Gap         `json:"gaps"`
	PRs     []*PR          `json:"prs"`
	Counts  map[string]int `json:"counts"`
	Skipped map[string]int `json:"skipped"`
}

// PR is one draft PR's worth of work. The script's changes go in one PR per
// widget, except that widgets whose changes edit the same FieldSpec list share
// a PR, so two PRs never edit the same lines. Each gap that needs a design
// choice, or that the script can't place, gets a PR of its own.
type PR struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"` // "script" or "design"
	Widgets []string `json:"widgets"`
	Path    string   `json:"path,omitempty"` // design PRs: the gap's JSON path
	Branch  string   `json:"branch"`
	Title   string   `json:"title"`
	Gaps    int      `json:"gaps"`

	gaps []*Gap
}

const (
	// The title prefix also covers datadog_dashboard: both resources run on
	// the same engine.
	titlePrefix  = "[datadog_dashboard_v2] "
	branchPrefix = "dashboard-terraform-sync/"
)

func main() {
	specSrc := flag.String("spec", defaultSpecURL, "path or URL of the v1 OpenAPI spec")
	apply := flag.Bool("apply", false, "write the simple gaps into the FieldSpec source")
	prID := flag.String("pr", "", "limit -apply, -json and -report to one PR from the prs list")
	jsonOut := flag.String("json", "", "write the gap list as JSON to this file")
	reportOut := flag.String("report", "", "write a Markdown summary (the PR description) to this file")
	knownPath := flag.String("known", "scripts/dashboard-terraform-sync/known_differences.yaml", "JSON paths to skip, with the reason")
	srcDir := flag.String("src", "datadog/dashboardmapping", "FieldSpec source directory")
	flag.Parse()

	doc, specUsed, err := loadSpec(*specSrc)
	if err != nil {
		log.Fatalf("load spec: %v", err)
	}
	known, err := loadKnown(*knownPath)
	if err != nil {
		log.Fatalf("load %s: %v", *knownPath, err)
	}

	w := &walker{doc: doc, known: known, skipped: map[string]int{}, seen: map[string]bool{}, blocks: map[string]string{}}
	w.compareWidgets()
	w.findSharedBlocks()

	ix, err := indexSource(*srcDir)
	if err != nil {
		log.Fatalf("index %s: %v", *srcDir, err)
	}
	rep := &Report{Spec: specUsed, Gaps: w.gaps, PRs: planPRs(w.gaps, ix), Counts: map[string]int{}, Skipped: w.skipped}
	if *prID != "" {
		pr := findPR(rep.PRs, *prID)
		if pr == nil {
			log.Fatalf("no PR with id %q; run without -pr for the list", *prID)
		}
		rep.PR, rep.PRs, rep.Gaps = pr.ID, []*PR{pr}, pr.gaps
	}

	if *apply {
		if err := applyGaps(ix, rep.Gaps); err != nil {
			log.Fatalf("write source: %v", err)
		}
	}

	for _, g := range rep.Gaps {
		rep.Counts[g.Kind]++
		if g.Applied {
			rep.Counts["applied"]++
		}
	}
	if *jsonOut != "" {
		data, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o600); err != nil {
			log.Fatal(err)
		}
	}
	md := markdown(rep, *apply)
	if *reportOut != "" {
		if err := os.WriteFile(*reportOut, []byte(md), 0o600); err != nil {
			log.Fatal(err)
		}
	} else {
		fmt.Print(md)
	}
}

// ---------------------------------------------------------------------------
// Spec reading
// ---------------------------------------------------------------------------

type specDoc struct {
	schemas map[string]interface{}
}

// loadSpec reads the spec from src. If src is the default URL and the download
// fails, it tries specFallbacks in order. It returns the URL or file it read,
// which the report names.
func loadSpec(src string) (*specDoc, string, error) {
	doc, err := readSpec(src)
	if err == nil || src != defaultSpecURL {
		return doc, src, err
	}
	errs := []string{err.Error()}
	for _, fallback := range specFallbacks {
		path, from, ferr := fallback()
		if ferr == nil {
			doc, ferr = readSpec(path)
		}
		if ferr != nil {
			errs = append(errs, ferr.Error())
			continue
		}
		log.Printf("could not download the spec (%v); using %s instead", err, from)
		return doc, path, nil
	}
	return nil, src, fmt.Errorf("no spec source worked: %s", strings.Join(errs, "; "))
}

// gitMasterSpec reads the spec from a shallow, blobless clone of the API
// client's master branch: only the spec file's content is fetched.
func gitMasterSpec() (path, from string, err error) {
	dir, err := os.MkdirTemp("", "datadog-api-client-go-")
	if err != nil {
		return "", "", err
	}
	// The arguments are constants and a temp dir this function created.
	if out, err := exec.Command("git", "clone", "--quiet", "--depth", "1", "--filter=blob:none", "--no-checkout", apiClientRepo, dir).CombinedOutput(); err != nil { // #nosec G204
		return "", "", fmt.Errorf("git clone %s: %w: %s", apiClientRepo, err, strings.TrimSpace(string(out)))
	}
	data, err := exec.Command("git", "-C", dir, "show", "HEAD:"+specPathInRepo).Output() // #nosec G204
	if err != nil {
		return "", "", fmt.Errorf("git show %s: %w", specPathInRepo, err)
	}
	sha, _ := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output() // #nosec G204
	path = filepath.Join(dir, "openapi.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", "", err
	}
	return path, fmt.Sprintf("%s master (%s), cloned with git", apiClientRepo, strings.TrimSpace(string(sha))), nil
}

// pinnedModuleSpec returns the spec file inside the API client module that
// go.mod pins, downloading the module through the Go proxy if needed.
func pinnedModuleSpec() (path, from string, err error) {
	out, err := exec.Command("go", "mod", "download", "-json", apiClientModule).Output()
	if err != nil {
		return "", "", fmt.Errorf("go mod download %s: %w", apiClientModule, err)
	}
	var mod struct{ Dir, Version string }
	if err := json.Unmarshal(out, &mod); err != nil {
		return "", "", err
	}
	if mod.Dir == "" {
		return "", "", fmt.Errorf("go mod download %s: no Dir in output", apiClientModule)
	}
	return filepath.Join(mod.Dir, filepath.FromSlash(specPathInRepo)), fmt.Sprintf("%s %s from go.mod", apiClientModule, mod.Version), nil
}

func readSpec(src string) (*specDoc, error) {
	var data []byte
	if strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://") {
		// The URL comes from the -spec flag, set by whoever runs the script.
		resp, err := http.Get(src) // #nosec G107
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: %s", src, resp.Status)
		}
		if data, err = io.ReadAll(resp.Body); err != nil {
			return nil, err
		}
	} else {
		var err error
		if data, err = os.ReadFile(filepath.Clean(src)); err != nil {
			return nil, err
		}
	}
	var doc map[string]interface{}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	schemas := asMap(asMap(doc["components"])["schemas"])
	if schemas == nil {
		return nil, fmt.Errorf("%s has no components.schemas", src)
	}
	return &specDoc{schemas: schemas}, nil
}

func loadKnown(path string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func asMap(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

func refName(ref string) string {
	return ref[strings.LastIndex(ref, "/")+1:]
}

// resolve follows $ref and single-entry allOf wrappers. It returns the schema
// and the name of the last named schema it passed through.
func (d *specDoc) resolve(node map[string]interface{}, name string) (map[string]interface{}, string) {
	for i := 0; i < 20 && node != nil; i++ {
		if ref, ok := node["$ref"].(string); ok {
			name = refName(ref)
			node = asMap(d.schemas[name])
			continue
		}
		if all, ok := node["allOf"].([]interface{}); ok && len(all) == 1 && len(asMap(node["properties"])) == 0 {
			node = asMap(all[0])
			continue
		}
		break
	}
	return node, name
}

// properties returns an object schema's properties, including allOf entries.
func (d *specDoc) properties(node map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for k, v := range asMap(node["properties"]) {
		out[k] = v
	}
	if all, ok := node["allOf"].([]interface{}); ok {
		for _, a := range all {
			sub, _ := d.resolve(asMap(a), "")
			for k, v := range d.properties(sub) {
				out[k] = v
			}
		}
	}
	return out
}

func (d *specDoc) required(node map[string]interface{}) map[string]bool {
	out := map[string]bool{}
	for _, r := range stringList(node["required"]) {
		out[r] = true
	}
	return out
}

// enumAt returns the enum at a dotted path such as "requests.0.request_type".
func (d *specDoc) enumAt(node map[string]interface{}, path string) []string {
	cur := node
	for _, part := range strings.Split(path, ".") {
		res, _ := d.resolve(cur, "")
		if res == nil {
			return nil
		}
		if _, err := strconv.Atoi(part); err == nil {
			cur = asMap(res["items"])
			continue
		}
		cur = asMap(d.properties(res)[part])
	}
	return d.shapeOf(cur).enum
}

func stringList(v interface{}) []string {
	items, _ := v.([]interface{})
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, fmt.Sprint(it))
	}
	return out
}

// shape is the rough form of a property: what the script needs to decide
// whether it can write the field itself.
type shape struct {
	kind   string // scalar, enum, array, object, oneof, freeform, unknown
	scalar string // string, boolean, integer or number, for scalar and enum
	enum   []string
	item   *shape // array items
	node   map[string]interface{}
	name   string
}

func (d *specDoc) shapeOf(prop map[string]interface{}) shape {
	node, name := d.resolve(prop, "")
	if node == nil {
		return shape{kind: "unknown"}
	}
	t, _ := node["type"].(string)
	switch {
	case node["oneOf"] != nil || node["anyOf"] != nil:
		return shape{kind: "oneof", node: node, name: name}
	case len(stringList(node["enum"])) > 0:
		return shape{kind: "enum", scalar: t, enum: stringList(node["enum"]), node: node, name: name}
	case t == "string" || t == "boolean" || t == "integer" || t == "number":
		return shape{kind: "scalar", scalar: t, node: node, name: name}
	case t == "array":
		item := d.shapeOf(asMap(node["items"]))
		return shape{kind: "array", item: &item, node: node, name: name}
	case len(d.properties(node)) > 0:
		return shape{kind: "object", node: node, name: name}
	case t == "object" || node["additionalProperties"] != nil:
		return shape{kind: "freeform", node: node, name: name}
	}
	return shape{kind: "unknown", node: node, name: name}
}

// object returns the object shape behind a block property: the property itself
// or, for a list, its items.
func (s shape) object() (shape, bool) {
	if s.kind == "array" && s.item != nil {
		return *s.item, s.item.kind == "object"
	}
	return s, s.kind == "object"
}

// widgetDefinitions maps each widget JSON type to the schemas that define it.
// A definition that is itself a oneOf (the topology map) contributes each variant.
func (d *specDoc) widgetDefinitions() map[string][]string {
	out := map[string][]string{}
	var add func(name string)
	add = func(name string) {
		def := asMap(d.schemas[name])
		if variants, ok := def["oneOf"].([]interface{}); ok {
			for _, v := range variants {
				if ref, ok := asMap(v)["$ref"].(string); ok {
					add(refName(ref))
				}
			}
			return
		}
		for _, t := range d.shapeOf(asMap(d.properties(def)["type"])).enum {
			out[t] = append(out[t], name)
		}
	}
	defs, _ := asMap(d.schemas["WidgetDefinition"])["oneOf"].([]interface{})
	for _, v := range defs {
		if ref, ok := asMap(v)["$ref"].(string); ok {
			add(refName(ref))
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Comparison
// ---------------------------------------------------------------------------

type walker struct {
	doc     *specDoc
	known   map[string]string
	gaps    []*Gap
	skipped map[string]int
	seen    map[string]bool
	blocks  map[string]string // "<schema>|<json key>" -> HCL key of a FieldSpec that maps it
}

// target is the widget a comparison runs for.
type target struct {
	widget    string // JSON type
	widgetHCL string
	variants  bool // the spec splits this widget into several schemas
}

func (w *walker) compareWidgets() {
	defs := w.doc.widgetDefinitions()
	byType := map[string][]dm.WidgetSpec{}
	for _, spec := range dm.AllWidgetSpecs() {
		byType[spec.JSONType] = append(byType[spec.JSONType], spec)
	}

	for _, jsonType := range sortedKeys(defs) {
		schemas := defs[jsonType]
		specs := byType[jsonType]
		if len(specs) == 0 {
			props := 0
			for _, s := range schemas {
				props += len(w.doc.properties(asMap(w.doc.schemas[s])))
			}
			w.add(&Gap{Kind: kindNewWidget, Widget: jsonType, Schema: strings.Join(schemas, ", "),
				Detail: fmt.Sprintf("widget isn't in the engine (%d properties)", props)})
			continue
		}
		for _, schemaName := range schemas {
			node := asMap(w.doc.schemas[schemaName])
			spec := w.bestSpec(specs, node)
			fields := append(append([]dm.FieldSpec{}, dm.CommonWidgetFields...), spec.Fields...)
			t := target{widget: jsonType, widgetHCL: spec.HCLKey, variants: len(schemas) > 1}
			w.compareObject(t, schemaName, node, fields, spec.Fields, "", 0)
		}
	}
}

// bestSpec picks, among widget specs that share a JSON type, the one the
// engine would use for this schema: by discriminator first, then by overlap.
func (w *walker) bestSpec(specs []dm.WidgetSpec, node map[string]interface{}) dm.WidgetSpec {
	if len(specs) == 1 {
		return specs[0]
	}
	for _, s := range specs {
		if s.JSONMatchPath != "" && len(intersect(w.doc.enumAt(node, s.JSONMatchPath), s.JSONMatchValues)) > 0 {
			return s
		}
	}
	for _, s := range specs {
		if s.JSONDefaultMatch {
			return s
		}
	}
	props := w.doc.properties(node)
	best, bestScore := specs[0], -1
	for _, s := range specs {
		score := 0
		for name := range props {
			if findField(s.Fields, name) != nil {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = s, score
		}
	}
	return best
}

// compareObject walks one object schema against the fields that map it.
// placement is the part of fields that lives in this block's own source (at
// the widget level it excludes CommonWidgetFields).
func (w *walker) compareObject(t target, schemaName string, node map[string]interface{}, fields, placement []dm.FieldSpec, path string, depth int) {
	if depth > 8 {
		return
	}
	props := w.doc.properties(node)
	required := w.doc.required(node)
	for _, name := range sortedKeys(props) {
		if depth == 0 && name == "type" {
			continue // the engine injects the widget type
		}
		p := joinPath(path, name)
		if _, ok := w.known[t.widget+"."+p]; ok {
			w.skipped["listed in known_differences.yaml"]++
			continue
		}
		if name == "response_format" && findField(fields, "queries") != nil {
			continue // formula requests inject it
		}
		prop := asMap(props[name])
		sh := w.doc.shapeOf(prop)
		f := findField(fields, name)
		if f == nil {
			if sh.kind == "enum" && len(sh.enum) == 1 && (name == "type" || strings.HasSuffix(name, "_type")) {
				w.skipped["constant discriminators the engine injects"]++
				continue
			}
			w.missing(t, schemaName, p, name, prop, sh, required[name], placement, depth == 0)
			continue
		}
		if f.JSONPath != "" || f.SchemaOnly || f.Type == dm.TypeOneOf || f.Type == dm.TypeJSON {
			continue // mapped by a path, by custom code, or as a union; not compared deeper
		}
		switch f.Type {
		case dm.TypeBlock, dm.TypeBlockList:
			if obj, ok := sh.object(); ok {
				if obj.name != "" {
					w.blocks[obj.name+"|"+name] = f.HCLKey
				}
				w.compareObject(t, firstNonEmpty(obj.name, schemaName), obj.node, f.Children, f.Children, p, depth+1)
			}
		case dm.TypeString, dm.TypeStringList:
			enum := sh.enum
			if sh.kind == "array" && sh.item != nil {
				enum = sh.item.enum
			}
			if len(enum) == 0 || len(f.ValidValues) == 0 {
				continue
			}
			if add := minus(enum, f.ValidValues); len(add) > 0 {
				w.add(&Gap{Kind: kindEnumValue, Widget: t.widget, Path: p, Schema: firstNonEmpty(sh.name, schemaName),
					Detail: "new enum values", Values: add, fieldHCLKey: f.HCLKey, oldValues: f.ValidValues})
			}
			if gone := minus(f.ValidValues, enum); len(gone) > 0 {
				w.add(&Gap{Kind: kindNote, Widget: t.widget, Path: p, Schema: firstNonEmpty(sh.name, schemaName),
					Detail: "the provider still accepts values the spec no longer lists: " + strings.Join(gone, ", ")})
			}
		}
	}

	// Fields the engine maps that the spec no longer has: removing them would
	// break configs, so a person decides. Skipped for widgets the spec splits
	// into variants, where each variant lacks the other variants' fields.
	for _, f := range placement {
		if t.variants {
			break
		}
		if f.SchemaOnly || f.JSONPath != "" || f.Deprecated != "" || props[jsonKeyOf(f)] != nil {
			continue
		}
		if _, ok := w.known[t.widget+"."+joinPath(path, jsonKeyOf(f))]; ok {
			continue
		}
		w.add(&Gap{Kind: kindNeedsPerson, Widget: t.widget, Path: joinPath(path, jsonKeyOf(f)), Schema: schemaName,
			Detail: "mapped in the engine but not in the spec"})
	}
}

func (w *walker) missing(t target, schemaName, p, name string, prop map[string]interface{}, sh shape, required bool, placement []dm.FieldSpec, widgetLevel bool) {
	node, _ := w.doc.resolve(prop, "")
	for _, m := range []map[string]interface{}{prop, node} {
		if b, _ := m["deprecated"].(bool); b {
			w.skipped["deprecated in the spec"]++
			return
		}
		if b, _ := m["readOnly"].(bool); b {
			w.skipped["read-only in the spec"]++
			return
		}
	}
	g := &Gap{Widget: t.widget, Path: p, Schema: schemaName, widgetHCL: t.widgetHCL,
		widgetLevel: widgetLevel, parentKeys: hclKeys(placement), jsonKey: name}
	obj, isObject := sh.object()
	switch {
	case required:
		g.Kind, g.Detail = kindNeedsPerson, "required in the spec but not mapped"
	case isSimple(sh):
		g.Kind, g.Detail = kindSimpleField, describeShape(sh)
		g.fieldText, g.Flags = fieldText(name, sh, description(prop, node))
	case isObject:
		g.Kind, g.Detail, g.propSchema = kindNestedField, describeShape(sh), obj.name
	case sh.kind == "oneof" || (sh.kind == "array" && sh.item != nil && sh.item.kind == "oneof"):
		g.Kind, g.Detail = kindEitherOr, describeShape(sh)
	default:
		g.Kind, g.Detail = kindFreeForm, describeShape(sh)
	}
	w.add(g)
}

// findSharedBlocks turns a missing widget-level block into a script change
// when the engine already maps the same schema under the same JSON key on
// other widgets, e.g. custom_links on a widget that doesn't have them yet.
// Nested blocks stay with Claude: a request-level block often differs by widget.
func (w *walker) findSharedBlocks() {
	for _, g := range w.gaps {
		if g.Kind != kindNestedField || g.propSchema == "" || !g.widgetLevel {
			continue
		}
		if hcl, ok := w.blocks[g.propSchema+"|"+g.jsonKey]; ok {
			g.Kind, g.reuseHCLKey = kindSharedBlock, hcl
			g.Detail += fmt.Sprintf(", which other widgets map as `%s`", hcl)
		}
	}
}

func (w *walker) add(g *Gap) {
	key := g.Kind + "|" + g.Widget + "|" + g.Path + "|" + strings.Join(g.Values, ",")
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	w.gaps = append(w.gaps, g)
}

// isSimple reports whether the script can write the field without a design
// choice: a scalar, a string enum, or a list of strings or integers.
func isSimple(sh shape) bool {
	switch sh.kind {
	case "scalar":
		return true
	case "enum":
		return sh.scalar == "string" || sh.scalar == ""
	case "array":
		return sh.item != nil && (sh.item.kind == "scalar" || sh.item.kind == "enum") &&
			(sh.item.scalar == "string" || sh.item.scalar == "integer" || sh.item.scalar == "")
	}
	return false
}

func describeShape(sh shape) string {
	switch sh.kind {
	case "scalar":
		return sh.scalar + " field"
	case "enum":
		return "enum field (" + strings.Join(sh.enum, ", ") + ")"
	case "array":
		if sh.item != nil {
			return "list of " + strings.TrimSuffix(describeShape(*sh.item), " field")
		}
	case "object":
		return "nested block " + sh.name
	case "oneof":
		return "either/or union " + sh.name
	}
	return strings.TrimSpace(sh.kind + " " + sh.name)
}

// fieldText renders the FieldSpec literal for a simple field. gofmt fixes the
// indentation after insertion.
func fieldText(name string, sh shape, desc string) (string, []string) {
	var flags []string
	typ, values := "TypeString", []string(nil)
	switch {
	case sh.kind == "enum":
		values = sh.enum
	case sh.kind == "scalar" && sh.scalar == "boolean":
		typ = "TypeBool"
	case sh.kind == "scalar" && sh.scalar == "integer":
		typ = "TypeInt"
	case sh.kind == "scalar" && sh.scalar == "number":
		typ = "TypeFloat"
	case sh.kind == "array" && sh.item.scalar == "integer":
		typ = "TypeIntList"
	case sh.kind == "array":
		typ = "TypeStringList"
		if sh.item.kind == "enum" {
			flags = append(flags, "list items aren't validated against the enum")
		}
	}
	if typ == "TypeBool" || typ == "TypeInt" || typ == "TypeFloat" {
		flags = append(flags, "check zero values: the cassette matcher can't tell false or 0 from a missing key")
	}
	if desc == "" {
		desc = "TODO: the spec has no description for this field."
		flags = append(flags, "the spec has no description")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "{HCLKey: %q, Type: %s, OmitEmpty: true,\n", name, typ)
	if len(values) > 0 {
		fmt.Fprintf(&b, "ValidValues: []string{%s},\n", quoteList(values))
	}
	fmt.Fprintf(&b, "Description: %q},", desc)
	return b.String(), flags
}

func description(prop, node map[string]interface{}) string {
	desc, _ := prop["description"].(string)
	if desc == "" && node != nil {
		desc, _ = node["description"].(string)
	}
	return strings.Join(strings.Fields(desc), " ")
}

// jsonKeyOf returns the top-level JSON key a FieldSpec maps. Formula requests
// list their queries and formulas under HCL "query" and "formula"; the request
// builder writes them as "queries" and "formulas".
func jsonKeyOf(f dm.FieldSpec) string {
	switch {
	case f.JSONPath != "":
		return strings.SplitN(f.JSONPath, ".", 2)[0]
	case f.JSONKey != "":
		return f.JSONKey
	case f.Type == dm.TypeBlockList && f.HCLKey == "query":
		return "queries"
	case f.Type == dm.TypeBlockList && f.HCLKey == "formula":
		return "formulas"
	}
	return f.HCLKey
}

func findField(fields []dm.FieldSpec, jsonKey string) *dm.FieldSpec {
	for i := range fields {
		if jsonKeyOf(fields[i]) == jsonKey {
			return &fields[i]
		}
	}
	return nil
}

func hclKeys(fields []dm.FieldSpec) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.HCLKey)
	}
	return out
}

// ---------------------------------------------------------------------------
// PRs
// ---------------------------------------------------------------------------

// planPRs splits the gaps into PRs and records each gap's PR id. It first
// locates every simple gap in the source, to find the widgets whose changes
// edit the same FieldSpec list.
func planPRs(gaps []*Gap, ix *sourceIndex) []*PR {
	parent := map[string]string{} // widget -> a widget in the same PR; the root names the PR
	var root func(string) string
	root = func(w string) string {
		p, ok := parent[w]
		if !ok || p == w {
			parent[w] = w
			return w
		}
		r := root(p)
		parent[w] = r
		return r
	}
	join := func(a, b string) {
		ra, rb := root(a), root(b)
		if rb < ra {
			ra, rb = rb, ra
		}
		parent[rb] = ra // the alphabetically first widget names the PR
	}

	firstAt := map[string]*Gap{} // list -> first gap that edits it
	sameEdit := map[string]*Gap{}
	for _, g := range gaps {
		if !scriptKinds[g.Kind] {
			continue
		}
		ix.locate(g)
		if g.loc == nil {
			continue
		}
		root(g.Widget)
		if first := firstAt[g.loc.key]; first != nil {
			join(first.Widget, g.Widget)
		} else {
			firstAt[g.loc.key] = g
		}
		// Widgets that share a list report the same missing field once each.
		if first := sameEdit[g.loc.key+"|"+g.loc.text]; first != nil {
			g.dup = true
			g.Placement = "same edit as for " + first.Widget + "; written once"
		} else {
			sameEdit[g.loc.key+"|"+g.loc.text] = g
		}
	}

	var prs []*PR
	byID := map[string]*PR{}
	for _, g := range gaps {
		if !scriptKinds[g.Kind] || g.loc == nil {
			continue
		}
		id := slug(root(g.Widget))
		pr := byID[id]
		if pr == nil {
			pr = &PR{ID: id, Kind: "script", Branch: branchPrefix + id}
			byID[id] = pr
			prs = append(prs, pr)
		}
		pr.add(g)
	}
	sort.Slice(prs, func(i, j int) bool { return prs[i].ID < prs[j].ID })
	for _, pr := range prs {
		pr.Title = scriptTitle(pr)
	}

	for _, g := range gaps {
		if !claudeKinds[g.Kind] && (!scriptKinds[g.Kind] || g.loc != nil) {
			continue
		}
		base := "design-" + slug(g.Widget)
		if g.Path != "" {
			base += "-" + slug(g.Path)
		}
		id := base
		for n := 2; byID[id] != nil; n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		pr := &PR{ID: id, Kind: "design", Path: g.Path, Branch: branchPrefix + id, Title: designTitle(g)}
		byID[id] = pr
		pr.add(g)
		prs = append(prs, pr)
	}
	return prs
}

// applyGaps writes the gaps the script located, once per edit.
func applyGaps(ix *sourceIndex, gaps []*Gap) error {
	for _, g := range gaps {
		switch {
		case g.loc == nil:
		case g.dup:
			g.Applied = true // written for the other widget's gap
		default:
			ix.apply(g)
		}
	}
	return ix.write()
}

func (pr *PR) add(g *Gap) {
	g.PR = pr.ID
	pr.gaps = append(pr.gaps, g)
	pr.Gaps = len(pr.gaps)
	if !slices.Contains(pr.Widgets, g.Widget) {
		pr.Widgets = append(pr.Widgets, g.Widget)
		sort.Strings(pr.Widgets)
	}
}

func findPR(prs []*PR, id string) *PR {
	for _, pr := range prs {
		if pr.ID == id {
			return pr
		}
	}
	return nil
}

// scriptTitle names a script PR the way the provider's changelog does, for
// example "[datadog_dashboard_v2] Add `palette` to the scatterplot widget".
func scriptTitle(pr *PR) string {
	var fields, enums []string
	for _, g := range pr.gaps {
		switch g.Kind {
		case kindEnumValue:
			enums = appendNew(enums, g.fieldHCLKey)
		case kindSharedBlock:
			fields = appendNew(fields, g.reuseHCLKey)
		default:
			fields = appendNew(fields, g.jsonKey)
		}
	}
	var what string
	switch {
	case len(enums) == 0 && len(fields) <= 3:
		what = codeList(fields)
	case len(enums) == 0:
		what = fmt.Sprintf("%d fields", len(fields))
	case len(fields) == 0 && len(enums) == 1:
		what = "new " + codeList(enums) + " values"
	case len(fields) == 0:
		what = "new enum values"
	default:
		what = "new fields and enum values"
	}
	return titlePrefix + "Add " + what + " to " + widgetPhrase(pr.Widgets)
}

// designTitle names the PR for one gap that needs a design choice.
func designTitle(g *Gap) string {
	if g.Kind == kindNewWidget {
		return titlePrefix + "Add the " + strings.ReplaceAll(g.Widget, "_", " ") + " widget"
	}
	return titlePrefix + "Add `" + g.Path + "` to " + widgetPhrase([]string{g.Widget})
}

// widgetPhrase reads "the scatterplot widget", "the list stream and wildcard
// widgets", or "3 widgets".
func widgetPhrase(widgets []string) string {
	names := make([]string, len(widgets))
	for i, w := range widgets {
		names[i] = strings.ReplaceAll(w, "_", " ")
	}
	switch len(names) {
	case 1:
		return "the " + names[0] + " widget"
	case 2:
		return "the " + names[0] + " and " + names[1] + " widgets"
	}
	return fmt.Sprintf("%d widgets", len(names))
}

// codeList reads "`a`", "`a` and `b`", or "`a`, `b` and `c`".
func codeList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "`" + s + "`"
	}
	if len(q) < 2 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

// slug keeps lowercase letters, digits and underscores, so PR ids are safe in
// branch names, artifact names and shell arguments.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// plural reads "1 change" or "2 changes".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func appendNew(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// ---------------------------------------------------------------------------
// Report
// ---------------------------------------------------------------------------

func markdown(rep *Report, applied bool) string {
	var b strings.Builder
	b.WriteString("## Dashboard spec sync\n\n")
	fmt.Fprintf(&b, "Spec: `%s`\n\n", rep.Spec)
	placed := func(g *Gap) bool { return scriptKinds[g.Kind] && g.loc != nil }
	unplaced := func(g *Gap) bool { return scriptKinds[g.Kind] && g.loc == nil }
	written := countIf(rep.Gaps, func(g *Gap) bool { return g.Applied })
	scriptable := countIf(rep.Gaps, placed)
	claude := countIf(rep.Gaps, func(g *Gap) bool { return claudeKinds[g.Kind] || unplaced(g) })
	person := countIf(rep.Gaps, func(g *Gap) bool { return g.Kind == kindNeedsPerson })
	switch {
	case rep.PR != "" && rep.PRs[0].Kind == "design":
		fmt.Fprintf(&b, "One gap in %s needs a design choice. Claude handles it in this PR.\n\n", widgetPhrase(rep.PRs[0].Widgets))
	case rep.PR != "" && applied:
		fmt.Fprintf(&b, "The script (no AI) wrote %s for %s.\n\n", plural(written, "change"), widgetPhrase(rep.PRs[0].Widgets))
	case rep.PR != "":
		fmt.Fprintf(&b, "The script can write %s for %s with `-apply`.\n\n", plural(scriptable, "change"), widgetPhrase(rep.PRs[0].Widgets))
	case applied:
		fmt.Fprintf(&b, "The script (no AI) wrote %s. Gaps that need a design choice: %d. Gaps that need a person: %d.\n\n", plural(written, "change"), claude, person)
	default:
		fmt.Fprintf(&b, "The script can write %s with `-apply`. Gaps that need a design choice: %d. Gaps that need a person: %d.\n\n", plural(scriptable, "change"), claude, person)
	}

	if rep.PR == "" && len(rep.PRs) > 0 {
		fmt.Fprintf(&b, "### PRs (%d)\n\nOne per widget for the script's changes, and one per gap that needs a design choice.\n\n| PR | Title | Gaps |\n| --- | --- | --- |\n", len(rep.PRs))
		for _, pr := range rep.PRs {
			fmt.Fprintf(&b, "| `%s` | %s | %d |\n", pr.ID, strings.TrimPrefix(pr.Title, titlePrefix), pr.Gaps)
		}
		b.WriteString("\n")
	}

	section := func(title string, keep func(*Gap) bool) {
		var rows []*Gap
		for _, g := range rep.Gaps {
			if keep(g) {
				rows = append(rows, g)
			}
		}
		if len(rows) == 0 {
			return
		}
		fmt.Fprintf(&b, "### %s (%d)\n\n| Widget | JSON path | Spec schema | Change | Notes |\n| --- | --- | --- | --- | --- |\n", title, len(rows))
		for _, g := range rows {
			change := g.Detail
			if len(g.Values) > 0 {
				change += ": " + strings.Join(g.Values, ", ")
			}
			notes := strings.Trim(strings.Join(append([]string{g.Placement}, g.Flags...), "; "), "; ")
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | %s | %s |\n", g.Widget, g.Path, g.Schema, change, notes)
		}
		b.WriteString("\n")
	}
	if applied {
		section("Written by the script", func(g *Gap) bool { return g.Applied })
	} else {
		section("The script can write these", placed)
	}
	section("Simple, but the script couldn't place it", unplaced)
	section("Needs a design choice (Claude)", func(g *Gap) bool { return claudeKinds[g.Kind] })
	section("Needs a person", func(g *Gap) bool { return g.Kind == kindNeedsPerson })
	section("No action", func(g *Gap) bool { return g.Kind == kindNote })

	if rep.PR == "" && len(rep.Skipped) > 0 {
		var parts []string
		for _, k := range sortedKeys(rep.Skipped) {
			parts = append(parts, fmt.Sprintf("%d %s", rep.Skipped[k], k))
		}
		b.WriteString("Skipped: " + strings.Join(parts, ", ") + ".\n")
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func minus(a, b []string) []string {
	in := map[string]bool{}
	for _, v := range b {
		in[v] = true
	}
	var out []string
	for _, v := range a {
		if !in[v] {
			out = append(out, v)
		}
	}
	return out
}

func intersect(a, b []string) []string {
	return minus(a, minus(a, b))
}

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

func quoteList(values []string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(q, ", ")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func countIf(gaps []*Gap, keep func(*Gap) bool) int {
	n := 0
	for _, g := range gaps {
		if keep(g) {
			n++
		}
	}
	return n
}
