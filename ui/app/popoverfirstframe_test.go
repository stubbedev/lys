package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

type configuredLater struct {
	fakePopSurface
	configured bool
	closes     int
	seals      int
	onClosed   func()
}

func (s *configuredLater) EnsureUsable() error {
	if !s.configured {
		return errors.New("popup: not configured yet")
	}
	return nil
}

func (s *configuredLater) SealInput() { s.seals++ }

func (s *configuredLater) Close() {
	s.closes++
	s.destroyed = true
	if s.onClosed != nil {
		s.onClosed()
	}
}

type framePainter struct {
	fakePopPainter
	surf    *configuredLater
	commits int
	record  func()
}

func (f *framePainter) Pass(time.Time) (bool, error) {
	if f.surf.destroyed || f.surf.EnsureUsable() != nil {
		return true, nil
	}
	f.commits++
	if f.record != nil {
		f.record()
	}
	return true, nil
}

func (f *framePainter) Shown() bool { return f.commits > 0 }

type popoverFrameRig struct {
	t       *testing.T
	a       *Application
	op      *openPopover
	surf    *configuredLater
	painter *framePainter
	held    heldAnswers
	closed  int
	now     time.Time
}

func newPopoverFrameRig(t *testing.T, content widget.Widget) *popoverFrameRig {
	t.Helper()
	r := &popoverFrameRig{t: t, now: time.Unix(1000, 0)}
	r.surf = &configuredLater{}
	root := &popoverKeyRoot{onDismiss: func() {}, content: content}
	r.painter = &framePainter{root: root, surf: r.surf}
	r.op = &openPopover{
		host: &fakeHost{w: 100, h: 100}, pop: r.surf, painter: r.painter,
		router: &widget.Router{Root: root}, keyRoot: root,
		popover: &Popover{}, detach: func() {}, unanchor: func() {},
	}
	r.op.fireClosed = func() {
		if r.op.popover.settle() {
			r.closed++
		}
	}
	r.surf.onClosed = r.op.fireClosed
	r.a = NewTestApplication(t, wlsession.Unconnected(), pinnedClock(func() time.Time { return r.now }))
	t.Cleanup(widget.SetInvoker(r.held.add))
	r.a.openPopovers = []*openPopover{r.op}
	return r
}

func (r *popoverFrameRig) pass(after time.Duration) {
	r.t.Helper()
	r.now = r.now.Add(after)
	r.a.anim.Tick(r.now)
	if err := r.a.drivePopovers(r.now); err != nil {
		r.t.Fatalf("drive popovers: %v", err)
	}
	widget.AttachAnimations(r.a.anim)
}

func (r *popoverFrameRig) answer() {
	for _, fn := range r.held.takeAll() {
		fn()
	}
}

// anchoredIconContent is a popover's content, around a card holding an
// icon not yet decoded, style-anchored to a widget of a window whose
// scale is known.
func anchoredIconContent(t *testing.T, around func(card widget.Widget) widget.Widget) (content, window widget.Widget) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "eye.svg")
	if err := os.WriteFile(path, []byte(scaleTestSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	bar := widget.NewBox(widget.Column, 0, 0)
	anchor := widget.NewBox(widget.Column, 0, 0)
	bar.Append(anchor, false)
	widget.SetStyleRoot(bar)
	widget.SetDeviceScale(bar, render.DeviceScale{Num: 120, Denom: 120})
	widget.SizeWithin(bar, widget.Size{W: 100, H: 20})
	bar.Arrange(render.Rect{W: 100, H: 20})
	card := widget.NewBox(widget.Column, 0, 0)
	card.Append(widget.NewThemeIcon(path, 16), false)
	content = around(card)
	widget.SetStyleAnchor(content, anchor)
	return content, bar
}

func bare(card widget.Widget) widget.Widget { return card }

// newIconPopoverRig opens a popover on anchoredIconContent as
// OpenPopover does, measured and arranged for its gutter before it
// learns its scale, the icon's decode held.
func newIconPopoverRig(t *testing.T, around func(card widget.Widget) widget.Widget) (r *popoverFrameRig, shownWithIcon *[]bool) {
	t.Helper()
	content, window := anchoredIconContent(t, around)
	r = newPopoverFrameRig(t, content)
	frames := []bool{}
	r.painter.record = func() {
		data := make([]byte, render.Stride(16)*16)
		cv := render.NewScaled(data, render.Stride(16), 16, 16, render.DeviceScale{Num: 120, Denom: 120})
		widget.SizeWithin(r.op.keyRoot, widget.Size{W: 16, H: 16})
		r.op.keyRoot.Arrange(render.Rect{W: 16, H: 16})
		r.op.keyRoot.Paint(cv)
		frames = append(frames, render.ColorFromBytes(data[8*render.Stride(16)+8*4:]) == render.RGB(0, 0xff, 0))
	}
	cfg := PopoverConfig{Content: content}
	popoverGutter(&surfx.Profile{}, cfg, widget.SizeWithinAsChild(content, widget.Size{W: 100, H: 100}))
	widget.SetDeviceScale(content, render.DeviceScale{Num: 120, Denom: 120})
	widget.WaitAssetLoads()
	if r.held.len() == 0 {
		t.Fatal("the popover's content asked for no icon before its first frame")
	}
	if owed := widget.TreeAssetsOwed(window); owed != 0 {
		t.Errorf("the window the popover opens from owes %d of the popover's icons, want none", owed)
	}
	r.surf.configured = true
	return r, &frames
}

func TestAPopoversFirstFrameWaitsForTheIconsItsContentAskedFor(t *testing.T) {
	r, frames := newIconPopoverRig(t, bare)
	r.pass(0)
	if r.painter.commits != 0 {
		t.Fatalf("the popover committed %d frame(s) while its icon was still owed", r.painter.commits)
	}
	if at, ok := r.op.firstFrameDeadline(); !ok || !at.Equal(r.now.Add(widget.AssetStall)) {
		t.Errorf("the held first frame wakes the loop at %v (%v), want %v", at, ok, r.now.Add(widget.AssetStall))
	}
	r.answer()
	r.pass(10 * time.Millisecond)
	r.pass(10 * time.Millisecond)
	if r.painter.commits == 0 {
		t.Fatal("no frame once the icon landed")
	}
	for i, withIcon := range *frames {
		if !withIcon {
			t.Errorf("committed frame %d shows the popover without its icon", i)
		}
	}
}

func TestAnIconThatNeverDecodesHoldsThePopoverOnlyToItsBound(t *testing.T) {
	r, _ := newIconPopoverRig(t, bare)
	r.pass(0)
	r.pass(widget.AssetStall - time.Millisecond)
	if r.painter.commits != 0 {
		t.Fatalf("%d commits inside the bound with the icon still owed", r.painter.commits)
	}
	r.pass(2 * time.Millisecond)
	if r.painter.commits != 1 {
		t.Errorf("%d commits past the bound, want the first frame without the icon", r.painter.commits)
	}
	if _, ok := r.op.firstFrameDeadline(); ok {
		t.Error("a shown popover still holds a first-frame deadline")
	}
}
