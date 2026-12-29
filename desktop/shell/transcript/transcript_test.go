package transcript

import (
	"image"
	"maps"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/preview"
	uidoc "github.com/stubbedev/lys/ui/document"
)

func TestTypedTextIsAsTypedButForFencedCode(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []uidoc.Block
	}{
		{"markup stays", "a *b* # c\n- d", []uidoc.Block{Plain("a *b* # c\n- d")}},
		{"a fence", "see\n```go\na := 1\n\nb\n```\nok", []uidoc.Block{Plain("see"), uidoc.Code{Text: "a := 1\n\nb", Language: "go"}, Plain("ok")}},
		{"an open fence", "see\n```go\na", []uidoc.Block{Plain("see\n```go\na")}},
		{"nothing", "", nil},
	} {
		if got := Typed(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %#v, want %#v", c.name, got, c.want)
		}
	}
}

func TestOnlyAnItemThatChangedIsMadeAgain(t *testing.T) {
	m := maker{pictures: preview.NewProsePictures(preview.Sources{}, "", image.Pt(1, 1))}
	item := func(name, text string) Item {
		return Item{Name: name, Of: []string{text}, Section: func() uidoc.SectionSpec { return uidoc.SectionSpec{Blocks: Typed(text)} }}
	}
	m.document(t.Context(), []Item{item("asked", "a"), item("answered", "b")})
	first := maps.Clone(m.made)
	m.document(t.Context(), []Item{item("asked", "a"), item("answered", "b c")})
	if m.made["asked"].section != first["asked"].section || m.made["answered"].section == first["answered"].section {
		t.Error("the message that stayed was made again, or the one that grew was not")
	}
	if doc := m.document(t.Context(), []Item{item("answered", "b c")}); len(m.made) != 1 || doc.Rows() != 1 {
		t.Errorf("%d items are held for a document of %d rows, want one of each", len(m.made), doc.Rows())
	}
}
