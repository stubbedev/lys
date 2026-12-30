// Package htmlwidget shows an htmlview Document in place as a widget,
// in the desktop's look.
package htmlwidget

import (
	"errors"
	"image"
	"log"
	"math"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// dragSlop is how far, in logical pixels, a press moves before it is a
// drag selecting text rather than a click on what it pressed.
const dragSlop = 4

// Config is what a View needs from its host.
type Config struct {
	// Scale is the desktop's text scale: logical pixels per CSS px.
	Scale func() float64
	// OnLink opens the address of a link clicked.
	OnLink func(href string)
	// Invoke runs fn on the view's loop, from any goroutine: what is made for
	// the document off it, a picture decoded or a layout for another width,
	// comes back to be shown through Invoke.
	Invoke func(fn func())
	// Log hears what could not be drawn.
	Log *log.Logger
	// OnReading hears how the reader chose to read the document, for a host
	// that lays it out anew later.
	OnReading func(htmlview.Reading)
	// Font labels the view's context menu.
	Font render.Font
}

// View shows a Document in place: it asks to be as tall as the
// document at the width it is given, and the document's paper fills
// whatever height more it is given, as a page fills a browser's
// window; drawn in tiles as it scrolls into view, never past the view's
// bounds, with selectable text and clickable links. A Page scrolls it; in
// none, a document wider than the view is drawn as small as fits.
type View struct {
	*widget.DrawingArea
	cfg       Config
	page      *Page
	doc       *htmlview.Document
	selection *widget.TextSelection
	edge      widget.EdgeScroll
	hover     widget.Point
	shape     string
	press     press
	next      press
	// playing holds the frame each picture that moves shows.
	playing map[htmlview.Playing]*anim.Timer
}

// press is a primary press: how many presses its run counts, whether
// it extends the selection, where it landed, and whether it dragged.
type press struct {
	clicks   int
	extend   bool
	at       widget.Point
	dragging bool
	moved    bool
}

// single is a press not part of a run.
var single = press{clicks: 1}

// New returns an empty View.
func New(cfg Config) *View {
	v := &View{DrawingArea: widget.NewDrawingArea(0, 0), cfg: cfg, next: single, playing: map[htmlview.Playing]*anim.Timer{}}
	v.AddClass("html-view")
	v.selection = widget.NewTextSelection(v)
	v.SetOnPointer(v.counted)
	return v
}

// counted takes the count and modifiers of a press the router hands
// the view, for the PressAt that follows it.
func (v *View) counted(e widget.PointerEvent) bool {
	if e.Button == evdev.BTNLeft {
		v.next = press{clicks: e.Clicks, extend: e.Mods&widget.ModShift != 0}
	}
	return false
}

// Show puts doc in the view, nil for none, and lets go of the tiles
// drawn of the document it showed and of the memory they were drawn in.
func (v *View) Show(doc *htmlview.Document) {
	if v.doc != doc {
		v.stopPlaying()
	}
	if v.doc != nil && v.doc != doc {
		if err := v.doc.Drop(); err != nil {
			v.cfg.Log.Printf("htmlwidget: %v", err)
		}
		v.shape = ""
	}
	v.doc = doc
	if doc != nil {
		doc.OnNews(func() { v.cfg.Invoke(func() { v.land(doc) }) })
	}
	v.InvalidateLayout()
}

// land shows what has been made for doc, while the view still shows doc.
func (v *View) land(doc *htmlview.Document) {
	if v.doc != doc {
		return
	}
	landing, err := doc.Land()
	if err := errors.Join(err, landing.Failed); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	if landing.Relaid {
		v.InvalidateLayout()
		v.Invalidate()
	}
	v.redrawn(landing.Boxes)
}

func (v *View) redrawn(boxes []htmlview.Box) {
	for _, box := range boxes {
		v.InvalidateRect(v.rect(box).Intersect(v.Bounds()))
	}
}

// Document is the document shown, nil for none.
func (v *View) Document() *htmlview.Document { return v.doc }

// device is how many device pixels a logical pixel of the view has: 1 until
// the view is in a window that knows.
func (v *View) device() float64 {
	s := widget.DeviceScaleOf(v)
	if s.Num == 0 {
		return 1
	}
	return float64(s.Num) / float64(s.Denom)
}

// Viewport is what a document laid out for width logical pixels of the
// view, at the device scale of its window, is laid out at.
func (v *View) Viewport(width int) htmlview.Viewport {
	scale := v.cfg.Scale()
	at := htmlview.Viewport{Width: float64(width) / scale, DPR: scale * v.device()}
	if v.page != nil {
		at.LeastZoom = htmlview.ReadableZoom
	}
	return at
}

// fit has the document fitted to the page the view is in, or in none to
// width; it stays as it is laid out until that lands.
func (v *View) fit(width int) {
	if v.page != nil {
		width = v.page.width
	}
	if v.doc == nil || width <= 0 {
		return
	}
	if err := v.doc.Fit(v.Viewport(width)); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
}

// Measure is as tall as the document at the width offered; across, the
// view takes what its parent gives it, but a page's is as wide as the page,
// or as the document in it where that is wider.
func (v *View) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(v.across())
	}
	if v.doc == nil {
		return widget.FixedSizes(0)
	}
	if forSize != widget.Unknown {
		v.fit(forSize)
	}
	return widget.FixedSizes(int(math.Ceil(v.doc.Height() * v.cfg.Scale())))
}

func (v *View) across() int {
	if v.page == nil {
		return 0
	}
	v.fit(v.page.width)
	if v.doc == nil || v.doc.Width() <= v.doc.Viewport().Width {
		return v.page.across
	}
	return max(v.page.across, int(math.Ceil(v.doc.Width()*v.cfg.Scale())))
}

// Arrange fits the document to the width the view is given; a
// drag in progress extends to what now lies under the pointer.
func (v *View) Arrange(r render.Rect) {
	v.DrawingArea.Arrange(r)
	v.fit(r.W)
	if v.press.dragging {
		v.input(v.doc.Drag, v.hover)
	}
}

// HitTest is the view itself under p.
func (v *View) HitTest(p widget.Point) widget.Widget { return v.HitLeaf(v, p) }

// Role is a document read in place.
func (v *View) Role() widget.Role { return widget.RoleDocument }

// Paint draws the tiles the canvas's clip reaches within the view,
// drawing those not yet drawn, and forgets the ones far out of view.
func (v *View) Paint(cv *render.Canvas) {
	if v.doc == nil {
		return
	}
	if err := v.doc.SetSelectionColors(v.selection.Colors()); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	prev := cv.PushClip(v.Bounds())
	defer cv.PopClip(prev)
	at := cv.MapRect(v.Bounds())
	clip := cv.Clip()
	part := image.Rect(clip.X, clip.Y, clip.X+clip.W, clip.Y+clip.H).Intersect(image.Rect(at.X, at.Y, at.X+at.W, at.Y+at.H)).Sub(image.Pt(at.X, at.Y))
	if part.Empty() {
		return
	}
	fill := func(r image.Rectangle, c render.Color) {
		cv.FillRectDevice(render.Rect{X: at.X + r.Min.X, Y: at.Y + r.Min.Y, W: r.Dx(), H: r.Dy()}, c)
	}
	if err := v.doc.Draw(part, fill, func(tile image.Image, to image.Point) { cv.DrawImageDevice(tile, at.X+to.X, at.Y+to.Y) }); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.play(part)
}

// local is p, in root coordinates, as a document point in CSS px.
func (v *View) local(p widget.Point) (float64, float64) {
	b, scale := v.Bounds(), v.cfg.Scale()
	return float64(p.X-b.X) / scale, float64(p.Y-b.Y) / scale
}

func (v *View) input(apply func(x, y float64) error, p widget.Point) {
	if v.doc == nil {
		return
	}
	if err := apply(v.local(p)); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.Invalidate()
}

// PressAt starts a selection at p: a caret, or the word or paragraph
// under p for the second or third press of a run, as the router
// counted it.
func (v *View) PressAt(p widget.Point) {
	v.press, v.next = v.next, single
	v.press.at, v.press.dragging, v.hover = p, true, p
	v.input(func(x, y float64) error { return v.doc.Press(x, y, v.press.clicks, v.press.extend) }, p)
}

// DragMove extends the selection to p, scrolling what shows the view
// while p rests at its edge.
func (v *View) DragMove(p widget.Point) {
	if abs(p.X-v.press.at.X) > dragSlop || abs(p.Y-v.press.at.Y) > dragSlop {
		v.press.moved = true
	}
	v.hover = p
	v.edge.Drag(v, p)
	if v.page != nil {
		v.page.follow(p.X)
	}
	v.input(v.doc.Drag, p)
}

// PressEnd ends the press where the pointer last was.
func (v *View) PressEnd() {
	v.press.dragging = false
	v.edge.Stop()
	v.input(v.doc.Release, v.hover)
}

// ClickAt activates what a single press that did not drag landed on.
func (v *View) ClickAt(p widget.Point) {
	if v.doc == nil || v.press.moved || v.press.clicks != 1 {
		return
	}
	v.activated(v.doc.Activate(v.local(p)))
}

func (v *View) activated(href string, err error) {
	if err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	if href != "" {
		v.cfg.OnLink(href)
	}
}

// HoverMove records where the pointer is and the shape it has there, and
// restyles what the document's :hover rules name there.
func (v *View) HoverMove(p widget.Point) {
	v.hover = p
	if v.doc == nil {
		return
	}
	shape, changed, err := v.doc.Hover(v.local(p))
	v.shape = shape
	v.restyled(changed, err)
}

// SetHovered takes the pointer off the document when it leaves.
func (v *View) SetHovered(on bool) {
	if on || v.doc == nil {
		return
	}
	v.restyled(v.doc.Leave())
}

func (v *View) restyled(changed bool, err error) {
	if err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	if changed {
		v.Invalidate()
	}
}

// TrapTab moves the keyboard focus to the document's next link or
// summary in dir, and lets Tab move on past the last and Shift+Tab past the first.
func (v *View) TrapTab(dir widget.FocusDirection) bool {
	if v.doc == nil {
		return false
	}
	step := v.doc.FocusNextLink
	if dir == widget.FocusBackward {
		step = v.doc.FocusPrevLink
	}
	on, err := step()
	if err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.Invalidate()
	if box, ok := v.doc.Focused(); ok {
		widget.RevealRect(v, v.rect(box))
	}
	return on
}

// FocusRing goes around what is focused in the document, else around the view.
func (v *View) FocusRing() (render.Rect, render.Corners) {
	if v.doc != nil {
		if box, ok := v.doc.Focused(); ok {
			return v.rect(box), render.Corners{}
		}
	}
	return v.Bounds(), widget.CornerRadii(v)
}

// rect is the document box b in root coordinates.
func (v *View) rect(b htmlview.Box) render.Rect {
	at, scale := v.Bounds(), v.cfg.Scale()
	x, y := int(math.Floor(b.X*scale)), int(math.Floor(b.Y*scale))
	return render.Rect{X: at.X + x, Y: at.Y + y, W: int(math.Ceil((b.X+b.W)*scale)) - x, H: int(math.Ceil((b.Y+b.H)*scale)) - y}
}

// CursorName is the shape the document asked for where the pointer was last.
func (v *View) CursorName() string { return v.shape }

// SelectedText is the text selected, which copying takes.
func (v *View) SelectedText() (string, bool) {
	if v.doc == nil {
		return "", false
	}
	return v.doc.SelectedText()
}

// SelectAll selects all the document's text.
func (v *View) SelectAll() {
	if v.doc == nil {
		return
	}
	if err := v.doc.SelectAll(); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.Invalidate()
}

// OpenContextMenu opens the text menu of a text widget at, Copy and Select
// All, with the ways to read the document.
func (v *View) OpenContextMenu(at widget.Point) {
	if v.doc == nil {
		return
	}
	now := v.doc.Reading()
	row := func(label string, checked bool, toggled htmlview.Reading) widget.MenuItem {
		return widget.MenuItem{Kind: widget.ItemCheck, Label: shelllocale.T(label), Checked: checked, OnClick: func() { v.ReadAs(toggled) }}
	}
	rows := []widget.MenuItem{row("message-original-colours", now.AsWritten, htmlview.Reading{AsWritten: !now.AsWritten, FixedWidth: now.FixedWidth})}
	if v.doc.HasPlainText() {
		rows = append(rows, row("message-fixed-width", now.FixedWidth, htmlview.Reading{AsWritten: now.AsWritten, FixedWidth: !now.FixedWidth}))
	}
	widget.OpenTextMenu(v, v.cfg.Font, at, rows...)
}

// ReadAs has the document shown read as r.
func (v *View) ReadAs(r htmlview.Reading) {
	if v.doc == nil {
		return
	}
	v.doc.ReadAs(r)
	if v.cfg.OnReading != nil {
		v.cfg.OnReading(r)
	}
}

// KeyAction takes focus, so a copy reads the view's selection: Enter
// activates what is focused in the document; with shift held the motion keys extend the selection as they do a text
// area's, ctrl stepping by words and to the document's ends; the keys
// themselves scroll the view's Page.
func (v *View) KeyAction(a widget.KeyAction, mods widget.Mods) {
	if v.doc == nil {
		return
	}
	if _, ok := v.doc.Focused(); ok && a == widget.KeyEnter {
		v.activated(v.doc.ActivateFocused())
		return
	}
	if mods&widget.ModShift == 0 {
		if v.page != nil {
			v.page.key(a)
		}
		return
	}
	m, ok := motionOf(a, mods&widget.ModCtrl != 0)
	if !ok {
		return
	}
	if err := v.doc.Extend(m); err != nil {
		v.cfg.Log.Printf("htmlwidget: %v", err)
	}
	v.Invalidate()
	if x, y, h, ok := v.doc.Focus(); ok {
		widget.RevealRect(v, v.rect(htmlview.Box{X: x, Y: y, W: 1 / v.cfg.Scale(), H: h}))
	}
}

// motions are the steps the motion keys extend the selection by,
// plain and with ctrl held.
var motions = map[widget.KeyAction][2]htmlview.Motion{
	widget.KeyLeft:  {htmlview.ClusterBack, htmlview.WordBack},
	widget.KeyRight: {htmlview.ClusterForward, htmlview.WordForward},
	widget.KeyUp:    {htmlview.LineUp, htmlview.LineUp},
	widget.KeyDown:  {htmlview.LineDown, htmlview.LineDown},
	widget.KeyHome:  {htmlview.LineStart, htmlview.DocumentStart},
	widget.KeyEnd:   {htmlview.LineEnd, htmlview.DocumentEnd},
}

func motionOf(a widget.KeyAction, ctrl bool) (htmlview.Motion, bool) {
	m, ok := motions[a]
	if !ok {
		return 0, false
	}
	if ctrl {
		return m[1], true
	}
	return m[0], true
}

func abs(n int) int { return max(n, -n) }
