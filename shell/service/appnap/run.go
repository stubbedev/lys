package appnap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/power/nap"
)

const wakeTimeout = 5 * time.Second

// Applier makes one change.
type Applier interface {
	Apply(ctx context.Context, c Change) error
}

// Napper remembers what it applied, so each plan costs only its changes.
type Napper struct {
	apply   Applier
	applied map[nap.Unit]nap.Treatment
}

// NewNapper starts with every app awake.
func NewNapper(a Applier) *Napper {
	return &Napper{apply: a, applied: map[nap.Unit]nap.Treatment{}}
}

// Reconcile applies the changes from the applied treatments to next.
func (n *Napper) Reconcile(ctx context.Context, next map[nap.Unit]nap.Treatment) error {
	var errs error
	for _, c := range Changes(n.applied, next) {
		errs = errors.Join(errs, n.apply.Apply(ctx, c))
	}
	clear(n.applied)
	for u, t := range next {
		if t != nap.Awake {
			n.applied[u] = t
		}
	}
	return errs
}

// WakeAll restores every app it napped.
func (n *Napper) WakeAll(ctx context.Context) error {
	return n.Reconcile(ctx, nil)
}

// Sources are the session's state as whoever follows it last heard it.
type Sources struct {
	Windows func() []wmipc.Window
	Streams func() []int32
	Holds   func() []Hold
	Supply  func() nap.Supply
	Levels  func() (map[string]nap.Level, error)
	Units   *Units
}

// Inputs is what the sources say now. A unit that could not be read
// leaves the others in it.
func (s Sources) Inputs() (Inputs, error) {
	levels, err := s.Levels()
	if err != nil {
		return Inputs{}, fmt.Errorf("the nap levels: %w", err)
	}
	in := Inputs{Windows: s.Windows(), Streams: s.Streams(), Holds: s.Holds(), Levels: levels, Supply: s.Supply()}
	pids := make([]int32, 0, len(in.Windows)+len(in.Streams)+len(in.Holds))
	for _, w := range in.Windows {
		pids = append(pids, w.PID)
	}
	pids = append(pids, in.Streams...)
	for _, h := range in.Holds {
		pids = append(pids, h.PID)
	}
	in.Units, err = s.Units.Of(pids)
	return in, err
}

// Deps is what Run naps by: the napper that applies a plan, the sources
// a plan is made from, the ticks that ask for a new one, and where the
// errors go.
type Deps struct {
	Napper  *Napper
	Sources Sources
	Ticks   <-chan struct{}
	Report  func(error)
}

// Run plans and applies on every tick until ctx ends or the ticks close,
// then wakes every app it napped.
func Run(ctx context.Context, d Deps) {
	defer func() {
		wake, cancel := context.WithTimeout(context.WithoutCancel(ctx), wakeTimeout)
		defer cancel()
		if err := d.Napper.WakeAll(wake); err != nil {
			d.Report(fmt.Errorf("wake the napping apps: %w", err))
		}
	}()
	for {
		in, err := d.Sources.Inputs()
		if err != nil {
			d.Report(err)
		}
		if err == nil || in.Units != nil {
			if err := d.Napper.Reconcile(ctx, Plan(in)); err != nil {
				d.Report(err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case _, ok := <-d.Ticks:
			if !ok {
				return
			}
		}
	}
}
