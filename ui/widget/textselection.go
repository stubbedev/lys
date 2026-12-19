package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

const selectionAlpha = 90

// TextSelection is the `selection` node under a widget that shows
// selectable text, as GTK names it (`text > selection`): its background
// fills what is selected, under the glyphs, and its color, where it
// declares one, inks them.
type TextSelection struct{ stylePart }

// NewTextSelection returns the selection node of owner.
func NewTextSelection(owner Widget) *TextSelection {
	s := &TextSelection{}
	s.SetElement("selection")
	setParents(owner, s)
	return s
}

// Colors is the fill under selected text, the theme's accent at
// selectionAlpha where the node names no background, and the ink over
// it, zero where the text keeps its own.
func (s *TextSelection) Colors() (fill, ink render.Color) {
	return selectionColors(s.style(s))
}

func selectionColors(v *style.Values) (fill, ink render.Color) {
	a := Current().Accent
	fill = render.RGBA(a.R(), a.G(), a.B(), selectionAlpha)
	if v.Declares(style.PropBackgroundColor) {
		fill = v.Background
	}
	if v.Declares(style.PropColor) {
		ink = v.Color
	}
	return fill, ink
}
