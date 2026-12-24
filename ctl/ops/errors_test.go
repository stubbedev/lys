package ops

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

	"github.com/stubbedev/lys/ctl/locale"
)

// TestAnErrorIsForAnyFrontend reads the errors that the operations make, in
// English: a client of lys-mcp gets them too, and has no flags to give.
func TestAnErrorIsForAnyFrontend(t *testing.T) {
	commandLine := regexp.MustCompile(`(^|[\s(])--?[a-z]|lysctl|give [A-Z]|command line`)
	makers := map[string]bool{"locale.Fail": true, "locale.Wrap": true, "op.Fail": true}
	files := token.NewFileSet()
	read := 0
	err := filepath.WalkDir(".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			maker, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			from, ok := maker.X.(*ast.Ident)
			if !ok || !makers[from.Name+"."+maker.Sel.Name] {
				return true
			}
			for _, argument := range call.Args {
				if text, ok := argument.(*ast.BasicLit); ok && text.Kind == token.STRING {
					read++
					said, err := strconv.Unquote(text.Value)
					if err != nil {
						t.Fatal(err)
					}
					said = locale.English().Get(said)
					if found := commandLine.FindString(said); found != "" {
						t.Errorf("%s: %q speaks of the command line, in %q", files.Position(call.Pos()), said, found)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil || read == 0 {
		t.Fatalf("read %d errors: %v", read, err)
	}
}
