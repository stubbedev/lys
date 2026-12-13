package touchinput

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// A pen drives the pointer and feeds its samples to the widget under
// it: hovering in range, the tip pressing (a stroke stays with the
// widget it began on), and leaving range ending the hover.
func TestTabletBridge(t *testing.T) {
	area := widget.NewDrawingArea(100, 100)
	var samples []widget.Stylus
	area.OnStylus = func(s widget.Stylus) { samples = append(samples, s) }
	row := widget.NewBox(widget.Row, 0, 0)
	row.Append(area, false)
	row.Append(widget.NewSpacer(100, 100), false)
	widget.SizeWithin(row, widget.Size{W: 200, H: 100})
	row.Arrange(render.Rect{W: 200, H: 100})
	r := &widget.Router{Root: row}
	in := Input{Tracker: widget.TouchTracker{Router: r, Owner: anim.NewClock(time.Now)}}
	frame := func(s wlsession.TabletSample) { in.HandleTabletFrame(s) }
	frame(wlsession.TabletSample{ProximityIn: true, X: 10, Y: 10})
	if r.Hovered() != widget.Widget(area) {
		t.Fatal("a pen in range does not hover")
	}
	frame(wlsession.TabletSample{Down: true, X: 10, Y: 10, Pressure: 0.5, Serial: 3})
	frame(wlsession.TabletSample{X: 150, Y: 10, Pressure: 0.9}) // the stroke wanders off the area
	frame(wlsession.TabletSample{Up: true, X: 150, Y: 10})
	frame(wlsession.TabletSample{ProximityOut: true, X: 150, Y: 10})
	if len(samples) != 4 {
		t.Fatalf("the area took %d samples, want 4 (the stroke's, plus hover)", len(samples))
	}
	if !samples[1].Down || samples[1].Pressure != 0.5 || !samples[2].Down || samples[2].At.X != 150 || samples[3].Down {
		t.Errorf("stroke samples: %+v", samples)
	}
	if r.Hovered() != nil || in.Serial != 3 {
		t.Errorf("after leaving range: hover %v serial %d", r.Hovered(), in.Serial)
	}
}

// tapTarget is a widget that counts its clicks and double clicks.
type tapTarget struct {
	widget.Base
	clicks, doubles int
}

func (w *tapTarget) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }
func (w *tapTarget) Arrange(r render.Rect)                 { w.ArrangeSelf(r) }
func (w *tapTarget) Paint(*render.Canvas)                  {}
func (w *tapTarget) HitTest(p widget.Point) widget.Widget  { return w.HitLeaf(w, p) }
func (w *tapTarget) ClickAt(widget.Point)                  { w.clicks++ }
func (w *tapTarget) DoubleClickAt(widget.Point)            { w.doubles++ }

// A finger's and a pen's taps reach the router with their events' own
// times: two taps within the double-click window pair into a double
// click, two past it click twice.
func TestTapsPairByTheirEventTimes(t *testing.T) {
	const first = 10 * time.Second
	devices := []struct {
		name string
		tap  func(in *Input, id int32, at time.Duration)
	}{
		{"touch", func(in *Input, id int32, at time.Duration) {
			in.HandleTouchDown(wlsession.TouchDown{ID: id, X: 10, Y: 10, Serial: uint32(id), Time: at})
			in.HandleTouchUp(id, at)
		}},
		{"pen", func(in *Input, id int32, at time.Duration) {
			in.HandleTabletFrame(wlsession.TabletSample{Down: true, X: 10, Y: 10, Serial: uint32(id), Time: at})
			in.HandleTabletFrame(wlsession.TabletSample{Up: true, X: 10, Y: 10, Time: at})
		}},
	}
	cases := []struct {
		name            string
		second          time.Duration
		clicks, doubles int
	}{
		{"within the window", first + 100*time.Millisecond, 1, 1},
		{"past the window", first + time.Second, 2, 0},
	}
	for _, d := range devices {
		for _, c := range cases {
			t.Run(d.name+" "+c.name, func(t *testing.T) {
				target := &tapTarget{}
				widget.SizeWithin(target, widget.Size{W: 100, H: 100})
				target.Arrange(render.Rect{W: 100, H: 100})
				in := Input{Tracker: widget.TouchTracker{Router: &widget.Router{Root: target}, Owner: anim.NewClock(time.Now)}}
				d.tap(&in, 1, first)
				d.tap(&in, 2, c.second)
				if target.clicks != c.clicks || target.doubles != c.doubles {
					t.Errorf("clicks = %d, doubles = %d, want %d and %d", target.clicks, target.doubles, c.clicks, c.doubles)
				}
			})
		}
	}
}
