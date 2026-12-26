package render

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestSpacingIsNoFaceOfItsOwn(t *testing.T) {
	f := testTypeface(t)
	chain := NewChain(f)
	for _, base := range []Font{f, chain} {
		if got := WithSpacing(base, Spacing{}); got != base {
			t.Errorf("zero spacing over %T is %T, want the font itself", base, got)
		}
		sp := WithSpacing(base, Spacing{Letter: 3, Word: 2})
		if got, s := SpacingOf(sp); got != base || s != (Spacing{Letter: 3, Word: 2}) {
			t.Errorf("SpacingOf %T is %T and %v, want the font and its spacing", base, got, s)
		}
		if WithSpacing(base, Spacing{Letter: 3, Word: 2}) != sp {
			t.Errorf("equal spacing over one %T is two fonts", base)
		}
		if got := WithSpacing(sp, Spacing{Letter: 5}); got != WithSpacing(base, Spacing{Letter: 5}) {
			t.Errorf("respacing %T stacks the spacing", base)
		}
		if got := WithSpacing(sp, Spacing{}); got != base {
			t.Errorf("zeroing the spacing of %T keeps a spaced font", base)
		}
	}
}

func TestEverySpacingSharesOneShapePerValue(t *testing.T) {
	f := testTypeface(t)
	three := WithSpacing(f, Spacing{Letter: 3}).Shape("Hello", 20)
	if WithSpacing(f, Spacing{Letter: 3}).Shape("Hello", 20) != three {
		t.Error("the same spacing shapes the line again")
	}
	if WithSpacing(f, Spacing{Letter: 4}).Shape("Hello", 20) == three {
		t.Error("a different spacing reuses the 3px line")
	}
	if f.Shape("Hello", 20) == three {
		t.Error("the unspaced face reuses the 3px line")
	}
}

func TestASpacingTransitionRasterizesNoGlyphTwice(t *testing.T) {
	f := testTypeface(t)
	for _, font := range []Font{f, NewChain(f)} {
		glyphs.DropAll()
		draw := func(sp Spacing) {
			cv, _ := newTestCanvas(600, 40)
			s := WithSpacing(font, sp)
			s.Draw(cv, s.Shape("letter spacing", 16), 4, 30, RGB(255, 255, 255))
		}
		draw(Spacing{})
		first := glyphs.Len()
		for px := 1; px <= 40; px++ {
			draw(Spacing{Letter: float64(px), Word: float64(px % 3)})
			draw(Spacing{Letter: float64(40 - px)})
		}
		if got := glyphs.Len(); got != first {
			t.Errorf("%T: 80 whole-pixel spacings grew the glyph cache from %d to %d entries", font, first, got)
		}
	}
}

func TestAWarmSpacedShapeAllocatesNothing(t *testing.T) {
	f := testTypeface(t)
	for _, base := range []Font{f, NewChain(f)} {
		font := WithSpacing(base, Spacing{Letter: 2, Word: 3})
		line, runes := "spaced line", []rune("spaced runes")
		shape := func() {
			if font.Shape(line, 14) == nil || font.ShapeRune('s', 14) == nil || font.ShapeRunes(runes, 14) == nil {
				panic("nil shape")
			}
		}
		shape()
		if allocs := testbuild.AllocsPerRun(100, shape); allocs != 0 {
			t.Errorf("a warm shape over spaced %T allocates %v times, want none", base, allocs)
		}
	}
}

func TestNoFontHasNoSpacingAndNoFallback(t *testing.T) {
	if f, sp := SpacingOf(nil); f != nil || sp != (Spacing{}) {
		t.Errorf("SpacingOf(nil) = %v, %v; want nil and no spacing", f, sp)
	}
	if g := FallbackGeneration(nil); g != 0 {
		t.Errorf("FallbackGeneration(nil) = %d, want 0", g)
	}
	spaced := WithSpacing(NewChain(testTypeface(t)), Spacing{Letter: 2})
	if g := FallbackGeneration(spaced); g != 0 {
		t.Errorf("a spaced chain without a fallback store is at generation %d, want 0", g)
	}
}

type wrappedFont struct{ Font }

func TestAFontWrappingAnotherKeepsItsIdentityUnspaced(t *testing.T) {
	for _, inner := range []Font{testTypeface(t), NewChain(testTypeface(t))} {
		w := wrappedFont{inner}
		if got, sp := SpacingOf(w); got != w || sp != (Spacing{}) {
			t.Errorf("SpacingOf(a wrapper of %T) = %T, %v; want the wrapper itself and no spacing", inner, got, sp)
		}
		if got := WithSpacing(w, Spacing{}); got != w {
			t.Errorf("WithSpacing(a wrapper of %T, no spacing) = %T, want the wrapper itself", inner, got)
		}
	}
}

func TestSpacingAFontWrappingAnotherPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("WithSpacing spaced a wrapper of a typeface it has no shaping of its own for, want a panic")
		}
	}()
	WithSpacing(wrappedFont{testTypeface(t)}, Spacing{Letter: 2})
}
