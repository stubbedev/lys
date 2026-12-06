package widget

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestEveryContainerThatClipsItsChildrenDeclaresTheClip(t *testing.T) {
	fset := token.NewFileSet()
	var files []*ast.File
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		t.Fatal("no sources found")
	}
	for _, c := range undeclaredClips(fset, files) {
		t.Errorf("%s paints %s's children inside a clip it does not declare: give %s a damageClip", c.pos, c.typ, c.typ)
	}
}

func TestUndeclaredClipsFindsAChildPaintedUnderAClip(t *testing.T) {
	src := `package p
type a struct{}
func (x *a) Paint(cv *C) {
	prev := cv.PushClip(x.r)
	PaintChild(cv, x.kid)
	cv.PopClip(prev)
}
type b struct{}
func (x *b) Paint(cv *C) {
	prev := cv.PushClipDevice(x.r)
	x.paintChildren(cv)
	cv.PopClip(prev)
}
func (x *b) damageClip() (R, bool, bool) { return x.r, true, false }
type c struct{}
func (x *c) Paint(cv *C) {
	PaintChild(cv, x.kid)
	prev := cv.PushClip(x.r)
	cv.FillRect(x.r, 0)
	cv.PopClip(prev)
}
type d struct{}
func (x d) paintPages(cv *C) {
	defer cv.PopClip(cv.PushClip(x.r))
	x.paintChildren(cv)
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range undeclaredClips(fset, []*ast.File{f}) {
		got = append(got, c.typ)
	}
	if !slices.Equal(got, []string{"a", "d"}) {
		t.Errorf("undeclared clips = %v, want a and d: b declares its clip and c paints its child before it clips", got)
	}
}

type undeclaredClip struct {
	pos string
	typ string
}

func undeclaredClips(fset *token.FileSet, files []*ast.File) []undeclaredClip {
	declared := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "damageClip" && fd.Recv != nil {
				declared[receiverType(fd)] = true
			}
		}
	}
	var found []undeclaredClip
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || fd.Body == nil {
				continue
			}
			typ := receiverType(fd)
			if declared[typ] {
				continue
			}
			if at := childPaintUnderClip(fd.Body); at.IsValid() {
				found = append(found, undeclaredClip{pos: fset.Position(at).String(), typ: typ})
			}
		}
	}
	return found
}

func receiverType(fd *ast.FuncDecl) string {
	e := fd.Recv.List[0].Type
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func childPaintUnderClip(body *ast.BlockStmt) token.Pos {
	clipped := token.NoPos
	at := token.NoPos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || at.IsValid() {
			return !at.IsValid()
		}
		switch name := calledName(call); {
		case name == "PushClip" || name == "PushClipDevice":
			if !clipped.IsValid() {
				clipped = call.Pos()
			}
		case (name == "PaintChild" || name == "paintChildren") && clipped.IsValid():
			at = call.Pos()
		}
		return true
	})
	return at
}

func calledName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}
