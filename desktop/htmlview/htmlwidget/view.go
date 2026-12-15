// Package htmlwidget shows an htmlview Document in place as a widget,
// in the desktop's look.
package htmlwidget

import (
	"image"
	"log"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"recursiveai.org/go/onerender"

	"github.com/stubbedev/lys/desktop/htmlview"
)

// dragSlop is how far, in logical pixels, a press moves before it is a
// drag selecting text rather than a click on what it pressed.
const dragSlop = 4

// cursors maps the CSS cursor keywords a document shows to xcursor
// names; any other keyword keeps the arrow.
var cursors = map[string]string{"pointer": "pointer", "text": "xterm"}

// Config is what a View needs from its host.
type Config struct {
	// Scale is the desktop's text scale: logical pixels per CSS px.
	Scale func() float64
	// OnLink opens the address of a link clicked.
	OnLink func(href string)
	// Log hears what could not be drawn.
	Log *log.Logger
}

// View shows a Document in place: it asks to be as tall as the
// document at the width it is given, and the document's paper fills
// whatever height more it is given, as a page fills a browser's
// window; drawn in tiles as it scrolls into view, never past the view's
// bounds, with selectable text and clickable links. Put it in a Scroll
// that fills its height.
type View struct {
	*widget.DrawingArea
	cfg    Config
	doc    *htmlview.Document
	device float64
	hover  widget.Point
	press  widget.Point
	moved  bool
}

// New returns an empty View.
func New(cfg Config) *View {
	v := &View{DrawingArea: widget.NewDrawingArea(0, 0), cfg: cfg, device: 1}
	v.AddClass("html-view")
	return v
}

// Show puts doc in the view, nil for none, and lets go of the tiles
// drawn of the document it showed.
func (v *View) Show(doc *htmlview.Document) {
	if v.doc != nil && v.doc != doc {
		v.doc.Drop()
	}
	v.doc = doc
	v.InvalidateLayout()
}

// Document is the document shown, nil for none.
func (v *View) Document() *htmlview.Document { return v.doc }

// Viewport is what a document laid out for width logical pixels of the
// view, at its current device scale, is laid out at.
func (v *View) Viewport(width int) htmlview.Viewport {
	scale := v.cfg.Scale()
	return htmlview.Viewport{Width: float64(width) / scale, DPR: scale * v.device}
}

func (v *View) fit(width int) {
	if v.doc == nil || width <= 0 {
		return
	}
	if err := v.doc.Fit(v.Viewport(width)); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
}

// Measure is as tall as the document at the width offered; across, the
// view takes what its parent gives it.
func (v *View) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Row || v.doc == nil {
		return widget.FixedSizes(0)
	}
	if forSize != widget.Unknown {
		v.fit(forSize)
	}
	return widget.FixedSizes(int(math.Ceil(v.doc.Height() * v.cfg.Scale())))
}

// Arrange lays the document out at the width the view is given.
func (v *View) Arrange(r render.Rect) {
	v.DrawingArea.Arrange(r)
	v.fit(r.W)
}

// HitTest is the view itself under p.
func (v *View) HitTest(p widget.Point) widget.Widget { return v.HitLeaf(v, p) }

// Role is a document read in place.
func (v *View) Role() widget.Role { return widget.RoleDocument }

// Paint draws the tiles the canvas's clip reaches within the view,
// drawing those not yet drawn, and forgets the ones far out of view.
func (v *View) Paint(cv *render.Canvas) {
	if device := float64(cv.DeviceScale().Num) / float64(cv.DeviceScale().Denom); device != v.device {
		v.device = device
		v.fit(v.Bounds().W)
	}
	if v.doc == nil {
		return
	}
	prev := cv.PushClip(v.Bounds())
	defer cv.PopClip(prev)
	at := cv.MapRect(v.Bounds())
	clip := cv.Clip()
	from, to := max(clip.Y, at.Y)-at.Y, min(clip.Y+clip.H, at.Y+at.H)-at.Y
	if to <= from {
		return
	}
	if err := v.doc.Draw(from, to, func(tile *image.RGBA, top int) { cv.DrawImageDevice(tile, at.X, at.Y+top) }); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
}

// local is p, in root coordinates, as a document point in CSS px.
func (v *View) local(p widget.Point) (float64, float64) {
	b, scale := v.Bounds(), v.cfg.Scale()
	return float64(p.X-b.X) / scale, float64(p.Y-b.Y) / scale
}

func (v *View) pointer(action onerender.PointerAction, p widget.Point) {
	if v.doc == nil {
		return
	}
	x, y := v.local(p)
	if err := v.doc.Pointer(action, x, y); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.Invalidate()
}

// PressAt starts a selection at p.
func (v *View) PressAt(p widget.Point) {
	v.press, v.moved = p, false
	v.pointer(onerender.PointerDown, p)
}

// DragMove extends the selection to p.
func (v *View) DragMove(p widget.Point) {
	if abs(p.X-v.press.X) > dragSlop || abs(p.Y-v.press.Y) > dragSlop {
		v.moved = true
	}
	v.hover = p
	v.pointer(onerender.PointerMove, p)
}

// PressEnd ends the press where the pointer last was.
func (v *View) PressEnd() { v.pointer(onerender.PointerUp, v.hover) }

// ClickAt opens the link a press that did not drag landed on.
func (v *View) ClickAt(p widget.Point) {
	if v.doc == nil || v.moved {
		return
	}
	if href, ok := v.doc.Link(v.local(p)); ok {
		v.cfg.OnLink(href)
	}
}

// HoverMove records where the pointer is, for its shape.
func (v *View) HoverMove(p widget.Point) { v.hover = p }

// CursorName is the shape the document asks for under the pointer.
func (v *View) CursorName() string {
	if v.doc == nil {
		return ""
	}
	return cursors[v.doc.Cursor(v.local(v.hover))]
}

// SelectedText is the text selected, which copying takes.
func (v *View) SelectedText() (string, bool) {
	if v.doc == nil {
		return "", false
	}
	return v.doc.SelectedText()
}

// KeyAction takes focus, so a copy reads the view's selection; the
// keys themselves scroll the view's Scroll.
func (v *View) KeyAction(widget.KeyAction, widget.Mods) {}

func abs(n int) int { return max(n, -n) }
