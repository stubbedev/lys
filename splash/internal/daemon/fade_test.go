package daemon

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vtconsole/vtconsoletest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/splash/internal/kms"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/theme"
)

var pictureSize = image.Pt(800, 600)

func (r *run) settles(t *testing.T) {
	t.Helper()
	waittest.Until(t, func() bool {
		from := r.presents()
		time.Sleep(stillWindow)
		return r.presents() == from
	}, "the screen to stop presenting")
}

func (r *run) screen() *fakeScreen {
	return r.display.screens[0].(*fakeScreen)
}

func lysPicture(t *testing.T) []byte {
	t.Helper()
	icon, err := splashframe.RasterizeLogo(1, theme.Default().Accent)
	if err != nil {
		t.Fatal(err)
	}
	pix := make([]byte, pictureSize.X*pictureSize.Y*4)
	cv := render.NewScaled(pix, pictureSize.X*4, pictureSize.X, pictureSize.Y, render.DeviceScale{Num: 1, Denom: 1})
	splashframe.Picture{Background: theme.Default().Background, Mark: splashframe.LysMark(pictureSize, 1, icon)}.Draw(cv)
	return pix
}

// introTicks is how many of the throbber's phases the intro lasts.
const introTicks = int((theme.IntroFade + FrameInterval - 1) / FrameInterval)

// mostFadeFrames is the most frames a fade lasting d can present: one
// first, then one at most every fadeFrameFloor.
func mostFadeFrames(d time.Duration) int {
	return 1 + int(d/fadeFrameFloor)
}

func pausedRun(t *testing.T, s setup) *run {
	t.Helper()
	s.screens, s.size, s.keep = 1, pictureSize, true
	r := start(t, s)
	r.call(t, protocol.PauseProgress{}, protocol.Ack{})
	r.settles(t)
	return r
}

func TestTheIntroFadesInWhilePausedThenTheLoopIdles(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	if got := r.presents(); got < 2 || got > 1+mostFadeFrames(theme.IntroFade) {
		t.Errorf("%d presents for the first frame and the intro, want 2 to %d", got, 1+mostFadeFrames(theme.IntroFade))
	}
	r.holdsStill(t, "a paused splash after its intro")
}

func TestReducedMotionHasNoIntro(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{theme: stillTheme()})
	if got := r.presents(); got != 1 {
		t.Errorf("%d presents for a paused splash without motion, want its first frame alone", got)
	}
}

func TestDeactivateFadesTheGroupOutRecordsTheFrameAndThenDrawsNothing(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	r.call(t, protocol.ShowMessage{Text: "Starting"}, protocol.Ack{})
	r.settles(t)
	from := r.presents()
	r.call(t, protocol.Deactivate{}, protocol.Ack{})
	if got := r.presents() - from; got < 1 || got > mostFadeFrames(theme.LeaveFade) {
		t.Errorf("%d presents for the leave, want 1 to %d", got, mostFadeFrames(theme.LeaveFade))
	}
	r.display.mu.Lock()
	deactivated := r.display.deactivated
	r.display.mu.Unlock()
	if !deactivated {
		t.Fatal("the display is active after the deactivate's answer")
	}
	if !bytes.Equal(r.screen().picture(), lysPicture(t)) {
		t.Error("the last frame before the deactivate is not the shared picture: the logo alone on black")
	}
	saved, _ := r.frames.state()
	want := splashframe.LastFrame{Background: theme.Default().Background, Logo: splashframe.LogoLys, LogoColor: theme.Default().Accent, Outputs: []splashframe.Output{{Name: "Virtual-1", Size: pictureSize, Scale: 1}}}
	if len(saved) != 1 || !reflect.DeepEqual(saved[0], want) {
		t.Errorf("recorded %+v, want %+v", saved, want)
	}
	r.call(t, protocol.ShowMessage{Text: "Late"}, protocol.Ack{})
	r.call(t, protocol.ResumeProgress{}, protocol.Ack{})
	r.holdsStill(t, "an inactive splash")
}

func TestReducedMotionDeactivatesWithOneCut(t *testing.T) {
	t.Parallel()
	still := stillTheme()
	r := pausedRun(t, setup{theme: still})
	r.call(t, protocol.ShowMessage{Text: "Starting"}, protocol.Ack{})
	from := r.presents()
	r.call(t, protocol.Deactivate{}, protocol.Ack{})
	if got := r.presents() - from; got != 1 {
		t.Errorf("%d presents for a leave without motion, want the one cut", got)
	}
	if !bytes.Equal(r.screen().picture(), lysPicture(t)) {
		t.Error("the cut does not land on the shared picture")
	}
	saved, _ := r.frames.state()
	if len(saved) != 1 || !saved[0].ReducedMotion {
		t.Errorf("recorded %+v, want one frame that asks for cuts", saved)
	}
}

func TestAQuitRetainingFadesOutAndTheRecordGoesWithTheSplash(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	from := r.presents()
	r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
	if err := r.finished(t); err != nil {
		t.Fatal(err)
	}
	if got := r.presents() - from; got < 1 || got > mostFadeFrames(theme.LeaveFade) {
		t.Errorf("%d presents for the leave, want 1 to %d", got, mostFadeFrames(theme.LeaveFade))
	}
	if !bytes.Equal(r.screen().picture(), lysPicture(t)) {
		t.Error("the retained frame is not the shared picture")
	}
	if saved, forgotten := r.frames.state(); len(saved) != 1 || forgotten != 1 {
		t.Errorf("%d records saved and %d removals, want the one record removed as the splash exits", len(saved), forgotten)
	}
}

func TestAQuitWithoutRetainCutsAndRecordsNothing(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	from := r.presents()
	r.call(t, protocol.Quit{}, protocol.Ack{})
	if err := r.finished(t); err != nil {
		t.Fatal(err)
	}
	if got := r.presents() - from; got != 0 {
		t.Errorf("a quit that gives the console back presented %d frames", got)
	}
	if saved, forgotten := r.frames.state(); len(saved) != 0 || forgotten != 1 {
		t.Errorf("%d records saved and %d removals, want none saved and a stale one removed", len(saved), forgotten)
	}
}

func TestSIGTERMAtShutdownFadesOutBeforeTheFrameStays(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{mode: Shutdown})
	from := r.presents()
	r.cancel()
	if err := r.finished(t); err != nil {
		t.Fatal(err)
	}
	if got := r.presents() - from; got < 1 || got > mostFadeFrames(theme.LeaveFade) {
		t.Errorf("%d presents for the shutdown's leave, want 1 to %d", got, mostFadeFrames(theme.LeaveFade))
	}
	if !r.display.retained || !bytes.Equal(r.screen().picture(), lysPicture(t)) {
		t.Errorf("retained %v: the frame that stays is not the logo alone", r.display.retained)
	}
}

func TestARetainedQuitAtTheEndOfAShutdownFadesOutOnceAndTheSplashStays(t *testing.T) {
	t.Parallel()
	for _, mode := range []Mode{Shutdown, Reboot, Kexec} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()
			var logs lockedBuffer
			r := pausedRun(t, setup{mode: mode, log: slog.New(slog.NewTextHandler(&logs, nil))})
			r.call(t, protocol.ShowMessage{Text: "Rebooting"}, protocol.Ack{})
			r.settles(t)
			from := r.presents()
			r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
			for _, want := range []string{
				fmt.Sprintf(`msg="fading the status group out for the reset" mode=%s`, mode),
				`msg="unbound the kernel's framebuffer console, so a switch to text mode leaves the frame on screen" vtconsoles=[vtcon1]`,
				fmt.Sprintf(`msg="the status group is gone, the frame stays until the reset" mode=%s`, mode),
			} {
				if n := strings.Count(logs.String(), want); n != 1 {
					t.Errorf("logged %d times %s by the quit's answer, want once; logged:\n%s", n, want, logs.String())
				}
			}
			if got := r.presents() - from; got < 1 || got > mostFadeFrames(theme.LeaveFade) {
				t.Errorf("%d presents for the leave, want 1 to %d", got, mostFadeFrames(theme.LeaveFade))
			}
			if !bytes.Equal(r.screen().picture(), lysPicture(t)) {
				t.Error("the frame after the quit is not the logo alone")
			}
			if n := r.unbinds.Load(); n != 1 {
				t.Errorf("unbound the framebuffer consoles %d times by the quit's answer, want once", n)
			}
			faded := r.presents()
			r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
			r.call(t, protocol.ShowMessage{Text: "Late"}, protocol.Ack{})
			r.holdsStill(t, "a splash whose group is gone")
			if got := r.presents(); got != faded || !bytes.Equal(r.screen().picture(), lysPicture(t)) {
				t.Errorf("%d more presents after the first quit, want the frame to stay the logo alone", got-faded)
			}
			r.display.mu.Lock()
			closed, deactivated := r.display.closed, r.display.deactivated
			r.display.mu.Unlock()
			if closed || deactivated {
				t.Errorf("display closed %v, deactivated %v: the splash let go of its card before the power goes", closed, deactivated)
			}
			select {
			case err := <-r.done:
				t.Fatalf("the splash ended on a retained quit in %s mode: %v", mode, err)
			default:
			}
			if saved, _ := r.frames.state(); len(saved) != 0 {
				t.Errorf("recorded %+v for a hand-over that never comes", saved)
			}
			r.cancel()
			if err := r.finished(t); err != nil {
				t.Fatal(err)
			}
			if got := r.presents(); got != faded || !r.display.retained {
				t.Errorf("%d presents and retained %v on the SIGTERM after the fade, want the frame kept as it was", got-faded, r.display.retained)
			}
		})
	}
}

func (r *run) vblank(t *testing.T) {
	t.Helper()
	n := r.display.vblanks.Load()
	r.display.events <- kms.Event{}
	waittest.Until(t, func() bool { return r.display.vblanks.Load() > n }, "the display to handle a vblank")
}

func (r *run) vblanksUntilShown(t *testing.T) {
	t.Helper()
	for range 2 {
		if r.screen().Shown() {
			return
		}
		r.vblank(t)
	}
	if !r.screen().Shown() {
		t.Fatal("the screen's last frame is not on screen two vblanks after the screen stopped presenting")
	}
}

// vblanksUntil gives every frame the splash presents its vblank until done
// is closed: a splash that draws slowly may present more after the test saw
// the screen still.
func (r *run) vblanksUntil(t *testing.T, done <-chan struct{}) {
	t.Helper()
	ended := func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
	for !ended() {
		waittest.Until(t, func() bool { return ended() || !r.screen().Shown() }, "an answer, or another frame to show")
		if !r.screen().Shown() {
			r.vblank(t)
		}
	}
}

func TestAQuitBeforeTheResetIsAnsweredOnceTheFadedFrameIsOnScreen(t *testing.T) {
	t.Parallel()
	for _, mode := range []Mode{Shutdown, Reboot, Kexec} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()
			r := pausedRun(t, setup{mode: mode, vblank: true})
			r.vblanksUntilShown(t)
			r.call(t, protocol.ShowMessage{Text: "Rebooting"}, protocol.Ack{})
			r.settles(t)
			r.vblanksUntilShown(t)
			c := r.dial(t)
			r.send(t, c, protocol.Quit{Retain: true})
			r.settles(t)
			if r.screen().Shown() {
				t.Fatal("the leave's last frame is on screen with no vblank since it was presented")
			}
			if err := c.SetReadDeadline(time.Now().Add(stillWindow)); err != nil {
				t.Fatal(err)
			}
			if got, err := protocol.ReadResponse(c); !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("answered %#v (err %v) while the leave's last frame waits for its vblank, want no answer until it is on screen", got, err)
			}
			if err := c.SetReadDeadline(time.Time{}); err != nil {
				t.Fatal(err)
			}
			var got protocol.Response
			var readErr error
			answered := make(chan struct{})
			go func() {
				defer close(answered)
				got, readErr = protocol.ReadResponse(c)
			}()
			r.vblanksUntil(t, answered)
			if got != (protocol.Ack{}) || readErr != nil {
				t.Fatalf("answered %#v (err %v) once the leave's last frame was on screen, want an acknowledgement", got, readErr)
			}
			if !bytes.Equal(r.screen().picture(), lysPicture(t)) {
				t.Error("the frame on screen once the quit is answered is not the logo alone")
			}
		})
	}
}

func (r *run) awaitRemovals(t *testing.T, n int32) {
	t.Helper()
	waittest.Until(t, func() bool { return r.display.removed.Load() >= n }, fmt.Sprintf("the display to handle %d removals", n))
}

func TestACardGoingAwayBeforeTheResetLeavesTheSplashInText(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{mode: Reboot})
	r.display.events <- kms.Event{}
	r.awaitRemovals(t, 1)
	r.vtSettled(t)
	if _, graphics := r.vt.reclaimed(); graphics {
		t.Error("the VT stayed in graphics with no screen left before the reset")
	}
}

func TestACardGoingAwayOnceTheFrameStaysUntilTheResetIsLeftAlone(t *testing.T) {
	t.Parallel()
	for _, mode := range []Mode{Shutdown, Reboot, Kexec} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Parallel()
			r := pausedRun(t, setup{mode: mode})
			r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
			r.display.events <- kms.Event{}
			time.Sleep(stillWindow)
			r.vtSettled(t)
			if n := r.display.removed.Load(); n != 0 {
				t.Errorf("the display handled %d removals after the frame was left until the reset, want none", n)
			}
			if len(r.display.events) != 1 {
				t.Error("the splash read the display's event after the frame was left until the reset")
			}
			if _, graphics := r.vt.reclaimed(); !graphics {
				t.Error("the VT went to text after the frame was left until the reset")
			}
		})
	}
}

// A console that has yet to take over the VTs does so while the splash holds
// the screen, and is unbound when the quit is answered. When it does not, the
// splash says why and the shutdown goes on.
func TestADeferredConsoleIsKeptOffTheFrameThatStaysUntilTheReset(t *testing.T) {
	t.Parallel()
	const unbound = `msg="unbound the kernel's framebuffer console`
	for _, tc := range []struct {
		name  string
		fails bool
		says  string
	}{
		{"it takes over", false, unbound},
		{"it does not", true, `msg="the kernel's framebuffer console may take the screen before the reset"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs lockedBuffer
			kernel := vtconsoletest.Deferred(t)
			takeOver := kernel.TakeOver
			if tc.fails {
				takeOver = func() error { return errors.New("input/output error") }
			}
			r := pausedRun(t, setup{mode: Reboot, log: slog.New(slog.NewTextHandler(&logs, nil)), deferred: &kernel, takeOver: takeOver})
			r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
			if !strings.Contains(logs.String(), tc.says) || strings.Contains(logs.String(), unbound) == tc.fails {
				t.Errorf("by the quit's answer the splash logged:\n%s\nwant %s", logs.String(), tc.says)
			}
			if !tc.fails && kernel.FramebufferBound(t) {
				t.Error("the framebuffer console is bound when the quit is answered")
			}
		})
	}
}

func TestARetainedQuitAtShutdownWithoutAPictureIsAnsweredAtOnce(t *testing.T) {
	t.Parallel()
	r := start(t, setup{mode: Reboot})
	r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
	r.call(t, protocol.Ping{}, protocol.Ack{})
	select {
	case err := <-r.done:
		t.Fatalf("the text splash ended on a retained quit at reboot: %v", err)
	default:
	}
	if n := r.unbinds.Load(); n != 0 {
		t.Errorf("the text splash unbound the framebuffer consoles it shows on %d times", n)
	}
}

func TestNoRecordWithoutAPictureOnScreen(t *testing.T) {
	t.Parallel()
	text := start(t, setup{})
	text.call(t, protocol.Deactivate{}, protocol.Ack{})
	if saved, _ := text.frames.state(); len(saved) != 0 {
		t.Errorf("the text splash recorded %+v", saved)
	}
	hidden := pausedRun(t, setup{})
	hidden.call(t, protocol.HideSplash{}, protocol.Ack{})
	from := hidden.presents()
	hidden.call(t, protocol.Deactivate{}, protocol.Ack{})
	if saved, _ := hidden.frames.state(); len(saved) != 0 {
		t.Errorf("a hidden splash recorded %+v", saved)
	}
	if got := hidden.presents() - from; got != 0 {
		t.Errorf("a hidden splash presented %d frames to leave", got)
	}
}

func TestAReactivateDuringTheFadeAnswersTheDeactivateAndShowsTheSplash(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	c := r.dial(t)
	r.send(t, c, protocol.Deactivate{}, protocol.Reactivate{})
	expect(t, c, protocol.Ack{})
	expect(t, c, protocol.Ack{})
	r.display.mu.Lock()
	deactivated := r.display.deactivated
	r.display.mu.Unlock()
	if deactivated {
		t.Error("the display is deactivated after the reactivate")
	}
	from := r.presents()
	r.call(t, protocol.ShowMessage{Text: "Back"}, protocol.Ack{})
	r.presentsAfter(t, from)
	if bytes.Equal(r.screen().picture(), lysPicture(t)) {
		t.Error("the splash shown again still has no status group")
	}
}

func TestAMessageCrossfadesOnlyTheGroup(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	l := image.Rectangle{Max: pictureSize}
	from := r.presents()
	r.call(t, protocol.ShowMessage{Text: "Starting Disk Encryption"}, protocol.Ack{})
	r.settles(t)
	s := r.screen()
	s.mu.Lock()
	presents := slices.Clone(s.presents[from:])
	s.mu.Unlock()
	if len(presents) < 1 || len(presents) > mostFadeFrames(theme.CrossfadeFade) {
		t.Errorf("%d presents for a crossfade, want 1 to %d", len(presents), mostFadeFrames(theme.CrossfadeFade))
	}
	for _, p := range presents {
		if p.Dy() >= l.Dy()/2 || p.Min.Y < l.Dy()/2 {
			t.Errorf("a crossfade frame presented %v, want the status group in the lower half of %v", p, l)
		}
	}
}

func TestAQuitWaitingOnAFadeOutlastsAReactivate(t *testing.T) {
	t.Parallel()
	r := pausedRun(t, setup{})
	c := r.dial(t)
	r.send(t, c, protocol.Quit{Retain: true}, protocol.Reactivate{})
	expect(t, c, protocol.Ack{})
	expect(t, c, protocol.Ack{})
	if err := r.finished(t); err != nil {
		t.Fatal(err)
	}
	if !r.display.retained || !bytes.Equal(r.screen().picture(), lysPicture(t)) {
		t.Error("a reactivate during a quit's fade left a frame other than the logo alone")
	}
}

func TestTheLogoIsLoggedOncePerOutputWhereSplashframePlacesIt(t *testing.T) {
	t.Parallel()
	firmware := &splashframe.BGRT{Image: image.NewRGBA(image.Rect(0, 0, 48, 32)), Offset: image.Pt((pictureSize.X-48)/2, 90)}
	lysTheme := theme.Default()
	lysTheme.Logo = theme.LysLogo
	tests := []struct {
		name  string
		bgrt  *splashframe.BGRT
		theme *theme.Theme
		want  func(scale int) image.Rectangle
	}{
		{"lys", nil, nil, func(scale int) image.Rectangle { return splashframe.LysLogo(pictureSize, scale) }},
		{"firmware", firmware, nil, func(int) image.Rectangle { return firmware.Rect(pictureSize) }},
		{"lys over firmware", firmware, &lysTheme, func(scale int) image.Rectangle { return splashframe.LysLogo(pictureSize, scale) }},
	}
	for _, tc := range tests {
		for _, scale := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s at scale %d", tc.name, scale), func(t *testing.T) {
				t.Parallel()
				var logs lockedBuffer
				r := pausedRun(t, setup{scale: scale, bgrt: tc.bgrt, theme: tc.theme, log: slog.New(slog.NewTextHandler(&logs, nil))})
				r.call(t, protocol.ShowMessage{Text: "Starting"}, protocol.Ack{})
				r.settles(t)
				want := fmt.Sprintf(`msg="placed the logo" output=Virtual-1 at=%v size=%v`, tc.want(scale), pictureSize)
				out := logs.String()
				if n := strings.Count(out, want); n != 1 {
					t.Errorf("logged %d times %s, want once over %d presents; logged:\n%s", n, want, r.presents(), out)
				}
				if n := strings.Count(out, `msg="placed the logo"`); n != 1 {
					t.Errorf("logged where the logo went %d times, want once; logged:\n%s", n, out)
				}
			})
		}
	}
}

func TestACardSwitchRedrawsWhatTheOldCardShowed(t *testing.T) {
	t.Parallel()
	easing := theme.State{Updating: true, Progress: theme.Progress{}.Toward(10).Toward(60)}
	tests := []struct {
		name    string
		paused  bool
		state   func(r *theme.Renderer, phase int) theme.State
		phases  int
		before  int
		after   int
		atOnce  bool
		settled func(s theme.State) bool
	}{
		{"paused once the intro landed", true, func(r *theme.Renderer, phase int) theme.State { return r.Intro(theme.State{Phase: phase}) }, theme.Frames, introTicks, 0, true, nil},
		{"paused mid-intro", true, func(r *theme.Renderer, phase int) theme.State { return r.Intro(theme.State{Phase: phase}) }, 2, 4, introTicks - 4, false, nil},
		{"running mid-intro", false, func(r *theme.Renderer, phase int) theme.State { return r.Intro(theme.State{Phase: phase}) }, 2, 4, introTicks, false, nil},
		{"mid-ease", false, func(_ *theme.Renderer, phase int) theme.State { s := easing; s.Phase = phase; return s }, 2, 5, 8, true, func(s theme.State) bool { return s.Progress.Left == 0 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for phase := range tc.phases {
				clock := newFakeClock()
				r, err := theme.NewRenderer(theme.Default(), nil)
				if err != nil {
					t.Fatal(err)
				}
				size := image.Pt(1280, 800)
				stay, old, lit := newScreen(size), newScreen(size), newScreen(size)
				display := &fakeDisplay{screens: []Screen{stay, old}}
				d := &daemon{
					cfg:      Config{RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: clock, Log: slog.New(slog.DiscardHandler)},
					display:  display,
					renderer: r,
					drawn:    map[Screen]drawnScreen{},
					state:    tc.state(r, phase),
					paused:   tc.paused,
					frames:   schedule{ticking: true, phaseAt: clock.Now(), fadeAt: clock.Now()},
					boot:     bootClock{started: clock.Now()},
				}
				frame := func() {
					t.Helper()
					clock.advance(FrameInterval)
					d.step()
					d.stepFade()
					if err := d.redraw(); err != nil {
						t.Fatal(err)
					}
				}
				if err := d.redraw(); err != nil {
					t.Fatal(err)
				}
				for range tc.before {
					frame()
				}
				shown := slices.Clone(old.frame.Pix)
				display.mu.Lock()
				display.screens = []Screen{stay}
				display.mu.Unlock()
				if err := d.redraw(); err != nil {
					t.Fatal(err)
				}
				display.mu.Lock()
				display.screens = []Screen{stay, lit}
				display.mu.Unlock()
				if err := d.redraw(); err != nil {
					t.Fatal(err)
				}
				if tc.atOnce && !bytes.Equal(lit.frame.Pix, shown) {
					t.Errorf("phase %d: the card lit in place of the one gone shows another picture than it showed, at %+v", phase, d.state)
				}
				for range tc.after {
					frame()
					if tc.atOnce && !bytes.Equal(lit.frame.Pix, stay.frame.Pix) {
						t.Fatalf("phase %d: the card lit and the card kept part at %+v", phase, d.state)
					}
				}
				if d.state.Fading() || tc.settled != nil && !tc.settled(d.state) {
					t.Fatalf("phase %d: the motion has not landed by the end: %+v", phase, d.state)
				}
				if !bytes.Equal(lit.frame.Pix, stay.frame.Pix) {
					t.Errorf("phase %d: the card lit lands on another picture than the card kept, at %+v", phase, d.state)
				}
			}
		})
	}
}

func TestThePictureSaysOnceEachTimeItComesToRest(t *testing.T) {
	t.Parallel()
	const still = `msg="the picture holds still" outputs=1`
	var logs lockedBuffer
	r := start(t, setup{screens: 1, size: pictureSize, log: slog.New(slog.NewTextHandler(&logs, nil))})
	r.advances(t)
	r.advances(t)
	if n := strings.Count(logs.String(), still); n != 0 {
		t.Fatalf("logged %d times that the picture holds still while the throbber turns; logged:\n%s", n, logs.String())
	}
	rested := func(times int, what string) {
		t.Helper()
		waittest.Until(t, func() bool { return strings.Count(logs.String(), still) >= times }, what)
		at := r.presents()
		r.settles(t)
		if got := r.presents(); got != at {
			t.Errorf("%s: %d presents after the picture said it holds still", what, got-at)
		}
		if n := strings.Count(logs.String(), still); n != times {
			t.Errorf("%s: logged %d times that the picture holds still, want %d; logged:\n%s", what, n, times, logs.String())
		}
	}
	r.call(t, protocol.PauseProgress{}, protocol.Ack{})
	rested(1, "the paused intro to come to rest")
	r.call(t, protocol.ShowMessage{Text: "Unlocking"}, protocol.Ack{})
	rested(2, "the message to come to rest")
	r.call(t, protocol.HideSplash{}, protocol.Ack{})
	r.call(t, protocol.ShowSplash{}, protocol.Ack{})
	rested(3, "the splash shown again to come to rest")
}

func TestALeaveFadesOneFramePerVblankWithAMonotonicBlend(t *testing.T) {
	t.Parallel()
	const refresh = time.Second / 144
	for _, tc := range []struct {
		name   string
		theme  theme.Theme
		frames func() (least, most int)
	}{
		{"motion", theme.Default(), func() (int, int) {
			n := int(theme.LeaveFade / refresh)
			return n, n + 2
		}},
		{"reduced motion", *stillTheme(), func() (int, int) { return 1, 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clock := newFakeClock()
			r, err := theme.NewRenderer(tc.theme, nil)
			if err != nil {
				t.Fatal(err)
			}
			s := newScreen(pictureSize)
			s.vblank = true
			d := &daemon{
				cfg:      Config{RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: clock, Log: slog.New(slog.DiscardHandler)},
				display:  &fakeDisplay{screens: []Screen{s}},
				renderer: r,
				drawn:    map[Screen]drawnScreen{},
				state:    theme.State{Message: "Starting"},
				paused:   true,
				boot:     bootClock{started: clock.Now()},
			}
			if err := d.redraw(); err != nil {
				t.Fatal(err)
			}
			s.landed()
			target := lysPicture(t)
			distance := func() int {
				n := 0
				for i, b := range s.frame.Pix {
					n += max(int(b)-int(target[i]), int(target[i])-int(b))
				}
				return n
			}
			before := len(s.presents)
			last := distance()
			d.state = r.Leave(d.state)
			d.stepFade()
			if err := d.redraw(); err != nil {
				t.Fatal(err)
			}
			for vblanks := 0; d.state.Fading() || d.state != d.settled; vblanks++ {
				if vblanks > 2*int(theme.LeaveFade/refresh) {
					t.Fatalf("the leave still runs after %d vblanks", vblanks)
				}
				presented := len(s.presents)
				clock.advance(refresh / 2)
				d.stepFade()
				if d.state != d.settled && !s.Shown() {
					t.Fatal("the fade moved on while its last frame waited for its vblank")
				}
				clock.advance(refresh - refresh/2)
				s.landed()
				d.stepFade()
				if err := d.redraw(); err != nil {
					t.Fatal(err)
				}
				if n := len(s.presents) - presented; n > 1 {
					t.Fatalf("%d frames presented within one vblank", n)
				}
				now := distance()
				if now > last {
					t.Fatalf("vblank %d: the group moved away from the picture the leave lands on: %d from %d", vblanks, now, last)
				}
				last = now
			}
			s.landed()
			last = distance()
			least, most := tc.frames()
			if n := len(s.presents) - before; n < least || n > most {
				t.Errorf("the leave presented %d frames over %v at %v a vblank, want %d to %d", n, theme.LeaveFade, refresh, least, most)
			}
			if last != 0 {
				t.Errorf("the leave landed %d away from the shared picture", last)
			}
		})
	}
}
