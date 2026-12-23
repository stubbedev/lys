package vtconsole_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/vtconsole"
	"github.com/stubbedev/lys/lib/vtconsole/vtconsoletest"
)

func TestATakeoverIsDeferredWhileAFramebufferHasNoConsole(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		framebuffers []string
		consoles     []string
		want         bool
	}{
		{"deferred", []string{"fb0", "fbcon"}, []string{vtconsoletest.Dummy}, true},
		{"taken over", []string{"fb0", "fbcon"}, []string{vtconsoletest.Dummy, vtconsoletest.Framebuffer}, false},
		{"no framebuffer to take over with", []string{"fbcon"}, []string{vtconsoletest.Dummy}, false},
		{"a kernel without the console", []string{"fb0"}, []string{vtconsoletest.Dummy}, false},
		{"a kernel without framebuffers", nil, []string{vtconsoletest.Dummy}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k := vtconsoletest.New(t, tc.framebuffers...)
			for i, name := range tc.consoles {
				k.Add(t, fmt.Sprintf("vtcon%d", i), name, true)
			}
			if got, err := k.TakeoverDeferred(); err != nil || got != tc.want {
				t.Errorf("deferred = %v with %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestADeferralThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	k := vtconsoletest.New(t, "fb0", "fbcon")
	unnamed(t, k.Class)
	if got, err := k.TakeoverDeferred(); got || err == nil || !strings.Contains(err.Error(), "read the name of") {
		t.Errorf("deferred = %v with %v, want an error naming the console that could not be read", got, err)
	}
	if err := k.EndDeferral(func() error { t.Error("took over without knowing of a deferral"); return nil }, time.After); err == nil {
		t.Error("a deferral that cannot be read was ended")
	}
}

// ticking fires at once for every poll, which calls onPoll with their count,
// and never for the deadline.
func ticking(onPoll func(polls int)) func(time.Duration) <-chan time.Time {
	polls := 0
	return func(d time.Duration) <-chan time.Time {
		if d == vtconsole.DeferralWait {
			return nil
		}
		polls++
		onPoll(polls)
		return fired()
	}
}

func fired() <-chan time.Time {
	c := make(chan time.Time, 1)
	c <- time.Time{}
	return c
}

func TestEndingADeferralWaitsForTheKernelToTakeOver(t *testing.T) {
	t.Parallel()
	k := vtconsoletest.Deferred(t)
	asked, looks := 0, 0
	takeOver := func() error { asked++; return nil }
	kernel := ticking(func(polls int) {
		if looks = polls; polls == 3 {
			if err := k.TakeOver(); err != nil {
				t.Fatal(err)
			}
		}
	})
	for range 2 {
		if err := k.EndDeferral(takeOver, kernel); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 1 || looks != 3 {
		t.Errorf("asked for the takeover %d times and looked %d times, want once and until it was there", asked, looks)
	}
}

func TestADeferralThatDoesNotEndIsGivenUp(t *testing.T) {
	t.Parallel()
	broken := errors.New("tty7: input/output error")
	if err := vtconsoletest.Deferred(t).EndDeferral(func() error { return broken }, time.After); !errors.Is(err, broken) {
		t.Errorf("got %v, want why the VT could not be written", err)
	}
	over := func(d time.Duration) <-chan time.Time {
		if d == vtconsole.DeferralWait {
			return fired()
		}
		return nil
	}
	if err := vtconsoletest.Deferred(t).EndDeferral(func() error { return nil }, over); err == nil || !strings.Contains(err.Error(), "within "+vtconsole.DeferralWait.String()) {
		t.Errorf("got %v, want how long it waited", err)
	}
}

type fakeVT struct {
	mode  vtconsole.Mode
	calls []string
	fail  string
}

func (f *fakeVT) call(what string) error {
	f.calls = append(f.calls, what)
	if what == f.fail {
		return errors.New("input/output error")
	}
	return nil
}

func (f *fakeVT) Write(b []byte) (int, error)    { return len(b), f.call(fmt.Sprintf("write %q", b)) }
func (f *fakeVT) Mode() (vtconsole.Mode, error)  { return f.mode, f.call("read the mode") }
func (f *fakeVT) SetMode(m vtconsole.Mode) error { return f.call(fmt.Sprintf("mode %d", m)) }

func TestTakingOverShowsTextAndLeavesTheVTAsItWas(t *testing.T) {
	t.Parallel()
	const write, erase = `write "."`, `write "\r\x1b[K"`
	for _, tc := range []struct {
		name string
		vt   fakeVT
		want []string
	}{
		{"under a compositor", fakeVT{mode: vtconsole.GraphicsMode}, []string{"read the mode", write, "mode 0", "mode 1", erase}},
		{"on a VT that shows text", fakeVT{mode: vtconsole.TextMode}, []string{"read the mode", write, "mode 0", "mode 0", erase}},
		{"text cannot be shown", fakeVT{mode: vtconsole.GraphicsMode, fail: "mode 0"}, []string{"read the mode", write, "mode 0", "mode 1", erase}},
		{"text cannot be written", fakeVT{mode: vtconsole.GraphicsMode, fail: write}, []string{"read the mode", write}},
		{"the mode is unknown", fakeVT{mode: vtconsole.GraphicsMode, fail: "read the mode"}, []string{"read the mode"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := vtconsole.TakeOver(&tc.vt)
			if !slices.Equal(tc.vt.calls, tc.want) {
				t.Errorf("calls %q, want %q", tc.vt.calls, tc.want)
			}
			if (err != nil) != (tc.vt.fail != "") {
				t.Errorf("error %v with %q failing", err, tc.vt.fail)
			}
		})
	}
}
