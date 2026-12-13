package daemon

import (
	"context"
	"image"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/splash/internal/kms"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/theme"
)

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

var diskPrompt = theme.Prompt{Kind: theme.PasswordPrompt, Text: "Please enter passphrase for disk root:"}

func clockedDaemon(t *testing.T, clock *fakeClock) (*daemon, *quietScreen) {
	t.Helper()
	r, err := theme.NewRenderer(theme.Default(), nil)
	if err != nil {
		t.Fatal(err)
	}
	size := image.Pt(320, 240)
	s := &quietScreen{frame: kms.Frame{Pix: make([]byte, size.X*size.Y*kms.BytesPerPixel), Stride: size.X * kms.BytesPerPixel, Size: size}}
	d := &daemon{
		cfg:      Config{RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: clock, Log: slog.New(slog.DiscardHandler)},
		display:  &fakeDisplay{screens: []Screen{s}},
		renderer: r,
		drawn:    map[Screen]drawnScreen{},
		inbox:    make(chan event, 1),
		done:     make(chan struct{}),
		frames:   schedule{timer: clock},
		boot:     bootClock{started: clock.Now()},
	}
	return d, s
}

func TestAPromptWakesTheLoopOnlyForItsCaretAndBreath(t *testing.T) {
	clock := newFakeClock()
	d, s := clockedDaemon(t, clock)
	d.showPrompt(diskPrompt)
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	want, phases := 0, 0
	for st := d.state; phases < 4*theme.Frames*8; want++ {
		n := d.renderer.PhasesToNextPicture(st, s.frame.Size, 1)
		st = st.Advance(n)
		phases += n
	}
	first := s.presents
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- d.loop(ctx) }()
	wakes := 0
	for elapsed := time.Duration(0); elapsed < time.Duration(phases)*FrameInterval; wakes++ {
		elapsed += clock.fire(t)
	}
	<-clock.armed
	cancel()
	waittest.For(t, done, "the loop to stop")
	if wakes != want {
		t.Errorf("%d wakes in %d phases of a prompt, want the %d pictures it shows", wakes, phases, want)
	}
	if got := s.presents - first; got != wakes {
		t.Errorf("%d presents for %d wakes", got, wakes)
	}
	if wakes*4 > phases {
		t.Errorf("%d wakes in %d phases: a waiting prompt draws more than a few frames a second", wakes, phases)
	}
}

func TestAPromptDoesNotAnimateWhileHiddenPausedOrInactive(t *testing.T) {
	clock := newFakeClock()
	d, _ := clockedDaemon(t, clock)
	d.term.graphics = true
	d.showPrompt(diskPrompt)
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	if !d.animating() {
		t.Fatal("a prompt on screen does not animate")
	}
	for name, stop := range map[string]func(*daemon){
		"hidden":   func(d *daemon) { d.state.Hidden = true },
		"paused":   func(d *daemon) { d.paused = true },
		"inactive": func(d *daemon) { d.inactive = true },
		"text":     func(d *daemon) { d.term.graphics = false },
	} {
		halted := *d
		stop(&halted)
		if halted.animating() {
			t.Errorf("a %s prompt animates", name)
		}
	}
}

func TestBootProgressHoldsWhileAPromptWaits(t *testing.T) {
	clock := newFakeClock()
	d, _ := clockedDaemon(t, clock)
	d.boot.previous, d.frames.ticking, d.frames.phaseAt = 10*time.Second, true, clock.Now()
	at := func(what string, want protocol.Percent) {
		t.Helper()
		d.step()
		if got := d.state.Progress.Percent(); got != want {
			t.Errorf("%s: progress %d%%, want %d%%", what, got, want)
		}
	}
	clock.advance(2 * time.Second)
	at("before the prompt", 20)
	d.showPrompt(diskPrompt)
	clock.advance(time.Minute)
	at("during the prompt", 20)
	d.showPrompt(theme.Prompt{})
	at("after answering", 20)
	clock.advance(time.Second)
	at("a second later", 30)
}

func TestEachQuestionIsLoggedOnceWhenItIsDrawn(t *testing.T) {
	t.Parallel()
	for name, screens := range map[string]int{"graphics": 1, "text": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var logs lockedBuffer
			r := start(t, setup{screens: screens, log: slog.New(slog.NewTextHandler(&logs, nil))})
			r.call(t, protocol.PauseProgress{}, protocol.Ack{})
			const (
				password = `msg="showing a prompt" kind=password text=Disk: retry=false`
				retry    = `msg="showing a prompt" kind=password text=Disk: retry=true`
				question = `msg="showing a prompt" kind=question text=Go? retry=false`
			)
			shown := func(what string, want ...int) {
				t.Helper()
				out := logs.String()
				for i, line := range []string{password, retry, question} {
					if n := strings.Count(out, line); n != want[i] {
						t.Errorf("%s: logged %s %d times, want %d; logged:\n%s", what, line, n, want[i], out)
					}
				}
			}
			shown("before any prompt", 0, 0, 0)
			c := r.dial(t)
			r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
			expect(t, c, protocol.Ack{})
			shown("once the password prompt is drawn", 1, 0, 0)
			r.typeKeys("ab")
			r.call(t, protocol.Ping{}, protocol.Ack{})
			shown("as the password is typed", 1, 0, 0)
			r.typeKeys("\r")
			expect(t, c, protocol.Answer{Data: []byte("ab")})
			r.call(t, protocol.Ping{}, protocol.Ack{})
			shown("after the answer", 1, 0, 0)
			r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
			expect(t, c, protocol.Ack{})
			shown("once the retry is drawn", 1, 1, 0)
			r.typeKeys("cd\r")
			expect(t, c, protocol.Answer{Data: []byte("cd")})
			r.send(t, c, protocol.Question{Prompt: "Go?"}, protocol.Ping{})
			expect(t, c, protocol.Ack{})
			shown("once the question is drawn", 1, 1, 1)
		})
	}
}
