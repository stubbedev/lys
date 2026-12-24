package inspect

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func panelPixels(p *Panel, size widget.Size, num int) []byte {
	scale := render.FractionalScale(num)
	w, h := size.W*num/render.FractionalDenom, size.H*num/render.FractionalDenom
	pix := make([]byte, render.Stride(w)*h)
	p.Paint(render.NewScaled(pix, render.Stride(w), w, h, scale))
	return pix
}

// A theme's stylesheet, however strong, leaves the panel as it is.
func TestAThemeDoesNotReachThePanel(t *testing.T) {
	rows := []Row{{"window: frame 1", headingColor}, {"M measured 3", textColor}}
	room := widget.Size{W: panelWidth, H: 200}
	draw := func() []byte {
		p := NewPanel()
		return panelPixels(p, p.Show(rows, room), render.FractionalDenom)
	}
	plain := draw()
	if !bytes.ContainsFunc(plain, func(r rune) bool { return r != 0 }) {
		t.Fatal("the panel draws nothing")
	}
	sheet := widget.AddStylesheet(`
		* { color: #000 !important; background: #000 !important; font-size: 40px !important; opacity: 0.1 !important; padding: 30px !important; }
		label { visibility: hidden; }`, widget.StylePriorityUser)
	defer sheet.Remove()
	if !bytes.Equal(draw(), plain) {
		t.Error("a stylesheet changed the panel")
	}
}

// The panel shows the rows that fit and says how many did not, its text
// following the scale.
func TestAPanelShowsWhatFits(t *testing.T) {
	var rows []Row
	for range 50 {
		rows = append(rows, Row{"a row", textColor})
	}
	p := NewPanel()
	room := widget.Size{W: panelWidth, H: 160}
	size := p.Show(rows, room)
	if size.W != room.W || size.H > room.H {
		t.Errorf("the panel takes %v of %v", size, room)
	}
	kids := p.root.Children()
	last := kids[len(kids)-1].(*widget.Label).Text()
	if !strings.HasPrefix(last, "+") || !strings.Contains(last, " more") {
		t.Errorf("the last row reads %q, want how many did not fit", last)
	}
	if b := kids[len(kids)-1].(*widget.Label).Bounds(); b.Y+b.H > size.H {
		t.Errorf("the last row ends at %d, past the panel's %d", b.Y+b.H, size.H)
	}
	if small := p.Show(rows[:2], room); small.H >= size.H || len(p.root.Children()) != 2 {
		t.Errorf("two rows take %v with %d labels", small, len(p.root.Children()))
	}
	if one, two := panelPixels(p, size, 120), panelPixels(p, size, 240); len(two) != 4*len(one) {
		t.Errorf("at twice the scale the panel has %d bytes, at one %d", len(two), len(one))
	}
}

// The panel goes to the corner that covers least of what is looked at,
// and beside a window too small to hold it.
func TestAPanelKeepsOutOfTheWay(t *testing.T) {
	window := widget.Size{W: 800, H: 600}
	room, inside := Room(window)
	if !inside {
		t.Fatal("a panel has no room in an 800x600 window")
	}
	size := widget.Size{W: room.W, H: 200}
	inWindow := render.Rect{W: window.W, H: window.H}
	free := Place(window, size, inside, SideBelow, nil)
	if free.Intersect(inWindow) != free {
		t.Errorf("the panel at %v leaves the window", free)
	}
	moved := Place(window, size, inside, SideBelow, []render.Rect{free})
	if !moved.Intersect(free).Empty() {
		t.Errorf("the panel at %v covers the pick at %v", moved, free)
	}
	bar := widget.Size{W: 800, H: 32}
	room, inside = Room(bar)
	if inside {
		t.Fatal("a panel fits a bar")
	}
	for side, off := range map[Side]func(render.Rect) bool{
		SideBelow: func(r render.Rect) bool { return r.Y >= bar.H },
		SideAbove: func(r render.Rect) bool { return r.Y+r.H <= 0 },
		SideRight: func(r render.Rect) bool { return r.X >= bar.W },
		SideLeft:  func(r render.Rect) bool { return r.X+r.W <= 0 },
	} {
		if at := Place(bar, size, inside, side, nil); !off(at) {
			t.Errorf("on side %d the panel is at %v, over the bar", side, at)
		}
	}
}
