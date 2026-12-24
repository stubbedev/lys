package preview

import (
	"context"
	"image"
	"log"
	"math"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget"
)

// shownModel is the 3D model a drawing is of: the file it is drawn
// from, local, and the view it is drawn in.
type shownModel struct {
	path string
	view dochelper.ModelView
}

// loadModel is the 3D model f shown as the picture lys-docthumb
// draws of it (dochelper.ModelFormat) seen as view, framed whole and
// lit, as src's thumbnailer has the helper draw it. The picture's pixel
// size is the drawing's, not the model's, so the detail line leaves it
// out; a model past what the helper draws is ModelTooLarge.
func loadModel(ctx context.Context, src Sources, f shownFile, view dochelper.ModelView) Content {
	path, info := f.path, f.info
	c := loadHelped(ctx, src, helped{path: path, info: info, orient: exif.TopLeft, decode: func(maxPixels int, alloc func(w, h int) (*image.RGBA, error)) (*image.RGBA, error) {
		return src.Thumbnails.Picture(ctx, dochelper.Picture{Input: path, View: view, MaxPixels: maxPixels}, alloc)
	}})
	c.picture.size = image.Point{}
	if c.failure == TooLarge {
		c.failure = ModelTooLarge
	}
	if c.renderer == Image {
		c.model = &shownModel{path: path, view: view}
	}
	return c
}

// The turns a model takes: the degrees a pixel of drag turns it by, the
// degrees an arrow key turns it by, and how far its pitch goes either
// way from the view it is first seen in, short of looking straight down
// or up at it.
const (
	dragDegrees  = 0.5
	arrowDegrees = 15
	maxPitchUp   = 64
	maxPitchDown = -114
)

// modelRotation is how a view turns the 3D model it shows: the view
// wanted, the view last asked of the helper and whether it is drawing
// it, how to stop that drawing, the drag turning it, and the widget the
// drawing shows in, which the pointer drags.
type modelRotation struct {
	want, asked dochelper.ModelView
	drawing     bool
	cancel      context.CancelFunc
	dragging    bool
	from        widget.Point
	at          dochelper.ModelView
	slot        *modelSlot
}

// startRotation readies the view to turn the model c shows.
func (v *View) startRotation(c Content) {
	v.stopRotation()
	if v.rotation.slot == nil {
		v.rotation.slot = newModelSlot(v)
	}
	v.rotation.want, v.rotation.asked = c.model.view, c.model.view
}

// stopRotation gives up the drawing being made and the drag.
func (v *View) stopRotation() {
	if v.rotation.cancel != nil {
		v.rotation.cancel()
	}
	v.rotation.cancel, v.rotation.drawing, v.rotation.dragging = nil, false, false
}

// turnModel turns the model shown by yaw and pitch degrees, its pitch
// within maxPitchDown and maxPitchUp, and has it drawn so; false while
// no model shows.
func (v *View) turnModel(yaw, pitch float64) bool {
	if v.shown.model == nil {
		return false
	}
	w := v.rotation.want
	v.setModelView(dochelper.ModelView{Yaw: w.Yaw + yaw, Pitch: w.Pitch + pitch})
	return true
}

// setModelView makes view, its yaw within a turn and its pitch within
// its bounds, the one the model shown is wanted in, and has it drawn.
func (v *View) setModelView(view dochelper.ModelView) {
	view.Yaw = math.Mod(view.Yaw, 360)
	view.Pitch = math.Max(maxPitchDown, math.Min(maxPitchUp, view.Pitch))
	v.rotation.want = view
	v.drawModel()
}

// drawModel has the helper draw the model shown in the view wanted, off
// the loop, unless it is drawing one already, when the view wanted then
// is drawn once that drawing lands: at most one drawing is made at a
// time, and the last view wanted is the one drawn.
func (v *View) drawModel() {
	r := &v.rotation
	m := v.shown.model
	if r.drawing || m == nil || r.want == r.asked {
		return
	}
	r.drawing, r.asked = true, r.want
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	req, shown := Request{Path: m.path, View: r.want}, v.shownPath
	load, invoke := v.cfg.Load, v.cfg.Invoke
	v.cfg.Spawn(func() {
		c := load(ctx, req)
		invoke(func() { v.landModel(ctx, shown, c) })
	})
}

// landModel shows a drawing of the model shown, made in ctx, in place of
// the one showing, and draws the view wanted next where it moved on. A
// drawing the view no longer waits for goes, and one that failed leaves
// the drawing showing.
func (v *View) landModel(ctx context.Context, shown string, c Content) {
	if ctx.Err() != nil || v.shownPath != shown || v.shown.model == nil {
		v.discard(c, shown)
		return
	}
	v.rotation.cancel()
	v.rotation.cancel, v.rotation.drawing = nil, false
	if c.model == nil {
		log.Printf("preview: drawing %s turned: %v", shown, c.err)
		v.discard(c, shown)
		v.drawModel()
		return
	}
	old := v.shown.picture
	v.shown.picture, v.shown.model = c.picture, c.model
	v.picture.SetImage(c.picture.img, c.picture.orient)
	v.fitPicture()
	if old.free != nil {
		render.Retire(old.free)
	}
	v.drawModel()
}

// modelSlot shows the drawing of a 3D model, the view's picture, and
// takes the pointer's drags over it, which turn the model.
type modelSlot struct {
	widget.Base
	v    *View
	kids [1]widget.Widget
}

func newModelSlot(v *View) *modelSlot {
	s := &modelSlot{Base: widget.NewBase(), v: v}
	s.kids[0] = v.picture
	return s
}

func (s *modelSlot) Measure(axis widget.Axis, forSize int) widget.Sizes {
	return s.kids[0].Measure(axis, forSize)
}

func (s *modelSlot) Arrange(r render.Rect) {
	s.ArrangeSelf(r)
	widget.ArrangeOwn(s.kids[0], r)
	widget.SetParents(s, s.kids[:]...)
}

func (s *modelSlot) Paint(cv *render.Canvas) { widget.PaintChild(cv, s.kids[0]) }

// Children are the picture the slot shows.
func (s *modelSlot) Children() []widget.Widget { return s.kids[:] }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (s *modelSlot) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, s.kids[:]...)
}

func (s *modelSlot) HitTest(p widget.Point) widget.Widget { return s.HitLeaf(s, p) }

// PressAt grabs the model where the press lands.
func (s *modelSlot) PressAt(at widget.Point) {
	r := &s.v.rotation
	r.dragging, r.from, r.at = true, at, r.want
}

// DragMove turns the grabbed model as the pointer moves: across about
// its up axis, up and down toward and away from the viewer.
func (s *modelSlot) DragMove(at widget.Point) {
	r := &s.v.rotation
	if !r.dragging {
		return
	}
	s.v.setModelView(dochelper.ModelView{
		Yaw:   r.at.Yaw - float64(float64(at.X-r.from.X)*dragDegrees),
		Pitch: r.at.Pitch + float64(float64(at.Y-r.from.Y)*dragDegrees),
	})
}

// SetPressed ends a drag at a release.
func (s *modelSlot) SetPressed(on bool) {
	if !on {
		s.v.rotation.dragging = false
	}
}

// CursorName is an open hand over the model, a closed one while it is
// dragged.
func (s *modelSlot) CursorName() string {
	if s.v.rotation.dragging {
		return xcursor.ShapeGrabbing
	}
	return xcursor.ShapeGrab
}
