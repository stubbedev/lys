package atspi

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// standUp is a box that stands up children for assistive technology
// alone, as a document view does for the lists it paints itself.
type standUp struct {
	*widget.Box
	kids []widget.Widget
}

func (s *standUp) AppendAccessibleChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, s.kids...)
}

// A document reads as AT-SPI's document text, its headings as headings
// with their level among their attributes, its paragraphs and list items
// as theirs, each serving its text; a widget standing up children is
// read through those, not the children of its tree.
func TestADocumentReadsAsADocument(t *testing.T) {
	for r, want := range map[widget.Role]atspiRoleInfo{
		widget.RoleDocument:  {94, "document text"},
		widget.RoleHeading:   {83, "heading"},
		widget.RoleParagraph: {73, "paragraph"},
		widget.RoleListItem:  {32, "list item"},
	} {
		if got := atspiRoleOf(r); got != want {
			t.Errorf("%v serves %+v, want %+v", r, got, want)
		}
	}
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	label := func(text string, role widget.Role, level int) *widget.RichLabel {
		l := widget.NewRichLabel(widget.TextFace{Font: face, Px: 14}, text, 0)
		l.SetAccessibleRole(role, level)
		return l
	}
	heading, body := label("Title", widget.RoleHeading, 2), label("Body", widget.RoleParagraph, 0)
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "painted, not read", 0), false)
	doc := &standUp{Box: box, kids: []widget.Widget{heading, body}}

	b := &Bridge{ids: map[widget.Widget]int32{}, last: &tree{nodes: map[int32]*anode{}}}
	tr := &tree{nodes: map[int32]*anode{}}
	n := tr.nodes[b.buildFrom(doc, spot{}, tr)]
	b.cur = tr
	if len(n.children) != 2 || tr.nodes[n.children[0]].w != widget.Widget(heading) || tr.nodes[n.children[1]].w != widget.Widget(body) {
		t.Fatalf("the document reads as %d children, want its heading and paragraph", len(n.children))
	}
	h, p := tr.nodes[n.children[0]], tr.nodes[n.children[1]]
	if h.st.Role != widget.RoleHeading || h.st.Level != 2 || !h.ifaces.has(ifText) || h.st.Text != "Title" {
		t.Errorf("the heading reads as %+v, text served %v", h.st, h.ifaces.has(ifText))
	}
	if got := b.attributesOf(h.id); got["level"] != "2" {
		t.Errorf("the heading's attributes are %v, want level 2", got)
	}
	if got := b.attributesOf(p.id); len(got) != 0 || p.st.Role != widget.RoleParagraph || !p.ifaces.has(ifText) {
		t.Errorf("the paragraph reads as %+v with attributes %v", p.st, got)
	}
	heading.SetAccessibleRole(widget.RoleNone, 0)
	if widget.RoleOf(heading) != widget.RoleLabel {
		t.Errorf("a label whose role was taken back reads as %v", widget.RoleOf(heading))
	}
}
