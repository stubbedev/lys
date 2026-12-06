// Package virtual is an output that exists only in memory: whatever backend
// runs the session, it renders offscreen with the session's renderer, paced by
// its own frame clock at its mode's refresh rate, and never presents.
package virtual

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/stubbedev/lys/lib/edid"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
)

const (
	MaxEdge       = 16384
	MaxRefreshMHz = 1000000
)

type Handler interface {
	Frame(o backend.Output) error
	Presented(o backend.Output, p backend.Presentation) error
}

type Output struct {
	name     string
	mode     backend.Mode
	state    backend.OutputState
	renderer render.Renderer
	handler  Handler
	target   render.ReadTarget
	drawn    bool
	clock    *backend.FrameClock
	vblanks  *backend.VblankTimer
	latch    *loop.Timer
	now      func() time.Duration
	budget   backend.RenderBudget
	started  time.Duration
	aimedAt  time.Duration
	pending  bool
	inFrame  bool
	closed   bool
	empties  int
	frames   uint64
}

var (
	_ backend.Output   = (*Output)(nil)
	_ backend.Latching = (*Output)(nil)
)

func Fits(m backend.Mode) error {
	if err := m.Valid(); err != nil {
		return err
	}
	if m.Size.X > MaxEdge || m.Size.Y > MaxEdge || m.RefreshMHz > MaxRefreshMHz {
		return fmt.Errorf("mode %dx%d@%dmHz is beyond %dx%d at %d Hz", m.Size.X, m.Size.Y, m.RefreshMHz, MaxEdge, MaxEdge, MaxRefreshMHz/1000)
	}
	return nil
}

func New(l *loop.Loop, r render.Renderer, h Handler, name string, m backend.Mode) (*Output, error) {
	if err := Fits(m); err != nil {
		return nil, fmt.Errorf("virtual: %s: %w", name, err)
	}
	m.Preferred = true
	o := &Output{name: name, mode: m, state: backend.OutputState{Mode: m}, renderer: r, handler: h, now: l.Now}
	o.clock = backend.NewFrameClock(l.Compose, o.frameReady, o.runFrame, &backend.Latch{
		Now: o.now,
		Wait: func() time.Duration {
			now := o.now()
			return o.budget.Deadline(o.pacing(), now) - now
		},
		Wake: func(after time.Duration) error { return o.latch.ArmFrame(after) },
	})
	var err error
	if o.vblanks, err = backend.NewVblankTimer(l, o.vblank); err != nil {
		return nil, fmt.Errorf("virtual: %s: %w", name, err)
	}
	if o.latch, err = l.AddTimer(o.clock.Woke); err != nil {
		return nil, errors.Join(fmt.Errorf("virtual: %s: %w", name, err), o.vblanks.Remove())
	}
	return o, nil
}

func (o *Output) Close() error {
	if o.closed {
		return nil
	}
	o.closed = true
	o.clock.Cancel()
	return errors.Join(o.vblanks.Remove(), o.latch.Remove(), o.freeTarget())
}

func (o *Output) Renew() error {
	if o.target == nil {
		return nil
	}
	if err := o.freeTarget(); err != nil {
		return err
	}
	return o.allocate(o.state.Mode.Size)
}

func (o *Output) Frames() uint64 {
	return o.frames
}

func (o *Output) Name() string {
	return o.name
}

func (o *Output) Description() string {
	return "Virtual output " + o.name
}

func (*Output) Identity() edid.Info {
	return edid.Info{}
}

func (*Output) PhysicalSize() image.Point {
	return image.Point{}
}

func (*Output) MaxBitDepth() backend.BitDepth {
	return backend.Depth8
}

func (o *Output) Modes() []backend.Mode {
	return []backend.Mode{o.mode}
}

func (o *Output) State() backend.OutputState {
	return o.state
}

func (o *Output) Commit(s backend.OutputState) error {
	switch {
	case o.closed:
		return fmt.Errorf("virtual: commit to removed output %s", o.name)
	case !s.Enabled():
		o.clock.Cancel()
		o.pending = false
		o.state = s
		return o.freeTarget()
	case backend.IndexMode(o.Modes(), s.Mode) < 0:
		return fmt.Errorf("virtual: %s has only the mode %dx%d@%dmHz, not %dx%d@%dmHz", o.name, o.mode.Size.X, o.mode.Size.Y, o.mode.RefreshMHz, s.Mode.Size.X, s.Mode.Size.Y, s.Mode.RefreshMHz)
	case s.Depth != backend.Depth8:
		return fmt.Errorf("virtual: %s: %w", o.name, backend.ErrDepthUnsupported)
	case s.HDR.Active:
		return fmt.Errorf("virtual: %s: %w", o.name, backend.ErrHDRUnsupported)
	}
	if o.target == nil {
		if err := o.allocate(s.Mode.Size); err != nil {
			return err
		}
	}
	if !s.Lit() {
		o.clock.Cancel()
		o.pending = false
	}
	o.state = s
	return nil
}

func (o *Output) allocate(size image.Point) error {
	t, err := o.renderer.NewTarget(size)
	if err != nil {
		return fmt.Errorf("virtual: %s: offscreen target of %v: %w", o.name, size, err)
	}
	o.target, o.drawn = t, false
	return nil
}

func (o *Output) freeTarget() error {
	t := o.target
	o.target, o.drawn = nil, false
	if t == nil {
		return nil
	}
	if err := t.Destroy(); err != nil {
		return fmt.Errorf("virtual: %s: free the offscreen target: %w", o.name, err)
	}
	return nil
}

func (o *Output) ScheduleFrame() error {
	if !o.state.Lit() || o.closed {
		return nil
	}
	return o.clock.Request()
}

func (o *Output) frameReady() bool {
	return !o.pending && o.empties < backend.EmptyFramesPerRefresh && !o.inFrame && !o.closed && o.state.Lit()
}

func (o *Output) runFrame() error {
	o.frames++
	now := o.now()
	o.started, o.aimedAt = o.clock.Started(now), 0
	if p := o.pacing(); p.Anchored(now) {
		o.aimedAt = p.Aim(now)
	}
	if err := o.handler.Frame(o); err != nil {
		return err
	}
	if !o.pending {
		o.empties++
	}
	return o.arm()
}

func (o *Output) BeginFrame() (backend.Frame, error) {
	switch {
	case o.closed:
		return backend.Frame{}, fmt.Errorf("virtual: frame on removed output %s", o.name)
	case o.target == nil:
		return backend.Frame{}, fmt.Errorf("virtual: frame on disabled output %s", o.name)
	case o.inFrame:
		return backend.Frame{}, backend.Broken("virtual: %s already has a frame in progress", o.name)
	}
	o.inFrame = true
	if !o.drawn {
		return backend.Frame{Renderer: o.renderer, Target: o.target}, nil
	}
	return backend.Frame{Renderer: o.renderer, Target: o.target, Age: 1, Previous: o.target}, nil
}

func (o *Output) AbortFrame() {
	o.inFrame, o.drawn = false, false
}

func (o *Output) Present(render.Region) error {
	if !o.inFrame {
		return backend.Broken("virtual: present on %s without BeginFrame", o.name)
	}
	o.inFrame, o.drawn, o.pending = false, true, true
	o.budget.Sample(o.now() - o.started)
	return o.arm()
}

func (*Output) CursorPlane() (backend.CursorPlane, error) {
	return nil, backend.ErrNoCursorPlanes
}

func (o *Output) arm() error {
	if err := o.vblanks.Arm(o.state.Mode.Interval()); err != nil {
		return fmt.Errorf("virtual: %s: %w", o.name, err)
	}
	return nil
}

func (o *Output) pacing() backend.Pacing {
	interval := o.state.Mode.Interval()
	return backend.Pacing{Vblank: o.vblanks.Last(), Refresh: interval, Paced: interval}
}

func (o *Output) LatchLead() time.Duration {
	interval := o.state.Mode.Interval()
	return min(o.budget.Lead(interval), interval)
}

func (o *Output) vblank() error {
	idle := o.empties > 0
	o.empties = 0
	p := backend.Presentation{Time: o.vblanks.Last(), Refresh: o.state.Mode.Interval(), Seq: o.vblanks.Seq()}
	switch {
	case o.closed:
		return nil
	case o.pending:
		o.pending = false
		if o.aimedAt != 0 && p.Time > o.aimedAt+p.Refresh/2 {
			o.budget.Missed(p.Refresh)
		}
		if err := o.handler.Presented(o, p); err != nil {
			return err
		}
	case idle:
		p.Idle = true
		if err := o.handler.Presented(o, p); err != nil {
			return err
		}
	}
	return o.clock.Kick()
}
