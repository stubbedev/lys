package notificationsipc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
)

// fake is a history of nothing with a do-not-disturb.
type fake struct {
	status           dbustest.Var[Status]
	history, changed feed.Tick
}

func (*fake) List(Key, int) ([]Entry, error)               { return nil, nil }
func (f *fake) Status() Status                             { return f.status.Load() }
func (*fake) Dismiss(uint32) error                         { return nil }
func (*fake) Clear()                                       {}
func (*fake) Invoke(context.Context, uint32, string) error { return nil }
func (*fake) ToggleDND() bool                              { return true }
func (*fake) SetDNDUntil(time.Time) error                  { return nil }
func (f *fake) HistoryChanges() (<-chan struct{}, func())  { return f.history.Subscribe() }
func (f *fake) StatusChanges() (<-chan struct{}, func())   { return f.changed.Subscribe() }

func (f *fake) SetDND(on bool) {
	f.status.Store(Status{Focus: Focus{On: on}})
	feed.Notify(&f.changed)
}

func TestADndReadBeforeAChangeIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	f := &fake{}
	d := NewDaemon(f)
	wire, held := dbusxtest.ExportHolding(t, bus, conn, Address.Path, d.served(), string(Dnd), d.export)
	wire.RequireReadAnsweredFirst(t, held, Interface,
		func() error { f.SetDND(true); return nil },
		func() bool { return f.Status().Focus.On },
		false, true)
}

func TestDoNotDisturbIsReadBackAsSoonAsACallAnswered(t *testing.T) {
	bus := dbustest.Start(t)
	f := &fake{}
	shellbustest.Serve(t, bus.Conn(t), NewDaemon(f).Export)
	client := NewClient(bus.Conn(t))
	for _, on := range []bool{true, false, true} {
		if err := client.SetDnd(t.Context(), on); err != nil {
			t.Fatal(err)
		}
		if now, err := client.Status(t.Context()); err != nil || now.Focus.On != on {
			t.Errorf("asked for do-not-disturb %v: %v, %v", on, now.Focus.On, err)
		}
	}
}

func TestAFocusReasonReadsBackFromItsName(t *testing.T) {
	for r := FocusOff; r <= FocusFullscreen; r++ {
		got, err := ParseFocusReason(r.String())
		if err != nil || got != r {
			t.Errorf("%s reads back as %v (%v)", r, got, err)
		}
	}
	for _, name := range []string{"", "Manual", "schedule"} {
		if _, err := ParseFocusReason(name); !errors.Is(err, ErrFocusReason) {
			t.Errorf("%q reads as a reason (%v)", name, err)
		}
	}
}
