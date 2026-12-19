package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type fakePlane struct {
	state     planeState
	mapped    bool
	sends     []string
	commits   []planeState
	destroyed bool
}

func (p *fakePlane) Map() error {
	p.mapped = true
	p.sends = append(p.sends, "map")
	return nil
}

func (p *fakePlane) Unmap() error {
	p.mapped = false
	p.sends = append(p.sends, "unmap")
	return nil
}

func (p *fakePlane) Move(x, y int) error {
	p.state.at.X, p.state.at.Y = x, y
	p.sends = append(p.sends, "move")
	return nil
}

func (p *fakePlane) Resize(w, h int) error {
	p.state.at.W, p.state.at.H = w, h
	p.sends = append(p.sends, "resize")
	return nil
}

func (p *fakePlane) SetShape(rects []render.Rect) error {
	p.state.shape = slices.Clone(rects)
	p.sends = append(p.sends, "shape")
	return nil
}

func (p *fakePlane) SetAlpha(alpha float64) error {
	p.state.alpha = alpha
	p.sends = append(p.sends, "alpha")
	return nil
}

func (p *fakePlane) Commit() error {
	if p.mapped {
		p.commits = append(p.commits, p.state)
	}
	p.sends = append(p.sends, "commit")
	return nil
}

func (p *fakePlane) Destroy() error {
	p.destroyed = true
	return nil
}

func (p *fakePlane) global() []render.Rect {
	out := make([]render.Rect, len(p.state.shape))
	for i, r := range p.state.shape {
		out[i] = render.Rect{X: r.X + p.state.at.X, Y: r.Y + p.state.at.Y, W: r.W, H: r.H}
	}
	return out
}

type frostHarness struct {
	*paintHarness
	static  *widget.Box
	cards   []*widget.Box
	revs    []*widget.Revealer
	planes  []*fakePlane
	advance func(time.Duration)
}

const frostFade = 160 * time.Millisecond

func newFrostHarness(t *testing.T, glass bool, cards int) *frostHarness {
	t.Helper()
	clock := time.Unix(1750000000, 0)
	root := widget.NewBox(widget.Column, 8, 0)
	fh := &frostHarness{static: frostCard(true)}
	root.Append(fh.static, false)
	for range cards {
		c := frostCard(glass)
		rev := widget.NewRevealer(c)
		rev.SetDuration(0)
		rev.SetRevealed(true)
		rev.SetDuration(frostFade)
		root.Append(rev, false)
		fh.cards, fh.revs = append(fh.cards, c), append(fh.revs, rev)
	}
	fh.paintHarness = newPaintHarness(root, 200, 60+70*cards)
	fh.pinClock(func() time.Time { return clock })
	fh.advance = func(d time.Duration) {
		clock = clock.Add(d)
		fh.wnd.anim.Tick(clock)
	}
	fh.surf.blurOffered = true
	fh.wnd.cfg.blur = true
	fh.wnd.frost.open = func() (frostPlane, error) {
		p := &fakePlane{state: planeState{alpha: 1}}
		fh.planes = append(fh.planes, p)
		return p, nil
	}
	fh.frame()
	return fh
}

func frostCard(glass bool) *widget.Box {
	c := widget.NewBox(widget.Column, 0, 0)
	if glass {
		c.AddClass(css.BlurBehind)
	}
	c.SetInlineStyle("border-radius: 10px; background-color: transparent; border-width: 0; box-shadow: none;")
	c.Append(widget.NewSpacer(160, 50), false)
	return c
}

func glassOf(ws ...widget.Widget) []render.Rect {
	var out []render.Rect
	for _, w := range ws {
		out = append(out, render.RoundedRectRegion(widget.ShownRect(w), widget.CornerRadii(w))...)
	}
	return out
}

func (h *frostHarness) region() []render.Rect { return h.surf.blur[len(h.surf.blur)-1] }

func TestAFadingCardsFrostFadesOnAPlaneOfItsOwn(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	if !slices.Equal(h.region(), glassOf(h.static, h.cards[0])) {
		t.Fatalf("at rest the region is %v, want both cards", h.region())
	}
	if len(h.planes) != 0 {
		t.Fatalf("a card at rest opened %d planes", len(h.planes))
	}
	h.revs[0].SetRevealed(false)
	frames := 0
	for h.revs[0].Progress() > 0 {
		h.advance(10 * time.Millisecond)
		h.frame()
		frames++
		if h.revs[0].Progress() == 0 {
			break
		}
		if !slices.Equal(h.region(), glassOf(h.static)) {
			t.Fatalf("frame %d: the window's region %v still holds the fading card", frames, h.region())
		}
		if len(h.planes) != 1 || !h.planes[0].mapped {
			t.Fatalf("frame %d: %d planes, want the fading card's one mapped", frames, len(h.planes))
		}
		p := h.planes[0]
		if want := h.revs[0].Progress(); p.state.alpha != want {
			t.Errorf("frame %d: the plane's alpha %v, want the card's %v", frames, p.state.alpha, want)
		}
		if !slices.Equal(p.global(), glassOf(h.cards[0])) {
			t.Errorf("frame %d: the plane blurs %v, want the card's shape %v", frames, p.global(), glassOf(h.cards[0]))
		}
		if last := p.commits[len(p.commits)-1]; last.alpha != p.state.alpha {
			t.Errorf("frame %d: the alpha went out without a commit", frames)
		}
		if !h.wnd.stateOwed && len(h.surf.shown) == 0 {
			t.Errorf("frame %d: the plane changed and the window owes no commit", frames)
		}
	}
	if frames < 10 {
		t.Fatalf("the fade took %d frames; the test proves no frame-by-frame alpha", frames)
	}
	if h.planes[0].mapped {
		t.Error("the plane still shows after the card hid")
	}
	if !slices.Equal(h.region(), glassOf(h.static)) {
		t.Errorf("after the fade the region is %v, want the static card alone", h.region())
	}
	alphas := make([]float64, 0, len(h.planes[0].commits))
	for _, c := range h.planes[0].commits {
		alphas = append(alphas, c.alpha)
	}
	if !slices.IsSortedFunc(alphas, func(a, b float64) int { return -compareFloat(a, b) }) || alphas[0] >= 1 {
		t.Errorf("the plane's alphas %v do not fall from below 1", alphas)
	}
}

func compareFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func TestAFadeFrameSendsTheAlphaAlone(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	h.revs[0].SetRevealed(false)
	h.advance(10 * time.Millisecond)
	h.frame()
	p := h.planes[0]
	p.sends = nil
	walks := widget.BackdropWalks()
	h.advance(10 * time.Millisecond)
	h.frame()
	if want := []string{"alpha", "commit"}; !slices.Equal(p.sends, want) {
		t.Errorf("a fade frame sent %v, want %v", p.sends, want)
	}
	if got := widget.BackdropWalks() - walks; got != 0 {
		t.Errorf("a fade frame walked the tree %d times, want none", got)
	}
}

func TestAFadeInHandsTheFrostBackAtFullStrength(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	h.revs[0].SetDuration(0)
	h.revs[0].SetRevealed(false)
	h.revs[0].SetDuration(frostFade)
	h.frame()
	h.revs[0].SetRevealed(true)
	for h.revs[0].Progress() < 1 {
		h.advance(10 * time.Millisecond)
		h.frame()
	}
	if len(h.planes) != 1 || h.planes[0].mapped {
		t.Fatalf("after the fade in %d planes, mapped %v; want one, unmapped", len(h.planes), len(h.planes) == 1 && h.planes[0].mapped)
	}
	if !slices.Equal(h.region(), glassOf(h.static, h.cards[0])) {
		t.Errorf("after the fade in the region is %v, want both cards", h.region())
	}
}

func TestAFrostPlaneFadesWithTheWindow(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	h.wnd.win = &Window{}
	h.wnd.win.opacity.setApp(0.5)
	h.revs[0].SetRevealed(false)
	h.advance(80 * time.Millisecond)
	h.frame()
	if got, want := h.planes[0].state.alpha, h.revs[0].Progress()*0.5; got != want {
		t.Errorf("the plane's alpha %v, want the card's times the window's, %v", got, want)
	}
}

func TestFrostThatDoesNotFadeApart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		glass bool
		open  bool
	}{
		{name: "unblurred card", glass: false, open: true},
		{name: "no alpha modifier", glass: true, open: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newFrostHarness(t, tc.glass, 1)
			if !tc.open {
				h.wnd.frost.open = nil
			}
			want := glassOf(h.static)
			if tc.glass {
				want = glassOf(h.static, h.cards[0])
			}
			h.revs[0].SetRevealed(false)
			for h.revs[0].Progress() > 0 {
				h.advance(10 * time.Millisecond)
				h.frame()
				if h.revs[0].Progress() == 0 {
					break
				}
				if !slices.Equal(h.region(), want) {
					t.Fatalf("mid-fade the region is %v, want %v", h.region(), want)
				}
			}
			if len(h.planes) != 0 {
				t.Errorf("%d planes opened", len(h.planes))
			}
			if !slices.Equal(h.region(), glassOf(h.static)) {
				t.Errorf("the hidden card's frost stays: %v", h.region())
			}
		})
	}
}

func TestFadingFrostsPastTheCapStayInTheRegion(t *testing.T) {
	h := newFrostHarness(t, true, maxFadingFrosts+2)
	for _, r := range h.revs {
		r.SetRevealed(false)
	}
	h.advance(10 * time.Millisecond)
	h.frame()
	if len(h.planes) != maxFadingFrosts {
		t.Fatalf("%d planes for %d fading cards, want the cap %d", len(h.planes), len(h.revs), maxFadingFrosts)
	}
	rest := []widget.Widget{h.static}
	for _, c := range h.cards[maxFadingFrosts:] {
		rest = append(rest, c)
	}
	if !slices.Equal(h.region(), glassOf(rest...)) {
		t.Errorf("the region %v, want the static card and those past the cap", h.region())
	}
}

func TestAFrostPlaneThatFailsFailsTheFrame(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	refused := errors.New("refused")
	h.wnd.frost.open = func() (frostPlane, error) { return nil, refused }
	h.revs[0].SetRevealed(false)
	h.advance(10 * time.Millisecond)
	h.wnd.dirty = true
	if h.wnd.draw() || !errors.Is(h.wnd.drawErr, refused) {
		t.Errorf("draw went on past a refused plane: %v", h.wnd.drawErr)
	}
}

func TestClosingAWindowDestroysItsFrostPlanes(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	h.revs[0].SetRevealed(false)
	h.advance(10 * time.Millisecond)
	h.frame()
	if err := h.wnd.frost.close(); err != nil {
		t.Fatal(err)
	}
	if !h.planes[0].destroyed {
		t.Error("the plane outlived the window")
	}
}

func TestNoFrostPlaneOpensWhereTheCompositorDoesNotBlur(t *testing.T) {
	h := newFrostHarness(t, true, 1)
	h.surf.blurOffered = false
	h.revs[0].SetRevealed(false)
	h.advance(10 * time.Millisecond)
	h.frame()
	if len(h.planes) != 0 || h.wnd.blurActive() {
		t.Errorf("%d planes, blur active %v, where the compositor offers no blur", len(h.planes), h.wnd.blurActive())
	}
}
