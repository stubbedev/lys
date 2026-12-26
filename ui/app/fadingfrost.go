package app

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	sys "github.com/stubbedev/lys/lib/third_party/wayland/os"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

const maxFadingFrosts = 4

type frostPlane interface {
	Map()
	Unmap()
	Move(x, y int)
	Resize(w, h int)
	SetShape(rects []render.Rect) error
	SetAlpha(alpha float64) error
	Commit()
	Destroy() error
}

type planeState struct {
	at    render.Rect
	shape []render.Rect
	alpha float64
}

type frostSlot struct {
	plane  frostPlane
	sent   planeState
	mapped bool
}

type fadingFrosts struct {
	open  func() (frostPlane, error)
	slots []frostSlot
	local []render.Rect
}

func (f *fadingFrosts) capacity() int {
	if f.open == nil {
		return 0
	}
	return maxFadingFrosts
}

func (f *fadingFrosts) show(frosts []widget.FadingFrost, opacity float64) (bool, error) {
	changed := false
	i := 0
	for _, fr := range frosts {
		at := render.UnionAll(fr.Shape)
		if at.Empty() {
			continue
		}
		if i == len(f.slots) {
			p, err := f.open()
			if err != nil {
				return changed, fmt.Errorf("app: open a frost plane: %w", err)
			}
			f.slots = append(f.slots, frostSlot{plane: p, sent: planeState{alpha: 1}})
		}
		f.local = f.local[:0]
		for _, r := range fr.Shape {
			f.local = append(f.local, render.Rect{X: r.X - at.X, Y: r.Y - at.Y, W: r.W, H: r.H})
		}
		c, err := f.slots[i].show(planeState{at: at, shape: f.local, alpha: fr.Alpha * opacity})
		if err != nil {
			return changed, err
		}
		changed = changed || c
		i++
	}
	for j := i; j < len(f.slots); j++ {
		changed = f.slots[j].hide() || changed
	}
	return changed, nil
}

func (f *fadingFrosts) showing() bool {
	return slices.ContainsFunc(f.slots, func(s frostSlot) bool { return s.mapped })
}

func (f *fadingFrosts) close() error {
	var errs []error
	for _, s := range f.slots {
		errs = append(errs, s.plane.Destroy())
	}
	f.slots = nil
	return errors.Join(errs...)
}

func (s *frostSlot) show(next planeState) (bool, error) {
	prev := s.sent
	if s.mapped && next.at == prev.at && next.alpha == prev.alpha && slices.Equal(next.shape, prev.shape) {
		return false, nil
	}
	if !s.mapped {
		s.plane.Map()
	}
	if next.at.X != prev.at.X || next.at.Y != prev.at.Y {
		s.plane.Move(next.at.X, next.at.Y)
	}
	if next.at.W != prev.at.W || next.at.H != prev.at.H {
		s.plane.Resize(next.at.W, next.at.H)
	}
	var errs []error
	if !slices.Equal(next.shape, prev.shape) {
		errs = append(errs, s.plane.SetShape(next.shape))
	}
	if next.alpha != prev.alpha {
		errs = append(errs, s.plane.SetAlpha(next.alpha))
	}
	s.plane.Commit()
	if err := errors.Join(errs...); err != nil {
		return true, fmt.Errorf("app: show a frost plane at %v: %w", next.at, err)
	}
	s.sent = planeState{at: next.at, shape: append(prev.shape[:0], next.shape...), alpha: next.alpha}
	s.mapped = true
	return true, nil
}

func (s *frostSlot) hide() bool {
	if !s.mapped {
		return false
	}
	s.plane.Unmap()
	s.plane.Commit()
	s.mapped = false
	return true
}

func (a *Application) frostPlanes(parent *wl.Surface) func() (frostPlane, error) {
	sess := a.sess
	subc := sess.Subcompositor()
	if subc == nil || sess.Viewporter() == nil || !sess.SurfaceAlphaAvailable() {
		return nil
	}
	return func() (frostPlane, error) { return a.openFrostPlane(subc, parent) }
}

type wirePlane struct {
	subsurface
	sess *wlsession.Session
	file *os.File
	pool *wl.ShmPool
	buf  *wl.Buffer
}

const clearPixel = 4

func (a *Application) openFrostPlane(subc *wl.Subcompositor, parent *wl.Surface) (frostPlane, error) {
	p := &wirePlane{subsurface: a.newSubsurface(subc, parent, subsurfaceBelow, subsurfaceSynced), sess: a.sess}
	if err := p.initBuffer(); err != nil {
		return nil, errors.Join(err, p.Destroy())
	}
	return p, nil
}

func (p *wirePlane) initBuffer() error {
	var err error
	if p.file, err = sys.CreateAnonymousFile(clearPixel); err != nil {
		return fmt.Errorf("app: frost plane buffer file: %w", err)
	}
	p.pool = p.sess.Shm().CreatePool(p.file.Fd(), clearPixel)
	p.buf = p.pool.CreateBuffer(0, 1, 1, clearPixel, wl.ShmFormatArgb8888)
	return nil
}

func (p *wirePlane) Map() {
	p.surf.Attach(p.buf, 0, 0)
	p.surf.DamageBuffer(0, 0, 1, 1)
}

func (p *wirePlane) Unmap() { p.surf.Attach(nil, 0, 0) }

func (p *wirePlane) Move(x, y int) {
	p.sub.SetPosition(intconv.Clamp[int32](x), intconv.Clamp[int32](y))
}

func (p *wirePlane) Resize(w, h int) {
	p.vp.SetDestination(intconv.Clamp[int32](w), intconv.Clamp[int32](h))
}

func (p *wirePlane) SetShape(rects []render.Rect) error { return p.sess.SetBlurRegion(p.surf, rects) }

func (p *wirePlane) SetAlpha(alpha float64) error { return p.sess.SetSurfaceAlpha(p.surf, alpha) }

func (p *wirePlane) Commit() { p.surf.Commit() }

func (p *wirePlane) Destroy() error {
	p.sess.ReleaseSurfaceHints(p.surf)
	if p.buf != nil {
		p.buf.Destroy()
	}
	if p.pool != nil {
		p.pool.Destroy()
	}
	p.destroy()
	if p.file == nil {
		return nil
	}
	return p.file.Close()
}
