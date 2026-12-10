package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// sourceIndex records where FieldSpec literals live in the dashboardmapping
// source, so the script can add a field or an enum value in the right place.
type sourceIndex struct {
	fset    *token.FileSet
	src     map[string][]byte
	groups  []*group            // every []FieldSpec literal
	widgets map[string]*group   // widget HCLKey -> its Fields literal
	fields  []*fieldLit         // every FieldSpec literal that sets HCLKey
	shared  map[string][]string // HCL key -> top-level FieldSpec vars, e.g. widgetCustomLinkField
	schemas map[string][]string // OpenAPI schema -> []FieldSpec vars whose comment says they map it
	vars    map[string]*group   // var name -> its []FieldSpec literal
	uses    map[string]int      // identifier -> occurrences, including its declaration
	edits   map[string][]edit
}

// schemaComment matches the convention in field_groups.go:
// "// listStreamQueryFields corresponds to OpenAPI components/schemas/ListStreamQuery."
var schemaComment = regexp.MustCompile(`OpenAPI\s+(?:components/schemas/)?([A-Za-z0-9]+)`)

type group struct {
	file    string
	lit     *ast.CompositeLit
	keys    []string
	varName string
}

type fieldLit struct {
	file   string
	hclKey string
	values *ast.CompositeLit // ValidValues literal; nil when absent or not a literal
}

type edit struct {
	off  int
	seq  int
	text string
}

// location is where the script writes one gap: text appended to a literal.
type location struct {
	file string
	lit  *ast.CompositeLit
	text string
	key  string // the literal's file and offset: gaps with the same key edit the same list
}

func (ix *sourceIndex) at(file string, lit *ast.CompositeLit, text string) *location {
	return &location{file: file, lit: lit, text: text, key: fmt.Sprintf("%s:%d", file, ix.offset(lit.Lbrace))}
}

func indexSource(dir string) (*sourceIndex, error) {
	ix := &sourceIndex{fset: token.NewFileSet(), src: map[string][]byte{}, widgets: map[string]*group{},
		shared: map[string][]string{}, schemas: map[string][]string{}, vars: map[string]*group{},
		uses: map[string]int{}, edits: map[string][]edit{}}
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}

	fieldVars := map[string]string{}         // var name -> HCLKey, for `var x = FieldSpec{...}`
	litVar := map[*ast.CompositeLit]string{} // literal -> the var it initializes
	var files []*ast.File
	var names []string
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Clean(p))
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(ix.fset, p, data, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		ix.src[p] = data
		files, names = append(files, f), append(names, p)
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				doc := vs.Doc
				if doc == nil && len(gd.Specs) == 1 {
					doc = gd.Doc
				}
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					switch v := vs.Values[i].(type) {
					case *ast.CompositeLit:
						if isIdent(v.Type, "FieldSpec") {
							key := stringField(v, "HCLKey")
							fieldVars[name.Name] = key
							ix.shared[key] = append(ix.shared[key], name.Name)
						}
						litVar[v] = name.Name
					case *ast.CallExpr: // append([]FieldSpec{...}, shared...)
						if isIdent(v.Fun, "append") && len(v.Args) > 0 {
							if lit, ok := v.Args[0].(*ast.CompositeLit); ok {
								litVar[lit] = name.Name
							}
						}
					}
					if doc != nil {
						for _, m := range schemaComment.FindAllStringSubmatch(doc.Text(), -1) {
							ix.schemas[m[1]] = append(ix.schemas[m[1]], name.Name)
						}
					}
				}
			}
		}
	}

	for i, f := range files {
		file := names[i]
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				ix.uses[x.Name]++
			case *ast.CompositeLit:
				if isFieldSpecSlice(x.Type) {
					g := &group{file: file, lit: x, varName: litVar[x]}
					for _, el := range x.Elts {
						switch e := el.(type) {
						case *ast.CompositeLit:
							g.keys = append(g.keys, stringField(e, "HCLKey"))
						case *ast.Ident:
							g.keys = append(g.keys, fieldVars[e.Name])
						}
					}
					ix.groups = append(ix.groups, g)
					if g.varName != "" {
						ix.vars[g.varName] = g
					}
				}
				if isIdent(x.Type, "WidgetSpec") {
					if lit, ok := fieldValue(x, "Fields").(*ast.CompositeLit); ok {
						ix.widgets[stringField(x, "HCLKey")] = &group{file: file, lit: lit}
					}
				}
				if key := stringField(x, "HCLKey"); key != "" && (x.Type == nil || isIdent(x.Type, "FieldSpec")) {
					fl := &fieldLit{file: file, hclKey: key}
					if lit, ok := fieldValue(x, "ValidValues").(*ast.CompositeLit); ok {
						fl.values = lit
					}
					ix.fields = append(ix.fields, fl)
				}
			}
			return true
		})
	}
	return ix, nil
}

// locate finds where the script would write one simple gap and stores it in
// g.loc. When the script can't place the gap, g.loc stays nil and
// g.Placement says why.
func (ix *sourceIndex) locate(g *Gap) {
	switch g.Kind {
	case kindSimpleField:
		grp, how := ix.placeField(g)
		g.Placement = how
		if grp != nil {
			g.loc = ix.at(grp.file, grp.lit, g.fieldText)
		}
	case kindEnumValue:
		var matches []*fieldLit
		for _, fl := range ix.fields {
			if fl.hclKey == g.fieldHCLKey && fl.values != nil && sameSet(literalStrings(fl.values), g.oldValues) {
				matches = append(matches, fl)
			}
		}
		if len(matches) != 1 {
			g.Placement = fmt.Sprintf("found %d matching ValidValues lists", len(matches))
			return
		}
		g.loc, g.Placement = ix.at(matches[0].file, matches[0].values, quoteList(g.Values)+","), "exact"
	case kindSharedBlock:
		vars := ix.shared[g.reuseHCLKey]
		if len(vars) != 1 {
			g.Placement = fmt.Sprintf("found %d shared FieldSpec vars for %s", len(vars), g.reuseHCLKey)
			return
		}
		grp, how := ix.placeField(g)
		g.Placement = how
		if grp == nil {
			return
		}
		g.loc = ix.at(grp.file, grp.lit, vars[0]+",")
		g.Flags = append(g.Flags, "reuses "+vars[0]+"; check the widget supports it in the UI")
	}
}

// apply records the edit for a located gap and marks it applied.
func (ix *sourceIndex) apply(g *Gap) {
	ix.appendElement(g.loc.file, g.loc.lit, g.loc.text)
	g.Applied = true
}

// placeField finds the []FieldSpec literal a new field belongs in.
//   - Widget-level fields go in the widget's Fields list.
//   - Nested fields go in the list that maps their parent schema. field_groups.go
//     names those lists after the schema and says so in a comment.
//   - Otherwise the largest list whose keys are a subset of the fields around
//     the gap, if it holds at least half of them.
func (ix *sourceIndex) placeField(g *Gap) (*group, string) {
	if g.widgetLevel {
		if grp := ix.widgets[g.widgetHCL]; grp != nil {
			return grp, "widget definition " + g.widgetHCL
		}
		return nil, "widget definition not found in the source"
	}
	want := map[string]bool{}
	for _, k := range g.parentKeys {
		want[k] = true
	}
	if name := ix.varForSchema(g.Schema); name != "" {
		grp := ix.vars[name]
		if subset(nonEmpty(grp.keys), want) {
			how := "list for " + g.Schema + " (" + name + ")"
			if refs := ix.uses[name] - 1; refs > 1 {
				how += fmt.Sprintf(", which %d blocks share", refs)
			}
			return grp, how
		}
	}
	var best *group
	bestLen, tie := 0, false
	for _, grp := range ix.groups {
		keys := nonEmpty(grp.keys)
		if len(keys) == 0 || !subset(keys, want) {
			continue
		}
		switch {
		case len(keys) > bestLen:
			best, bestLen, tie = grp, len(keys), false
		case len(keys) == bestLen:
			tie = true
		}
	}
	switch {
	case best == nil:
		return nil, "no FieldSpec list in the source matches the fields around it"
	case tie:
		return nil, "more than one FieldSpec list matches; left for review"
	case bestLen*2 < len(want):
		return nil, "the closest FieldSpec list holds less than half the fields around it; left for review"
	}
	return best, "matched by neighbouring fields"
}

// varForSchema returns the []FieldSpec var that maps an OpenAPI schema: the one
// whose comment names the schema, else the one named after it.
func (ix *sourceIndex) varForSchema(schema string) string {
	if schema == "" {
		return ""
	}
	if vars := ix.schemas[schema]; len(vars) == 1 && ix.vars[vars[0]] != nil {
		return vars[0]
	}
	name := strings.ToLower(schema[:1]) + schema[1:] + "Fields"
	if ix.vars[name] != nil {
		return name
	}
	return ""
}

// appendElement adds text after the last element of a composite literal.
func (ix *sourceIndex) appendElement(file string, lit *ast.CompositeLit, text string) {
	src := ix.src[file]
	add := func(off int, s string) {
		ix.edits[file] = append(ix.edits[file], edit{off: off, seq: len(ix.edits[file]), text: s})
	}
	if len(lit.Elts) == 0 {
		add(ix.offset(lit.Lbrace)+1, "\n"+text+"\n")
		return
	}
	end := ix.offset(lit.Elts[len(lit.Elts)-1].End())
	rb := ix.offset(lit.Rbrace)
	between := string(src[end:rb])
	if i := strings.IndexByte(between, ','); i >= 0 && !strings.Contains(between[:i], "\n") {
		add(end+i+1, "\n"+text)
		return
	}
	if ix.fset.Position(lit.Lbrace).Line == ix.fset.Position(lit.Rbrace).Line && !strings.Contains(text, "\n") {
		add(end, ", "+strings.TrimSuffix(text, ","))
		return
	}
	add(end, ",\n"+text+"\n")
}

// write applies the planned edits and gofmts each changed file.
func (ix *sourceIndex) write() error {
	for file, edits := range ix.edits {
		sort.Slice(edits, func(i, j int) bool {
			if edits[i].off != edits[j].off {
				return edits[i].off > edits[j].off
			}
			return edits[i].seq > edits[j].seq
		})
		src := string(ix.src[file])
		for _, e := range edits {
			src = src[:e.off] + e.text + src[e.off:]
		}
		out, err := format.Source([]byte(src))
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if err := os.WriteFile(file, out, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (ix *sourceIndex) offset(p token.Pos) int {
	return ix.fset.Position(p).Offset
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

func isFieldSpecSlice(e ast.Expr) bool {
	at, ok := e.(*ast.ArrayType)
	return ok && at.Len == nil && isIdent(at.Elt, "FieldSpec")
}

func fieldValue(lit *ast.CompositeLit, key string) ast.Expr {
	for _, el := range lit.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok && isIdent(kv.Key, key) {
			return kv.Value
		}
	}
	return nil
}

func stringField(lit *ast.CompositeLit, key string) string {
	if bl, ok := fieldValue(lit, key).(*ast.BasicLit); ok && bl.Kind == token.STRING {
		s, _ := strconv.Unquote(bl.Value)
		return s
	}
	return ""
}

func literalStrings(lit *ast.CompositeLit) []string {
	var out []string
	for _, el := range lit.Elts {
		if bl, ok := el.(*ast.BasicLit); ok && bl.Kind == token.STRING {
			s, _ := strconv.Unquote(bl.Value)
			out = append(out, s)
		}
	}
	return out
}

func sameSet(a, b []string) bool {
	return len(minus(a, b)) == 0 && len(minus(b, a)) == 0
}

func subset(keys []string, want map[string]bool) bool {
	for _, k := range keys {
		if !want[k] {
			return false
		}
	}
	return true
}

func nonEmpty(keys []string) []string {
	var out []string
	for _, k := range keys {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}
