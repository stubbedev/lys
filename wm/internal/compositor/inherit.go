package compositor

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/region"
	"github.com/stubbedev/lys/wm/internal/render"
)

type inheritedFade struct {
	frame     *gpu.Buffer
	tex       render.Texture
	transform render.Transform
	curve     anim.Curve
	alpha     anim.Tween[float64]
	begun     bool
}

func (f *inheritedFade) start(now time.Duration) {
	f.begun = true
	f.alpha.Jump(1)
	f.alpha.Set(0, now, f.curve)
}

const DefaultInheritTimeout = 30 * time.Second

const DefaultInheritGrace = time.Second

const DefaultInheritSettle = 150 * time.Millisecond

const DefaultInheritColorGrace = 5 * time.Second

const HandoverFades = "fades its desktop in over the frame handed to it"

const HandoverCuts = "shows its desktop at once"

const (
	fromScreen  = "the frame its screen showed"
	fromGreeter = "the greeter's frame in " + splashframe.GreeterFramePath
)

var (
	errNoHandover = errors.New("no frame was handed over")
	ErrFadeOff    = errors.New("its fade_in animation is off")
	errFrameLeft  = errors.New("the frame handed to it left its screen")
)

type Handover struct {
	Output string
	From   string
	Cut    error
}

func (h Handover) Error() string {
	if h.Cut != nil {
		return fmt.Sprintf("compositor: %s %s: %v", h.Output, HandoverCuts, h.Cut)
	}
	return fmt.Sprintf("compositor: %s %s, %s", h.Output, HandoverFades, h.From)
}

func (h Handover) Unwrap() error {
	return h.Cut
}

func (Handover) outcome() {}

type inheritHold struct {
	timeout, grace, settle *loop.Timer
	picture                render.Texture
}

func showsInherited(o *output.Output) bool {
	in, ok := o.Backend().(backend.Inheriting)
	return ok && in.Inherited()
}

func (c *Compositor) holeRule(o *output.Output) holeRule {
	if showsInherited(o) || c.adopting != nil && !c.adopting.shown[o] {
		return everySkip
	}
	return hidingSkips
}

func (c *Compositor) keepInherited(o *output.Output) error {
	h := &inheritHold{}
	if !showsInherited(o) {
		tex, err := c.greeterTexture(o)
		switch {
		case errors.Is(err, errNoHandover):
			return nil
		case err != nil:
			c.cutsIn(o, err)
			return nil
		}
		h.picture = tex
	}
	t, err := c.inheritTimer(o, c.inheritTimeout, func() error { return c.inheritTimedOut(o) })
	if err != nil {
		return errors.Join(err, h.dropPicture())
	}
	h.timeout = t
	c.inherited[o] = h
	c.presence.unmoved = true
	return nil
}

func (c *Compositor) inheritTimer(o *output.Output, d time.Duration, fired func() error) (*loop.Timer, error) {
	t, err := c.loop.AddTimer(fired)
	if err != nil {
		return nil, fmt.Errorf("compositor: time the frame %s took over: %w", o.Backend().Name(), err)
	}
	if err := t.Arm(d); err != nil {
		return nil, errors.Join(fmt.Errorf("compositor: time the frame %s took over: %w", o.Backend().Name(), err), t.Remove())
	}
	return t, nil
}

func (h *inheritHold) dropPicture() error {
	tex := h.picture
	if tex == nil {
		return nil
	}
	h.picture = nil
	return tex.Destroy()
}

func (c *Compositor) holdsInherited(o *output.Output, content, covered bool) (bool, error) {
	h, ok := c.inherited[o]
	if !ok {
		return false, nil
	}
	if h.picture == nil && !showsInherited(o) {
		c.cutsIn(o, errFrameLeft)
		return false, c.endInherited(o)
	}
	settled, err := c.awaitDesktop(o, h, content, covered)
	if err != nil {
		return false, err
	}
	if settled {
		c.fadeFromInherited(o)
		return false, c.endInherited(o)
	}
	return h.picture == nil, nil
}

func (c *Compositor) awaitDesktop(o *output.Output, h *inheritHold, content, covered bool) (settled bool, err error) {
	if !content {
		return false, nil
	}
	if h.grace == nil {
		if h.grace, err = c.inheritTimer(o, c.inheritGrace, func() error { return c.inheritReleased(o) }); err != nil {
			return false, err
		}
		err = h.timeout.Remove()
		h.timeout = nil
		if err != nil {
			return false, err
		}
	}
	switch {
	case !covered:
		return false, nil
	case c.animations.Curve(anim.FadeIn) == anim.Instant:
		return true, nil
	case h.settle == nil:
		h.settle, err = c.inheritTimer(o, c.inheritSettle, func() error { return c.inheritReleased(o) })
		return false, err
	}
	if err := h.settle.Arm(c.inheritSettle); err != nil {
		return false, fmt.Errorf("compositor: time the frame %s took over: %w", o.Backend().Name(), err)
	}
	return false, nil
}

func (c *Compositor) inheritReleased(o *output.Output) error {
	if _, ok := c.inherited[o]; !ok {
		return nil
	}
	c.fadeFromInherited(o)
	return errors.Join(c.endInherited(o), c.schedule(o))
}

func (c *Compositor) drawInheritedHold(pass *frame, o *output.Output, bounds image.Rectangle) {
	h := c.inherited[o]
	if h == nil || h.picture == nil {
		return
	}
	pass.DrawTexture(h.picture, pictureSource(h.picture), bounds, render.Normal, 1)
}

func pictureSource(tex render.Texture) render.Source {
	size := tex.Size()
	return render.FRect{W: float64(size.X), H: float64(size.Y)}.Source()
}

func (c *Compositor) inheritCovered(pass *frame, o *output.Output, bounds image.Rectangle) bool {
	if _, ok := c.inherited[o]; !ok {
		return false
	}
	return pass.clientsCover(bounds, &c.inheritCover)
}

func (f *frame) clientsCover(bounds image.Rectangle, covered *region.Set) bool {
	covered.Reset()
	for _, op := range f.ops {
		if op.surface != nil {
			op.solid(covered.Add)
		}
	}
	return covered.Covers(bounds)
}

func (c *Compositor) fadeFromInherited(o *output.Output) {
	h := c.inherited[o]
	if h == nil {
		return
	}
	curve := c.animations.Curve(anim.FadeIn)
	if curve == anim.Instant {
		c.cutsIn(o, ErrFadeOff)
		return
	}
	f := &inheritedFade{curve: curve, alpha: anim.NewTween(1.0, anim.Lerp)}
	from, err := c.handedOver(o, h, f)
	if err != nil {
		c.cutsIn(o, err)
		return
	}
	c.inheritFades[o] = f
	c.report(Handover{Output: o.Backend().Name(), From: from})
}

func (c *Compositor) cutsIn(o *output.Output, why error) {
	c.report(Handover{Output: o.Backend().Name(), Cut: why})
}

func (c *Compositor) handedOver(o *output.Output, h *inheritHold, f *inheritedFade) (string, error) {
	if h.picture != nil {
		f.tex, h.picture = h.picture, nil
		return fromGreeter, nil
	}
	frame, tex, err := c.inheritedPicture(o)
	if err == nil {
		f.frame, f.tex, f.transform = frame, tex, o.Transform().Invert()
		return fromScreen, nil
	}
	tex, greeter := c.greeterTexture(o)
	switch {
	case errors.Is(greeter, errNoHandover):
		return "", err
	case greeter != nil:
		return "", fmt.Errorf("%w; %w", err, greeter)
	}
	c.report(fmt.Errorf("compositor: %w", err))
	f.tex = tex
	return fromGreeter, nil
}

func (c *Compositor) inheritedPicture(o *output.Output) (*gpu.Buffer, render.Texture, error) {
	in, ok := o.Backend().(backend.Inheriting)
	if !ok || !in.Inherited() {
		return nil, nil, errFrameLeft
	}
	frame, err := in.InheritedFrame()
	if err != nil {
		return nil, nil, err
	}
	tex, err := c.inheritedTexture(frame.DMABUF)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("read the frame %s inherited: %w", o.Backend().Name(), err), frame.Close())
	}
	return frame, tex, nil
}

func (c *Compositor) inheritedTexture(frame gpu.DMABUF) (render.Texture, error) {
	var imported error
	if c.importer != nil {
		tex, err := c.importer.ImportTexture(frame)
		if err == nil {
			return tex, nil
		}
		imported = err
	}
	tex, err := c.copyInherited(frame)
	if err != nil {
		return nil, errors.Join(imported, err)
	}
	return tex, nil
}

func (c *Compositor) copyInherited(frame gpu.DMABUF) (render.Texture, error) {
	linear := frame.Modifier == fourcc.Linear || frame.Modifier == fourcc.Invalid
	opaque := frame.Format == fourcc.XRGB8888 || frame.Format == fourcc.ARGB8888
	if !linear || !opaque || len(frame.Planes) != 1 {
		return nil, fmt.Errorf("compositor: a %v frame in modifier %v with %d planes is no linear 32-bit RGB frame to copy", frame.Format, frame.Modifier, len(frame.Planes))
	}
	p := frame.Planes[0]
	stride := int(p.Stride)
	length := int(p.Offset) + stride*frame.Size.Y
	mem, err := memory.NewConstMapping(uintptr(p.FD), 0, length)
	if err != nil {
		return nil, fmt.Errorf("compositor: map the %v frame to copy it: %w", frame.Size, err)
	}
	defer func() { _ = mem.Close() }()
	if err := dmabuf.BeginCPURead(p.FD); err != nil {
		return nil, err
	}
	tex, err := c.renderer.NewTexture(render.XRGB8888, frame.Size, stride, mem.Bytes()[p.Offset:])
	if end := dmabuf.EndCPURead(p.FD); err == nil && end != nil {
		return nil, errors.Join(end, tex.Destroy())
	}
	if err != nil {
		return nil, fmt.Errorf("compositor: copy the %v frame: %w", frame.Size, err)
	}
	return tex, nil
}

func (c *Compositor) entersUnderInherited(o *output.Output) bool {
	if o == nil {
		return false
	}
	_, held := c.inherited[o]
	_, fading := c.inheritFades[o]
	return held || fading
}

func (c *Compositor) drawInheritedFade(pass *frame, o *output.Output, bounds image.Rectangle) {
	f := c.inheritFades[o]
	if f == nil {
		return
	}
	if !f.begun || showsInherited(o) {
		f.start(c.frameTime)
	}
	alpha := min(max(f.alpha.At(c.frameTime), 0), 1)
	if alpha <= 0 {
		return
	}
	pass.DrawTexture(f.tex, pictureSource(f.tex), bounds, f.transform, float32(alpha))
}

func (c *Compositor) inheritFading(o *output.Output, now time.Duration) bool {
	f := c.inheritFades[o]
	return f != nil && (!f.begun || !f.alpha.Done(now))
}

func (c *Compositor) settleInheritedFade(o *output.Output, now time.Duration) error {
	if f := c.inheritFades[o]; f == nil || c.inheritFading(o, now) {
		return nil
	}
	return c.dropInheritedFade(o)
}

func (c *Compositor) dropInheritedFade(o *output.Output) error {
	f := c.inheritFades[o]
	if f == nil {
		return nil
	}
	delete(c.inheritFades, o)
	errs := []error{f.tex.Destroy()}
	if f.frame != nil {
		errs = append(errs, f.frame.Close())
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("compositor: release the frame %s took over: %w", o.Backend().Name(), err)
	}
	return nil
}

func (c *Compositor) inheritTimedOut(o *output.Output) error {
	if _, ok := c.inherited[o]; !ok {
		return nil
	}
	c.report(fmt.Errorf("compositor: no client drew on %s within %v, so lys-wm draws over the frame it took over", o.Backend().Name(), c.inheritTimeout))
	return c.inheritReleased(o)
}

func (c *Compositor) awaitColorClaim(o *output.Output) error {
	var t *loop.Timer
	t, err := c.inheritTimer(o, c.inheritColorGrace, func() error {
		return errors.Join(t.Remove(), c.dropUnclaimedColor(o))
	})
	return err
}

func (c *Compositor) dropUnclaimedColor(o *output.Output) error {
	b := o.Backend()
	if !c.outputLive(o) || c.colorClaimed[b] || c.hdr[b] != nil {
		return nil
	}
	if err := c.applySDRMatrix(b); err != nil {
		return fmt.Errorf("compositor: clear the colour transform %s inherited: %w", b.Name(), err)
	}
	return nil
}

func (c *Compositor) endInherited(o *output.Output) error {
	h, ok := c.inherited[o]
	if !ok {
		return nil
	}
	delete(c.inherited, o)
	if len(c.inherited) == 0 {
		c.splash = nil
	}
	errs := []error{h.dropPicture()}
	if !c.leaving && c.adopting == nil {
		errs = append(errs, c.awaitColorClaim(o))
	}
	for _, t := range []*loop.Timer{h.timeout, h.grace, h.settle} {
		if t != nil {
			errs = append(errs, t.Remove())
		}
	}
	return errors.Join(errs...)
}
