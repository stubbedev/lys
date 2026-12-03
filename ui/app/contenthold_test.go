package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/animclock"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// The card a surface that is already on screen gains: a plate with its
// own colour and an icon in it, so a frame that shows the plate without
// the icon is a card that painted before its icons decoded.
var (
	cardPlate = render.RGB(0xd0, 0x30, 0x20)
	cardIcon  = render.RGB(0, 0xff, 0)
)

// cardCentre is the x of the card's icon, centred in the 64px window the
// plate fills.
const cardCentre = 32

type contentHoldRig struct {
	t    *testing.T
	a    *Application
	h    *paintHarness
	root *widget.Box
	held heldAnswers
	seen int
	rev  *widget.Revealer
	now  time.Time
}

// newContentHoldRig is a window past its first frame on the fake
// compositor, its tree hosted and its scale known, the icon decodes it
// asks for held.
func newContentHoldRig(t *testing.T) *contentHoldRig {
	t.Helper()
	r := &contentHoldRig{t: t, now: time.Unix(1750000000, 0)}
	t.Cleanup(animclock.SetClock(func() time.Time { return r.now }))
	r.root = widget.NewBox(widget.Column, 0, 0)
	r.h = newPaintHarness(r.root, 64, 48)
	r.a = NewTestApplication(t, &wlsession.Session{})
	r.a.step = func() error { return nil }
	r.a.wake = func(time.Duration) {}
	r.a.arm = func(time.Time) {}
	r.h.wnd.anim = &r.a.anim
	r.a.windows = []*hostWindow{r.h.wnd}
	t.Cleanup(widget.SetInvoker(r.held.add))
	r.h.wnd.rescale(120)
	r.tick(0)
	if r.h.surf.commits != 1 {
		t.Fatalf("an empty window made %d commits, want its first frame", r.h.surf.commits)
	}
	return r
}

func (r *contentHoldRig) tick(after time.Duration) {
	r.t.Helper()
	r.now = r.now.Add(after)
	if err := r.a.tick(r.a.step, r.now); err != nil {
		r.t.Fatalf("tick: %v", err)
	}
}

// addCard adds a card whose icon is still decoding to the shown window
// and asks for its reveal, as the popups window does as a notification
// arrives.
func (r *contentHoldRig) addCard() {
	r.t.Helper()
	path := filepath.Join(r.t.TempDir(), "eye.svg")
	if err := os.WriteFile(path, []byte(scaleTestSVG), 0o600); err != nil {
		r.t.Fatal(err)
	}
	card := widget.NewBox(widget.Column, 0, 0)
	card.SetSizeRequest(16, 16)
	card.SetInlineStyle("background-color: #d03020;")
	card.Append(widget.NewFileIcon(path, 16), false)
	r.rev = widget.NewRevealer(card)
	r.rev.SetTransition(widget.RevealNone)
	r.rev.SetDuration(0)
	r.root.Append(r.rev, false)
	r.rev.SetRevealed(true)
}

// frames is the colour at the card's centre in each frame committed
// since the last call: the plate, the icon over it, or neither.
func (r *contentHoldRig) frames() []render.Color {
	r.t.Helper()
	var out []render.Color
	for _, b := range r.h.surf.shown[r.seen:] {
		out = append(out, render.ColorFromBytes(b.Data[8*b.Stride+cardCentre*4:]))
	}
	r.seen = len(r.h.surf.shown)
	widget.WaitAssetLoads()
	return out
}

func TestACardAddedToAShownWindowWaitsForItsIcon(t *testing.T) {
	r := newContentHoldRig(t)
	r.a.Invoke(r.addCard)
	// The pass that lays the card out asks for its icon; the reveal holds
	// until the answer lands.
	r.tick(0)
	widget.WaitAssetLoads()
	if r.held.len() == 0 {
		t.Fatal("the card asked for no icon as it laid out")
	}
	for range 3 {
		r.tick(widget.AssetStall / 4)
	}
	for i, c := range r.frames() {
		if c == cardPlate {
			t.Fatalf("frame %d shows the card before its icon decoded", i)
		}
	}
	for _, fn := range r.held.takeAll() {
		fn()
	}
	// The wait's frame: the reveal shows the card it was held back from.
	r.tick(widget.AssetStall / 4)
	frames := r.frames()
	if len(frames) == 0 {
		t.Fatal("no frame once the card's icon landed")
	}
	if got := frames[len(frames)-1]; got != cardIcon {
		t.Errorf("the frame once the icon landed shows %v at the card's centre, want its icon", got)
	}
}

func TestACardsIconThatNeverDecodesDelaysItOnlyToItsBound(t *testing.T) {
	r := newContentHoldRig(t)
	r.a.Invoke(r.addCard)
	r.tick(0)
	start := r.now
	for r.now.Sub(start) < widget.AssetStall-time.Millisecond {
		r.tick(widget.AssetStall / 4)
	}
	for i, c := range r.frames() {
		if c == cardPlate {
			t.Fatalf("frame %d shows the card %v into the stall with its icon still owed", i, r.now.Sub(start))
		}
	}
	r.tick(2 * time.Millisecond)
	r.tick(widget.AssetStall / 4)
	frames := r.frames()
	if len(frames) == 0 {
		t.Fatalf("no frame %v into the wait, want the card at the hold's bound", r.now.Sub(start))
	}
	if got := frames[len(frames)-1]; got != cardPlate {
		t.Errorf("the frame past the bound shows %v at the card's centre, want the card without its icon", got)
	}
}
