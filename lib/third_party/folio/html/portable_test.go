package html

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// archMath is the functions of package math whose results depend on the
// architecture, which lys calls through third_party/gomath instead.
var archMath = regexp.MustCompile(`^(Sin|Cos|Sincos|Tan|Atan|Atan2|Asin|Acos|Exp|Exp2|Log|Log2|Log10|Pow|Cbrt|Hypot|Erf|Erfc)$`)

// No folio code calls a math function whose result depends on the
// architecture, so a page draws the same bits on amd64 and arm64: the
// arcs of a sunburst drawn with math.Cos and math.Sin moved pixels of
// its golden on arm64.
func TestFolioCallsNoArchitectureDependentMath(t *testing.T) {
	fset := token.NewFileSet()
	var found []string
	err := filepath.WalkDir("..", func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		name := ""
		for _, im := range f.Imports {
			if p, _ := strconv.Unquote(im.Path.Value); p == "math" {
				name = "math"
				if im.Name != nil {
					name = im.Name.Name
				}
			}
		}
		if name == "" {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name && archMath.MatchString(sel.Sel.Name) {
				found = append(found, fset.Position(sel.Pos()).String()+" math."+sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("folio calls math functions whose results depend on the architecture; call gomath's:\n%s", strings.Join(found, "\n"))
	}
}
