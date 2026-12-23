package dm

import (
	"context"
	"errors"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/vtconsole"
)

type fbconsoleCalls struct {
	mu    sync.Mutex
	calls []string
}

func (c *fbconsoleCalls) add(call string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, call)
}

func (c *fbconsoleCalls) got() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

func recordedConsole(unbindErr error) (*framebufferConsole, *fbconsoleCalls) {
	calls := &fbconsoleCalls{}
	return &framebufferConsole{
		deferred: func() (bool, error) { return false, nil },
		unbind: func() ([]string, error) {
			calls.add("unbind")
			return []string{"vtcon1"}, unbindErr
		},
		bind: func(entries []string) error {
			calls.add("bind " + strings.Join(entries, " "))
			return nil
		},
	}, calls
}

func TestTheFramebufferConsoleIsBoundAgainOnceAndOnlyAfterItWasUnbound(t *testing.T) {
	f, calls := recordedConsole(nil)
	f.restore("nothing was unbound")
	f.handOff(1, systemClock)
	f.restore("the session took over")
	f.restore("again")
	if got, want := calls.got(), []string{"unbind", "bind vtcon1"}; !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
}

func TestAPartlyFailedUnbindStillBindsWhatItUnbound(t *testing.T) {
	f, calls := recordedConsole(errors.New("vtcon2: permission denied"))
	f.handOff(1, systemClock)
	f.restore("the session ended")
	if got, want := calls.got(), []string{"unbind", "bind vtcon1"}; !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
}

// kernelConsoles is a kernel's console classes, with a framebuffer whose
// console has not taken over the VTs yet.
func kernelConsoles(t *testing.T) vtconsole.Class {
	t.Helper()
	root := t.TempDir()
	class := vtconsole.Class{Consoles: filepath.Join(root, "vtconsole"), Framebuffers: filepath.Join(root, "graphics")}
	addVTConsole(t, class, "vtcon0", "(S) dummy device")
	for _, name := range []string{"fbcon", "fb0"} {
		if err := os.MkdirAll(filepath.Join(class.Framebuffers, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return class
}

func addVTConsole(t *testing.T, class vtconsole.Class, entry, name string) {
	t.Helper()
	dir := filepath.Join(class.Consoles, entry)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, content := range map[string]string{"bind": "1\n", "name": name + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func boundVTConsole(t *testing.T, class vtconsole.Class, entry string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(class.Consoles, entry, "bind"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// A console whose takeover the kernel deferred takes over during the
// hand-off, while the greeter's compositor holds the screen, and is unbound
// before the compositor lets go. The next hand-off finds it as any other.
func TestADeferredConsoleTakesOverAndIsUnboundBeforeTheGreeterLetsGo(t *testing.T) {
	class := kernelConsoles(t)
	f := newFramebufferConsole(class)
	var tookOverOn []int
	polls := 0
	f.takeOver = func(vt int) error {
		tookOverOn = append(tookOverOn, vt)
		return nil
	}
	kernel := clock{now: time.Now, after: func(d time.Duration) <-chan time.Time {
		if d == deferralWait {
			return nil
		}
		if polls++; polls == 3 {
			addVTConsole(t, class, "vtcon1", "(M) frame buffer device")
		}
		tick := make(chan time.Time, 1)
		tick <- time.Time{}
		return tick
	}}
	f.handOff(7, kernel)
	if polls != 3 || !slices.Equal(tookOverOn, []int{7}) {
		t.Errorf("took over on VTs %v and was looked for %d times, want once on VT 7 and until it was there", tookOverOn, polls)
	}
	if fbcon, dummy := boundVTConsole(t, class, "vtcon1"), boundVTConsole(t, class, "vtcon0"); fbcon != "0" || dummy != "1" {
		t.Errorf("after the hand-off the framebuffer console's bind reads %s and the dummy's %s, want 0 and 1", fbcon, dummy)
	}
	f.restore("the session ended")
	if got := boundVTConsole(t, class, "vtcon1"); got != "1" {
		t.Errorf("after the session the framebuffer console's bind reads %s, want 1", got)
	}
	f.handOff(7, kernel)
	if got := boundVTConsole(t, class, "vtcon1"); got != "0" || len(tookOverOn) != 1 {
		t.Errorf("after the next hand-off its bind reads %s and it was made to take over %d times, want 0 and once", got, len(tookOverOn))
	}
}

// The hand-off goes on without a console that does not take over, and says so.
func TestAHandOffDoesNotHangOnADeferredConsole(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		says string
	}{
		{"it never takes over", nil, "it has not within " + deferralWait.String()},
		{"the VT cannot be written", errors.New("tty7: input/output error"), "tty7: input/output error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFramebufferConsole(kernelConsoles(t))
			f.takeOver = func(int) error { return tc.err }
			over := make(chan time.Time, 1)
			over <- time.Time{}
			said := logtest.Capture(t)
			f.handOff(7, steppedClock{deadline: over, polls: make(chan time.Time)}.clock())
			if !strings.Contains(said.String(), tc.says) {
				t.Errorf("the journal says %q, want why the console did not take over: %q", said.String(), tc.says)
			}
			f.restore("nothing was unbound")
		})
	}
}

type steppedClock struct {
	deadline chan time.Time
	polls    chan time.Time
}

func (s steppedClock) clock() clock {
	return clock{now: time.Now, after: func(d time.Duration) <-chan time.Time {
		if d == takeoverWait || d == deferralWait {
			return s.deadline
		}
		return s.polls
	}}
}

func TestTheConsoleWaitsForACompositorToReplaceTheGreetersFrame(t *testing.T) {
	f, calls := recordedConsole(nil)
	f.handOff(1, systemClock)
	left := scanouts{"/dev/dri/card0": {31: 40}}
	shown := make(chan scanouts)
	read := func() (scanouts, error) { return <-shown, nil }
	c := steppedClock{deadline: make(chan time.Time), polls: make(chan time.Time)}
	done := make(chan struct{})
	go func() {
		f.awaitTakeover(1, screenWatch{left: left, read: read}, c.clock(), make(chan struct{}))
		close(done)
	}()
	shown <- scanouts{"/dev/dri/card0": {31: 40}}
	c.polls <- time.Time{}
	shown <- scanouts{"/dev/dri/card0": {31: 40, 32: 7}}
	c.polls <- time.Time{}
	if got := calls.got(); !slices.Equal(got, []string{"unbind"}) {
		t.Fatalf("calls %v while the greeter's frame still shows, want the console left unbound", got)
	}
	shown <- scanouts{"/dev/dri/card0": {31: 41}}
	<-done
	if got, want := calls.got(), []string{"unbind", "bind vtcon1"}; !slices.Equal(got, want) {
		t.Fatalf("calls %v once a compositor flipped, want %v", got, want)
	}
}

func TestTheConsoleIsBoundAgainWhenNoCompositorTakesTheScreen(t *testing.T) {
	f, calls := recordedConsole(nil)
	f.handOff(1, systemClock)
	left := scanouts{"/dev/dri/card0": {31: 40}}
	c := steppedClock{deadline: make(chan time.Time, 1), polls: make(chan time.Time)}
	c.deadline <- time.Time{}
	f.awaitTakeover(1, screenWatch{left: left, read: func() (scanouts, error) { return left, nil }}, c.clock(), make(chan struct{}))
	if got, want := calls.got(), []string{"unbind", "bind vtcon1"}; !slices.Equal(got, want) {
		t.Fatalf("calls %v after the wait, want %v", got, want)
	}
}

func TestTheConsoleIsBoundAgainWhenTheScreenCannotBeRead(t *testing.T) {
	f, calls := recordedConsole(nil)
	f.handOff(1, systemClock)
	c := steppedClock{deadline: make(chan time.Time), polls: make(chan time.Time)}
	f.awaitTakeover(1, screenWatch{left: scanouts{}, read: func() (scanouts, error) { return nil, errors.New("card0 is gone") }}, c.clock(), make(chan struct{}))
	if got, want := calls.got(), []string{"unbind", "bind vtcon1"}; !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
}

func TestAStoppedWaitLeavesTheBindToTheStop(t *testing.T) {
	f, calls := recordedConsole(nil)
	f.handOff(1, systemClock)
	left := scanouts{"/dev/dri/card0": {31: 40}}
	stopped := make(chan struct{})
	close(stopped)
	c := steppedClock{deadline: make(chan time.Time), polls: make(chan time.Time)}
	f.awaitTakeover(1, screenWatch{left: left, read: func() (scanouts, error) { return left, nil }}, c.clock(), stopped)
	if got := calls.got(); !slices.Equal(got, []string{"unbind"}) {
		t.Fatalf("calls %v, want the bind left to the daemon's stop", got)
	}
}

func TestALaterHandOffOutlivesAnEarlierWait(t *testing.T) {
	f, calls := recordedConsole(nil)
	first := f.handOff(1, systemClock)
	f.restore("the first session ended")
	f.handOff(1, systemClock)
	left := scanouts{"/dev/dri/card0": {31: 40}}
	c := steppedClock{deadline: make(chan time.Time), polls: make(chan time.Time)}
	f.awaitTakeover(first, screenWatch{left: left, read: func() (scanouts, error) { return scanouts{"/dev/dri/card0": {31: 41}}, nil }}, c.clock(), make(chan struct{}))
	if got, want := calls.got(), []string{"unbind", "bind vtcon1", "unbind"}; !slices.Equal(got, want) {
		t.Fatalf("calls %v, want the first login's wait to leave the second's unbind alone", got)
	}
}

// What the greeter left on screen is read once its compositor has
// exited, not when the hand-off starts: a frame it still flips on its
// way out is the one that stays, so it is not taken for the session's
// compositor replacing it, and the console stays unbound for it.
func TestTheGreetersLastFrameIsReadOnceItHasExited(t *testing.T) {
	d := testSeat(log.New(io.Discard, "", 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.ctx = ctx
	f, calls := recordedConsole(nil)
	d.c.fbcon = f
	card := "/dev/dri/card0"
	shown := scanouts{card: {31: 40}}
	g := &greeterRun{vt: d.o.VT, cancel: func() {}, screen: screenWatch{read: func() (scanouts, error) { return shown, nil }}}
	d.greeter = g
	d.handOff(g)
	shown = scanouts{card: {31: 41}}
	d.greeted(greetResult{g: greeted{login: &pendingLogin{existing: "stubbe"}}})
	if want := (scanouts{card: {31: 41}}); !maps.EqualFunc(g.screen.left, want, maps.Equal) {
		t.Fatalf("the greeter left %v, want %v: the frame it flipped on its way out", g.screen.left, want)
	}
	if g.screen.left.replacedIn(shown) {
		t.Error("the greeter's own last flip counted as a compositor replacing its frame")
	}
	if got := calls.got(); !slices.Equal(got, []string{"unbind"}) {
		t.Errorf("calls %v, want the console unbound before the greeter let go and left unbound", got)
	}
}
