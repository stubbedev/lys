package widget

import (
	"bytes"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

func TestSliderKeyboard(t *testing.T) {
	t.Run("arrows nudge by the step", func(t *testing.T) {
		s := NewSlider(0, 100, 5, 50)
		s.KeyAction(KeyRight, 0)
		if got := s.Value(); got != 55 {
			t.Errorf("after right = %v, want 55", got)
		}
		s.KeyAction(KeyLeft, 0)
		s.KeyAction(KeyLeft, 0)
		if got := s.Value(); got != 45 {
			t.Errorf("after lefts = %v, want 45", got)
		}
	})

	t.Run("home and end jump to the extremes", func(t *testing.T) {
		s := NewSlider(10, 20, 0, 15)
		s.KeyAction(KeyHome, 0)
		if got := s.Value(); got != 10 {
			t.Errorf("home = %v, want 10", got)
		}
		s.KeyAction(KeyEnd, 0)
		if got := s.Value(); got != 20 {
			t.Errorf("end = %v, want 20", got)
		}
	})

	t.Run("without a step a tenth of the range nudges", func(t *testing.T) {
		s := NewSlider(0, 100, 0, 50)
		s.KeyAction(KeyRight, 0)
		if got := s.Value(); got != 60 {
			t.Errorf("after right = %v, want 60", got)
		}
	})
}

// The theme's slider is a 6px track under an 18px white thumb in both
// palettes. The thumb carries no border: a hairline ring of shadow and
// a drop shadow set it apart, so even on a pale accent fill a darker
// ring runs between the fill and the thumb, where an accent ring
// blended into the fill.
func TestSliderTrackAndThumb(t *testing.T) {
	prev := Current()
	t.Cleanup(func() { SetTheme(prev) })
	for _, th := range []*Theme{DarkTheme(), LightTheme()} {
		th.Accent = render.RGB(0xbd, 0xc2, 0xff)
		SetTheme(th)
		s := NewSlider(0, 100, 1, 50)
		const w, h = 200, 40
		data := paintPixels(t, s, w, h)
		tr := s.troughRect()
		if tr.H != 6 {
			t.Errorf("track %v, want 6px thick", tr)
		}
		kw, kh := s.knobSize()
		if kw != 18 || kh != 18 {
			t.Errorf("thumb %dx%d, want 18x18", kw, kh)
		}
		if bg := s.trough.knob.style(&s.trough.knob).Background; bg != render.RGB(255, 255, 255) {
			t.Errorf("dark=%v: thumb fill %#x, want white", th.IsDark(), uint32(bg))
		}
		origin, span := s.along(tr)
		at := origin + span/2
		y := tr.Y + tr.H/2
		fill := luma(pxAt(data, w, origin+4, y))
		ring := 255
		for x := at - kw/2 - 2; x <= at-kw/2; x++ {
			ring = min(ring, luma(pxAt(data, w, x, y)))
		}
		if ring+48 > fill {
			t.Errorf("dark=%v: between the fill (luma %d) and the thumb the darkest pixel has luma %d, want a ring well darker than the fill", th.IsDark(), fill, ring)
		}
	}
}

func luma(c render.Color) int { return (int(c.R())*299 + int(c.G())*587 + int(c.B())*114) / 1000 }

// A track paints the trough's colours from the minimum's end to the
// maximum's, with no highlight up to the knob; cleared, inverted or
// disabled, the slider paints what it painted before.
func TestSliderTrackPaintsAGradient(t *testing.T) {
	prev := Current()
	t.Cleanup(func() { SetTheme(prev) })
	SetTheme(DarkTheme())
	red, blue := render.RGB(255, 0, 0), render.RGB(0, 0, 255)
	const w, h = 200, 40
	ends := func(s *Slider) (render.Color, render.Color) {
		data := paintPixels(t, s, w, h)
		tr := s.troughRect()
		y := tr.Y + tr.H/2
		return pxAt(data, w, tr.X+3, y), pxAt(data, w, tr.X+tr.W-4, y)
	}
	reddish := func(c render.Color) bool { return c.R() > 200 && c.B() < 60 }
	bluish := func(c render.Color) bool { return c.B() > 200 && c.R() < 60 }

	s := NewSlider(0, 100, 1, 50)
	plainLo, plainHi := ends(s)
	s.SetTrack(red, blue)
	lo, hi := ends(s)
	if !reddish(lo) || !bluish(hi) {
		t.Errorf("track ends %#x .. %#x, want red .. blue", uint32(lo), uint32(hi))
	}
	s.SetInverted(true)
	if lo, hi := ends(s); !bluish(lo) || !reddish(hi) {
		t.Errorf("inverted track ends %#x .. %#x, want blue .. red", uint32(lo), uint32(hi))
	}
	s.SetInverted(false)
	s.SetEnabled(false)
	if lo, _ := ends(s); reddish(lo) {
		t.Errorf("disabled track still paints %#x", uint32(lo))
	}
	s.SetEnabled(true)
	s.SetTrack()
	if lo, hi := ends(s); lo != plainLo || hi != plainHi {
		t.Errorf("cleared track %#x .. %#x, want the plain %#x .. %#x", uint32(lo), uint32(hi), uint32(plainLo), uint32(plainHi))
	}
}

// A new range clamps the value into it, saying so only when it moved,
// and the ends it reports are the new ones.
func TestSliderSetRangeClampsTheValue(t *testing.T) {
	s := NewSlider(0, 100, 0, 80)
	var heard []float64
	s.OnChanged = func(v float64) { heard = append(heard, v) }
	s.SetRange(0, 200)
	if lo, hi := s.Range(); lo != 0 || hi != 200 || s.Value() != 80 || len(heard) != 0 {
		t.Errorf("widened to [%v, %v]: value %v, heard %v; want 80 kept unannounced", lo, hi, s.Value(), heard)
	}
	s.SetRange(0, 50)
	if s.Value() != 50 || len(heard) != 1 || heard[0] != 50 {
		t.Errorf("narrowed below the value: value %v, heard %v; want 50 announced once", s.Value(), heard)
	}
}

// A slider's unfilled trough was the theme's muted fill, about a card's
// own color, so the track all but vanished; disabled, it turned to a
// light text color, brighter than an enabled one. The trough reads
// against the card behind it, and a disabled one more faintly.
func TestASlidersTroughShowsOnItsCardAndFadesWhenDisabled(t *testing.T) {
	trough := func(enabled bool) float64 {
		s := NewSlider(0, 100, 1, 0)
		s.SetEnabled(enabled)
		const w, h = 200, 30
		s.Arrange(render.Rect{W: w, H: h})
		data := make([]byte, render.Stride(w)*h)
		cv := render.New(data, render.Stride(w), w, h)
		bg := Current().Surface
		cv.Clear(render.Rect{W: w, H: h}, bg)
		s.Paint(cv)
		i := (h/2)*render.Stride(w) + (w-20)*4
		return contrastRatio(render.RGBA(data[i], data[i+1], data[i+2], 255), bg)
	}
	on, off := trough(true), trough(false)
	if on < 1.4 {
		t.Errorf("an enabled trough reads at %.2f:1 on its card", on)
	}
	if off >= on || off <= 1.05 {
		t.Errorf("a disabled trough reads at %.2f:1, the enabled one at %.2f:1; want fainter but seen", off, on)
	}
}

// Overhang is how far the painted knob reaches past the slider's end at
// the maximum, unstyled and with a stylesheet's flush trough alike.
func TestASlidersOverhangIsWhereItsKnobEnds(t *testing.T) {
	bareTheme(t)
	knobEnd := func(s *Slider) int {
		const w, h, x, sw = 200, 30, 50, 100
		SizeWithin(s, Size{W: sw, H: h})
		s.Arrange(render.Rect{X: x, W: sw, H: h})
		data := paintTree(s, w, h)
		last := -1
		for px := range w {
			for y := range h {
				if render.ColorFromBytes(data[y*render.Stride(w)+px*4:])>>24 != 0 {
					last = px
					break
				}
			}
		}
		return last + 1 - (x + sw)
	}
	plain := NewSlider(0, 100, 0, 100)
	if got, want := knobEnd(plain), plain.Overhang(); got != want || want != 16/2-sliderPad {
		t.Errorf("unstyled knob ends %dpx past the slider, Overhang %d, want %d", got, want, 16/2-sliderPad)
	}
	loadCSS(t, `scale trough { background-color: #333333; } scale trough slider { min-width: 20px; min-height: 20px; background-color: #ffffff; }`)
	styled := NewSlider(0, 100, 0, 100)
	if got, want := knobEnd(styled), styled.Overhang(); got != want || want != 10 {
		t.Errorf("styled knob ends %dpx past the slider, Overhang %d, want 10", got, want)
	}
	styled.SetValue(50)
	if knobEnd(styled) > 0 {
		t.Error("a knob mid-trough reaches past the slider")
	}
}

// A disabled slider's knob fades with its trough, keeping the knob's
// own colors, instead of staying the stylesheet's full white (#362).
func TestADisabledSlidersKnobFades(t *testing.T) {
	knobAt := func(enabled bool) render.Color {
		s := NewSlider(0, 100, 0, 50)
		s.SetEnabled(enabled)
		const w, h = 200, 30
		arrangeTree(t, s, w, h)
		data := paintTree(s, w, h)
		return render.ColorFromBytes(data[(h/2)*render.Stride(w)+(w/2)*4:])
	}
	on, off := knobAt(true), knobAt(false)
	if on.A() != 0xff || off.A() >= on.A() {
		t.Errorf("knob %08x enabled, %08x disabled; want the disabled one faded", uint32(on), uint32(off))
	}
}

// A slider look paints what a Slider paints, from the scale rules as
// they cascade at its owner, its knob fading while the owner is
// disabled: a hand-drawn range slider wears the slider's trough and
// knob, not a copy of their rules (#262).
func TestASliderLookPaintsAsASliderDoes(t *testing.T) {
	loadCSS(t, `.owner scale trough { background-color: #ff0000; min-height: 4px; } .owner scale trough highlight { background-color: #00ff00; } .owner scale trough slider { background-color: #0000ff; min-width: 20px; min-height: 20px; }`)
	owner := NewBox(Row, 0, 0)
	owner.AddClass("owner")
	arrangeTree(t, owner, 10, 10)
	look := NewSliderLook(owner)
	if look.KnobSize() != (Size{W: 20, H: 20}) || look.TroughThickness() != 4 {
		t.Fatalf("knob %v, trough %dpx; want the owner's rules' 20x20 and 4px", look.KnobSize(), look.TroughThickness())
	}
	const w, h = 100, 30
	paint := func() []byte {
		data := make([]byte, render.Stride(w)*h)
		cv := render.New(data, render.Stride(w), w, h)
		look.PaintTrough(cv, render.Rect{X: 0, Y: 13, W: w, H: 4})
		look.PaintFill(cv, render.Rect{X: 0, Y: 13, W: 30, H: 4})
		look.PaintKnob(cv, render.Rect{X: 60, Y: 5, W: 20, H: 20})
		return data
	}
	px := func(data []byte, x, y int) render.Color {
		return render.ColorFromBytes(data[y*render.Stride(w)+x*4:])
	}
	data := paint()
	if px(data, 45, 15) != render.RGB(0xff, 0, 0) || px(data, 15, 15) != render.RGB(0, 0xff, 0) || px(data, 70, 15) != render.RGB(0, 0, 0xff) {
		t.Errorf("trough %08x, fill %08x, knob %08x; want the owner's red, green and blue", uint32(px(data, 45, 15)), uint32(px(data, 15, 15)), uint32(px(data, 70, 15)))
	}
	owner.SetEnabled(false)
	data = paint()
	if k := px(data, 70, 8); k.A() == 0xff {
		t.Errorf("a disabled owner's knob %08x, want it faded", uint32(k))
	}
}

// sliderScene is a slider between margins wide enough for its knob's
// overhang and shadow, drawn whole once into a buffer as a window keeps
// its pixels.
type sliderScene struct {
	s      *Slider
	root   *Box
	w, h   int
	buf    []byte
	damage DamageCollector
}

func newSliderScene(t *testing.T, value float64) *sliderScene {
	t.Helper()
	sc := &sliderScene{s: NewSlider(0, 100, 0, value), w: 300, h: 80}
	row := NewBox(Row, 0, 0).Append(NewSpacer(40, 10), false).Append(sc.s, true).Append(NewSpacer(40, 10), false)
	sc.root = NewBox(Column, 0, 0).Append(NewSpacer(10, 30), false).Append(row, false)
	t.Cleanup(Host(sc.root, anim.NewClock(time.Now)))
	sc.buf = make([]byte, render.Stride(sc.w)*sc.h)
	sc.frame()
	return sc
}

// frame lays the scene out and repaints what it owes, as a window does,
// returning the area it owed.
func (sc *sliderScene) frame() render.Rect {
	SizeWithin(sc.root, Size{W: sc.w, H: sc.h})
	sc.root.Arrange(render.Rect{W: sc.w, H: sc.h})
	rects, _, _ := sc.damage.CollectFrame(sc.root)
	cv := render.New(sc.buf, render.Stride(sc.w), sc.w, sc.h)
	for _, r := range rects {
		prev := cv.PushClip(r)
		cv.Clear(r, render.Color(0xff000000))
		PaintRoot(cv, sc.root)
		cv.PopClip(prev)
	}
	return render.UnionAll(rects)
}

// checkWhole fails t unless the kept pixels are what painting the scene
// whole gives.
func (sc *sliderScene) checkWhole(t *testing.T, what string) {
	t.Helper()
	want := make([]byte, len(sc.buf))
	cv := render.New(want, render.Stride(sc.w), sc.w, sc.h)
	cv.Clear(render.Rect{W: sc.w, H: sc.h}, render.Color(0xff000000))
	PaintRoot(cv, sc.root)
	if !bytes.Equal(want, sc.buf) {
		t.Errorf("%s: the repainted pixels differ from painting the slider whole", what)
	}
}

func TestASliderOwesWhatItsKnobPaintsPastItsBounds(t *testing.T) {
	loadCSS(t, `scale slider { box-shadow: 0 0 0 6px #ff0000; } scale:hover slider { box-shadow: 0 0 0 9px #00ff00; }`)
	sc := newSliderScene(t, 0)
	for _, v := range []float64{3, 50, 100} {
		sc.s.SetValue(v)
		sc.frame()
		sc.checkWhole(t, "a value change")
	}
	sc.s.SetHovered(true)
	sc.frame()
	sc.checkWhole(t, "a hover growing the knob's shadow")
	sc.s.SetHovered(false)
	sc.frame()
	sc.checkWhole(t, "a hover ending and the knob's shadow shrinking")
}

func TestASliderValueChangeOwesOnlyItsKnobsSweep(t *testing.T) {
	loadCSS(t, `scale slider { box-shadow: 0 0 0 6px #ff0000; }`)
	sc := newSliderScene(t, 40)
	sc.s.SetValue(42)
	owed := sc.frame()
	b := sc.s.Bounds()
	if owed.Empty() || owed.W*2 > b.W {
		t.Errorf("a step of the knob owed %+v, want its sweep, under half the slider's %+v", owed, b)
	}
	if owed.Y > b.Y-6 || owed.Y+owed.H < b.Y+b.H+6 {
		t.Errorf("a step of the knob owed %+v, want its 6 px shadow past the slider's %+v", owed, b)
	}
	sc.checkWhole(t, "a step of the knob")
}
