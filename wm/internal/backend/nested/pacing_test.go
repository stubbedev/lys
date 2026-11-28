package nested

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/loop"
)

const hostRefresh = time.Second / 60

func pacedOutput(t *testing.T, monotonic bool) (*Output, *loop.Loop) {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return &Output{backend: &Backend{loop: l, monotonic: monotonic}}, l
}

func TestANestedOutputLatchesItsClientsByTheHostLeadAndItsOwnBudget(t *testing.T) {
	o, l := pacedOutput(t, true)
	const hostLead = 3 * time.Millisecond
	o.host.lead = hostLead
	vblank := l.Now()
	o.hostShown(vblank, hostRefresh)
	if got, want := o.LatchLead(), hostRefresh/2+hostLead; got != want {
		t.Fatalf("lead %v, want the cold half-refresh budget and the host's %v: %v", got, hostLead, want)
	}
	elapsed := l.Now() - vblank
	wait := o.latchWait()
	if want := hostRefresh - o.LatchLead() - elapsed; wait <= 0 || wait > want {
		t.Errorf("a frame requested %v after the host's vblank waits %v, want up to %v, its latch before the next", elapsed, wait, want)
	}
	if got := o.presentedAt(vblank + time.Millisecond); got != vblank {
		t.Errorf("a callback a millisecond after the host's vblank is stamped %v, want the vblank %v", got, vblank)
	}
	o.hostShown(vblank+hostRefresh, hostRefresh/2)
	if got, want := o.LatchLead(), min(hostRefresh/4+hostLead, hostRefresh/2); got != want {
		t.Errorf("lead %v at the host's doubled rate, want %v", got, want)
	}
}

func TestANestedOutputWithoutHostTimesStartsFramesAtOnce(t *testing.T) {
	for name, o := range map[string]*Output{
		"no feedback":      func() *Output { o, _ := pacedOutput(t, true); return o }(),
		"another clock":    func() *Output { o, l := pacedOutput(t, false); o.hostShown(l.Now(), hostRefresh); return o }(),
		"no refresh known": func() *Output { o, l := pacedOutput(t, true); o.hostShown(l.Now(), 0); return o }(),
		"a virtual loop": func() *Output {
			l, _, err := loop.NewManual(time.Second)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = l.Close() })
			o := &Output{backend: &Backend{loop: l, monotonic: true}}
			o.hostShown(l.Now(), hostRefresh)
			return o
		}(),
	} {
		if lead, wait := o.LatchLead(), o.latchWait(); lead != 0 || wait != 0 {
			t.Errorf("%s: lead %v, wait %v; want neither", name, lead, wait)
		}
	}
}
