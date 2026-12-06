package app

import (
	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"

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
func naturalSize(root widget.Widget, limit widget.Size, pinW bool) widget.Size {
	size := sizeIn(root, limit, pinW)
	for range maxLayoutPasses {
		widget.ArrangeOwn(root, render.Rect{W: size.W, H: size.H})
		if !widget.LayoutPending(root) {
			break
		}
		size = sizeIn(root, limit, pinW)
	}
	return size
}

// measureOnly is a settled tree's size within limit (sizeIn): its
// styles resolved in an earlier frame, so the cached measures answer
// without disturbing the arrangement the frame is about to make.
func measureOnly(root widget.Widget, limit widget.Size, pinW bool) widget.Size {
	return sizeIn(root, limit, pinW)
}

// sizeIn is root's size within limit: its width pinned to limit's when
// pinW (a surface whose width does not follow the content), and its
// height at that width.
func sizeIn(root widget.Widget, limit widget.Size, pinW bool) widget.Size {
	if !pinW {
		return widget.SizeWithin(root, limit)
	}
	return widget.Size{W: limit.W, H: root.Measure(widget.Column, limit.W).Within(limit.H)}
}

func leastSize(root widget.Widget, width int) widget.Size {
	return widget.Size{W: sizeIn(root, widget.Size{}, false).W, H: sizeIn(root, widget.Size{W: width}, true).H}
}

// fittedSize resolves the requested size against the content: each
// content-sized axis takes root's natural extent (at least one pixel,
// the protocol's floor for a non-automatic axis), measured with the
// other axis at its current size when that one is fixed.
func fittedSize(root widget.Widget, fit fitAxes, width, height uint32, cur [2]int, out *wlsession.Output, all []*wlsession.Output, measure func(widget.Widget, widget.Size, bool) widget.Size) (uint32, uint32) {
	limit := fitBounds(out, all)
	pinW := !fit.w && cur[0] > 0
	if pinW {
		limit.W = cur[0]
	}
	if !fit.h && cur[1] > 0 {
		limit.H = cur[1]
	}
	size := measure(root, limit, pinW)
	if fit.w {
		width = intconv.Clamp[uint32](max(size.W, 1))
	}
	if fit.h {
		height = intconv.Clamp[uint32](max(size.H, 1))
	}
	return width, height
}

// layerRefit is what refit asked of the compositor for the next
// commit.
type layerRefit uint8

const (
	// refitNone asked for nothing.
	refitNone layerRefit = iota
	// refitSized asked for a new size with the content where it was in
	// the surface: the buffer at the old size stays right until the
	// configure brings the new one.
	refitSized
	// refitMoved moved the paint gutter, and with it the content inside
	// the surface, and the margins that keep it in place on screen: the
	// commit carrying those margins must show the content at its new
	// offset.
	refitMoved
)

// refit runs before each frame of a layer surface with content-sized
// axes: when the content's natural size or its paint gutter moved, the
// surface asks for the new size and margins, which land with this
// frame's commit; the compositor's configure then resizes the buffers.
// While animating, the gutter only grows: a shrinking gutter would move
// the content inside the surface and repaint it whole on every frame of
// a collapse, so it waits for the first refit after the animations
// settle.
func (l *LayerWindow) refit(root widget.Widget, morph *widget.Morph, animating bool) layerRefit {
	if !l.fit.any() || l.ls.Closed() {
		return refitNone
	}
	sc := l.ls.Config()
	nw, nh, gutter := l.contentFit(root, l.fit, sc.Width, sc.Height, measureOnly)
	l.gutterHeld = animating && gutter < l.gutter
	if l.gutterHeld {
		grow := intconv.Clamp[uint32](2 * (l.gutter - gutter))
		nw, nh, gutter = nw+grow, nh+grow, l.gutter
	}
	var moved layersurface.Sent
	if gutter != l.gutter {
		l.gutter = gutter
		setGutter(morph, gutter)
		var err error
		if moved, err = l.ls.SetMargin(l.shiftedMargin()); err != nil {
			debug.Log("frame", "layer gutter margins: %v", err)
		}
	}
	sized, err := l.ls.SetSize(nw, nh)
	if err != nil {
		debug.Log("frame", "layer content size: %v", err)
	}
	switch {
	case bool(moved):
		return refitMoved
	case bool(sized):
		return refitSized
	}
	return refitNone
}

func (l *LayerWindow) layoutRect(buf render.Rect) render.Rect {
	c := l.ls.Config()
	if l.fit.w && c.Width != 0 {
		buf.W = int(c.Width)
	}
	if l.fit.h && c.Height != 0 {
		buf.H = int(c.Height)
	}
	return buf
}

// contentFit resolves the requested size against the content as
// fittedSize does, then grows it by the content's paint gutter, which
// it reports too.
func (l *LayerWindow) contentFit(root widget.Widget, fit fitAxes, width, height uint32, measure func(widget.Widget, widget.Size, bool) widget.Size) (uint32, uint32, int) {
	w, h := l.ls.Size()
	cur := [2]int{w - 2*l.gutter, h - 2*l.gutter}
	return fitLayer(root, fit, [2]uint32{width, height}, cur, l.gutter, l.cfg, l.cfg.Output, l.app.sess.Outputs(), measure)
}

// fitLayer is a layer surface's size and paint gutter from root: the
// requested size, each fitting axis resolved to the content's natural
// extent, grown by paintGutter on both axes. The gutter is measured
// with the content arranged at its own size, where the frame places it
// inside the room around it: measured on the frame's arrangement, the
// box the last gutter grew reaches into the room this one is sized
// from, and a surface that resizes as its content changes (a stack of
// notifications opening under the pointer) never settles.
func fitLayer(root widget.Widget, fit fitAxes, req [2]uint32, cur [2]int, gutter int, cfg LayerConfig, out *wlsession.Output, all []*wlsession.Output, measure func(widget.Widget, widget.Size, bool) widget.Size) (uint32, uint32, int) {
	width, height := fittedSize(root, fit, req[0], req[1], cur, out, all, measure)
	content := widget.Size{W: int(width), H: int(height)}
	if fit.w && fit.h {
		widget.ArrangeOwn(root, render.Rect{X: gutter, Y: gutter, W: content.W, H: content.H})
	}
	gutter = paintGutter(root, content, fit, cfg)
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
func paintGutter(root widget.Widget, size widget.Size, fit fitAxes, cfg LayerConfig) int {
	if !fit.w || !fit.h || cfg.ExclusiveZone > 0 || cfg.OwnMotion {
		return 0
	}
	visuals, peak := surfx.Plan(layerMotion(cfg), true).Reach()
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
	return fittedSize(root, fitAxes{w: width == 0, h: height == 0}, width, height, [2]int{int(width), int(height)}, nil, first, naturalSize)
}
