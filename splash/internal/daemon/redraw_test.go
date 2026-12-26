package daemon

import (
	"context"
	"errors"
	"image"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/splash/internal/kms"
	"github.com/stubbedev/lys/splash/internal/theme"
)

type quietScreen struct {
	frame    kms.Frame
	frames   int
	presents int
}

func (s *quietScreen) Frame() kms.Frame {
	s.frames++
	return s.frame
}

func (s *quietScreen) Scale() int { return 1 }

func (s *quietScreen) Name() string { return "Virtual-1" }

func (s *quietScreen) Present(kms.Damage) error {
	s.presents++
	return nil
}

func (s *quietScreen) Shown() bool { return true }

func newQuietDaemon(t *testing.T, th theme.Theme) (*daemon, *quietScreen) {
	t.Helper()
	size := image.Pt(1920, 1080)
	s := &quietScreen{frame: kms.Frame{Pix: make([]byte, size.X*size.Y*kms.BytesPerPixel), Stride: size.X * kms.BytesPerPixel, Size: size}}
	r, err := theme.NewRenderer(th, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := &daemon{
		cfg:      Config{RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: SystemClock{}, Log: slog.New(slog.DiscardHandler)},
		display:  &fakeDisplay{screens: []Screen{s}},
		renderer: r,
		drawn:    map[Screen]drawnScreen{},
	}
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	return d, s
}

func TestARedrawAllocatesNothing(t *testing.T) {
	for _, throbber := range []theme.Throbber{theme.Spinner, theme.Dots} {
		th := theme.Default()
		th.Throbber = throbber
		d, _ := newQuietDaemon(t, th)
		step := func() {
			d.state.Phase = (d.state.Phase + 1) % theme.Frames
			if err := d.redraw(); err != nil {
				t.Fatal(err)
			}
		}
		for range theme.Frames {
			step()
		}
		if n := testbuild.AllocsPerRun(theme.Frames, step); n != 0 {
			t.Errorf("throbber %v: %v allocations per tick", throbber, n)
		}
		if n := testbuild.AllocsPerRun(100, func() {
			if err := d.redraw(); err != nil {
				t.Fatal(err)
			}
		}); n != 0 {
			t.Errorf("throbber %v: %v allocations per redraw of an unchanged state", throbber, n)
		}
	}
}

type flippingDisplay struct {
	fakeDisplay
	events  chan kms.Event
	handled chan struct{}
	changed atomic.Bool
}

func (d *flippingDisplay) Events() <-chan kms.Event { return d.events }

func (d *flippingDisplay) Handle(kms.Event) (bool, error) {
	d.handled <- struct{}{}
	return d.changed.Load(), nil
}

func TestAFlipDrawsNothing(t *testing.T) {
	size := image.Pt(320, 240)
	s := &quietScreen{frame: kms.Frame{Pix: make([]byte, size.X*size.Y*kms.BytesPerPixel), Stride: size.X * kms.BytesPerPixel, Size: size}}
	display := &flippingDisplay{events: make(chan kms.Event, 1), handled: make(chan struct{}, 1)}
	display.screens = []Screen{s}
	r, err := theme.NewRenderer(theme.Default(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d := &daemon{
		cfg:      Config{RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: SystemClock{}, Log: slog.New(slog.DiscardHandler)},
		display:  display,
		renderer: r,
		drawn:    map[Screen]drawnScreen{},
		inbox:    make(chan event, 1),
		done:     make(chan struct{}),
		paused:   true,
		frames:   schedule{timer: SystemClock{}.NewTimer()},
	}
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- d.loop(ctx) }()
	flip := func() {
		t.Helper()
		display.events <- kms.Event{}
		waittest.For(t, display.handled, "the loop to handle the event")
	}
	for range 100 {
		flip()
	}
	display.changed.Store(true)
	flip()
	cancel()
	waittest.For(t, done, "the loop to stop")
	if s.frames != 2 {
		t.Errorf("%d draws: the first frame, nothing for 100 flips and one for the change is 2", s.frames)
	}
}

type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	armed chan time.Duration
	c     chan time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1000, 0), armed: make(chan time.Duration, 1), c: make(chan time.Time, 1)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer() Timer { return c }

func (c *fakeClock) C() <-chan time.Time { return c.c }

func (c *fakeClock) Reset(d time.Duration) { c.armed <- d }

func (c *fakeClock) Stop() {}

func (*fakeClock) After(time.Duration) <-chan time.Time { return nil }

func (c *fakeClock) fire(t *testing.T) time.Duration {
	t.Helper()
	d := waittest.For(t, c.armed, "the loop to arm a timer")
	c.mu.Lock()
	c.now = c.now.Add(d)
	now := c.now
	c.mu.Unlock()
	c.c <- now
	return d
}

func TestTheLoopWakesOnlyForAPictureThatChanges(t *testing.T) {
	tests := []struct {
		name     string
		throbber theme.Throbber
		previous time.Duration
		wakes    int
	}{
		{"dots", theme.Dots, 0, 3},
		{"spinner", theme.Spinner, 0, theme.Frames},
		{"a bar with its next pixel turns away", theme.Dots, 1000 * turn, 1},
		{"a bar moving four pixels in the turn", theme.Spinner, 256 * turn / 4, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := theme.Default()
			th.Throbber = tc.throbber
			clock := newFakeClock()
			r, err := theme.NewRenderer(th, nil)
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
				boot:     bootClock{started: clock.Now(), previous: tc.previous},
			}
			d.estimate(clock.Now())
			if err := d.redraw(); err != nil {
				t.Fatal(err)
			}
			first := s.presents
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- d.loop(ctx) }()
			wakes := 0
			for elapsed := time.Duration(0); elapsed < turn; wakes++ {
				elapsed += clock.fire(t)
			}
			<-clock.armed
			cancel()
			waittest.For(t, done, "the loop to stop")
			if wakes != tc.wakes {
				t.Errorf("%d wakes in a turn, want %d", wakes, tc.wakes)
			}
			if got := s.presents - first; got != wakes {
				t.Errorf("%d presents for %d wakes: a wake without a new picture is wasted", got, wakes)
			}
		})
	}
}

type failingScreen struct {
	quietScreen
	err error
}

func (s *failingScreen) Present(kms.Damage) error {
	s.presents++
	return s.err
}

type countingHandler struct {
	slog.Handler
	records *atomic.Int32
}

func (countingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h countingHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn {
		h.records.Add(1)
	}
	return nil
}

func TestAFailingScreenBacksOffAndLogsOnce(t *testing.T) {
	for name, paused := range map[string]bool{"animating": false, "still": true} {
		t.Run(name, func(t *testing.T) {
			th := theme.Default()
			clock := newFakeClock()
			r, err := theme.NewRenderer(th, nil)
			if err != nil {
				t.Fatal(err)
			}
			size := image.Pt(320, 240)
			logo, err := theme.RasterizeLogo(1, r.LogoColor())
			if err != nil {
				t.Fatal(err)
			}
			r.AddLogo(logo)
			s := &failingScreen{err: errors.New("commit refused")}
			s.frame = kms.Frame{Pix: make([]byte, size.X*size.Y*kms.BytesPerPixel), Stride: size.X * kms.BytesPerPixel, Size: size}
			var records atomic.Int32
			d := &daemon{
				cfg:      Config{RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: clock, Log: slog.New(countingHandler{slog.DiscardHandler, &records})},
				display:  &fakeDisplay{screens: []Screen{s}},
				renderer: r,
				drawn:    map[Screen]drawnScreen{},
				inbox:    make(chan event, 1),
				done:     make(chan struct{}),
				paused:   paused,
				frames:   schedule{timer: clock},
				boot:     bootClock{started: clock.Now()},
			}
			d.stale = true
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- d.loop(ctx) }()
			d.post(event{previous: &previousBoot{err: errors.New("first event")}})
			const minute = time.Minute
			for elapsed := time.Duration(0); elapsed < minute; {
				elapsed += clock.fire(t)
			}
			cancel()
			waittest.For(t, done, "the loop to stop")
			if got := records.Load(); got != 2 {
				t.Errorf("%d log records in a minute of failing commits, want the failure once beside the first event", got)
			}
			wantAtMost := 7 + int(minute/lastPresentRetry)
			if s.presents > wantAtMost || s.presents < int(minute/lastPresentRetry) {
				t.Errorf("%d commits tried in a minute, want about one per %v and at most %d", s.presents, lastPresentRetry, wantAtMost)
			}
		})
	}
}

func TestAFrameBackOffEndsWhenAPresentSucceeds(t *testing.T) {
	d, s := newQuietDaemon(t, theme.Default())
	failing := &failingScreen{err: errors.New("commit refused")}
	failing.frame = s.frame
	clock := newFakeClock()
	d.cfg.Clock = clock
	d.display = &fakeDisplay{screens: []Screen{failing}}
	if err := d.redraw(); err == nil {
		t.Fatal("the first failure was not reported")
	}
	first := failing.presents
	if d.frames.retryAt.IsZero() {
		t.Fatal("a failing screen has no retry")
	}
	if err := d.redraw(); err != nil || failing.presents != first {
		t.Errorf("before its retry: %v, %d presents after %d", err, failing.presents, first)
	}
	clock.mu.Lock()
	clock.now = d.frames.retryAt
	clock.mu.Unlock()
	if err := d.redraw(); err != nil || failing.presents != first+1 {
		t.Errorf("a repeated failure: %v, %d presents after %d", err, failing.presents, first)
	}
	clock.mu.Lock()
	clock.now = d.frames.retryAt
	clock.mu.Unlock()
	failing.err = nil
	if err := d.redraw(); err != nil || failing.presents != first+2 {
		t.Errorf("the retry that works: %v, %d presents after %d", err, failing.presents, first)
	}
	if !d.frames.retryAt.IsZero() {
		t.Error("a screen that works still has a retry")
	}
	if err := d.redraw(); err != nil || failing.presents != first+2 {
		t.Errorf("an unchanged state after recovering: %v, %d presents", err, failing.presents)
	}
}

type scaledScreen struct {
	quietScreen
	scale int
}

func (s *scaledScreen) Scale() int { return s.scale }

func TestALogoIsRasterizedOffTheLoopAndTheScreenWaitsForIt(t *testing.T) {
	size := image.Pt(1920, 1080)
	frame := func() kms.Frame {
		return kms.Frame{Pix: make([]byte, size.X*size.Y*kms.BytesPerPixel), Stride: size.X * kms.BytesPerPixel, Size: size}
	}
	first := &quietScreen{frame: frame()}
	later := &scaledScreen{scale: 2}
	later.frame = frame()
	display := &fakeDisplay{screens: []Screen{first}}
	r, err := theme.NewRenderer(theme.Default(), nil)
	if err != nil {
		t.Fatal(err)
	}
	loop := testbuild.GoroutineID()
	var onLoop atomic.Int32
	entered, release := make(chan struct{}, 1), make(chan struct{})
	clock := newFakeClock()
	d := &daemon{
		cfg: Config{Clock: clock, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Log: slog.New(slog.DiscardHandler), RasterizeLogo: func(scale int, c render.Color) (*theme.LogoRaster, error) {
			if testbuild.GoroutineID() == loop {
				onLoop.Add(1)
			}
			entered <- struct{}{}
			<-release
			return theme.RasterizeLogo(scale, c)
		}},
		display:  display,
		renderer: r,
		drawn:    map[Screen]drawnScreen{},
		inbox:    make(chan event, 4),
		done:     make(chan struct{}),
		frames:   schedule{timer: clock},
		boot:     bootClock{started: clock.Now()},
		logos:    logoRequests{looping: true, asked: map[int]bool{}},
	}
	logo, err := theme.RasterizeLogo(1, r.LogoColor())
	if err != nil {
		t.Fatal(err)
	}
	r.AddLogo(logo)
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	display.screens = []Screen{first, later}
	d.stale = true
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, entered, "the logo to be rasterized")
	if later.presents != 0 {
		t.Errorf("a screen presented %d frames without its logo", later.presents)
	}
	before := first.presents
	for range 3 {
		d.state.Phase++
		if err := d.redraw(); err != nil {
			t.Fatal(err)
		}
	}
	if got := first.presents - before; got != 3 {
		t.Errorf("the screen with a logo presented %d frames while another waited, want 3", got)
	}
	close(release)
	if err := d.logoRasterized(waittest.For(t, d.inbox, "the logo to arrive").logo); err != nil {
		t.Fatal(err)
	}
	if err := d.redraw(); err != nil {
		t.Fatal(err)
	}
	if later.presents != 1 {
		t.Errorf("the screen presented %d frames once its logo came, want 1", later.presents)
	}
	if got := onLoop.Load(); got != 0 {
		t.Errorf("%d rasters on the loop's goroutine", got)
	}
	close(d.done)
}
