package onerender

import (
	"math"
	"testing"
)

func TestOnlyPaintPropertiesRestyleWithoutALayout(t *testing.T) {
	red := Color{R: 1, A: 1}
	cases := []struct {
		name    string
		display Display
		change  func(st *Style)
		paint   bool
	}{
		{"color", DisplayInline, func(st *Style) { st.Color = red }, true},
		{"background-color", DisplayBlock, func(st *Style) { st.BackgroundColor = red }, true},
		{"text-decoration-color", DisplayInline, func(st *Style) { st.Paint.Deco.Color = red }, true},
		{"outline", DisplayInline, func(st *Style) { st.Paint.Outline.Width = 2 }, true},
		{"box-shadow", DisplayBlock, func(st *Style) { st.Paint.BoxShadow = []ShadowSpec{{Color: red}} }, true},
		{"border-color of a block", DisplayBlock, func(st *Style) { st.BorderColor[0] = red }, true},
		{"border-color of a table cell", DisplayTableCell, func(st *Style) { st.BorderColor[0] = red }, false},
		{"font-weight", DisplayInline, func(st *Style) { st.FontWeight = 700 }, false},
		{"padding", DisplayInline, func(st *Style) { st.Padding[1] = PxLength(12) }, false},
		{"display", DisplayInline, func(st *Style) { st.Display = DisplayInlineBlock }, false},
		{"colour and weight together", DisplayInline, func(st *Style) { st.Color, st.FontWeight = red, 700 }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			old := NewStyle()
			old.Display = c.display
			st := new(Style)
			*st = *old
			c.change(st)
			if got := paintsOnly(old, st); got != c.paint {
				t.Errorf("a change of %s restyles in paint alone %v, want %v", c.name, got, c.paint)
			}
		})
	}
}

func TestAnAutoUnderlineOffsetEqualsItself(t *testing.T) {
	a := NewStyle()
	a.Paint.Deco.Offset = math.NaN()
	b := new(Style)
	*b = *a
	if !styleEq(a, b) {
		t.Error("two styles that both leave the underline offset auto compare unequal")
	}
	b.Paint.Deco.Offset = 1
	if styleEq(a, b) {
		t.Error("an auto underline offset equals one of 1 px")
	}
}
