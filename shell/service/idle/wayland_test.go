package idle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wlr"
)

type recordingActions struct {
	mu    sync.Mutex
	calls []string
	out   *Compositor
}

func (a *recordingActions) record(call string) {
	a.mu.Lock()
	a.calls = append(a.calls, call)
	a.mu.Unlock()
}

func (a *recordingActions) Calls() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.calls)
}

func (a *recordingActions) Dim(idlepolicy.DimPercent) (func() error, error) {
	a.record("dim")
	return func() error { a.record("undim"); return nil }, nil
}

func (a *recordingActions) KeyboardOff() (func() error, error) {
	a.record("keyboard-off")
	return func() error { a.record("keyboard-on"); return nil }, nil
}

func (a *recordingActions) Lock() error { a.record("lock"); return nil }

func (a *recordingActions) ScreenOff() (func() error, error) {
	a.record("screen-off")
	restore, err := a.out.PowerOff()
	if err != nil {
		return nil, err
	}
	return func() error { a.record("screen-on"); return restore() }, nil
}

func (a *recordingActions) Sleep(action logind.PowerAction) error {
	a.record(action.String())
	return nil
}

func (a *recordingActions) Look(context.Context) (idlepolicy.Presence, error) {
	return 0, errors.New("attention is off in the compositor tests")
}

func connectSway(t *testing.T) *Compositor {
	t.Helper()
	swaytest.Start(t)
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func outputsPowered(t *testing.T) []bool {
	t.Helper()
	var outputs []struct {
		Power bool `json:"power"`
	}
	if err := json.Unmarshal(swaytest.Msg(t, "-t", "get_outputs", "-r"), &outputs); err != nil {
		t.Fatal(err)
	}
	powered := make([]bool, len(outputs))
	for i, o := range outputs {
		powered[i] = o.Power
	}
	return powered
}

func awaitCalls(t *testing.T, a *recordingActions, want []string) {
	t.Helper()
	waittest.Until(t, func() bool { return len(a.Calls()) >= len(want) }, fmt.Sprintf("the stages %v to run", want))
	if got := a.Calls(); !slices.Equal(got, want) {
		t.Fatalf("stages ran %v, want %v", got, want)
	}
}

func secondsPolicy(t *testing.T, stages ...idlepolicy.Stage) idlepolicy.Policy {
	t.Helper()
	share, err := idlepolicy.NewDimPercent(50)
	if err != nil {
		t.Fatal(err)
	}
	p := idlepolicy.Policy{DimPercent: share, Sleep: logind.Suspend}
	for i, stage := range stages {
		p.Timeouts[stage] = idlepolicy.Timeouts{AC: timeout(t, time.Duration(i+1)*time.Second), Battery: timeout(t, time.Duration(i+1)*time.Second)}
	}
	return p
}

func TestClosingWithOutputsThatDoNotComeBackOnSaysSo(t *testing.T) {
	for _, off := range []bool{true, false} {
		t.Run(fmt.Sprintf("off %t", off), func(t *testing.T) {
			socket := filepath.Join(sockdir.Dir(t), "wayland")
			listener, err := net.Listen("unix", socket)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = listener.Close() })
			display, err := wl.Connect(socket)
			if err != nil {
				t.Fatal(err)
			}
			gone := display.Context()
			if err := gone.Close(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan struct{})
			close(ended)
			c := &Compositor{ctx: gone, display: display, ended: ended, off: off, outputs: map[uint32]*powerOutput{7: {power: wlr.NewZwlrOutputPowerV1(gone)}}}
			logged := logtest.Capture(t)
			c.Close()
			if said := strings.Contains(logged.String(), "idle: closing with outputs off: idle: set the outputs' power mode"); said != off {
				t.Errorf("logged %q with the outputs off %t", logged.String(), off)
			}
		})
	}
}

func TestAnIdleSessionWalksEveryStageOnTheCompositor(t *testing.T) {
	c := connectSway(t)
	a := &recordingActions{out: c}
	s := New(c, a)
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Configure(secondsPolicy(t, idlepolicy.Dim, idlepolicy.Lock, idlepolicy.ScreenOff, idlepolicy.Suspend), true, idlepolicy.AC); err != nil {
		t.Fatal(err)
	}
	awaitCalls(t, a, []string{"dim", "lock", "screen-off", "suspend"})
	if powered := outputsPowered(t); slices.Contains(powered, true) || len(powered) == 0 {
		t.Fatalf("after screen-off the outputs are powered %v", powered)
	}
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pointer.Close)
	if err := pointer.Motion(5, 5); err != nil {
		t.Fatal(err)
	}
	if err := pointer.Roundtrip(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(a.Calls()) >= 6 }, "input to undo the dim and the screen-off")
	if undone := slices.Sorted(slices.Values(a.Calls()[4:])); !slices.Equal(undone, []string{"screen-on", "undim"}) {
		t.Fatalf("input undid %v, want the dim and the screen-off", undone)
	}
	waittest.Until(t, func() bool { return !slices.Contains(outputsPowered(t), false) }, "input to power every output")
}

func TestInputBeforeATimeoutHoldsItsStage(t *testing.T) {
	c := connectSway(t)
	a := &recordingActions{out: c}
	s := New(c, a)
	t.Cleanup(func() { _ = s.Close() })
	share, err := idlepolicy.NewDimPercent(50)
	if err != nil {
		t.Fatal(err)
	}
	p := idlepolicy.Policy{DimPercent: share}
	p.Timeouts[idlepolicy.Dim] = idlepolicy.Timeouts{AC: timeout(t, 2*time.Second), Battery: timeout(t, time.Second)}
	if err := s.Configure(p, true, idlepolicy.AC); err != nil {
		t.Fatal(err)
	}
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pointer.Close)
	for range 6 {
		time.Sleep(500 * time.Millisecond)
		if err := pointer.Motion(1, 0); err != nil {
			t.Fatal(err)
		}
		if err := pointer.Roundtrip(); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.Calls(); len(got) != 0 {
		t.Fatalf("input every 500ms still ran %v on a 2s timeout", got)
	}
	if err := s.SetPowerSource(idlepolicy.Battery); err != nil {
		t.Fatal(err)
	}
	awaitCalls(t, a, []string{"dim"})
}
