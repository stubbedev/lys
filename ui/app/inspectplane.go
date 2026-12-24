package app

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

// inspectPlane is a surface the inspector draws on, above the one it
// inspects, so that nothing it draws is part of that one's frames.
type inspectPlane interface {
	// draw places the plane at r in the inspected surface's coordinates,
	// which that surface's next commit applies, and shows what paint draws there. It
	// reports false, having shown nothing, while the compositor has yet to
	// take what was drawn before; its answer wakes the loop.
	draw(r render.Rect, frac120 uint32, paint func(cv *render.Canvas)) (bool, error)
	close()
}

// openInspectPlane opens a plane above parent. It shows once parent
// commits.
func (a *Application) openInspectPlane(parent *wl.Surface) (inspectPlane, error) {
	subc := a.sess.Subcompositor()
	if subc == nil {
		return nil, ErrNoSubsurfaces
	}
	ss, err := a.newSubsurface(subc, parent, subsurfaceAbove, subsurfaceDesync)
	if err != nil {
		return nil, err
	}
	sc, err := scale.Over(ss.surf, ss.vp)
	if err != nil {
		ss.destroy()
		return nil, fmt.Errorf("app: inspector plane: %w", err)
	}
	p := &wireInspectPlane{subsurface: ss, sess: a.sess, scale: sc}
	p.pool = buffer.New(p.create, buffer.SurfaceBuffers)
	return p, nil
}

type wireInspectPlane struct {
	subsurface
	sess    *wlsession.Session
	scale   scaleApplier
	pool    *buffer.Pool
	at      render.Rect
	frac120 uint32
	frame   wlsession.FrameDone
	pending bool
}

func (p *wireInspectPlane) draw(r render.Rect, frac120 uint32, paint func(cv *render.Canvas)) (bool, error) {
	if err := p.place(r, frac120); err != nil {
		return false, err
	}
	if p.pending && !p.frame.Ready {
		return false, nil
	}
	p.pending, p.frame.Ready = false, false
	b, err := p.pool.Acquire()
	if errors.Is(err, buffer.ErrBusy) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("app: inspector plane buffer: %w", err)
	}
	whole := render.Rect{W: b.Width, H: b.Height}
	cv := render.NewScaled(b.Data, b.Stride, b.Width, b.Height, render.FractionalScale(p.drawnScale(frac120)))
	cv.ClearDevice(whole, 0)
	paint(cv)
	if err := p.commit(b); err != nil {
		b.Release()
		return false, fmt.Errorf("app: inspector plane: %w", err)
	}
	return true, nil
}

// place moves and sizes the plane; the size goes out with the next
// commit, the position with the parent's.
func (p *wireInspectPlane) place(r render.Rect, frac120 uint32) error {
	was, wasScale := p.at, p.frac120
	p.at, p.frac120 = r, frac120
	if r.X != was.X || r.Y != was.Y {
		if err := p.sub.SetPosition(intconv.Clamp[int32](r.X), intconv.Clamp[int32](r.Y)); err != nil {
			return fmt.Errorf("app: move the inspector plane: %w", err)
		}
	}
	if r.W == was.W && r.H == was.H && frac120 == wasScale {
		return nil
	}
	if err := p.scale.Apply(frac120, r.W, r.H); err != nil {
		return fmt.Errorf("app: scale the inspector plane: %w", err)
	}
	p.pool.Resize(p.create, buffer.DropContent)
	return nil
}

func (p *wireInspectPlane) create() (*buffer.Buffer, error) {
	size := p.deviceSize(p.at.W, p.at.H, p.frac120)
	return p.sess.Arena().Acquire(size.W, size.H, 1)
}

func (p *wireInspectPlane) commit(b *buffer.Buffer) error {
	if err := p.surf.Attach(b.WL, 0, 0); err != nil {
		return err
	}
	if err := p.surf.DamageBuffer(0, 0, intconv.Clamp[int32](b.Width), intconv.Clamp[int32](b.Height)); err != nil {
		return err
	}
	cb, err := p.surf.Frame()
	if err != nil {
		return err
	}
	wlclient.CallbackAddListener(cb, &p.frame)
	p.pending = true
	return p.surf.Commit()
}

func (p *wireInspectPlane) close() {
	p.destroy()
	p.pool.Close()
	if p.pool.Pending() == 0 {
		return
	}
	if err := p.sess.AfterSync(p.pool.Reclaim); err != nil {
		debug.Log("frame", "reclaim the inspector plane's buffers now: %v", err)
		p.pool.Reclaim()
	}
}
