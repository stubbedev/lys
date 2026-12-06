package dbusx_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/srcroot"
)

func TestNothingOutsideDbusxEmitsPropertiesChanged(t *testing.T) {
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	own, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	files := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == own || path != root && strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "third_party" || d.Name() == "vendor" || strings.HasSuffix(d.Name(), "test") {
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
		for _, at := range propertiesChangedEmits(fset, f) {
			t.Errorf("%s: PropertiesChanged emitted outside dbusx: announce it through dbusx.PropertyChanges", at)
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

func TestPropertiesChangedEmitsAreFoundInEveryShape(t *testing.T) {
	src := `package p
func a() { conn.Emit(path, dbusx.PropertiesInterface+".PropertiesChanged", iface, changed, nil) }
func b() { conn.Emit(path, "org.freedesktop.DBus.Properties.PropertiesChanged", iface, changed, nil) }
func c() { conn.Emit(path, dbusx.PropertiesChanged.Name(), iface, changed, nil) }
func d() { dbusxtest.EmitPropertiesChanged(conn, path, changed) }
func h() { dbusx.PropertiesChanged.Emit(conn, path, changed) }
func e() { DeviceAdded.Emit(conn, path, change) }
func f() { changes.Announce(path, iface, change) }
func g() { log.Printf("%s", dbusx.PropertiesChanged.Name()) }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, at := range propertiesChangedEmits(fset, f) {
		lines = append(lines, at.Line)
	}
	if want := []int{2, 3, 4, 5, 6}; !slices.Equal(lines, want) {
		t.Fatalf("emits found on lines %v, want %v", lines, want)
	}
}

func propertiesChangedEmits(fset *token.FileSet, f *ast.File) []token.Position {
	var found []token.Position
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch callee(call) {
		case "EmitPropertiesChanged":
			found = append(found, fset.Position(call.Pos()))
		case "Emit":
			if mentionsPropertiesChanged(append([]ast.Expr{call.Fun}, call.Args...)) {
				found = append(found, fset.Position(call.Pos()))
			}
		}
		return true
	})
	return found
}

func callee(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

func mentionsPropertiesChanged(args []ast.Expr) bool {
	mentions := false
	for _, arg := range args {
		ast.Inspect(arg, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.BasicLit:
				mentions = mentions || v.Kind == token.STRING && strings.Contains(v.Value, "PropertiesChanged")
			case *ast.Ident:
				mentions = mentions || v.Name == "PropertiesChanged"
			}
			return !mentions
		})
	}
	return mentions
}
