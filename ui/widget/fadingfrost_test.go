package widget

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget/css"
)

type frostStack struct {
	root   *Box
	static *Box
	cards  []*Box
	revs   []*Revealer
	clock  *animClock
}

func newFrostStack(t *testing.T, tr RevealTransition, glass bool, n int) *frostStack {
	t.Helper()
	s := &frostStack{clock: pinAnimClock(t), static: NewBox(Column, 0, 0)}
	s.static.AddClass(css.BlurBehind)
	s.static.SetSizeRequest(100, 40)
	s.root = NewBox(Column, 0, 0).Append(s.static, false)
	for range n {
		c := NewBox(Column, 0, 0)
		if glass {
			c.AddClass(css.BlurBehind)
		}
		c.SetSizeRequest(100, 40)
		r := NewRevealer(c)
		r.SetTransition(tr)
		r.SetRevealed(true)
		r.Finish()
		s.root.Append(r, false)
		s.cards, s.revs = append(s.cards, c), append(s.revs, r)
	}
	s.clock.host(t, s.root)
	s.layout()
	return s
}

func roundedOf(ws ...Widget) []render.Rect {
	var out []render.Rect
	for _, w := range ws {
		out = append(out, render.RoundedRectRegion(ShownRect(w), CornerRadii(w))...)
	}
	return out
}

func (s *frostStack) layout() {
	SizeWithin(s.root, Size{W: 100, H: 400})
	s.root.Arrange(render.Rect{W: 100, H: 400})
}

func TestBackdropLayersSplitsOffAFadingRevealer(t *testing.T) {
	for _, tr := range []RevealTransition{RevealFade, RevealGenie, RevealZoom} {
		t.Run(fmt.Sprint(tr), func(t *testing.T) {
			s := newFrostStack(t, tr, true, 1)
			rest, fading := BackdropLayers(s.root, 1)
			if want := roundedOf(s.static, s.cards[0]); !slices.Equal(rest, want) || len(fading) != 0 {
				t.Fatalf("at rest: %v and %d fading, want %v and none", rest, len(fading), want)
			}
			s.revs[0].SetRevealed(false)
			advance(s.clock, 50*time.Millisecond)
			rest, fading = BackdropLayers(s.root, 1)
			if want := roundedOf(s.static); !slices.Equal(rest, want) {
				t.Errorf("mid-fade the rest is %v, want the static card %v", rest, want)
			}
			if len(fading) != 1 {
				t.Fatalf("%d fading frosts, want 1", len(fading))
			}
			m, alpha, _ := s.revs[0].transform(s.revs[0].bounds)
			if fading[0].Alpha != alpha || alpha <= 0 || alpha >= 1 {
				t.Errorf("the frost's alpha %v, want the paint's %v, mid-way", fading[0].Alpha, alpha)
			}
			if want := m.MapRegion(roundedOf(s.cards[0])); !slices.Equal(fading[0].Shape, want) {
				t.Errorf("the frost's shape %v, want the card where the frame draws it %v", fading[0].Shape, want)
			}
			s.revs[0].Finish()
			rest, fading = BackdropLayers(s.root, 1)
			if want := roundedOf(s.static); !slices.Equal(rest, want) || len(fading) != 0 {
				t.Errorf("hidden: %v and %d fading, want %v and none", rest, len(fading), want)
			}
		})
	}
}

func TestBackdropLayersKeepsWhatDoesNotFadeApart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tr    RevealTransition
		glass bool
		apart int
	}{
		{name: "a slide", tr: RevealSlideDown, glass: true, apart: 1},
		{name: "no glass", tr: RevealFade, glass: false, apart: 1},
		{name: "no room apart", tr: RevealFade, glass: true, apart: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newFrostStack(t, tc.tr, tc.glass, 1)
			s.revs[0].SetRevealed(false)
			advance(s.clock, 50*time.Millisecond)
			rest, fading := BackdropLayers(s.root, tc.apart)
			if len(fading) != 0 {
				t.Errorf("%d fading frosts, want none", len(fading))
			}
			want := roundedOf(s.static)
			if tc.glass {
				want = roundedOf(s.static, s.cards[0])
			}
			if !slices.Equal(rest, want) {
				t.Errorf("the rest %v, want %v", rest, want)
			}
		})
	}
}

func TestBackdropLayersFadesNoMoreThanAskedApart(t *testing.T) {
	s := newFrostStack(t, RevealFade, true, 3)
	for _, r := range s.revs {
		r.SetRevealed(false)
	}
	advance(s.clock, 50*time.Millisecond)
	rest, fading := BackdropLayers(s.root, 2)
	if len(fading) != 2 {
		t.Fatalf("%d fading frosts, want 2", len(fading))
	}
	if want := roundedOf(s.static, s.cards[2]); !slices.Equal(rest, want) {
		t.Errorf("the rest %v, want the static card and the third %v", rest, want)
	}
}

func TestATreeWhoseGlassAllFadesApartIsNotBlurredWhole(t *testing.T) {
	s := newFrostStack(t, RevealFade, true, 1)
	s.static.RemoveClass(css.BlurBehind)
	s.layout()
	s.revs[0].SetRevealed(false)
	advance(s.clock, 50*time.Millisecond)
	rest, fading := BackdropLayers(s.root, 1)
	if len(rest) != 0 || len(fading) != 1 {
		t.Errorf("rest %v and %d fading, want no rest and the card's frost", rest, len(fading))
	}
}

func TestAFadeFrameReadsItsFrostWithoutAWalk(t *testing.T) {
	s := newFrostStack(t, RevealFade, true, 1)
	s.revs[0].SetDuration(time.Second)
	s.revs[0].SetRevealed(false)
	advance(s.clock, 20*time.Millisecond)
	BackdropLayers(s.root, 1)
	walks := BackdropWalks()
	var alphas []float64
	for range 10 {
		advance(s.clock, 20*time.Millisecond)
		_, fading := BackdropLayers(s.root, 1)
		alphas = append(alphas, fading[0].Alpha)
	}
	if got := BackdropWalks() - walks; got != 0 {
		t.Errorf("%d walks across fade frames, want none", got)
	}
	if len(slices.Compact(slices.Clone(alphas))) != len(alphas) {
		t.Errorf("the alpha stood still across frames: %v", alphas)
	}
	t.Run("allocations", func(t *testing.T) {
		testbuild.SkipAllocBudget(t)
		if allocs := testbuild.AllocsPerRun(50, func() { BackdropLayers(s.root, 1) }); allocs > 0 {
			t.Errorf("a fade frame's layers allocate %v", allocs)
		}
	})
}
