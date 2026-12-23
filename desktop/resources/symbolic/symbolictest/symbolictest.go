// Package symbolictest finds the icons that Go sources show, for the tests
// that hold an app to the icons it ships.
package symbolictest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/srcroot"
)

// constants are the packages whose constants are icons, below the module.
var constants = []string{"desktop/resources/symbolic", "lib/icons/stock"}

var iconName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Bundled reports whether desktop/resources holds icon.
func Bundled(icon string) bool {
	_, err := fs.Stat(resources.Icons, path.Join(resources.IconsDir, icon+".svg"))
	return err == nil
}

// Named is the icons that the Go files name, by a constant or spelled, each
// with a place that does. Test files name none.
func Named(t testing.TB, files ...string) map[string]string {
	t.Helper()
	root, module, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	icons := make(map[string]map[string]string, len(constants))
	for _, dir := range constants {
		icons[module+"/"+dir] = values(t, filepath.Join(root, dir))
	}
	named := map[string]string{}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		imported := map[string]map[string]string{}
		for _, spec := range file.Imports {
			if from := icons[unquoted(t, spec.Path)]; from != nil {
				imported[path.Base(unquoted(t, spec.Path))] = from
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if of, ok := n.X.(*ast.Ident); ok {
					if icon := imported[of.Name][n.Sel.Name]; icon != "" {
						named[icon] = fset.Position(n.Pos()).String()
					}
				}
			case *ast.BasicLit:
				if n.Kind != token.STRING {
					return true
				}
				if text := unquoted(t, n); iconname.IsSymbolic(text) && iconName.MatchString(text) {
					named[text] = fset.Position(n.Pos()).String()
				}
			}
			return true
		})
	}
	return named
}

// RequireShipped fails t unless the lines of the file list are the icons that
// the Go files name, and each is bundled.
func RequireShipped(t testing.TB, list string, files ...string) {
	t.Helper()
	text, err := os.ReadFile(list) //nolint:gosec // the caller's list
	if err != nil {
		t.Fatal(err)
	}
	listed := strings.Fields(string(text))
	named := Named(t, files...)
	if len(named) == 0 {
		t.Fatalf("%q name no icon", files)
	}
	for _, icon := range slices.Sorted(maps.Keys(named)) {
		if !slices.Contains(listed, icon) {
			t.Errorf("%s names %s, which %s does not list", named[icon], icon, list)
		}
	}
	for _, icon := range listed {
		if named[icon] == "" {
			t.Errorf("%s lists %s, which nothing names", list, icon)
		}
		if !Bundled(icon) {
			t.Errorf("%s lists %s, which is not bundled", list, icon)
		}
	}
}

// values are the constants of the package in dir, by name. A constant that is
// another one has its value.
func values(t testing.TB, dir string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	spelled, same := map[string]string{}, map[string]string{}
	for _, name := range files {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			constant, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			switch value := constant.Values[0].(type) {
			case *ast.BasicLit:
				spelled[constant.Names[0].Name] = unquoted(t, value)
			case *ast.Ident:
				same[constant.Names[0].Name] = value.Name
			}
			return false
		})
	}
	for name, of := range same {
		spelled[name] = spelled[of]
	}
	if len(spelled) == 0 {
		t.Fatalf("%s has no constants", dir)
	}
	return spelled
}

func unquoted(t testing.TB, literal *ast.BasicLit) string {
	t.Helper()
	text, err := strconv.Unquote(literal.Value)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
