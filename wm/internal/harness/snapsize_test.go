package harness

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cxdg "github.com/stubbedev/lys/wm/internal/protocol/client/xdgshell"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const gridCell = 8

func onGrid(asked image.Point) image.Point {
	return image.Pt(asked.X/gridCell*gridCell, asked.Y/gridCell*gridCell)
}

func TestAFloatingWindowThatSnapsToAGridIsFramedAroundWhatItDraws(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		edge  cxdg.XdgToplevelResizeEdge
		steps []image.Point
		kept  func(r image.Rectangle) image.Point
	}{
		"from the bottom right": {cxdg.XdgToplevelResizeEdgeBottomRight, []image.Point{{3, 1}, {7, 5}, {9, 9}, {12, 11}}, func(r image.Rectangle) image.Point { return r.Min }},
		"from the top left":     {cxdg.XdgToplevelResizeEdgeTopLeft, []image.Point{{-3, -1}, {-7, -5}, {-9, -9}, {-12, -11}}, func(r image.Rectangle) image.Point { return r.Max }},
	} {
		t.Run(name, func(t *testing.T) {
			h := StartWith(t, clientDragConfig, small)
			cl, seat, in, w := floatingClient(t, h, "grid", func(w *testclient.Window) error {
				w.Fits = onGrid
				return nil
			})
			from := h.titledRect("grid")
			serial := pressOn(h, cl, in, image.Pt(80, 50))
			request(t, cl, func() error { return w.Toplevel.Resize(seat, serial, c.edge) })
			for _, by := range c.steps {
				asks := w.Configures
				h.movePointer(image.Pt(80, 50).Add(by))
				grown := image.Pt(max(by.X, -by.X), max(by.Y, -by.Y))
				size := onGrid(from.Size().Add(grown))
				want := image.Rectangle{Min: c.kept(from), Max: c.kept(from).Add(size)}
				if c.kept(from) == from.Max {
					want = image.Rectangle{Min: from.Max.Sub(size), Max: from.Max}
				}
				cl.DispatchUntil("the client at the step", func() bool { return w.Configures > asks && w.Logical == size })
				cl.Sync()
				h.settledAt("grid", want)
				frame := h.Rendered(0)
				for _, corner := range []image.Point{want.Min, want.Max.Sub(image.Pt(1, 1))} {
					if got := pixel(frame, corner.X, corner.Y); got != redColor {
						t.Errorf("dragged by %v: the corner %v shows %v, want the window's own colour", by, corner, got)
					}
				}
			}
			at := h.titledRect("grid")
			h.button(false)
			cl.Sync()
			h.settledAt("grid", at)
		})
	}
}

func TestSmallResizesOfAGridWindowAddUpToACell(t *testing.T) {
	t.Parallel()
	h := StartWith(t, clientDragConfig, small)
	c, _, _, w := floatingClient(t, h, "grid", func(w *testclient.Window) error {
		w.Fits = onGrid
		return nil
	})
	at := h.titledRect("grid").Min
	for _, width := range []int{80, 80, 88} {
		asks := w.Configures
		h.dispatch("resizeactive 3 0")
		c.DispatchUntil("the client asked", func() bool { return w.Configures > asks })
		c.Sync()
		h.settledAt("grid", image.Rectangle{Min: at, Max: at.Add(image.Pt(width, 48))})
	}
}

func TestAFloatingWindowTakesTheSizeItsClientPicks(t *testing.T) {
	t.Parallel()
	for name, size := range map[string]image.Point{"smaller": {40, 30}, "larger": {120, 80}} {
		t.Run(name, func(t *testing.T) {
			h := StartWith(t, func(cfg *compositor.Config) {
				clientDragConfig(cfg)
				cfg.Decor.BorderWidth = 2
				cfg.Decor.ActiveBorder = render.SolidBorder(render.Straight{G: 0xff, A: 0xff})
			}, small)
			c := testclient.Connect(t, h.Socket())
			app := c.Window("app", fillRed)
			app.AwaitMapped("the window behind to map")
			dialog := c.Dialog(app, "dialog", fill(quickLookColor))
			dialog.AwaitMapped("the dialog to map")
			dialog.Stop()
			c.Sync()
			resize(t, c, dialog, size)
			want := wm.Centered(image.Rectangle{Max: small.Size}, size)
			h.settledAt("dialog", want)
			frame := h.Rendered(0)
			for what, p := range map[string]struct {
				at    image.Point
				color [3]byte
			}{
				"inside the corner":    {want.Min, quickLookColor},
				"the border beside it": {want.Min.Sub(image.Pt(1, 1)), greenColor},
				"the window behind":    {want.Min.Sub(image.Pt(3, 3)), redColor},
			} {
				if got := pixel(frame, p.at.X, p.at.Y); got != p.color {
					t.Errorf("%s at %v shows %v, want %v", what, p.at, got, p.color)
				}
			}
			h.movePointer(want.Min.Sub(image.Pt(4, 4)))
			h.Eventually("the pointer beside the border on the window behind", func(_ *headless.Backend, comp *compositor.Compositor) bool {
				f := comp.Seat().PointerFocus()
				return f != nil && f == comp.Toplevels()[0].Surface()
			})
		})
	}
}

func TestADraggedWindowThatStopsAnsweringKeepsItsFrameAroundWhatItShows(t *testing.T) {
	t.Parallel()
	h := StartWith(t, clientDragConfig, small)
	c, seat, in, w := floatingClient(t, h, "mute", noSetup)
	from := h.titledRect("mute")
	serial := pressOn(h, c, in, image.Pt(80, 50))
	request(t, c, func() error { return w.Toplevel.Resize(seat, serial, cxdg.XdgToplevelResizeEdgeLeft) })
	w.Answer = testclient.AnswerNever
	asks := w.Configures
	for _, x := range []int{70, 65, 60} {
		h.movePointer(image.Pt(x, 50))
		c.DispatchUntil("the client asked", func() bool { return w.Configures > asks })
		h.Eventually("the wait for its answer over", landed)
		h.settledAt("mute", from)
	}
	h.button(false)
	h.settledAt("mute", from)
	c.DispatchUntil("the client asked for where the drag ended", func() bool { return w.Configures > asks+1 })
	request(t, c, w.AnswerLatest)
	h.settledAt("mute", image.Rect(from.Min.X-20, from.Min.Y, from.Max.X, from.Max.Y))
}

func TestAWindowSmallerThanItsSlotKeepsTheSlot(t *testing.T) {
	t.Parallel()
	backdrop := [3]byte{compositor.Background.R(), compositor.Background.G(), compositor.Background.B()}
	black := [3]byte{}
	for _, tt := range []struct {
		name, action string
		drawn        image.Rectangle
		beside       [3]byte
	}{
		{"tiled", "", image.Rect(0, 0, 140, 90), backdrop},
		{"maximized", "maximize", image.Rect(0, 0, 140, 90), backdrop},
		{"fullscreen", "fullscreen", image.Rect(10, 5, 150, 95), black},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := StartWith(t, clientDragConfig, small)
			c := testclient.Connect(t, h.Socket())
			w := c.WindowWith("slot", fillRed, func(w *testclient.Window) error {
				w.Fits = func(asked image.Point) image.Point { return asked.Sub(image.Pt(20, 10)) }
				return nil
			})
			w.AwaitMapped("the window to map")
			if tt.action != "" {
				h.dispatch(tt.action)
			}
			c.Sync()
			h.settledAt("slot", image.Rectangle{Max: small.Size})
			frame := h.Rendered(0)
			for _, p := range []image.Point{tt.drawn.Min, tt.drawn.Max.Sub(image.Pt(1, 1))} {
				if got := pixel(frame, p.X, p.Y); got != redColor {
					t.Errorf("%v shows %v, want the window at %v", p, got, tt.drawn)
				}
			}
			for _, p := range []image.Point{{155, 50}, {80, 97}} {
				if got := pixel(frame, p.X, p.Y); got != tt.beside {
					t.Errorf("%v shows %v beside the window, want %v", p, got, tt.beside)
				}
			}
		})
	}
}
