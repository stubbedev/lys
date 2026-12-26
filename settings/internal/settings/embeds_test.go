package settings

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// How part.go names what a root embeds, and a part's hold on its root.
const (
	ownedType  = "owned"
	holdPrefix = "on"
)

// structShape is a struct type as the embedding rule reads it: the types it
// embeds, a toolkit's under its package's name, and whether it answers
// the toolkit with a method of its own.
type structShape struct {
	embeds  []string
	answers bool
}

// structsIn is the struct types files declare, by name.
func structsIn(files []*ast.File) map[string]*structShape {
	types := map[string]*structShape{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			e := &structShape{}
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					e.embeds = append(e.embeds, typeName(field.Type))
				}
			}
			types[spec.Name.Name] = e
			return true
		})
	}
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.IsExported() {
				if e := types[typeName(fn.Recv.List[0].Type)]; e != nil {
					e.answers = true
				}
			}
		}
	}
	return types
}

// typeName is the name of the type x reads, its pointer and its type
// arguments left out.
func typeName(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.StarExpr:
		return typeName(x.X)
	case *ast.IndexExpr:
		return typeName(x.X)
	case *ast.IndexListExpr:
		return typeName(x.X)
	case *ast.SelectorExpr:
		return typeName(x.X) + "." + x.Sel.Name
	case *ast.Ident:
		return x.Name
	}
	return ""
}

// needlessEmbeds are the types that embed a toolkit widget, or a type
// that does, for its methods alone: neither answering the toolkit with a
// method of their own nor being the one root parts hold that widget by.
func needlessEmbeds(files []*ast.File) []string {
	types := structsIn(files)
	var widgets func(name string) []string
	widgets = func(name string) []string {
		if pkg, of, toolkit := strings.Cut(name, "."); toolkit {
			if (pkg == "widget" || pkg == "widgets") && of != "Widget" {
				return []string{name}
			}
			return nil
		}
		var out []string
		if e := types[name]; e != nil {
			for _, embedded := range e.embeds {
				out = append(out, widgets(embedded)...)
			}
		}
		return out
	}
	rooted := map[string]bool{}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(types)) {
		e, on := types[name], widgets(name)
		if len(on) == 0 || e.answers {
			continue
		}
		if slices.Contains(e.embeds, ownedType) && !rooted[on[0]] {
			rooted[on[0]] = true
			continue
		}
		out = append(out, name)
	}
	return out
}

// unclaimed are the parts built on another part that a function makes
// without claiming the widget: the tree finds only the inner part.
func unclaimed(files []*ast.File) []string {
	types := structsIn(files)
	isHold := func(name string) bool { return strings.HasPrefix(name, holdPrefix) && types[name] != nil }
	var isPart func(name string) bool
	isPart = func(name string) bool {
		e := types[name]
		return e != nil && !isHold(name) && slices.ContainsFunc(e.embeds, func(embedded string) bool {
			return isHold(embedded) || isPart(embedded)
		})
	}
	onPart := func(name string) bool {
		e := types[name]
		return e != nil && slices.ContainsFunc(e.embeds, isPart)
	}
	var out []string
	for _, f := range files {
		for _, d := range f.Decls {
			made, claims := map[string]bool{}, 0
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if name := typeName(n.Type); onPart(name) {
						made[name] = true
					}
				case *ast.CallExpr:
					if fn, ok := n.Fun.(*ast.SelectorExpr); ok && fn.Sel.Name == "claim" {
						claims++
					}
				}
				return true
			})
			if claims < len(made) {
				out = append(out, slices.Sorted(maps.Keys(made))...)
			}
		}
	}
	return out
}

// A part of a page holds its widget in a field. One that embeds it is
// compiled with two wrappers for each of the widget's hundreds of methods,
// and the package's compile grew to 5.4 GB on such types (#1230). A part
// built on another claims the widget, or the tree finds the inner one.
func TestNoPartEmbedsAWidget(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	files := make([]*ast.File, len(paths))
	for i, path := range paths {
		if files[i], err = parser.ParseFile(fset, path, nil, parser.SkipObjectResolution); err != nil {
			t.Fatal(err)
		}
	}
	if len(structsIn(files)["rootBox"].embeds) == 0 {
		t.Fatal("the package's own root of a box embeds nothing")
	}
	for _, name := range needlessEmbeds(files) {
		t.Errorf("%s embeds a widget for its methods alone: hold it in a field, as the types embedding onBox do", name)
	}
	for _, name := range unclaimed(files) {
		t.Errorf("a %s is made without claiming its widget, which so shows the part it is built on", name)
	}
}

func TestTheEmbeddingRuleTellsAPartFromAWidget(t *testing.T) {
	const roots = "type owned struct{}\ntype rootBox struct {\n*widget.Box\nowned\n}\ntype onBox struct{ root rootBox }\n"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"a part holding its box", "type editor struct {\nonBox\nn int\n}", nil},
		{"an editor embedding a box", "type editor struct{ *widget.Box }", []string{"editor"}},
		{"a generic editor embedding a box", "type editor[E any] struct {\n*widget.Box\nitems []E\n}\nfunc (e *editor[E]) refresh() {}", []string{"editor"}},
		{"one embedding another package's widget", "type editor struct{ *widgets.DebouncedSlider }", []string{"editor"}},
		{"one embedding an editor that embeds a box", "type row struct{ *widget.Item }\nfunc (r *row) Gesture() {}\ntype editor struct{ *row }", []string{"editor"}},
		{"a widget that answers the toolkit", "type fitted struct{ *widget.Box }\nfunc (f *fitted) Measure() {}", nil},
		{"a second root of the box", "type rootPane struct {\n*widget.Box\nowned\n}", []string{"rootPane"}},
		{"a decorated widget", "type placed struct{ widget.Widget }", nil},
	} {
		if got := needlessEmbeds([]*ast.File{parsed(t, roots+c.src)}); !slices.Equal(got, c.want) {
			t.Errorf("%s: the rule names %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTheClaimRuleTellsAPartLeftToTheOneInsideIt(t *testing.T) {
	const parts = "type onOwn[W any] struct{ root W }\ntype onRow struct{ onOwn[*row] }\ntype onBox struct{ root rootBox }\ntype list struct{ onBox }\ntype apps struct {\n*list\nn int\n}\n"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"claimed", "func newApps() *apps {\nc := &apps{list: newList()}\nc.root.claim(c)\nreturn c\n}", nil},
		{"left to the inner part", "func newApps() *apps { return &apps{list: newList()} }", []string{"apps"}},
		{"built on none", "func newList() *list { return &list{} }", nil},
		{"holding a row", "type field struct{ onRow }\nfunc newField() *field { return &field{} }", nil},
	} {
		if got := unclaimed([]*ast.File{parsed(t, parts+c.src)}); !slices.Equal(got, c.want) {
			t.Errorf("%s: the rule names %q, want %q", c.name, got, c.want)
		}
	}
}

func parsed(t *testing.T, src string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "", "package settings\n"+src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
