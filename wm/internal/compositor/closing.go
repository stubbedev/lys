package compositor

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/shell"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type snapshot struct {
	target  render.TextureTarget
	area    image.Rectangle
	opacity float32
	mask    render.Mask
}

func (s *snapshot) texture() render.Texture {
	return s.target.Texture()
}

func (s *snapshot) src() render.Source {
	return render.FRect{W: float64(s.area.Dx()), H: float64(s.area.Dy())}.Source()
}

func (s *snapshot) draw(pass *frame) {
	pass.ops = append(pass.ops, drawOp{tex: s.texture(), src: s.src(), dst: s.area, alpha: s.opacity, mask: s.mask})
}

func (s *snapshot) destroy() error {
	return s.target.Destroy()
}

type keptShot struct {
	snapshot *snapshot
	frost    *frost
}

func (k *keptShot) drop() error {
	s := k.snapshot
	*k = keptShot{}
	if s == nil {
		return nil
	}
	return s.destroy()
}

type closing struct {
	keptShot
	output *output.Output
	level  level
	bud    image.Rectangle
	motion anim.Tween[image.Rectangle]
	fade   anim.Tween[float64]
	genie  *genie
	jelly  jelly
}

func newClosing(k keptShot, o *output.Output, at level, start image.Rectangle, shown float64) *closing {
	return &closing{keptShot: k, output: o, level: at, motion: anim.NewTween(start, anim.LerpRect), fade: anim.NewTween(shown, anim.Lerp)}
}

func (c *Compositor) keepsFrostOf(s *surface.Surface) bool {
	frosts := func(k keptShot) bool { return k.frost != nil && k.frost.surface == s }
	return slices.ContainsFunc(c.closing, func(cl *closing) bool { return frosts(cl.keptShot) }) ||
		slices.ContainsFunc(c.windows, func(w *window) bool { return frosts(w.kept) }) ||
		slices.ContainsFunc(c.layers, func(l *layer) bool { return frosts(l.kept) })
}

func (c *Compositor) addClosing(cl *closing) error {
	c.closing = append(c.closing, cl)
	return c.scheduleAll()
}

type level struct {
	layer  shell.Layer
	window bool
}

var windowLevel = level{window: true}

func (cl *closing) done(now time.Duration) bool {
	return cl.motion.Done(now) && cl.fade.Done(now) && (cl.genie == nil || cl.genie.progress.Done(now))
}

func styled(st anim.Style, area, goal image.Rectangle) image.Rectangle {
	if st.Kind == anim.Bud {
		st = anim.Style{Kind: anim.Popin, Percent: budFallback}
	}
	switch st.Kind {
	case anim.Popin:
		k := st.Percent / 100
		size := image.Pt(int(math.Round(float64(goal.Dx())*k)), int(math.Round(float64(goal.Dy())*k)))
		corner := goal.Min.Add(goal.Size().Sub(size).Div(2))
		return image.Rectangle{Min: corner, Max: corner.Add(size)}
	case anim.Slide:
		return slideOff(area, goal)
	}
	return goal
}

func slideOff(area, r image.Rectangle) image.Rectangle {
	moves := [4]image.Point{{area.Min.X - r.Max.X, 0}, {area.Max.X - r.Min.X, 0}, {0, area.Min.Y - r.Max.Y}, {0, area.Max.Y - r.Min.Y}}
	return r.Add(moves[nearestEdge(area, r)])
}

const (
	budShare    = 0.1
	budFallback = 80
)

func budRect(neighbour, goal image.Rectangle) image.Rectangle {
	size := image.Pt(max(int(float64(goal.Dx())*budShare), 1), max(int(float64(goal.Dy())*budShare), 1))
	corner := neighbour.Min.Add(neighbour.Size().Div(2)).Sub(size.Div(2))
	return image.Rectangle{Min: corner, Max: corner.Add(size)}
}

func travelled(from, at, to image.Rectangle) float64 {
	centre := func(r image.Rectangle) (float64, float64) {
		return float64(float64(r.Min.X+r.Max.X) / 2), float64(float64(r.Min.Y+r.Max.Y) / 2)
	}
	fx, fy := centre(from)
	ax, ay := centre(at)
	tx, ty := centre(to)
	total := gomath.Hypot(tx-fx, ty-fy)
	if total == 0 {
		return 1
	}
	return min(max(1-gomath.Hypot(tx-ax, ty-ay)/total, 0), 1)
}

func (c *Compositor) drawBud(pass *frame, o *output.Output, neighbour, at image.Rectangle, strength float64) {
	a, b := deviceRect(o, neighbour), deviceRect(o, at)
	if strength <= 0 || a.Empty() || b.Empty() {
		return
	}
	color := scaleColor(c.decor.InactiveBorder.Colors()[0].Premultiply(), float32(strength))
	smooth := float32(min(a.Dx(), a.Dy(), b.Dx(), b.Dy()))
	pass.fillGoo(a.Union(b), color, render.Goo{A: render.RoundRect{Rect: a, Radius: c.decorRadius(o)}, B: render.RoundRect{Rect: b, Radius: c.decorRadius(o)}, Smooth: smooth})
}

func (c *Compositor) decorRadius(o *output.Output) float32 {
	if c.decor.Rounding <= 0 {
		return 0
	}
	return deviceLength(o, c.decor.Rounding+c.decor.BorderWidth)
}

func (c *Compositor) neighbour(w *window, r image.Rectangle) (image.Rectangle, bool) {
	o := c.outputAtRect(r)
	var others []*window
	for _, x := range c.windows {
		if x != w && x.visible && o != nil && x.output == o && x.layer != wm.LayerFullscreen {
			others = append(others, x)
		}
	}
	if len(others) == 0 {
		return image.Rectangle{}, false
	}
	return nearest(others, r).tile, true
}

func (c *Compositor) appear(w *window, goal image.Rectangle, now time.Duration) {
	o := c.outputAtRect(goal)
	if c.stillWindow(w) || c.entersUnderInherited(o) {
		w.motion.Jump(goal)
		return
	}
	w.bud = image.Rectangle{}
	if o != nil {
		style := c.windowStyle(w, anim.WindowsIn)
		start := styled(style, o.Logical(), goal)
		if style.Kind == anim.Bud {
			if n, ok := c.neighbour(w, goal); ok {
				w.bud, start = n, budRect(n, goal)
			}
		}
		w.motion.Jump(start)
		w.motion.Set(goal, now, c.animations.Curve(anim.WindowsIn))
	}
	if fade := c.animations.Curve(anim.FadeIn); fade != anim.Instant {
		w.fade.Jump(0)
		w.fade.Set(1, now, fade)
	}
}

func (c *Compositor) closeAnimated() bool {
	return c.animations.Curve(anim.WindowsOut) != anim.Instant || c.animations.Curve(anim.FadeOut) != anim.Instant
}

type snapshotBorder uint8

const (
	withBorder snapshotBorder = iota
	withoutBorder
)

func (c *Compositor) snapshot(w *window, border snapshotBorder) (*snapshot, error) {
	o := w.output
	if o == nil || !w.visible || w.kept.snapshot != nil {
		return nil, nil
	}
	var f frame
	c.drawTree(&f, o, plainTree(w.top.Surface(), c.windowOrigin(w)).clipped(c.windowMask(o, w), c.opacity(w)), nil)
	c.stretchStale(&f, o, 0, w)
	if !slices.ContainsFunc(f.ops, func(op drawOp) bool { return op.surface != nil }) {
		return nil, nil
	}
	if border == withBorder {
		c.drawBorder(&f, o, w)
	}
	s, err := c.renderOffscreen(o, &f, deviceRect(o, w.tile))
	if err != nil {
		return nil, fmt.Errorf("compositor: snapshot window %d: %w", w.id, err)
	}
	return s, nil
}

func (c *Compositor) renderOffscreen(o *output.Output, f *frame, area image.Rectangle) (*snapshot, error) {
	if area.Empty() {
		return nil, nil
	}
	tt, err := c.newSceneTarget(o, roomyTextureSize(area.Size()))
	if err != nil {
		return nil, err
	}
	if err := c.replayInto(tt, f, area, c.sceneOut(o)); err != nil {
		return nil, errors.Join(err, tt.Destroy())
	}
	return &snapshot{target: tt, area: area, opacity: 1}, nil
}

func (c *Compositor) replayInto(tt render.TextureTarget, f *frame, area image.Rectangle, out colorOut) error {
	p, err := c.renderer.Begin(tt, render.Region{{Max: area.Size()}})
	if err != nil {
		return err
	}
	p.Clear(render.Color(0))
	f.replayFrom(p, area.Min, out)
	return p.End()
}

func (c *Compositor) keepSnapshot(s *surface.Surface) error {
	if e := c.layerWithSurface(s); e != nil && c.animations.Curve(anim.LayersOut) != anim.Instant {
		k, err := c.keepLayer(e)
		e.kept = k
		return err
	}
	w := c.windowWithSurface(s)
	if w == nil || !c.closeAnimated() {
		return nil
	}
	shot, err := c.snapshot(w, withoutBorder)
	if err != nil || shot == nil {
		return err
	}
	w.kept = keptShot{snapshot: shot, frost: c.keptWindowFrost(w)}
	return nil
}

func (c *Compositor) startClosing(w *window, now time.Duration) error {
	if !c.closeAnimated() || c.stillWindow(w) {
		return nil
	}
	k := w.kept
	if k.snapshot == nil {
		s, err := c.snapshot(w, withoutBorder)
		if err != nil || s == nil {
			return err
		}
		k = keptShot{snapshot: s, frost: c.keptWindowFrost(w)}
	}
	w.kept = keptShot{}
	start, goal := w.motion.At(now), w.tile
	if at, ok := c.overviewRect(w, now); ok {
		start, goal = at, at
	}
	cl := newClosing(k, w.output, windowLevel, start, w.fade.At(now))
	if curve := c.animations.Curve(anim.WindowsOut); curve != anim.Instant {
		style := c.windowStyle(w, anim.WindowsOut)
		end := styled(style, w.output.Logical(), goal)
		if style.Kind == anim.Bud {
			if n, ok := c.neighbour(w, w.tile); ok {
				cl.bud, end = n, budRect(n, w.tile)
			}
		}
		cl.motion.Set(end, now, curve)
	}
	cl.fade.Set(0, now, c.animations.Curve(anim.FadeOut))
	return c.addClosing(cl)
}

func (c *Compositor) drawClosing(pass *frame, o *output.Output, at level) {
	for _, cl := range c.closing {
		if cl.output != o || cl.level != at || cl.done(c.frameTime) {
			continue
		}
		if cl.genie != nil {
			c.drawLeavingGenie(pass, o, cl)
			continue
		}
		if !cl.bud.Empty() {
			now := cl.motion.At(c.frameTime)
			c.drawBud(pass, o, cl.bud, now, travelled(cl.motion.Source(), now, cl.motion.Target()))
		}
		c.drawShot(pass, o, cl)
	}
}

func (c *Compositor) drawLeavingGenie(pass *frame, o *output.Output, cl *closing) {
	shot := cl.snapshot
	if cl.frost == nil {
		c.drawGenie(pass, o, cl.genie, shot.texture(), shot.area.Size(), 0)
		return
	}
	from := len(pass.ops)
	c.drawKept(pass, o, cl.keptShot)
	if err := c.renderJelly(pass, o, &cl.jelly, shot.area, from); err != nil {
		c.report(fmt.Errorf("compositor: a minimizing window's frost: %w", err))
		return
	}
	c.drawGenie(pass, o, cl.genie, cl.jelly.texture(), shot.area.Size(), cl.jelly.version)
}

func (c *Compositor) dropClosing(cl *closing) error {
	return errors.Join(c.releaseTarget(cl.snapshot.target), c.dropJelly(&cl.jelly))
}

func (cl *closing) destroy() error {
	err := cl.snapshot.destroy()
	if cl.jelly.target != nil {
		err = errors.Join(err, cl.jelly.target.Destroy())
	}
	return err
}

func (c *Compositor) finishClosing(o *output.Output, now time.Duration) error {
	var errs []error
	c.closing = slices.DeleteFunc(c.closing, func(cl *closing) bool {
		if cl.output != o || !cl.done(now) {
			return false
		}
		errs = append(errs, c.dropClosing(cl))
		return true
	})
	return errors.Join(errs...)
}

func (c *Compositor) dropClosingOn(o *output.Output) error {
	var errs []error
	c.closing = slices.DeleteFunc(c.closing, func(cl *closing) bool {
		if cl.output != o {
			return false
		}
		errs = append(errs, cl.destroy())
		return true
	})
	return errors.Join(errs...)
}

func (c *Compositor) dropAllClosing() error {
	var errs []error
	for _, cl := range c.closing {
		errs = append(errs, cl.destroy())
	}
	c.closing = nil
	return errors.Join(errs...)
}

const morphLead = 60 * time.Millisecond

func (c *Compositor) drawMorph(pass *frame, o *output.Output, w *window, v view, from int) error {
	if c.animations.Style(anim.WindowsMove).Kind != anim.Morph || w.motion.Done(c.frameTime) || w.genie != nil {
		return nil
	}
	area := o.Logical()
	now := v.rect(w.motion.At(c.frameTime), area)
	a := deviceRect(o, now)
	b := deviceRect(o, v.rect(w.motion.At(c.frameTime+morphLead), area))
	if a == b || a.Empty() || b.Empty() {
		return nil
	}
	if err := c.renderJelly(pass, o, &w.jelly, a, from); err != nil {
		return err
	}
	smooth := float32(min(a.Dx(), a.Dy(), b.Dx(), b.Dy())) / 2
	pass.ops = append(pass.ops, drawOp{
		tex: w.jelly.texture(), src: render.FRect{W: float64(a.Dx()), H: float64(a.Dy())}.Source(), dst: a.Union(b), alpha: 1, version: w.jelly.version,
		mask: render.Mask{Keep: render.RoundRect{Rect: a, Radius: c.outerRadius(o, w)}, Merge: b, Smooth: smooth},
	})
	return nil
}
