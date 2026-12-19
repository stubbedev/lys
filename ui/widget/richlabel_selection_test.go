package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestRichLabelSelectionFillsFromItsSelectionNode(t *testing.T) {
	a := Current().Accent
	for _, tc := range []struct {
		name, css string
		want      render.Color
	}{
		{"the accent by default", `label { background-color: #000000; }`, render.RGBA(a.R(), a.G(), a.B(), selectionAlpha)},
		{"the stylesheet's background", `label { background-color: #000000; } label > selection { background-color: #0000ff; }`, render.RGB(0, 0, 0xff)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loadCSS(t, tc.css)
			l := NewRichLabel(TextFace{Font: testFace(t), Px: 14}, "selected", render.RGB(0xff, 0xff, 0xff))
			const w, h = 120, 30
			arrangeTree(t, l, w, h)
			l.SetSelection(0, 8)
			if fill, _ := l.sel.Colors(); fill != tc.want {
				t.Fatalf("selection fill %v, want %v", fill, tc.want)
			}
			data := make([]byte, render.Stride(w)*h)
			l.Paint(render.New(data, render.Stride(w), w, h))
			band := l.SelectionBands(0, 8)[0]
			want := render.RGB(0, 0, 0xff)
			if got := pxAt(data, w, band.X, band.Y); (got == want) != (tc.want == want) {
				t.Errorf("the band's corner painted %v with fill %v", got, tc.want)
			}
		})
	}
}
