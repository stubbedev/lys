package compositor

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/shell"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const (
	overviewRadius      = lookUnit + 4
	overviewRingWidth   = 2
	overviewRingGap     = 2
	overviewTrayPad     = 12
	overviewLabelPx     = 12
	overviewLabelHeight = 22
	overviewLabelGap    = 6
	overviewPlusArm     = 2
	overviewGlassTint   = 0.55
	overviewRimStrength = 0.12
	overviewHoverInk    = 0.1
	overviewMeasured    = 64
)

var overviewGlass wm.Look

func fadeOrDrop(pass *frame, from int, a float32) {
	switch {
	case a <= 0:
		pass.ops = pass.ops[:from]
	case a < 1:
		pass.fade(from, a)
	}
}

type overviewCanvas struct {
	pass *frame
	o    *output.Output
	p    float64
}

func (d overviewCanvas) in() float32 {
	return fadeStep(d.p)
}

type overviewLabel struct {
	text string
	icon *shell.Icon
}

func (c *Compositor) drawOverview(pass *frame, o *output.Output, v *overviewView, shown []*surface.Surface) ([]*surface.Surface, error) {
	d := overviewCanvas{pass: pass, o: o, p: c.overview.progress.At(c.frameTime)}
	in := d.in()
	shown = c.drawLayers(pass, o, belowWindows, shown)
	pass.background = len(pass.ops)
	pass.sharedBlur = true
	c.drawOverviewBackdrop(d)
	from := len(pass.ops)
	shown = c.drawLayers(pass, o, aboveWindows, shown)
	fadeOrDrop(pass, from, 1-in)
	if in < 1 {
		from = len(pass.ops)
		c.drawTabBars(pass, o)
		fadeOrDrop(pass, from, 1-in)
	}
	if c.switches[o] == nil {
		v.leaving = nil
	}
	c.drawOverviewPane(d, v)
	if err := c.drawOverviewText(d, v); err != nil {
		return shown, err
	}
	shown = c.drawOverviewEntries(d, v, shown)
	c.drawOverviewStrip(d, v)
	c.drawClosing(pass, o, windowLevel)
	if in > 0 {
		for _, t := range v.spaces {
			if t.id != v.workspace {
				shown = append(shown, t.surfaces...)
			}
		}
	}
	if err := c.drawOverviewSelection(d, v); err != nil {
		return shown, err
	}
	shown = c.drawOverviewDragged(d, shown)
	if err := c.evictLabels(o); err != nil {
		return shown, err
	}
	return c.drawTopmost(pass, o, c.drawLayers(pass, o, overlay, shown), 1-in)
}

func isOverlay(l *shell.LayerSurface) bool {
	return l.Current().Layer == overlay[0]
}

func (c *Compositor) drawOverviewBackdrop(d overviewCanvas) {
	in := d.in()
	if in <= 0 {
		return
	}
	bounds := image.Rectangle{Max: d.o.PixelSize()}
	if c.overviewStyle.Blur {
		c.drawBlur(d.pass, d.o, glassDraw{shape: c.sceneOf(d.o).blurs.one(bounds), extent: bounds, alpha: in, look: &overviewGlass, mica: true})
	}
	if dim := c.overviewStyle.Dim; dim > 0 {
		d.pass.FillRect(bounds, render.Straight{A: uint8(math.Round(float64(dim * in * 0xff)))}.Premultiply())
	}
}

func (c *Compositor) drawOverviewEntries(d overviewCanvas, v *overviewView, shown []*surface.Surface) []*surface.Surface {
	sw := c.switches[d.o]
	if sw != nil && len(v.leaving) > 0 {
		out, _ := sw.viewOf(v.left)
		for _, e := range v.leaving {
			shown = c.drawOverviewEntry(d, e, out, shown)
		}
	}
	view := identity
	if sw != nil {
		view, _ = sw.viewOf(v.workspace)
	}
	for _, e := range v.order {
		if pr := c.overview.press; pr != nil && pr.dragging && pr.item == e.item {
			continue
		}
		shown = c.drawOverviewEntry(d, e, view, shown)
	}
	return shown
}

func (c *Compositor) drawOverviewEntry(d overviewCanvas, e overviewEntry, v view, shown []*surface.Surface) []*surface.Surface {
	w := e.w
	alpha := w.fade.At(c.frameTime) * v.alpha * e.item.fade.At(c.frameTime)
	if !e.front {
		alpha *= float64(d.in())
	}
	if alpha <= 0 {
		return shown
	}
	return c.drawOverviewWindow(d, w, windowPaint{at: v.rect(e.rect(d.o, d.p, c.frameTime), d.o.Logical()), alpha: alpha, border: wholeBorder{}}, shown)
}

func (c *Compositor) drawOverviewWindow(d overviewCanvas, w *window, wp windowPaint, shown []*surface.Surface) []*surface.Surface {
	pass, o, at := d.pass, d.o, wp.at
	if !c.drawable(w.top.Surface()) {
		r := deviceRect(o, at)
		pass.fillMasked(r, scaleColor(c.decor.Tab.Inactive.Background.Premultiply(), float32(wp.alpha)), render.Mask{Keep: render.RoundRect{Rect: r, Radius: deviceLength(o, overviewRadius)}})
		return shown
	}
	painted := len(pass.ops)
	shown = c.paintWindow(pass, o, w, wp, shown)
	if undecorated(w.layer) && c.decor.Rounding > 0 {
		pass.roundBare(painted, deviceRect(o, at), deviceLength(o, c.decor.Rounding)*d.in())
	}
	from := len(pass.ops)
	shown = c.drawOwnPopups(pass, o, w, shown)
	if at != w.tile {
		pass.remap(from, deviceRect(o, w.tile), deviceRect(o, at))
	}
	if wp.alpha < 1 {
		pass.fade(from, float32(wp.alpha))
	}
	return shown
}

func (c *Compositor) drawOverviewDragged(d overviewCanvas, shown []*surface.Surface) []*surface.Surface {
	pr := c.overview.press
	if pr == nil || !pr.dragging {
		return shown
	}
	for from, v := range c.overview.views {
		for _, e := range v.order {
			if e.item != pr.item {
				continue
			}
			at := e.rect(from, d.p, c.frameTime)
			if !at.Overlaps(d.o.Logical()) {
				continue
			}
			shown = c.drawOverviewWindow(d, e.w, windowPaint{at: at, alpha: e.w.fade.At(c.frameTime), border: wholeBorder{}}, shown)
		}
	}
	return shown
}

func stripSlide(o *output.Output, r image.Rectangle, p float64) image.Rectangle {
	return anim.LerpRect(r.Sub(image.Pt(0, r.Max.Y-o.Logical().Min.Y)), r, p)
}

func overviewPane(o *output.Output, v *overviewView, p float64) image.Rectangle {
	return stripSlide(o, v.spaces[0].rect.Union(v.plus).Inset(-overviewTrayPad), p)
}

func (c *Compositor) drawOverviewPane(d overviewCanvas, v *overviewView) {
	if d.in() <= 0 || v.plus.Empty() || len(v.spaces) == 0 {
		return
	}
	pane := overviewPane(d.o, v, d.p)
	c.drawOverviewGlass(d, deviceRect(d.o, pane), deviceLength(d.o, overviewRadius+overviewTrayPad))
}

func (c *Compositor) drawOverviewStrip(d overviewCanvas, v *overviewView) {
	pass, o, in := d.pass, d.o, d.in()
	if in <= 0 {
		return
	}
	slide := func(r image.Rectangle) image.Rectangle { return stripSlide(o, r, d.p) }
	radius := deviceLength(o, overviewRadius)
	for _, t := range v.spaces {
		if t.rect.Empty() {
			continue
		}
		if v.redraw == nil && t.due(deviceRect(o, t.rect).Size(), c.frameTime) {
			v.redraw = t
		}
		dst := deviceRect(o, slide(t.rect))
		if t.version == 0 {
			pass.fillMasked(dst, scaleColor(Background, in), render.Mask{Keep: render.RoundRect{Rect: dst, Radius: radius}})
			continue
		}
		pass.ops = append(pass.ops, t.op(dst, radius, in))
		c.drawOverviewRim(d, dst, radius)
		if t.id == v.workspace {
			c.drawOverviewRing(d, slide(t.rect), radius)
		}
	}
	if v.plus.Empty() {
		return
	}
	dst := deviceRect(o, slide(v.plus))
	c.drawOverviewGlass(d, dst, radius)
	arm := max(o.Scale().ToDevice(overviewPlusArm), 1)
	span := min(dst.Dx(), dst.Dy()) / 4
	mid := dst.Min.Add(dst.Size().Div(2))
	ink := c.overviewInk(1, in)
	pass.FillRect(image.Rect(mid.X-span/2, mid.Y-arm/2, mid.X+span/2, mid.Y-arm/2+arm), ink)
	pass.FillRect(image.Rect(mid.X-arm/2, mid.Y-span/2, mid.X-arm/2+arm, mid.Y+span/2), ink)
}

func (c *Compositor) overviewInk(strength, in float32) render.Color {
	return scaleColor(c.decor.Tab.Inactive.Text.Premultiply(), strength*in)
}

func (c *Compositor) drawOverviewGlass(d overviewCanvas, r image.Rectangle, radius float32) {
	d.pass.fillMasked(r, scaleColor(c.decor.Tab.Inactive.Background.Premultiply(), overviewGlassTint*d.in()), render.Mask{Keep: render.RoundRect{Rect: r, Radius: radius}})
	c.drawOverviewRim(d, r, radius)
}

func (c *Compositor) drawOverviewRim(d overviewCanvas, r image.Rectangle, radius float32) {
	d.pass.fillMasked(r, c.overviewInk(overviewRimStrength, d.in()), insetRing(render.RoundRect{Rect: r, Radius: radius}, max(d.o.Scale().ToDevice(1), 1)))
}

func (c *Compositor) drawOverviewRing(d overviewCanvas, r image.Rectangle, radius float32) {
	gap, width := d.o.Scale().ToDevice(overviewRingGap), d.o.Scale().ToDevice(overviewRingWidth)
	ring := outsetRing(render.RoundRect{Rect: deviceRect(d.o, r).Inset(-gap), Radius: radius + float32(gap)}, width)
	c.paintBorder(d.pass, c.decor.ActiveBorder, ring, d.in())
}

func (c *Compositor) redrawThumb(o *output.Output) error {
	if c.overview == nil {
		return nil
	}
	v := c.overview.views[o]
	if v == nil || v.redraw == nil {
		return nil
	}
	t := v.redraw
	v.redraw = nil
	if !slices.Contains(v.spaces, t) {
		return nil
	}
	if err := c.refreshThumb(o, v, t); err != nil {
		return fmt.Errorf("the thumbnail of workspace %d: %w", t.id, err)
	}
	return c.schedule(o)
}

func thumbStep(i int, size, screen image.Point) (image.Point, bool) {
	at := image.Pt(screen.X>>i, screen.Y>>i)
	if i == 0 {
		return at, size.X < screen.X && size.Y < screen.Y
	}
	return at, at.X >= size.X && at.Y >= size.Y
}

func (c *Compositor) thumbFilter(o *output.Output, v *overviewView, size image.Point) error {
	screen := o.PixelSize()
	n, same := 0, true
	for {
		at, ok := thumbStep(n, size, screen)
		if !ok {
			break
		}
		same = same && n < len(v.filter) && v.filter[n].Size() == at
		n++
	}
	if same && n == len(v.filter) {
		return nil
	}
	if err := c.dropFilter(v); err != nil {
		return err
	}
	for i := range n {
		at, _ := thumbStep(i, size, screen)
		t, err := c.newSceneTarget(o, at)
		if err != nil {
			return err
		}
		v.filter = append(v.filter, t)
	}
	return nil
}

func (c *Compositor) drawThumbMember(f *frame, o *output.Output, m thumbMember, shown []*surface.Surface) []*surface.Surface {
	return c.drawTree(f, o, plainTree(m.w.top.Surface(), c.windowOrigin(m.w)).clipped(c.windowMask(o, m.w), c.opacity(m.w)), shown)
}

func (c *Compositor) refreshThumb(o *output.Output, v *overviewView, t *overviewThumb) error {
	started := c.clock()
	size := deviceRect(o, t.rect).Size()
	if err := t.fit(c, o, size); err != nil {
		return err
	}
	f := &c.overview.scratch
	f.ops = f.ops[:0]
	bounds := deviceRect(o, o.Logical())
	for e := range c.layersAt(o, belowWindows) {
		c.drawTree(f, o, plainTree(e.surface.Surface(), flat(e.bounds().Min)), nil)
	}
	shown := t.surfaces[:0]
	for _, m := range t.members {
		if !m.fullscreen {
			shown = c.drawThumbMember(f, o, m, shown)
		}
	}
	for e := range c.layersAt(o, aboveWindows) {
		c.drawTree(f, o, plainTree(e.surface.Surface(), flat(e.bounds().Min)), nil)
	}
	for _, m := range t.members {
		if m.fullscreen {
			shown = c.drawThumbMember(f, o, m, shown)
		}
	}
	t.surfaces = shown
	if err := c.thumbFilter(o, v, size); err != nil {
		return err
	}
	draw, chain := t.target, v.filter
	if len(chain) > 0 {
		draw = chain[0]
	}
	f.remap(0, bounds, image.Rectangle{Max: draw.Size()})
	region := c.overview.region[:]
	region[0] = image.Rectangle{Max: draw.Size()}
	pass, err := c.renderer.Begin(draw, region)
	if err != nil {
		return err
	}
	pass.Clear(Background)
	f.replayFrom(pass, image.Point{}, c.sceneOut(o))
	if err := pass.End(); err != nil {
		return err
	}
	for i, from := range chain {
		to := t.target
		if i+1 < len(chain) {
			to = chain[i+1]
		}
		region[0] = image.Rectangle{Max: to.Size()}
		step, err := c.renderer.Begin(to, region)
		if err != nil {
			return err
		}
		step.Clear(render.Color(0))
		c.kawase(step, from.Texture(), image.Rectangle{Max: to.Size()}, region, 1, render.KawaseDown)
		if err := step.End(); err != nil {
			return err
		}
	}
	c.jellyGen++
	t.version, t.dirty = c.jellyGen, false
	t.next = c.frameTime + thumbShare*(c.clock()-started)
	c.tallied.thumbs++
	return nil
}

func (c *Compositor) drawOverviewSelection(d overviewCanvas, v *overviewView) error {
	if d.in() <= 0 || c.overview.selected == nil {
		return nil
	}
	return c.overview.selected.drawSelected(c, d, v)
}

func (t overviewWindow) drawSelected(c *Compositor, d overviewCanvas, v *overviewView) error {
	for _, e := range v.order {
		if e.w != t.w {
			continue
		}
		r := e.rect(d.o, d.p, c.frameTime)
		c.drawOverviewRing(d, r, deviceLength(d.o, c.decor.Rounding))
		dev := deviceRect(d.o, r)
		return c.drawOverviewLabel(d, overviewLabel{text: t.w.top.Title(), icon: t.w.top.Icon()}, dev.Max.Y-d.o.Scale().ToDevice(overviewLabelHeight+overviewLabelGap), dev)
	}
	return nil
}

func (t overviewSpace) drawSelected(c *Compositor, d overviewCanvas, _ *overviewView) error {
	if t.t.o != d.o {
		return nil
	}
	return c.drawOverviewHover(d, t.t.rect, t.t.label)
}

func (t overviewPlus) drawSelected(c *Compositor, d overviewCanvas, v *overviewView) error {
	if t.v != v {
		return nil
	}
	return c.drawOverviewHover(d, v.plus, "New workspace")
}

func (c *Compositor) drawOverviewHover(d overviewCanvas, r image.Rectangle, text string) error {
	dev := deviceRect(d.o, r)
	d.pass.fillMasked(dev, c.overviewInk(overviewHoverInk, d.in()), render.Mask{Keep: render.RoundRect{Rect: dev, Radius: deviceLength(d.o, overviewRadius)}})
	return c.drawOverviewLabel(d, overviewLabel{text: text}, dev.Max.Y+d.o.Scale().ToDevice(overviewLabelGap), dev)
}

func (c *Compositor) overviewLabelWidth(text string, px int) int {
	k := measureKey{text: text, px: px}
	if w, ok := c.measuredLabel[k]; ok {
		return w
	}
	if len(c.measuredLabel) >= overviewMeasured {
		clear(c.measuredLabel)
	}
	if c.measuredLabel == nil {
		c.measuredLabel = make(map[measureKey]int, overviewMeasured)
	}
	w := int(math.Ceil(c.font.Shape(text, float64(px)).Advance()))
	c.measuredLabel[k] = w
	return w
}

func (c *Compositor) drawOverviewLabel(d overviewCanvas, l overviewLabel, y int, under image.Rectangle) error {
	if l.text == "" {
		return nil
	}
	o := d.o
	s := o.Scale()
	px, pad, h := s.ToDevice(overviewLabelPx), s.ToDevice(c.decor.Tab.TextPadding), s.ToDevice(overviewLabelHeight)
	w := c.overviewLabelWidth(l.text, px) + 2*pad
	if l.icon != nil {
		w += h
	}
	screen := o.PixelSize()
	w = min(w, screen.X/2)
	tex := c.label(o, labelKey{text: l.text, icon: l.icon, theme: c.icons, size: image.Pt(w, h), px: px, colors: c.decor.Tab.Active}, labelSlot{})
	if tex == nil {
		return nil
	}
	x := under.Min.X + (under.Dx()-w)/2
	x = min(max(x, 0), screen.X-w)
	dst := image.Rect(x, y, x+w, y+h)
	size := tex.Size()
	d.pass.ops = append(d.pass.ops, drawOp{tex: tex, src: render.FRect{W: float64(size.X), H: float64(size.Y)}.Source(), dst: dst, alpha: d.in(), mask: render.Mask{Keep: render.RoundRect{Rect: dst, Radius: float32(h) / 2}}})
	return nil
}

func (c *Compositor) drawOverviewText(d overviewCanvas, v *overviewView) error {
	if d.in() <= 0 {
		return nil
	}
	var errs error
	for _, g := range v.groups {
		dev := deviceRect(d.o, g.rect)
		errs = errors.Join(errs, c.drawOverviewLabel(d, overviewLabel{text: g.label}, dev.Min.Y, dev))
	}
	if q := c.overview.query; q != "" && len(v.spaces) > 0 {
		dev := deviceRect(d.o, overviewPane(d.o, v, d.p))
		errs = errors.Join(errs, c.drawOverviewLabel(d, overviewLabel{text: q}, dev.Max.Y-d.o.Scale().ToDevice(overviewLabelHeight+overviewTrayPad/2), dev))
	}
	return errs
}
