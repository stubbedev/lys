package uigen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestABuilderCallsMutatorsAndNoAppenderOrFailingMethod(t *testing.T) {
	src := `package p
func (w *W) AppendChildren(buf []Widget) []Widget { return buf }
func (w *W) Append(c Widget) *Handle { return nil }
func (w *W) SetGap(n int) {}
func (w *W) Load(path string) error { return nil }
func (w *W) AppendPair(a, b []Widget) []Widget { return a }
`
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"AppendChildren": false, "Append": true, "SetGap": true, "Load": false, "AppendPair": true}
	for _, d := range f.Decls {
		fn := d.(*ast.FuncDecl)
		if got := resultsOK(fn); got != want[fn.Name.Name] {
			t.Errorf("resultsOK(%s) = %v, want %v", fn.Name.Name, got, want[fn.Name.Name])
		}
	}
}
