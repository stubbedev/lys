package anim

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

func TestNoTweenStandsInForATimer(t *testing.T) {
	if _, err := os.Stat(filepath.Join(moduleRoot, "go.mod")); err != nil {
		t.Fatalf("%s is not the module root: %v", moduleRoot, err)
	}
	fset := token.NewFileSet()
	files := 0
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != moduleRoot && strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "third_party" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files++
		for _, at := range timerTweens(fset, f) {
			t.Errorf("%s: a tween callback that acts only once its progress reaches 1 is a timer: use anim.Timer", at)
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

func TestTimerTweensFindsBothShapes(t *testing.T) {
	src := `package p
func a() { Start(o, d, func(t float64) {
	if t < 1 {
		return
	}
	fire()
}) }
func b() { Start(o, d, func(t float64) {
	if t >= 1 {
		fire()
	}
}) }
func c() { Start(o, d, func(t float64) {
	move(t)
	if t >= 1 {
		done()
	}
}) }
func e() { Start(o, d, func(t float64) {
	if t < 1 {
		move(t)
		return
	}
	done()
}) }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	got := timerTweens(fset, f)
	if len(got) != 2 || !strings.HasSuffix(got[0], ":2:24") || !strings.HasSuffix(got[1], ":8:24") {
		t.Errorf("timer tweens = %v, want only the two that do nothing before 1, at lines 2 and 8", got)
	}
}

func timerTweens(fset *token.FileSet, f *ast.File) []string {
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok || !tweenOnlyLands(lit) {
			return true
		}
		found = append(found, fset.Position(lit.Pos()).String())
		return true
	})
	return found
}

func tweenOnlyLands(lit *ast.FuncLit) bool {
	params := lit.Type.Params.List
	if len(params) != 1 || len(params[0].Names) != 1 {
		return false
	}
	if typ, ok := params[0].Type.(*ast.Ident); !ok || typ.Name != "float64" {
		return false
	}
	p := params[0].Names[0].Name
	body := lit.Body.List
	if len(body) == 0 {
		return false
	}
	first, ok := body[0].(*ast.IfStmt)
	if !ok || first.Init != nil || first.Else != nil {
		return false
	}
	switch {
	case comparesToOne(first.Cond, p, token.LSS):
		return len(first.Body.List) == 1 && isReturn(first.Body.List[0])
	case comparesToOne(first.Cond, p, token.GEQ):
		return len(body) == 1
	}
	return false
}

func comparesToOne(e ast.Expr, p string, op token.Token) bool {
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != op {
		return false
	}
	x, ok := b.X.(*ast.Ident)
	if !ok || x.Name != p {
		return false
	}
	one, ok := b.Y.(*ast.BasicLit)
	return ok && one.Value == "1"
}

func isReturn(s ast.Stmt) bool {
	r, ok := s.(*ast.ReturnStmt)
	return ok && len(r.Results) == 0
}
