package compositor

import (
	"fmt"
	"image"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	swlr "github.com/stubbedev/lys/wm/internal/protocol/server/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/surface"
)

func (c *Compositor) layerWithSurface(s *surface.Surface) *layer {
	for _, e := range c.layers {
		if e.surface.Surface() == s {
			return e
		}
	}
	return nil
}

func anchoredSlide(area, r image.Rectangle, anchor swlr.ZwlrLayerSurfaceV1Anchor) image.Rectangle {
	top, bottom := anchor&swlr.ZwlrLayerSurfaceV1AnchorTop != 0, anchor&swlr.ZwlrLayerSurfaceV1AnchorBottom != 0
	left, right := anchor&swlr.ZwlrLayerSurfaceV1AnchorLeft != 0, anchor&swlr.ZwlrLayerSurfaceV1AnchorRight != 0
	switch {
	case top && !bottom:
		return r.Add(image.Pt(0, area.Min.Y-r.Max.Y))
	case bottom && !top:
		return r.Add(image.Pt(0, area.Max.Y-r.Min.Y))
	case left && !right:
		return r.Add(image.Pt(area.Min.X-r.Max.X, 0))
	case right && !left:
		return r.Add(image.Pt(area.Max.X-r.Min.X, 0))
	}
	return slideOff(area, r)
}

func (c *Compositor) layerStyled(e anim.Event, l *layer) (image.Rectangle, float64) {
	st, _ := c.layerStyle(l, e)
	return layerStyledAs(st, l.output.Logical(), l.bounds(), l.surface.Current().Anchor)
}

func layerStyledAs(st anim.Style, area, goal image.Rectangle, anchor swlr.ZwlrLayerSurfaceV1Anchor) (image.Rectangle, float64) {
	switch {
	case st.Kind == anim.Slide:
		return anchoredSlide(area, goal, anchor), 1
	case st.Enlarges():
		return styled(st, area, goal), 0
	case st.Kind == anim.Popin:
		return styled(st, area, goal), 1
	}
	return goal, 0
}

func (c *Compositor) layerAppear(l *layer, now time.Duration) {
	l.appeared = true
	goal := l.box
	l.motion = anim.NewTween(goal, anim.LerpRect)
	l.fade = anim.NewTween(1.0, anim.Lerp)
	if c.entersUnderInherited(l.output) {
		return
	}
	curve := c.animations.Curve(anim.LayersIn)
	if _, animated := c.layerStyle(l, anim.LayersIn); curve == anim.Instant || !animated {
		return
	}
	start, alpha := c.layerStyled(anim.LayersIn, l)
	l.motion.Jump(start.Sub(l.output.Position()))
	l.motion.Set(goal, now, curve)
	l.fade.Jump(alpha)
	l.fade.Set(1, now, curve)
}

func (c *Compositor) keepLayer(l *layer) (keptShot, error) {
	if !l.placed || l.kept.snapshot != nil {
		return l.kept, nil
	}
	o := l.output
	var f frame
	c.drawTree(&f, o, plainTree(l.surface.Surface(), flat(l.bounds().Min)), nil)
	if len(f.ops) == 0 {
		return keptShot{}, nil
	}
	shot, err := c.renderOffscreen(o, &f, deviceRect(o, l.bounds()))
	if err != nil {
		return keptShot{}, fmt.Errorf("compositor: snapshot the %q layer surface: %w", l.surface.Namespace(), err)
	}
	shot.opacity, shot.mask = c.layerOpacity(l), c.layerMask(o, l)
	return keptShot{snapshot: shot, frost: c.keptLayerFrost(l, shot)}, nil
}

func (c *Compositor) layerClosing(l *layer, now time.Duration) error {
	shown := l.fade.At(now)
	appeared := l.appeared
	l.appeared = false
	curve := c.animations.Curve(anim.LayersOut)
	if _, animated := c.layerStyle(l, anim.LayersOut); curve == anim.Instant || !animated {
		return nil
	}
	k, err := c.keepLayer(l)
	if err != nil || k.snapshot == nil {
		return err
	}
	l.kept = keptShot{}
	if !appeared {
		shown = 1
	}
	end, alpha := c.layerStyled(anim.LayersOut, l)
	cl := newClosing(k, l.output, level{layer: l.surface.Current().Layer}, l.motion.At(now).Add(l.output.Position()), shown)
	cl.motion.Set(end, now, curve)
	cl.fade.Set(alpha, now, curve)
	return c.addClosing(cl)
}
