package app

import (
	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/layersurface"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// unboundedFit bounds a content-sized axis when no output reports a
// logical size yet.
const unboundedFit = 1 << 14

// fitAxes says which axes of a layer surface follow its content.
type fitAxes struct{ w, h bool }

func (f fitAxes) any() bool { return f.w || f.h }

// contentAxes is gtk4-layer-shell's sizing rule: an automatic (zero)
// axis anchored on both of its edges stretches across the output, and
// one that is not takes the window content's natural size.
func contentAxes(width, height uint32, a layersurface.Anchor) fitAxes {
	return fitAxes{
		w: width == 0 && a&(layersurface.AnchorLeft|layersurface.AnchorRight) != layersurface.AnchorLeft|layersurface.AnchorRight,
		h: height == 0 && a&(layersurface.AnchorTop|layersurface.AnchorBottom) != layersurface.AnchorTop|layersurface.AnchorBottom,
	}
}

// fitBounds is the space a content-sized axis may take: the surface's
// output's logical size; for a surface the compositor places, the
// largest output it could pick; unboundedFit while none reports a size.
func fitBounds(out *wlsession.Output, all []*wlsession.Output) widget.Size {
	if out != nil {
		all = []*wlsession.Output{out}
	}
	bound := widget.Size{}
	for _, o := range all {
		bound.W, bound.H = max(bound.W, int(o.LogicalW)), max(bound.H, int(o.LogicalH))
	}
	if bound.W <= 0 || bound.H <= 0 {
		return widget.Size{W: unboundedFit, H: unboundedFit}
	}
	return bound
}

// naturalSize measures root within limit (sizeIn), arranging and
// re-measuring while the tree settles: a subtree first measured without
// its ancestors resolves its scoped stylesheet only once arranged.
func naturalSize(root widget.Widget, limit widget.Size, width widthBasis) widget.Size {
	size := sizeIn(root, limit, width)
	for range maxLayoutPasses {
		widget.ArrangeOwn(root, render.Rect{W: size.W, H: size.H})
		if !widget.LayoutPending(root) {
			break
		}
		size = sizeIn(root, limit, width)
	}
	return size
}

// measureOnly is a settled tree's size within limit (sizeIn): its
// styles resolved in an earlier frame, so the cached measures answer
// without disturbing the arrangement the frame is about to make.
func measureOnly(root widget.Widget, limit widget.Size, width widthBasis) widget.Size {
	return sizeIn(root, limit, width)
}

// widthBasis is where a measured tree's width comes from.
type widthBasis uint8

const (
	// contentWidth is the content's own width within the limit.
	contentWidth widthBasis = iota
	// pinnedWidth is the limit's width: a surface whose width does not
	// follow the content.
	pinnedWidth
)

// sizeIn is root's size within limit, its width taken as width says
// and its height at that width.
func sizeIn(root widget.Widget, limit widget.Size, width widthBasis) widget.Size {
	if width == contentWidth {
		return widget.SizeWithin(root, limit)
	}
	return widget.Size{W: limit.W, H: root.Measure(widget.Column, limit.W).Within(limit.H)}
}

func leastSize(root widget.Widget, width int) widget.Size {
	return widget.Size{W: sizeIn(root, widget.Size{}, contentWidth).W, H: sizeIn(root, widget.Size{W: width}, pinnedWidth).H}
}

// fitRequest is what a surface sized to its content is fitted against:
// the axes that follow the content, the size requested, the content's
// current size, the room the content may take (fitBounds), and how the
// tree is measured.
type fitRequest struct {
	axes    fitAxes
	size    [2]uint32
	cur     [2]int
	bounds  widget.Size
	measure func(root widget.Widget, limit widget.Size, width widthBasis) widget.Size
	motion  *surfx.Profile
}

// fittedSize resolves the requested size against the content: each
// content-sized axis takes root's natural extent (at least one pixel,
// the protocol's floor for a non-automatic axis), measured with the
// other axis at its current size when that one is fixed.
func fittedSize(root widget.Widget, r fitRequest) (uint32, uint32) {
	limit := r.bounds
	width := contentWidth
	if !r.axes.w && r.cur[0] > 0 {
		limit.W, width = r.cur[0], pinnedWidth
	}
	if !r.axes.h && r.cur[1] > 0 {
		limit.H = r.cur[1]
	}
	size := r.measure(root, limit, width)
	w, h := r.size[0], r.size[1]
	if r.axes.w {
		w = intconv.Clamp[uint32](max(size.W, 1))
	}
	if r.axes.h {
		h = intconv.Clamp[uint32](max(size.H, 1))
	}
	return w, h
}

// refit runs before each frame of a layer surface with content-sized
// axes: when the content's natural size or its paint gutter moved, the
// surface asks for the new size and margins, which land with this
// frame's commit, and the frame draws at that size (bufferSize). It
// reports whether the gutter moved, which moves the content inside the
// surface in the same commit as the margins that keep it in place on
// screen. While animating, the gutter only grows: a shrinking gutter
// would move the content inside the surface and repaint it whole on
// every frame of a collapse, so it waits for the first refit after the
// animations settle. While a size transition in the content runs (holds,
// for a surface whose clear background lets it show room around the
// content) the content's size moves every frame: the surface keeps its
// size while the content shrinks and grows in popoverGrowStep steps, the
// content laid out at its own size inside it (layoutRect), and takes the
// exact size once the transition lands, so the transition resizes the
// surface per step, not per frame.
func (l *LayerWindow) refit(root widget.Widget, animating, holds bool) (gutterMoved bool) {
	if !l.fit.any() || l.ls.Closed() {
		return false
	}
	sc := l.ls.Config()
	nw, nh, gutter := l.contentFit(root, l.fit, [2]uint32{sc.Width, sc.Height}, measureOnly)
	l.gutterHeld = animating && gutter < l.gutter
	if l.gutterHeld {
		grow := intconv.Clamp[uint32](2 * (l.gutter - gutter))
		nw, nh, gutter = nw+grow, nh+grow, l.gutter
	}
	l.fitted = [2]int{int(nw), int(nh)}
	if holds && sc.Width != 0 && sc.Height != 0 && widget.SizeTransitioning(root) {
		limit := fitBounds(l.cfg.Output, l.app.sess.Outputs())
		g := intconv.Clamp[uint32](2 * gutter)
		if l.fit.w {
			nw = intconv.Clamp[uint32](stepGrowth(int(sc.Width), int(nw), int(intconv.Clamp[uint32](limit.W)+g)))
		}
		if l.fit.h {
			nh = intconv.Clamp[uint32](stepGrowth(int(sc.Height), int(nh), int(intconv.Clamp[uint32](limit.H)+g)))
		}
	}
	var moved layersurface.Sent
	if gutter != l.gutter {
		l.gutter = gutter
		var err error
		if moved, err = l.ls.SetMargin(l.shiftedMargin()); err != nil {
			debug.Log("frame", "layer gutter margins: %v", err)
		}
	}
	if _, err := l.ls.SetSize(nw, nh); err != nil {
		debug.Log("frame", "layer content size: %v", err)
	}
	return bool(moved)
}

func (l *LayerWindow) bufferSize(w, h int) (int, int) {
	c := l.ls.Config()
	if l.fit.w && c.Width != 0 {
		w = int(c.Width)
	}
	if l.fit.h && c.Height != 0 {
		h = int(c.Height)
	}
	return w, h
}

// layoutRect is where the content lies in a surface buf large: inside
// a surface held larger than the content (refit) the content's own size
// against the edges the surface is anchored to, centred along an axis
// anchored to neither, where a surface of its size would show it.
func (l *LayerWindow) layoutRect(buf render.Rect) render.Rect {
	a := l.ls.Config().Anchor
	if l.fit.w {
		buf.X, buf.W = anchoredSpan(buf.X, buf.W, l.fitted[0], a&layersurface.AnchorLeft != 0, a&layersurface.AnchorRight != 0)
	}
	if l.fit.h {
		buf.Y, buf.H = anchoredSpan(buf.Y, buf.H, l.fitted[1], a&layersurface.AnchorTop != 0, a&layersurface.AnchorBottom != 0)
	}
	return buf
}

// anchoredSpan places an extent want long in the span at, size long:
// the whole span when want fills it or is unknown (zero), else against
// the start or end edge the surface is anchored to, centred with
// neither.
func anchoredSpan(at, size, want int, start, end bool) (int, int) {
	if want <= 0 || want >= size {
		return at, size
	}
	switch {
	case start:
		return at, want
	case end:
		return at + size - want, want
	}
	return at + (size-want)/2, want
}

// contentFit resolves the requested size against the content as
// fittedSize does, then grows it by the content's paint gutter, which
// it reports too.
func (l *LayerWindow) contentFit(root widget.Widget, fit fitAxes, size [2]uint32, measure func(widget.Widget, widget.Size, widthBasis) widget.Size) (uint32, uint32, int) {
	w, h := l.ls.Size()
	return fitLayer(root, fitRequest{
		axes:    fit,
		size:    size,
		cur:     [2]int{w - 2*l.gutter, h - 2*l.gutter},
		bounds:  fitBounds(l.cfg.Output, l.app.sess.Outputs()),
		measure: measure,
		motion:  &l.app.surfaces,
	}, l.gutter, l.cfg)
}

// fitLayer is a layer surface's size and paint gutter from root: the
// requested size, each fitting axis resolved to the content's natural
// extent, grown by paintGutter on both axes. The gutter is measured
// with the content arranged at its own size, where the frame places it
// inside the room around it: measured on the frame's arrangement, the
// box the last gutter grew reaches into the room this one is sized
// from, and a surface that resizes as its content changes (a stack of
// notifications opening under the pointer) never settles.
func fitLayer(root widget.Widget, r fitRequest, gutter int, cfg LayerConfig) (uint32, uint32, int) {
	width, height := fittedSize(root, r)
	content := widget.Size{W: int(width), H: int(height)}
	if r.axes.w && r.axes.h {
		widget.ArrangeOwn(root, render.Rect{X: gutter, Y: gutter, W: content.W, H: content.H})
	}
	gutter = paintGutter(r.motion, root, content, r.axes, cfg)
	grow := intconv.Clamp[uint32](2 * gutter)
	return width + grow, height + grow, gutter
}

// paintGutter is the room a layer surface sized to its content on both
// axes reserves around content of size: what the content paints
// outside itself, through every frame of its own transitions and of the
// surface's enter and exit, so neither the elevation nor the motion
// meets the surface's edge. A surface stretched along an axis, holding
// an exclusive zone, or playing its own motion keeps its content edge
// to edge.
func paintGutter(motion *surfx.Profile, root widget.Widget, size widget.Size, fit fitAxes, cfg LayerConfig) int {
	if !fit.w || !fit.h || cfg.ExclusiveZone > 0 || cfg.OwnMotion {
		return 0
	}
	visuals, peak := motion.Plan(layerMotion(cfg), anim.MotionFull).Reach()
	return widget.MorphOutset(size, widget.PaintReach(root), 0.5, 0.5, peak, visuals[:]...).Max()
}

// setGutter insets the content gutter px inside the morph that draws
// the surface, which then measures and arranges it there.
func setGutter(morph *widget.Morph, px int) {
	if morph != nil {
		morph.SetPlate(px, nil)
	}
}

// shiftedMargin is the margin the app asked for less the paint gutter,
// so the content, not the gutter around it, keeps that distance from
// the anchored edges.
func (l *LayerWindow) shiftedMargin() layersurface.Margins {
	g := intconv.Clamp[int32](l.gutter)
	m := l.cfg.Margin
	return layersurface.Margins{Top: m.Top - g, Right: m.Right - g, Bottom: m.Bottom - g, Left: m.Left - g}
}

// defaultSize resolves a toplevel's initial size: each zero axis takes
// root's natural extent within the first output (GTK's default size),
// at least one pixel, so a compositor that leaves the size to the
// client (sway's first configure is 0x0) still gets a buffer to map.
func defaultSize(root widget.Widget, width, height uint32, outputs []*wlsession.Output) (uint32, uint32) {
	if width != 0 && height != 0 || root == nil {
		return width, height
	}
	var first []*wlsession.Output
	if len(outputs) > 0 {
		first = outputs[:1]
	}
	widget.SetStyleRoot(root)
	return fittedSize(root, fitRequest{
		axes:    fitAxes{w: width == 0, h: height == 0},
		size:    [2]uint32{width, height},
		cur:     [2]int{int(width), int(height)},
		bounds:  fitBounds(nil, first),
		measure: naturalSize,
	})
}
