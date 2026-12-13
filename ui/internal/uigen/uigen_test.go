package uigen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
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

func TestATextFaceParameterComesFromTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	src := `package widget

import "github.com/stubbedev/lys/lib/render"

type node struct{}

type TextFace struct {
	Font render.Font
	Px   float64
}

type Label struct{ node }

func (l *Label) Paint() {}

func NewLabel(text string, face TextFace) *Label { return nil }

type Glyph struct{ node }

func (g *Glyph) Paint() {}

func NewGlyph(font render.Font, gap float64) *Glyph { return nil }
`
	if err := os.WriteFile(filepath.Join(dir, "widget.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{
		"func Label(text string) *LabelBuilder {",
		"widget.NewLabel(text, widget.TextFace{Font: s.face(b.face), Px: s.size(b.size)})",
		"func (b *LabelBuilder) Font(tf widget.TextFace) *LabelBuilder {",
		"func Glyph(font render.Font, gap float64) *GlyphBuilder {",
		"widget.NewGlyph(font, gap)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the generated builders lack %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "func (b *GlyphBuilder) Font(") {
		t.Errorf("a builder whose constructor takes no text face from the environment has a Font method:\n%s", got)
	}
}
