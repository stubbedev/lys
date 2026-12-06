package widget

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const moduleRoot = "../.."

// Every arrange of a widget runs inside the bracket that charges what
// it shapes to it: a container arranges a child through arrangeChild or
// ArrangeOwn, never by calling the child's Arrange, so a fallback-font
// miss is never charged to the wrong widget. The only direct calls left
// are the bracket's own, a widget's Arrange handing down to a type it
// embeds, and a node's Arrange, the bookkeeping that records a rect and
// shapes nothing.
func TestNothingArrangesAWidgetOutsideTheBracket(t *testing.T) {
	if _, err := os.Stat(filepath.Join(moduleRoot, "go.mod")); err != nil {
		t.Fatalf("%s is not the module root: %v", moduleRoot, err)
	}
	files := 0
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if path != moduleRoot && strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "third_party" || d.Name() == "vendor" {
			return filepath.SkipDir
		}
		n, direct := directArranges(t, path)
		files += n
		for _, at := range direct {
			t.Errorf("%s calls Arrange outside the bracket: use arrangeChild or ArrangeOwn", at)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no sources found")
	}
}

// The check flags a child's direct Arrange and passes a super-call,
// through a type embedded at any depth, a node's Arrange and the
// bracket's own.
func TestDirectArrangesFindsAChildsArrange(t *testing.T) {
	src := `package p
type node struct{}
type composite struct{ node }
type kid struct{ composite }
type tiling struct{ Windows []int }
type layout struct{}
func (layout) Arrange(int) tiling { return tiling{} }
type box struct {
	composite
	child kid
	tiles layout
}
func (b *box) Arrange(r int) {
	b.node.Arrange(r)
	b.composite.Arrange(r)
	b.child.Arrange(r)
	b.child.node.Arrange(r)
	_ = b.tiles.Arrange(r).Windows
	defer b.child.Arrange(r)
}
func ArrangeOwn(w kid, r int) { w.Arrange(r) }
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	_, got := directArranges(t, dir)
	if len(got) != 2 || !strings.HasSuffix(got[0], ":16:2") || !strings.HasSuffix(got[1], ":19:8") {
		t.Errorf("direct arranges = %v, want only the child's at lines 16 and 19", got)
	}
}

// directArranges returns the positions of the Arrange calls in dir's
// non-test Go files that run outside the bracket, and how many files it
// read.
func directArranges(t *testing.T, dir string) (int, []string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	embeds := embeddedFields(files)
	var out []string
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Recv == nil && fn.Name.Name == "ArrangeOwn" {
				continue
			}
			recv, recvType := receiver(fn)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := statementCall(n)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Arrange" || superCall(sel.X, recv, recvType, embeds) {
					return true
				}
				out = append(out, fset.Position(call.Pos()).String())
				return true
			})
		}
	}
	return len(files), out
}

func statementCall(n ast.Node) (*ast.CallExpr, bool) {
	switch s := n.(type) {
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		return call, ok
	case *ast.DeferStmt:
		return s.Call, true
	case *ast.GoStmt:
		return s.Call, true
	}
	return nil, false
}

// embeddedFields maps each struct type of files to the types it embeds.
func embeddedFields(files []*ast.File) map[string][]string {
	embeds := map[string][]string{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				for _, fd := range st.Fields.List {
					if len(fd.Names) == 0 {
						embeds[ts.Name.Name] = append(embeds[ts.Name.Name], typeName(fd.Type))
					}
				}
			}
			return true
		})
	}
	return embeds
}

// promotes reports whether field is embedded in typ at any depth.
func promotes(embeds map[string][]string, typ, field string) bool {
	for _, e := range embeds[typ] {
		if e == field || promotes(embeds, e, field) {
			return true
		}
	}
	return false
}

func receiver(fn *ast.FuncDecl) (name, typ string) {
	if fn.Recv == nil || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return "", ""
	}
	return fn.Recv.List[0].Names[0].Name, typeName(fn.Recv.List[0].Type)
}

func typeName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return typeName(x.X)
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.IndexExpr:
		return typeName(x.X)
	case *ast.IndexListExpr:
		return typeName(x.X)
	case *ast.Ident:
		return x.Name
	}
	return ""
}

// superCall reports whether x, the value Arrange is called on, is a
// node, the receiver's own embedded part, or the receiver itself, whose
// Arrange then is the promoted one.
func superCall(x ast.Expr, recv, recvType string, embeds map[string][]string) bool {
	if id, ok := x.(*ast.Ident); ok {
		return recv != "" && id.Name == recv
	}
	sel, ok := x.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if sel.Sel.Name == "node" {
		return true
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && recv != "" && id.Name == recv && promotes(embeds, recvType, sel.Sel.Name)
}
