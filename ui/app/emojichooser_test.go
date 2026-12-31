package app

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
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

// The chooser opens at the cost of its first category; the others come one a
// frame, below what shows, and none of them moves or redraws that.
func TestTheEmojiChooserBuildsACategoryAFrame(t *testing.T) {
	face := testFace(t)
	p := newEmojiPicker(face, face, func(string) {})
	now := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return now })
	t.Cleanup(widget.Host(p, clock))
	room := widget.Size{W: 400, H: 600}
	frame := func() widget.Size {
		size := widget.SizeWithin(p, room)
		p.Arrange(render.Rect{W: size.W, H: size.H})
		widget.AttachAnimations(clock)
		widget.CollectDamage(p)
		return size
	}
	flows := func() (out []*widget.FlowBox) {
		for _, w := range p.categories.Children()[0].(*widget.Box).Children() {
			if f, ok := w.(*widget.FlowBox); ok {
				out = append(out, f)
			}
		}
		return out
	}
	opened := frame()
	first := flows()[0]
	held := first.Children()
	at := held[0].(widget.Boundser).Bounds()
	categories := emoji.Categories()
	for i := range categories {
		all := flows()
		if len(all) != i+1 {
			t.Fatalf("frame %d has %d categories, want %d", i, len(all), i+1)
		}
		if got, want := all[i].Len(), len(categories[i].Items); got != want {
			t.Errorf("%s has %d emoji, want %d", categories[i].Name, got, want)
		}
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
		if size := frame(); size != opened {
			t.Errorf("frame %d takes %v, want %v as it opened", i, size, opened)
		}
	}
	if got := len(flows()); got != len(categories) {
		t.Errorf("a frame after the last category there are %d, want %d", got, len(categories))
	}
	if !slices.Equal(first.Children(), held) || held[0].(widget.Boundser).Bounds() != at {
		t.Error("what showed is made again or moved")
	}
	if clock.Active() {
		t.Error("the chooser goes on asking for frames")
	}
}
