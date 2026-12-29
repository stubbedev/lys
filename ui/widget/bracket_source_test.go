package widget

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const moduleRoot = "../.."

// brackets maps each widget method that must run inside a bracket to
// the functions that are the bracket: a container arranges a child
// through arrangeChild or ArrangeOwn and paints one through PaintChild,
// a host its root through ArrangeOwn and PaintRoot, and a container a
// part it records into a layer of its own through paintOwn; paintMoving
// and paintShared run inside PaintChild's.
var brackets = map[string][]string{
	"Arrange": {"ArrangeOwn"},
	"Paint":   {"PaintChild", "PaintRoot", "paintOwn", "paintMoving", "paintShared"},
}

// Every arrange and paint of a widget runs inside the bracket that
// charges what it shapes, and what its paint reads of the theme, to it,
// so a fallback-font miss is never charged to the wrong widget. The
// only direct calls left are the bracket's own, a widget's method
// handing down to a type it embeds, and a node's, the bookkeeping that
// records a rect and shapes nothing.
func TestNothingRunsAWidgetOutsideTheBracket(t *testing.T) {
	for _, at := range moduleSources(t).direct {
		t.Errorf("%s calls %s outside the bracket: use %s", at.pos, at.method, strings.Join(brackets[at.method], " or "))
	}
}

// sourceFindings are what the checks of the module's sources find.
type sourceFindings struct {
	files      int
	direct     []directCall
	containers int
	// bare are the containers without AppendChildren.
	bare []string
}

func (f *sourceFindings) add(o sourceFindings) {
	f.files += o.files
	f.direct = append(f.direct, o.direct...)
	f.containers += o.containers
	f.bare = append(f.bare, o.bare...)
}

func findingsIn(dir string) (sourceFindings, error) {
	fset, files, err := parseSources(dir)
	if err != nil {
		return sourceFindings{}, err
	}
	f := sourceFindings{files: len(files), direct: directCalls(fset, files)}
	f.containers, f.bare = childrenWithoutAppend(fset, files)
	return f, nil
}

// readModule reads the non-test Go files of every package directory in the
// module once, for all the checks of them.
var readModule = sync.OnceValues(func() (sourceFindings, error) {
	if _, err := os.Stat(filepath.Join(moduleRoot, "go.mod")); err != nil {
		return sourceFindings{}, fmt.Errorf("%s is not the module root: %w", moduleRoot, err)
	}
	var dirs []string
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !d.IsDir():
			return nil
		case path != moduleRoot && strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "third_party" || d.Name() == "vendor":
			return filepath.SkipDir
		}
		dirs = append(dirs, path)
		return nil
	})
	if err != nil {
		return sourceFindings{}, err
	}
	found, errs := make([]sourceFindings, len(dirs)), make([]error, len(dirs))
	var next atomic.Int64
	var readers sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		readers.Go(func() {
			for i := next.Add(1) - 1; i < int64(len(dirs)); i = next.Add(1) - 1 {
				found[i], errs[i] = findingsIn(dirs[i])
			}
		})
	}
	readers.Wait()
	var all sourceFindings
	for _, f := range found {
		all.add(f)
	}
	return all, errors.Join(errs...)
})

func moduleSources(t *testing.T) sourceFindings {
	t.Helper()
	found, err := readModule()
	if err != nil {
		t.Fatal(err)
	}
	if found.files == 0 {
		t.Fatal("no sources found")
	}
	return found
}

func parseSources(dir string) (*token.FileSet, []*ast.File, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, f)
	}
	return fset, files, nil
}

// The check flags a child's direct Arrange and Paint and passes a
// super-call, through a type embedded at any depth, a node's and the
// brackets' own.
func TestDirectCallsFindsAChildsArrangeAndPaint(t *testing.T) {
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
func (b *box) Paint(cv int) {
	b.composite.Paint(cv)
	b.child.Paint(cv)
}
func ArrangeOwn(w kid, r int) { w.Arrange(r) }
func PaintChild(cv int, w kid) { w.Paint(cv) }
func (n *node) paintMoving(cv int, w kid) { w.Paint(cv) }
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := findingsIn(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := found.direct
	want := []directCall{{":16:2", "Arrange"}, {":19:8", "Arrange"}, {":23:2", "Paint"}}
	if len(got) != len(want) {
		t.Fatalf("direct calls = %v, want %v", got, want)
	}
	for i, w := range want {
		if !strings.HasSuffix(got[i].pos, w.pos) || got[i].method != w.method {
			t.Errorf("direct call %d = %v, want %s at line:col %s", i, got[i], w.method, w.pos)
		}
	}
}

// directCall is a call of a bracketed method outside its bracket.
type directCall struct{ pos, method string }

// directCalls returns the calls of the bracketed methods in one
// package's files that run outside their bracket.
func directCalls(fset *token.FileSet, files []*ast.File) []directCall {
	embeds := embeddedFields(files)
	var out []directCall
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			recv, recvType := receiver(fn)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := statementCall(n)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				own, bracketed := brackets[sel.Sel.Name]
				if !bracketed || slices.Contains(own, fn.Name.Name) || superCall(sel.X, recv, recvType, embeds) {
					return true
				}
				out = append(out, directCall{fset.Position(call.Pos()).String(), sel.Sel.Name})
				return true
			})
		}
	}
	return out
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

// superCall reports whether x, the value a bracketed method is called on, is a
// node, the receiver's own embedded part, or the receiver itself, whose
// method then is the promoted one.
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
