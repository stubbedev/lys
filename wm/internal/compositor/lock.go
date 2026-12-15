package compositor

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/shell"
	"github.com/stubbedev/lys/wm/internal/surface"
)

const DefaultLockGrace = time.Second

const (
	LockedColour    = render.Color(0xff000000)
	AbandonedColour = render.Color(0xff600000)
)

const LockFadesIn = "the lock fades in over the desktop"

const LockCoversAtOnce = "the lock covers the desktop at once"

const LockFadesOut = "the lock fades out over the desktop"

const LockLeavesAtOnce = "the lock leaves the desktop at once"

type Outcome interface {
	error
	outcome()
}

type LockEdge uint8

const (
	LockArrives LockEdge = iota
	LockLeaves
)

var lockEdgePhrases = [...]struct{ fades, cuts string }{
	LockArrives: {LockFadesIn, LockCoversAtOnce},
	LockLeaves:  {LockFadesOut, LockLeavesAtOnce},
}

var (
	ErrFadeOutOff  = errors.New("its fade_out animation is off")
	errNoOutputLit = errors.New("no output is lit")
	errNoLockShot  = errors.New("no output kept a picture of the lock")
)

type LockFade struct {
	Edge LockEdge
	Cut  error
}

func (f LockFade) Error() string {
	phrases := lockEdgePhrases[f.Edge]
	if f.Cut != nil {
		return fmt.Sprintf("compositor: %s: %v", phrases.cuts, f.Cut)
	}
	return "compositor: " + phrases.fades
}

func (f LockFade) Unwrap() error {
	return f.Cut
}

func (LockFade) outcome() {}

func (c *Compositor) LockChanged() error {
	if !c.shell.LockConfirmed() {
		clear(c.blanked)
	}
	if err := c.fadeLock(); err != nil {
		return err
	}
	var errs []error
	if c.shell.Locked() {
		errs = append(errs, c.disableCapture(), c.dismissGrabs(), c.overviewLocked(), c.closeSwitcher())
	}
	return errors.Join(append(errs, c.refocus(), c.refreshPointer(), c.scheduleAll(), c.confirmLock())...)
}

func (c *Compositor) LockOutputSize(wl *sw.WlOutput) (image.Point, bool) {
	o := c.layout.Owner(wl)
	if !c.outputLive(o) {
		return image.Point{}, false
	}
	return o.LogicalSize(), true
}

func (c *Compositor) lockSurfaceOn(o *output.Output) *shell.LockSurface {
	for _, s := range c.shell.LockSurfaces() {
		if c.layout.Owner(s.Output()) == o {
			return s
		}
	}
	return nil
}

func (c *Compositor) lockTarget() *surface.Surface {
	surfaces := c.shell.LockSurfaces()
	if len(surfaces) == 0 {
		return nil
	}
	focused := c.wm.FocusedOutput()
	for _, s := range surfaces {
		if o := c.layout.Owner(s.Output()); o != nil && o.Backend().Name() == focused {
			return s.Surface()
		}
	}
	return surfaces[0].Surface()
}

func (c *Compositor) hitLock(p point) (*surface.Surface, point) {
	o := c.outputAt(p)
	if o == nil {
		return nil, point{}
	}
	s := c.lockSurfaceOn(o)
	if s == nil {
		return nil, point{}
	}
	return hitTree(s.Surface(), flat(o.Position()), p)
}

func (c *Compositor) lockColour() render.Color {
	if c.shell.LockAlive() {
		return LockedColour
	}
	return AbandonedColour
}

func (c *Compositor) drawLocked(pass *frame, o *output.Output, shown []*surface.Surface, alpha float64) []*surface.Surface {
	if alpha <= 0 {
		return shown
	}
	from := len(pass.ops)
	s := c.lockSurfaceOn(o)
	if s == nil || alpha >= 1 {
		pass.FillRect(image.Rectangle{Max: o.PixelSize()}, c.lockColour())
	}
	if s != nil {
		shown = c.drawTree(pass, o, plainTree(s.Surface(), flat(o.Position())), shown)
	}
	if alpha < 1 {
		pass.fade(from, float32(alpha))
	}
	return shown
}

func (c *Compositor) lockBlanked(o *output.Output) error {
	if !c.shell.Locked() || c.shell.LockConfirmed() || c.lockOpacity(c.frameTime) < 1 {
		return nil
	}
	c.blanked[o] = true
	return c.confirmLock()
}

func (c *Compositor) confirmLock() error {
	if !c.shell.Locked() || c.shell.LockConfirmed() {
		return nil
	}
	for _, o := range c.outputs {
		if o.Backend().State().Lit() && !c.blanked[o] {
			return nil
		}
	}
	return c.shell.ConfirmLock()
}

func (c *Compositor) lockFadeCurve(locked bool) anim.Curve {
	if locked {
		return c.animations.Curve(anim.FadeIn)
	}
	return c.animations.Curve(anim.FadeOut)
}

func (c *Compositor) fadeLock() error {
	locked := c.shell.Locked()
	if locked && !c.shell.LockAlive() {
		c.lockFade.Jump(1)
		c.lockBegins = false
		return c.endLockWait()
	}
	if locked == c.lockShown {
		return c.lockPictured()
	}
	c.lockShown = locked
	if locked {
		return c.awaitLockPictures()
	}
	if len(c.lockSnapshots) == 0 {
		c.lockFade.Jump(0)
		c.lockBegins = false
		c.report(LockFade{Edge: LockLeaves, Cut: c.unlockCut()})
		return c.endLockWait()
	}
	c.beginLockFade()
	return c.endLockWait()
}

func (c *Compositor) awaitLockPictures() error {
	from := c.lockOpacity(c.clock())
	if c.lockBegins {
		from = 1
	}
	c.lockBegins = false
	if cut := c.lockCut(); cut != nil {
		c.lockFade.Jump(1)
		c.report(LockFade{Edge: LockArrives, Cut: cut})
		return c.dropLockSnapshots()
	}
	c.lockFade.Jump(from)
	t, err := c.loop.AddTimer(c.lockGraceEnded)
	if err != nil {
		return fmt.Errorf("compositor: time the grace a lock has for its picture: %w", err)
	}
	if err := t.Arm(c.lockGrace); err != nil {
		return errors.Join(fmt.Errorf("compositor: time the grace a lock has for its picture: %w", err), t.Remove())
	}
	c.lockWait = t
	return c.lockPictured()
}

func (c *Compositor) lockCut() error {
	switch {
	case c.lockFadeCurve(true) == anim.Instant:
		return ErrFadeOff
	case !c.anyOutputLit():
		return errNoOutputLit
	}
	return nil
}

func (c *Compositor) unlockCut() error {
	if c.lockFadeCurve(false) == anim.Instant {
		return ErrFadeOutOff
	}
	return errNoLockShot
}

func (c *Compositor) anyOutputLit() bool {
	return slices.ContainsFunc(c.outputs, func(o *output.Output) bool {
		return c.outputLive(o) && o.Backend().State().Lit()
	})
}

func (c *Compositor) lockPictured() error {
	if c.lockWait == nil {
		return nil
	}
	for _, o := range c.outputs {
		if c.outputLive(o) && o.Backend().State().Lit() && c.lockSurfaceOn(o) == nil {
			return nil
		}
	}
	c.beginLockFade()
	return c.endLockWait()
}

func (c *Compositor) lockGraceEnded() error {
	if c.lockWait == nil {
		return nil
	}
	c.beginLockFade()
	return errors.Join(c.endLockWait(), c.scheduleAll())
}

func (c *Compositor) endLockWait() error {
	t := c.lockWait
	if t == nil {
		return nil
	}
	c.lockWait = nil
	if err := t.Remove(); err != nil {
		return fmt.Errorf("compositor: end the grace a lock has for its picture: %w", err)
	}
	return nil
}

func (c *Compositor) beginLockFade() {
	c.lockBegins, c.lockAsked = true, c.clock()
}

func (c *Compositor) startLockFade() error {
	if !c.lockBegins {
		return nil
	}
	c.lockBegins = false
	locked := c.shell.Locked()
	target := 0.0
	if locked {
		target = 1
	}
	c.lockFade.Set(target, dissolveStart(c.lockAsked, c.frameTime), c.lockFadeCurve(locked))
	if locked {
		c.report(LockFade{Edge: LockArrives})
		return c.dropLockSnapshots()
	}
	c.report(LockFade{Edge: LockLeaves})
	return nil
}

func (c *Compositor) drawLock(pass *frame, o *output.Output, shown []*surface.Surface, alpha float64) []*surface.Surface {
	if c.lockWait != nil {
		c.drawLockSnapshot(pass, o, alpha)
		return shown
	}
	return c.drawLocked(pass, o, shown, alpha)
}

func (c *Compositor) LockReleasing() error {
	if err := c.dropLockSnapshots(); err != nil {
		return err
	}
	if c.animations.Curve(anim.FadeOut) == anim.Instant {
		return nil
	}
	for _, o := range c.outputs {
		if !c.outputLive(o) {
			continue
		}
		bounds := image.Rectangle{Max: o.PixelSize()}
		var f frame
		c.drawLocked(&f, o, nil, 1)
		s, err := c.renderOffscreen(o, &f, bounds)
		if err != nil {
			return fmt.Errorf("compositor: snapshot the lock on %s: %w", o.Backend().Name(), err)
		}
		if s != nil {
			c.lockSnapshots[o] = s
		}
	}
	return nil
}

func (c *Compositor) lockOpacity(now time.Duration) float64 {
	return min(max(c.lockFade.At(now), 0), 1)
}

func (c *Compositor) lockFading(now time.Duration) bool {
	return c.lockBegins || !c.lockFade.Done(now)
}

func (c *Compositor) drawLockSnapshot(pass *frame, o *output.Output, alpha float64) {
	s := c.lockSnapshots[o]
	if s == nil || alpha <= 0 {
		return
	}
	pass.DrawTexture(s.texture(), s.src(), image.Rectangle{Max: o.PixelSize()}, render.Normal, float32(alpha))
}

func (c *Compositor) settleLockFade(now time.Duration) error {
	if c.shell.Locked() || len(c.lockSnapshots) == 0 || c.lockFading(now) {
		return nil
	}
	return c.dropLockSnapshots()
}

func (c *Compositor) dropLockSnapshotOn(o *output.Output) error {
	s, ok := c.lockSnapshots[o]
	if !ok {
		return nil
	}
	delete(c.lockSnapshots, o)
	return c.releaseTarget(s.target)
}

func (c *Compositor) dropLockSnapshots() error {
	var errs []error
	for o := range c.lockSnapshots {
		errs = append(errs, c.dropLockSnapshotOn(o))
	}
	return errors.Join(errs...)
}
