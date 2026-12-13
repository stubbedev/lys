package settings

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// vettingBackend hands every write and reset to its vetter, which makes it
// once the vet passed the value it would leave.
type vettingBackend struct {
	backend
	v *vetter
}

func (b vettingBackend) slot(path string) slot {
	s := b.backend.slot(path)
	return slot{
		get: s.get,
		set: func(value any) error {
			b.v.start(value, func() error { return s.set(value) })
			return nil
		},
		unset: s.unset,
	}
}

func (b vettingBackend) reset(path string) {
	d, ok := b.defaultOf(path)
	if !ok {
		b.v.row.showProblem(rowProblem{summary: locale.T().Get("settings-row-not-reset"), err: fmt.Errorf("settings: %s has no default to check before resetting it", path)})
		return
	}
	b.v.start(d, func() error {
		b.backend.reset(path)
		return nil
	})
}

// vetter runs a row's vet off the loop while the row says the value is
// being checked: a value that passed is written, one that failed or took
// longer than commandTimeout on the kit's clock is refused. A newer value
// drops the check of the one before.
type vetter struct {
	k       *kit
	check   func(ctx context.Context, value any) rowProblem
	row     *fieldRow
	current uint64
	cancel  context.CancelFunc
}

func (v *vetter) start(value any, write func() error) {
	v.drop()
	v.current++
	run := v.current
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.row.showPending(value)
	stop := v.k.clock.AfterFunc(commandTimeout, func() {
		v.k.invoke(func() { v.settle(run, checkTimedOut(value), write) })
	})
	async(v.k, func() rowProblem { return v.check(ctx, value) }, func(why rowProblem) {
		stop()
		v.settle(run, why, write)
	})
}

func (v *vetter) drop() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

func (v *vetter) settle(run uint64, why rowProblem, write func() error) {
	if run != v.current || v.cancel == nil {
		return
	}
	v.drop()
	if why.err == nil {
		why = notSaved(write())
	}
	v.row.showProblem(why)
	v.row.refresh()
}

// checkTimedOut is the problem of value, whose check took longer than
// commandTimeout.
func checkTimedOut(value any) rowProblem {
	return rowProblem{
		summary: locale.T().Get("settings-check-timed-out", i18n.Int("seconds", int64(commandTimeout/time.Second))),
		err:     fmt.Errorf("settings: checking %v did not finish within %s", value, commandTimeout),
	}
}

// reportingBackend hands report the outcome of every write through its
// slots: the error a refused value gets, nil once one lands.
type reportingBackend struct {
	backend
	report func(error)
}

func (b reportingBackend) slot(path string) slot {
	s := b.backend.slot(path)
	return slot{
		get: s.get,
		set: func(v any) error {
			err := s.set(v)
			b.report(err)
			return err
		},
		unset: func() {
			s.unset()
			b.report(nil)
		},
	}
}
