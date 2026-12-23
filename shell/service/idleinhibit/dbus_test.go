package idleinhibit

import (
	"context"
	"errors"
	"math"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

// served is a state on a bus of its own.
type served struct {
	bus   *dbustest.Bus
	clock *fakeclock.Clock
	state *State
}

func serve(t *testing.T, duration inhibitduration.Duration) served {
	t.Helper()
	s := served{bus: dbustest.Start(t), clock: fakeclock.At(time.Unix(1_800_000_000, 0))}
	s.state = NewState(s.clock, duration)
	shellbustest.Serve(t, s.bus.Conn(t), NewDaemon(s.state).Export)
	return s
}

func awaitStatus(t *testing.T, what string, followed <-chan idleinhibitipc.Status, want idleinhibitipc.Status) {
	t.Helper()
	got := waittest.For(t, followed, what)
	if len(got.Holds) == 0 {
		got.Holds = nil
	}
	if !got.Ends.Equal(want.Ends) {
		t.Fatalf("%s: ends %v, want %v", what, got.Ends, want.Ends)
	}
	got.Ends = want.Ends
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: %+v, want %+v", what, got, want)
	}
}

func TestAFollowerSeesEachChangeOnceAndNoneWhileTimePasses(t *testing.T) {
	s := serve(t, minutes(t, 60))
	client := idleinhibitipc.NewClient(s.bus.Conn(t))
	followed := dbusxtest.Following(t, client.Follow)
	hour := minutes(t, 60)
	awaitStatus(t, "the status at first", followed, idleinhibitipc.Status{Duration: hour})

	if err := client.Enable(t.Context(), minutes(t, 2)); err != nil {
		t.Fatal(err)
	}
	on := idleinhibitipc.Status{Active: true, Ends: s.clock.Now().Add(2 * time.Minute), Duration: hour}
	awaitStatus(t, "enabled", followed, on)
	now, err := client.Status(t.Context())
	if err != nil || !now.Active || !now.Ends.Equal(on.Ends) {
		t.Errorf("status = %+v, %v; want %+v", now, err, on)
	}

	s.clock.Advance(time.Minute)
	id, err := client.Hold(t.Context(), "org.app", "playing")
	if err != nil {
		t.Fatal(err)
	}
	on.Holds = []idleinhibitipc.AppHold{{ID: id, App: "org.app", Reason: "playing"}}
	awaitStatus(t, "held, with nothing told in the minute before", followed, on)

	s.clock.Advance(time.Minute)
	awaitStatus(t, "at the end", followed, idleinhibitipc.Status{Duration: hour, Holds: on.Holds})

	if err := client.Release(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, "released", followed, idleinhibitipc.Status{Duration: hour})

	if err := client.SetDuration(t.Context(), noEnd); err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, "another duration", followed, idleinhibitipc.Status{})
	if err := client.Enable(t.Context(), noEnd); err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, "enabled without an end", followed, idleinhibitipc.Status{Active: true})
	if err := client.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, "disabled", followed, idleinhibitipc.Status{})
}

func TestTheStatusIsReadBackAsSoonAsACallAnswered(t *testing.T) {
	s := serve(t, noEnd)
	client := idleinhibitipc.NewClient(s.bus.Conn(t))
	for _, on := range []bool{true, false, true} {
		act := client.Disable
		if on {
			act = func(ctx context.Context) error { return client.Enable(ctx, minutes(t, 1)) }
		}
		if err := act(t.Context()); err != nil {
			t.Fatal(err)
		}
		if now, err := client.Status(t.Context()); err != nil || now.Active != on {
			t.Errorf("asked for active %v: active %v, %v", on, now.Active, err)
		}
	}
}

func TestThePropertiesCrossTheBusInTheirOwnTypes(t *testing.T) {
	s := serve(t, minutes(t, 1))
	s.state.AddHold(Hold{Owner: ":1.99", App: "org.app"})
	obj := s.bus.Conn(t).Object(idleinhibitipc.Address.Name, idleinhibitipc.Address.Path)
	for name, want := range map[string]string{"Active": "b", "Ends": "x", "Duration": "u", "Holds": "a(uss)"} {
		value, err := obj.GetProperty(idleinhibitipc.Interface + "." + name)
		if err != nil {
			t.Fatal(err)
		}
		if got := value.Signature().String(); got != want {
			t.Errorf("%s is %s, want %s", name, got, want)
		}
	}
	for _, gone := range []string{"Remaining", "Indefinite"} {
		if _, err := obj.GetProperty(idleinhibitipc.Interface + "." + gone); dbusxtest.ErrorName(err) != dbusx.NameUnknownProperty {
			t.Errorf("%s: %v, want it unknown", gone, err)
		}
	}
	for _, gone := range []string{"AdjustDuration", "AdjustRemaining", "SetRemaining"} {
		if err := obj.Call(idleinhibitipc.Interface+"."+gone, 0, uint32(1)).Err; dbusxtest.ErrorName(err) != dbusx.NameUnknownMethod {
			t.Errorf("%s: %v, want it unknown", gone, err)
		}
	}
}

// Over the bus a hold belongs to its caller: only it releases the hold, and
// its holds go when it leaves the bus.
func TestHoldsFollowTheirCaller(t *testing.T) {
	s := serve(t, noEnd)
	conn := s.bus.Conn(t)
	app, other := idleinhibitipc.NewClient(conn), idleinhibitipc.NewClient(s.bus.Conn(t))
	followed := dbusxtest.Following(t, other.Follow)
	awaitStatus(t, "no hold", followed, idleinhibitipc.Status{})
	id, err := app.Hold(t.Context(), "org.app", "playing")
	if err != nil || id == 0 {
		t.Fatalf("Hold = %d, %v", id, err)
	}
	awaitStatus(t, "the hold", followed, idleinhibitipc.Status{Holds: []idleinhibitipc.AppHold{{ID: id, App: "org.app", Reason: "playing"}}})
	if h := s.state.Holds()[id]; h.App != "org.app" || h.Reason != "playing" || h.Owner != conn.Names()[0] || int(h.PID) != os.Getpid() {
		t.Errorf("hold = %+v", h)
	}
	if err := other.Release(t.Context(), id); !errors.Is(err, dbusx.ErrNotFound) || !s.state.Inhibiting() {
		t.Errorf("another caller's release = %v, inhibiting %v; want ErrNotFound and the hold kept", err, s.state.Inhibiting())
	}
	if err := app.Release(t.Context(), id); err != nil || s.state.Inhibiting() {
		t.Errorf("Release = %v, inhibiting %v", err, s.state.Inhibiting())
	}
	awaitStatus(t, "the release", followed, idleinhibitipc.Status{})
	if err := app.Release(t.Context(), id); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("a second release = %v, want ErrNotFound", err)
	}
	again, err := app.Hold(t.Context(), "org.app", "again")
	if err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, "the next hold", followed, idleinhibitipc.Status{Holds: []idleinhibitipc.AppHold{{ID: again, App: "org.app", Reason: "again"}}})
	_ = conn.Close()
	awaitStatus(t, "a departed caller's hold to end", followed, idleinhibitipc.Status{})
}

// Past the longest duration a call is refused and leaves the inhibition.
func TestSecondsPastTheLongestAreRefused(t *testing.T) {
	s := serve(t, noEnd)
	s.state.Enable(noEnd)
	obj := s.bus.Conn(t).Object(idleinhibitipc.Address.Name, idleinhibitipc.Address.Path)
	for _, method := range []string{"Enable", "SetDuration"} {
		for _, seconds := range []uint32{inhibitduration.MaxSeconds + 1, math.MaxUint32} {
			if err := obj.Call(idleinhibitipc.Interface+"."+method, 0, seconds).Err; dbusxtest.ErrorName(err) != dbusx.NameInvalidArgs {
				t.Errorf("%s(%d) = %v, want InvalidArgs", method, seconds, err)
			}
		}
		requireStatus(t, method+" refused", s.state, idleinhibitipc.Status{Active: true})
	}
	longest := minutes(t, inhibitduration.MaxMinutes)
	client := idleinhibitipc.NewClient(s.bus.Conn(t))
	if err := client.SetDuration(t.Context(), longest); err != nil {
		t.Fatal(err)
	}
	if now, err := client.Status(t.Context()); err != nil || now.Duration != longest || now.Remaining(s.clock.Now()) != longest.Length() {
		t.Errorf("the longest duration reads back as %+v, %v", now, err)
	}
}

func TestAStoppedShellIsNotRunning(t *testing.T) {
	client := idleinhibitipc.NewClient(dbustest.Start(t).Conn(t))
	if err := client.Enable(t.Context(), noEnd); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("enable = %v, want ErrNotRunning", err)
	}
	if _, err := client.Status(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("status = %v, want ErrNotRunning", err)
	}
}

// The daemon follows departing callers through a watch on the shell's
// shared connection: releasing it takes the watch's match rule off the
// connection again.
func TestAReleasedDaemonLeavesTheConnectionAsItWas(t *testing.T) {
	conn := dbustest.Start(t).Conn(t)
	release, err := NewDaemon(NewState(fakeclock.New(), noEnd)).Export(conn)
	if err != nil {
		t.Fatal(err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) == 0 {
		t.Fatal("the daemon holds no match rule: nothing tells it of a caller leaving")
	}
	release()
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("the released daemon left the match rules %q", rules)
	}
}
