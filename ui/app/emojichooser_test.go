package app

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/emoji"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheEmojiChooserRedrawsWhatASearchChanges(t *testing.T) {
	face, picked := testFace(t), ""
	p := newEmojiPicker(face, face, func(e string) { picked = e })
	frame := func() {
		for range 3 {
			widget.SizeWithin(p, widget.Size{W: 400, H: 320})
			p.Arrange(render.Rect{W: 400, H: 320})
		}
		widget.CollectDamage(p)
	}
	frame()
	if !widget.IsVisible(p.categories) || widget.IsVisible(p.grid) {
		t.Fatal("it does not open on the categories")
	}
	p.show("cat")
	frame()
	if widget.IsVisible(p.categories) || len(p.found.All()) == 0 {
		t.Fatalf("a search finds %d emoji", len(p.found.All()))
	}
	was := widget.DamageGeneration()
	p.show("cat")
	if widget.DamageGeneration() != was {
		t.Error("a search that finds the same redraws")
	}
	b := p.grid.Children()[0].(widget.Boundser).Bounds()
	p.grid.ClickAt(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	if want := emoji.Matches("cat", 1)[0].Glyph; picked != want {
		t.Errorf("a click picks %q, want %q", picked, want)
	}
	p.show("no emoji is called this")
	if frame(); len(p.grid.Children()) != 0 {
		t.Error("a search that finds nothing leaves what was found")
	}
	if p.show(""); !widget.IsVisible(p.categories) {
		t.Error("a search that ends does not bring the categories back")
	}
}
