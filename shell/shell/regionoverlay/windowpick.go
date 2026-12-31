package regionoverlay

import (
	"context"
	"image"
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func rectOf(w sharepickeripc.Window) image.Rectangle {
	return image.Rect(int(w.X), int(w.Y), int(w.X+w.Width), int(w.Y+w.Height))
}

// WindowAt is the frontmost of windows, listed front to back on each
// output, that output shows at the global point p.
func WindowAt(windows []sharepickeripc.Window, output string, p image.Point) (sharepickeripc.Window, bool) {
	i := slices.IndexFunc(windows, func(w sharepickeripc.Window) bool { return w.Output == output && p.In(rectOf(w)) })
	if i < 0 {
		return sharepickeripc.Window{}, false
	}
	return windows[i], true
}

// Picked is a window pick's answer: the window clicked, or the screen
// Enter shares.
type Picked struct {
	// Window is the clicked window's ID, "" when Enter chose the screen.
	Window string
	// Screen is the output Enter shared.
	Screen string
}

// windowOutline is the line around a window not under the pointer.
var windowOutline = render.RGBA(255, 255, 255, 96)

// WindowPick is the click-to-pick overlay: a layer surface on every
// monitor dims the desktop and outlines the windows a click can pick,
// the one under the pointer cleared and outlined in the accent. A click
// picks it, Enter shares the screen where the request offers one, and
// Escape gives up. Request is its only entry point; everything else
// runs on the lys-ui loop goroutine.
type WindowPick struct {
	app     *app.Application
	gate    *Gate
	outputs func() []*app.Output
	font    render.Font
	sheet   *widget.Stylesheet

	reply    chan windowResult
	surfaces []*app.LayerWindow
	areas    []*windowArea
	windows  []sharepickeripc.Window
	screen   string
	// pointer is the last global pointer position any surface saw;
	// onSurface is false once it left them all.
	pointer   image.Point
	onSurface bool
}

type windowResult struct {
	picked Picked
	ok     bool
}

// NewWindowPick builds the click-to-pick overlay on d.
func NewWindowPick(d Deps) *WindowPick {
	return &WindowPick{app: d.App, gate: d.Gate, outputs: d.Outputs, font: d.Font, sheet: d.Sheet}
}

// Request opens the overlay over windows, listed front to back on each
// output, and blocks until a click picks one or Enter shares screen
// ("" offers no screen): ok. Escape, or ctx ending, answers not ok
// without an error; another capture session holding the gate answers
// ErrBusy. Call it from any goroutine but the loop's.
func (o *WindowPick) Request(ctx context.Context, windows []sharepickeripc.Window, screen string) (Picked, bool, error) {
	r, err := OpenSession(ctx, o.gate, AppLoop(o.app), Request[windowResult]{
		Show: func(_ map[string]render.StillImage, ch chan windowResult) {
			o.show(ch, windows, screen)
		},
		Cancel: o.cancelOpen,
	})
	return r.picked, r.ok, err
}

// Hovered is the window under the pointer, on the loop.
func (o *WindowPick) Hovered() (sharepickeripc.Window, bool) {
	if !o.onSurface {
		return sharepickeripc.Window{}, false
	}
	for _, a := range o.areas {
		if o.pointer.In(a.mon.rect()) {
			return WindowAt(o.windows, a.mon.Connector, o.pointer)
		}
	}
	return sharepickeripc.Window{}, false
}

// cancelOpen answers the request at ch, if it is still the open one, as
// cancelled.
func (o *WindowPick) cancelOpen(ch chan windowResult) {
	if o.reply == ch {
		o.cancel()
	}
}

// show maps one surface per monitor for the request.
func (o *WindowPick) show(ch chan windowResult, windows []sharepickeripc.Window, screen string) {
	o.reply, o.windows, o.screen, o.onSurface = ch, windows, screen, false
	for _, out := range o.outputs() {
		a := &windowArea{o: o, mon: MonitorOf(out)}
		a.AddClass("region-overlay-area")
		if o.font != nil {
			items := []legendItem{{[]keyCap{{icon: symbolic.Mouse}}, "window-pick-click"}}
			if screen != "" {
				items = append(items, legendItem{[]keyCap{{icon: symbolic.CornerDownLeft}}, "window-pick-screen"})
			}
			a.legend = legend(o.font, append(items, legendItem{[]keyCap{{text: "Esc"}}, "window-pick-picker"})...)
		}
		layer, err := o.app.NewLayer(SurfaceOn(out, layers.WindowPick, overlayRoot(a, o.sheet),
			keys.OnKey(o.app.KeySym, func(_ *widget.Router, sym xkb.Keysym, _ app.Mods) { o.key(sym) })))
		if err != nil {
			log.Printf("window pick: surface on %s: %v", a.mon.Connector, err)
			continue
		}
		o.surfaces = append(o.surfaces, layer)
		o.areas = append(o.areas, a)
	}
	if len(o.surfaces) == 0 {
		log.Print("window pick: no surface could be mapped")
		o.cancel()
	}
}

// finish tears the surfaces down and answers the open request, if any,
// with p.
func (o *WindowPick) finish(p Picked) { o.answer(windowResult{picked: p, ok: true}) }

// cancel tears the surfaces down and answers the open request, if any,
// with no pick.
func (o *WindowPick) cancel() { o.answer(windowResult{}) }

// answer tears the surfaces down and answers the open request, if any.
func (o *WindowPick) answer(r windowResult) {
	for _, s := range o.surfaces {
		s.Close()
	}
	o.surfaces, o.areas, o.windows = nil, nil, nil
	if o.reply != nil {
		o.reply <- r
		o.reply = nil
	}
}

// key handles the overlay's keys by the symbol the seat's keymap gives
// them: Escape gives up, Enter shares the offered screen.
func (o *WindowPick) key(sym xkb.Keysym) {
	switch sym {
	case xkb.KeyEscape:
		o.cancel()
	case xkb.KeyReturn, xkb.KeyKPEnter:
		if o.screen != "" {
			o.finish(Picked{Screen: o.screen})
		}
	}
}

// click picks the window under the global point p; a click on none
// does nothing.
func (o *WindowPick) click(p image.Point) {
	o.pointer, o.onSurface = p, true
	if w, ok := o.Hovered(); ok {
		o.finish(Picked{Window: w.ID})
	}
}

// point takes the pointer to the global point p, on a surface or off them
// all, and repaints the window that it left and the one that it reached.
func (o *WindowPick) point(p image.Point, on bool) {
	was, lit := o.Hovered()
	o.pointer, o.onSurface = p, on
	now, lights := o.Hovered()
	if was == now {
		return
	}
	if lit {
		o.repaint(was)
	}
	if lights {
		o.repaint(now)
	}
}

// repaint owes the surface of w's output what w's look covers.
func (o *WindowPick) repaint(w sharepickeripc.Window) {
	for _, a := range o.areas {
		if a.mon.Connector == w.Output {
			a.InvalidateRect(a.local(rectOf(w).Inset(-accentReach)))
		}
	}
}

// windowArea is one monitor's drawing area: the wash, the windows'
// outlines, the hovered window's hole and the legend.
type windowArea struct {
	widget.Base
	o      *WindowPick
	mon    Monitor
	legend *widget.Box
}

// Children are the legend.
func (a *windowArea) Children() []widget.Widget { return a.AppendChildren(nil) }

// AppendChildren appends the legend onto buf, the buffered tree walks'
// form.
func (a *windowArea) AppendChildren(buf []widget.Widget) []widget.Widget {
	if a.legend == nil {
		return buf
	}
	return append(buf, a.legend)
}

// Arrange lays the legend centred at the bottom of the surface.
func (a *windowArea) Arrange(r render.Rect) {
	a.ArrangeSelf(r)
	if a.legend == nil {
		return
	}
	widget.SetParents(a, a.legend)
	size := widget.SizeWithin(a.legend, widget.Size{W: r.W, H: r.H})
	widget.ArrangeOwn(a.legend, render.Rect{X: r.X + (r.W-size.W)/2, Y: r.Y + r.H - legendMargin - size.H, W: size.W, H: size.H})
}

// Measure asks for nothing: the area takes the whole output.
func (a *windowArea) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

func (a *windowArea) HitTest(p widget.Point) widget.Widget { return a.HitLeaf(a, p) }

// global maps a surface-local point to the layout.
func (a *windowArea) global(p widget.Point) image.Point {
	b := a.Bounds()
	return image.Pt(a.mon.X+p.X-b.X, a.mon.Y+p.Y-b.Y)
}

// CursorName implements widget.CursorNamer: a hand over a window a
// click picks.
func (a *windowArea) CursorName() string {
	if _, ok := a.o.Hovered(); ok {
		return xcursor.ShapePointer
	}
	return xcursor.ShapeDefault
}

// HoverMove implements widget.HoverMover: the window under the pointer
// lights up.
func (a *windowArea) HoverMove(p widget.Point) {
	a.o.point(a.global(p), true)
}

// SetHovered implements widget.HoverSetter: leaving every surface
// lights none.
func (a *windowArea) SetHovered(on bool) {
	if !on {
		a.o.point(a.o.pointer, false)
	}
}

// ClickAt implements widget.Clicker: a click picks the window under it.
func (a *windowArea) ClickAt(p widget.Point) { a.o.click(a.global(p)) }

// local maps a global rectangle into this surface's coordinates.
func (a *windowArea) local(r image.Rectangle) render.Rect {
	b := a.Bounds()
	return render.Rect{X: r.Min.X - a.mon.X + b.X, Y: r.Min.Y - a.mon.Y + b.Y, W: r.Dx(), H: r.Dy()}
}

// Paint washes the monitor and draws its windows back to front, each
// covering the outlines of those behind it: the hovered one as a hole
// in the wash outlined in the accent, the others outlined faintly.
func (a *windowArea) Paint(cv *render.Canvas) {
	dev := cv.MapRect(a.Bounds())
	wash := render.Color(dimAlpha << 24)
	cv.ClearDevice(dev, wash)
	hovered, lit := a.o.Hovered()
	for _, w := range slices.Backward(a.o.windows) {
		if w.Output != a.mon.Connector {
			continue
		}
		r := a.local(rectOf(w))
		if lit && w == hovered {
			cv.ClearDevice(cv.MapRect(r).Intersect(dev), 0)
			strokeAccent(cv, r, widget.CascadeColor(a))
			continue
		}
		cv.ClearDevice(cv.MapRect(r).Intersect(dev), wash)
		cv.BorderRect(r, 1, windowOutline)
	}
	if a.legend != nil {
		widget.PaintChild(cv, a.legend)
	}
}
