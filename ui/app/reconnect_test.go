package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/window"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

// The disconnect policy plans a rebuild only when reconnect is on, the
// connection was lost without a verdict, and every window can be
// rebuilt; the event tells the hook which way it goes.
func TestReconnectPlanning(t *testing.T) {
	lost := &wlsession.DisconnectError{Reason: DisconnectConnectionLost, Err: errors.New("eof")}
	verdict := &wlsession.DisconnectError{Reason: DisconnectProtocol, Err: errors.New("bad")}
	mk := func(windows ...*hostWindow) (*Application, *[]DisconnectedEvent) {
		var events []DisconnectedEvent
		a := &Application{anim: anim.NewClock(time.Now), windows: windows}
		a.OnDisconnect(func(ev DisconnectedEvent) { events = append(events, ev) })
		return a, &events
	}
	own := func() *hostWindow { return &hostWindow{host: &fakeHost{}, win: &Window{win: &window.Window{}}} }

	a, events := mk(own())
	a.handleDisconnect(lost)
	if a.rebuildPlan != nil || (*events)[0].Reconnecting {
		t.Error("planned a rebuild without SetReconnect")
	}

	a, events = mk(own())
	a.SetReconnect(&ReconnectOptions{})
	a.handleDisconnect(lost)
	if len(a.rebuildPlan) != 1 || !(*events)[0].Reconnecting || a.windows != nil {
		t.Errorf("lost connection: plan %d, reconnecting %v, windows left %d", len(a.rebuildPlan), (*events)[0].Reconnecting, len(a.windows))
	}

	a, events = mk(own())
	a.SetReconnect(&ReconnectOptions{})
	a.handleDisconnect(verdict)
	if a.rebuildPlan != nil || (*events)[0].Reconnecting {
		t.Error("planned a rebuild after a protocol verdict")
	}

	a, events = mk(own(), &hostWindow{host: &fakeHost{}}) // a foreign host
	a.SetReconnect(&ReconnectOptions{})
	a.handleDisconnect(lost)
	if a.rebuildPlan != nil || (*events)[0].Reconnecting {
		t.Error("planned a rebuild with a host the app cannot rebuild")
	}
}

// Without a plan, or for an error that is not a disconnect, the loop
// does not go on; a compositor that never comes back fails the
// reconnect within the timeout, measured on the application's clock,
// and leaves no plan behind.
func TestReconnectAfter(t *testing.T) {
	now := time.Unix(1000, 0)
	var slept []time.Duration
	a := &Application{anim: anim.NewClock(func() time.Time { return now }), sleep: func(d time.Duration) {
		slept = append(slept, d)
		now = now.Add(d)
	}}
	if a.reconnectAfter(ErrDisconnected) {
		t.Error("reconnected with nothing planned")
	}
	dials := 0
	a.SetReconnect(&ReconnectOptions{
		Timeout: 200 * time.Millisecond,
		Connect: func() (*wlsession.Session, error) { dials++; return nil, errors.New("no compositor") },
	})
	a.rebuildPlan = []*hostWindow{}
	if a.reconnectAfter(errors.New("draw failed")) || a.rebuildPlan != nil {
		t.Error("an unrelated error reconnected or kept the plan")
	}
	a.rebuildPlan = []*hostWindow{}
	if a.reconnectAfter(ErrDisconnected) {
		t.Error("reconnected to nothing")
	}
	if want := []time.Duration{50 * time.Millisecond, 100 * time.Millisecond}; dials != 3 || !slices.Equal(slept, want) {
		t.Errorf("redial dialed %d times, waiting %v; want 3 dials backing off %v within the 200ms timeout", dials, slept, want)
	}
	if a.rebuildPlan != nil {
		t.Error("a failed reconnect kept its plan")
	}
}
