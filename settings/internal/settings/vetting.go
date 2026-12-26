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

func (b vettingBackend) place(path string) valuePlace {
	return vettedPlace{b.backend.place(path), b.v}
}

type vettedPlace struct {
	valuePlace
	v *vetter
}

func (p vettedPlace) set(value any) error {
	p.v.start(value, func() error { return p.valuePlace.set(value) })
	return nil
}

func (b vettingBackend) reset(path string) error {
	d, ok := b.defaultOf(path)
	if !ok {
		return fmt.Errorf("settings: %s has no default to check before resetting it", path)
	}
	b.v.start(d, func() error { return b.backend.reset(path) })
	return nil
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
	v.row.root.showPending(value)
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
	v.row.root.showProblem(why)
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

// reportingBackend tells its row the outcome of every reset and of every
// write through its places, and why a value held there is not one its
// editor reads.
type reportingBackend struct {
	backend
	row *rowReports
}

func (b reportingBackend) place(path string) valuePlace {
	return reportedPlace{b.backend.place(path), b.row}
}

func (b reportingBackend) reset(path string) error { return b.row.wrote(b.backend.reset(path)) }

type reportedPlace struct {
	valuePlace
	row *rowReports
}

func (p reportedPlace) set(v any) error  { return p.row.wrote(p.valuePlace.set(v)) }
func (p reportedPlace) unset() error     { return p.row.wrote(p.valuePlace.unset()) }
func (p reportedPlace) unread(err error) { p.row.unread(err) }

// rowReports are a row's reports from its control, which is built, and
// reads the value held, before the row stands.
type rowReports struct {
	row   *fieldRow
	early error
}

// wrote is err, the error a refused value gets, or nil once one lands.
func (r *rowReports) wrote(err error) error {
	if r.row != nil {
		r.row.root.showProblem(notSaved(err))
	}
	return err
}

func (r *rowReports) unread(err error) {
	if r.row == nil {
		r.early = err
		return
	}
	r.row.cannotRead(err)
}

// to says to row what its control reported while it was built, and all it
// reports from then on.
func (r *rowReports) to(row *fieldRow) {
	r.row = row
	if r.early != nil {
		row.cannotRead(r.early)
	}
}
