package app

import (
	"fmt"
	"image"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	cardFadeSteps = 10
	cardFade      = 200 * time.Millisecond
	cardFadeSlack = 0.06
	// The pacer waits for vblanks it heard of near its clock: one held
	// past every presentation never waits.
	heldPastVblanks = time.Hour
	cardFrostWM     = "decoration:\n  blur:\n    enabled: true\n    size: 4\n    passes: 2\n    saturation: 1\n"
)

type cardStage struct {
	t        *testing.T
	a        *Application
	hw       *hostWindow
	clock    *atomic.Int64
	shots    *capture.Client
	fading   *widget.Revealer
	plain    *widget.Revealer
	at       [3]image.Point
	frosted  [3]float64
	presents chan float64
}

func stripes(cv *render.Canvas, r render.Rect) {
	cv.FillRect(r, render.RGB(0, 0, 0))
	for x := r.X + 1; x < r.X+r.W; x += 2 {
		cv.FillRect(render.Rect{X: x, Y: r.Y, W: 1, H: r.H}, render.RGB(0xff, 0xff, 0xff))
	}
}

func newCardStage(t *testing.T) *cardStage {
	t.Helper()
	lyswmtest.HeadlessWith(t, cardFrostWM)
	t.Setenv("LYS_UI_RENDERER", "cpu")
	sess, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	s := &cardStage{t: t, clock: new(atomic.Int64), presents: make(chan float64, 1)}
	s.clock.Store(time.Now().Add(heldPastVblanks).UnixNano())
	s.a = NewTestApplication(t, sess, pinnedClock(func() time.Time { return time.Unix(0, s.clock.Load()) }))
	out := sess.Outputs()[0]
	backdrop := widget.NewDrawingArea(1, 1)
	backdrop.OnDraw = stripes
	if _, err := s.a.NewLayer(LayerConfig{Output: out, Layer: LayerBackground, Anchor: AnchorTop | AnchorBottom | AnchorLeft | AnchorRight, Namespace: "lys-ui-cardfrost-backdrop", Root: backdrop, Background: render.RGB(0, 0, 0), OwnMotion: true}); err != nil {
		t.Fatal(err)
	}
	stack := widget.NewBox(widget.Column, 20, 0)
	static := frostCard(true)
	stack.Append(static, false)
	s.fading = widget.NewRevealer(frostCard(true))
	s.plain = widget.NewRevealer(frostCard(false))
	for _, r := range []*widget.Revealer{s.fading, s.plain} {
		r.SetDuration(0)
		r.SetRevealed(true)
		r.SetDuration(cardFade)
		stack.Append(r, false)
	}
	cards, err := s.a.NewLayer(LayerConfig{Output: out, Layer: LayerOverlay, Anchor: AnchorTop | AnchorLeft, Width: 240, Height: 260, Namespace: "lys-ui-cardfrost-stack", Root: stack, BackgroundBlur: true, OwnMotion: true})
	if err != nil {
		t.Fatal(err)
	}
	s.hw = s.a.hostWindowOf(cards)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.a.Run()
	}()
	t.Cleanup(func() {
		s.a.Invoke(s.a.Quit)
		waittest.For(t, done, "the application to quit")
	})
	if s.shots, err = capture.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.shots.Close() })
	laid := make(chan [3]render.Rect, 1)
	wltest.Eventually(t, "the cards laid out", func() error {
		s.a.Invoke(func() { laid <- [3]render.Rect{static.Bounds(), s.fading.Bounds(), s.plain.Bounds()} })
		for i, b := range waittest.For(t, laid, "the cards' bounds") {
			if b.Empty() {
				return fmt.Errorf("card %d has no bounds yet", i)
			}
			s.at[i] = image.Pt(b.X+b.W/2, b.Y+b.H/2)
		}
		return nil
	})
	wltest.Eventually(t, "the cards frosted", func() error {
		img, err := s.shoot()
		if err != nil {
			return err
		}
		for i, at := range s.at[:2] {
			v := float64(img.RGBAAt(at.X, at.Y).R)
			if v < 0x30 || v > 0xd0 {
				return fmt.Errorf("card %d at %v shows %#x, not frost", i, at, int(v))
			}
			s.frosted[i] = v
		}
		s.frosted[2] = s.frosted[0]
		return nil
	})
	return s
}

func (s *cardStage) shoot() (*image.RGBA, error) {
	f, err := s.shots.CaptureOutput(s.shots.Outputs()[0], capture.Options{})
	if err != nil {
		return nil, err
	}
	return f.Image()
}

func sharpAt(at image.Point) float64 {
	if at.X%2 == 1 {
		return 0xff
	}
	return 0
}

func (s *cardStage) share(img *image.RGBA, i int) float64 {
	at := s.at[i]
	sharp := sharpAt(at)
	return (float64(img.RGBAAt(at.X, at.Y).R) - sharp) / (s.frosted[i] - sharp)
}

func (s *cardStage) frameAt(d time.Duration, start int64) (float64, *image.RGBA) {
	s.t.Helper()
	s.clock.Store(start + int64(d))
	s.a.Invoke(func() {
		s.hw.whenNextPresented(func() { s.presents <- s.fading.Progress() })
		s.fading.Invalidate()
		s.hw.dirty = true
	})
	p := waittest.For(s.t, s.presents, "the frame presented")
	img, err := s.shoot()
	if err != nil {
		s.t.Fatal(err)
	}
	return p, img
}

func TestAFadingCardsFrostFollowsItsAlphaOnLysWM(t *testing.T) {
	wltest.Require(t)
	s := newCardStage(t)
	start := s.clock.Load()
	s.a.Invoke(func() {
		s.fading.SetRevealed(false)
		s.plain.SetRevealed(false)
	})
	last := 1.0
	for i := range cardFadeSteps + 1 {
		p, img := s.frameAt(time.Duration(i)*cardFade/cardFadeSteps, start)
		got := s.share(img, 1)
		if math.Abs(got-p) > cardFadeSlack {
			t.Errorf("step %d: the fading card shows %.2f of its frost, want its alpha %.2f", i, got, p)
		}
		if math.Abs(got-last) > 1.0/cardFadeSteps+cardFadeSlack {
			t.Errorf("step %d: the frost stepped from %.2f to %.2f", i, last, got)
		}
		last = got
		if still := s.share(img, 0); math.Abs(still-1) > cardFadeSlack {
			t.Errorf("step %d: the card that does not fade shows %.2f of its frost, want all of it", i, still)
		}
		if bare := s.share(img, 2); math.Abs(bare) > cardFadeSlack {
			t.Errorf("step %d: the unblurred card shows %.2f frost, want none", i, bare)
		}
	}
	if last > cardFadeSlack {
		t.Errorf("the hidden card keeps %.2f of its frost", last)
	}
	showing := make(chan bool, 1)
	s.a.Invoke(func() { showing <- s.hw.frost.showing() })
	if waittest.For(t, showing, "the frost planes") {
		t.Error("a frost plane still shows after the fade")
	}
}
