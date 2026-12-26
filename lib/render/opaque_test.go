package render

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

const (
	markColor  Color = 0xffe61428
	coverColor Color = 0xff14a050
)

var (
	markRect  = Rect{X: 20, Y: 20, W: 10, H: 10}
	coverRect = Rect{X: 10, Y: 10, W: 30, H: 30}
)

const hiddenW, hiddenH = 120, 90

// marksPlayed records paint, holds its raster to painting directly, and
// returns how many of the calls drawing in markColor it played of how many
// there are.
func marksPlayed(t *testing.T, paint func(cv *Canvas)) (played, marks int) {
	t.Helper()
	one := DeviceScale{Num: 1, Denom: 1}
	want, got := make([]byte, Stride(hiddenW)*hiddenH), make([]byte, Stride(hiddenW)*hiddenH)
	paint(NewScaled(want, Stride(hiddenW), hiddenW, hiddenH, one))
	rec := NewRecorder(hiddenW, hiddenH, one)
	l := rec.Recording()
	defer l.End()
	paint(rec)
	l.Raster(NewScaled(got, Stride(hiddenW), hiddenW, hiddenH, one))
	if n := diffBytes(want, got); n != 0 {
		t.Errorf("playing the List differs from painting it at %d pixels", n)
	}
	for i := range l.ops {
		if o := &l.ops[i]; o.kind == opFill && l.argsOf(o).col == markColor {
			marks++
			if !o.skip {
				played++
			}
		}
	}
	return played, marks
}

func TestWhatALaterOpaqueFillCoversIsNotPlayed(t *testing.T) {
	mark := func(cv *Canvas) { cv.FillRect(markRect, markColor) }
	corner := func(cv *Canvas) { cv.FillRect(Rect{X: 11, Y: 11, W: 4, H: 4}, markColor) }
	for _, tc := range []struct {
		name   string
		hidden bool
		under  func(cv *Canvas)
		over   func(cv *Canvas)
	}{
		{"nothing", false, mark, func(*Canvas) {}},
		{"a fill", true, mark, func(cv *Canvas) { cv.FillRect(coverRect, coverColor) }},
		{"a fill exactly over it", true, mark, func(cv *Canvas) { cv.FillRect(markRect, coverColor) }},
		{"a fill over a part of it", false, mark, func(cv *Canvas) { cv.FillRect(Rect{X: 10, Y: 10, W: 19, H: 30}, coverColor) }},
		{"a fill beside it", false, mark, func(cv *Canvas) { cv.FillRect(Rect{X: 60, Y: 10, W: 30, H: 30}, coverColor) }},
		{"a translucent fill", false, mark, func(cv *Canvas) { cv.FillRect(coverRect, RGBA(20, 160, 80, 254)) }},
		{"a faded fill", false, mark, func(cv *Canvas) {
			prev := cv.PushAlpha(0.99)
			cv.FillRect(coverRect, coverColor)
			cv.PopAlpha(prev)
		}},
		{"a brightened fill", true, mark, func(cv *Canvas) {
			prev := cv.PushBrightness(1.4)
			cv.FillRect(coverRect, coverColor)
			cv.PopBrightness(prev)
		}},
		{"a fill clipped off it", false, mark, func(cv *Canvas) {
			prev := cv.PushClip(Rect{X: 25, Y: 0, W: 60, H: 60})
			cv.FillRect(coverRect, coverColor)
			cv.PopClip(prev)
		}},
		{"a transparent clear, faded", true, mark, func(cv *Canvas) {
			prev := cv.PushAlpha(0.2)
			cv.Clear(coverRect, 0)
			cv.PopAlpha(prev)
		}},
		{"the middle of a rounded fill", true, mark, func(cv *Canvas) { cv.RoundedRect(coverRect, 12, coverColor) }},
		{"the corner of a rounded fill", false, corner, func(cv *Canvas) { cv.RoundedRect(coverRect, 12, coverColor) }},
		{"the middle of uneven corners", true, mark, func(cv *Canvas) { cv.RoundedRectCorners(coverRect, Corners{TopLeft: 12}, coverColor) }},
		{"the round one of uneven corners", false, corner, func(cv *Canvas) { cv.RoundedRectCorners(coverRect, Corners{TopLeft: 12}, coverColor) }},
		{"a translucent rounded fill", false, mark, func(cv *Canvas) { cv.RoundedRect(coverRect, 12, RGBA(20, 160, 80, 200)) }},
		{"the middle of a rounded clip", true, mark, func(cv *Canvas) {
			prev := cv.PushClipRounded(coverRect, UniformCorners(12))
			cv.FillRect(Rect{W: 80, H: 80}, coverColor)
			cv.PopClipRounded(prev)
		}},
		{"the corner of a rounded clip", false, corner, func(cv *Canvas) {
			prev := cv.PushClipRounded(coverRect, UniformCorners(12))
			cv.FillRect(Rect{W: 80, H: 80}, coverColor)
			cv.PopClipRounded(prev)
		}},
		{"a gradient", false, mark, func(cv *Canvas) {
			cv.PaintGradient(coverRect, Corners{}, Linear(0, GradientStop{Color: RGBA(1, 2, 3, 40)}, GradientStop{Pos: 1, Color: coverColor}))
		}},
		{"a layer's own fill", false, mark, func(cv *Canvas) {
			l := cv.ScratchLayer(coverRect)
			l.Canvas().FillRect(coverRect, coverColor)
			prev := cv.PushAlpha(0.5)
			cv.DrawLayer(l, coverRect, BlendNormal)
			cv.PopAlpha(prev)
			l.Release()
		}},
		{"many smaller fills after a large one", true, mark, func(cv *Canvas) {
			cv.FillRect(coverRect, coverColor)
			for i := range 3 * maxOpaques {
				cv.FillRect(Rect{X: 50 + i, Y: 50, W: 5, H: 5}, coverColor)
			}
		}},
		{"a smaller fill before as many as are kept", true, mark, func(cv *Canvas) {
			cv.FillRect(Rect{X: 100, Y: 70, W: 5, H: 5}, coverColor)
			for i := range maxOpaques - 1 {
				cv.FillRect(Rect{X: 50 + i, Y: 10, W: coverRect.W, H: coverRect.H}, coverColor)
			}
			cv.FillRect(coverRect, coverColor)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			played, marks := marksPlayed(t, func(cv *Canvas) {
				tc.under(cv)
				tc.over(cv)
			})
			if want := 1; marks != want || (played == 0) != tc.hidden {
				t.Errorf("%d of %d marks played, want them hidden: %v", played, marks, tc.hidden)
			}
		})
	}
}

// Each of these takes what the mark drew somewhere before the fill covers
// it, so the mark plays; without what reads it, none does.
func TestWhatACallReadsBeforeItIsCoveredIsPlayed(t *testing.T) {
	one := func(op FilterOp) *Filters {
		var fl Filters
		fl.Append(op)
		return &fl
	}
	region := Rect{X: 5, Y: 5, W: 50, H: 50}
	blur, refract := one(FilterOp{Kind: FilterBlur, Amount: 6}), one(FilterOp{Kind: FilterRefract, Amount: 20, Bezel: 24})
	shadow := one(FilterOp{Kind: FilterDropShadow, Shadow: DropShadow{DX: 14, DY: 14, Blur: 1, Color: RGB(0, 0, 0)}})
	backdrop := func(fl *Filters) func(cv *Canvas, read bool) {
		return func(cv *Canvas, read bool) {
			cv.FillRect(markRect, markColor)
			if read {
				l := cv.ScratchSnapshot(region)
				ApplyFilters(l, region, fl, FilterShape{Box: region})
				cv.DrawLayer(l, region, BlendNormal)
				l.Release()
			}
			cv.FillRect(Rect{X: 18, Y: 18, W: 14, H: 14}, coverColor)
		}
	}
	// drawn marks a layer, has draw read it, covers the mark on the layer
	// and draws it.
	drawn := func(draw func(cv *Canvas, l *Layer)) func(cv *Canvas, read bool) {
		return func(cv *Canvas, read bool) {
			l := cv.ScratchLayer(region)
			l.Canvas().FillRect(markRect, markColor)
			if read {
				draw(cv, l)
			}
			l.Canvas().FillRect(coverRect, coverColor)
			cv.Composite(l, region, Translate(55, 0), 1)
			l.Release()
		}
	}
	// into has work rework a layer from the marked one.
	into := func(work func(l, marked *Layer)) func(cv *Canvas, read bool) {
		return drawn(func(cv *Canvas, marked *Layer) {
			l := cv.ScratchLayer(region)
			l.Canvas().FillRect(region, RGB(200, 200, 40))
			work(l, marked)
			cv.DrawLayer(l, region, BlendNormal)
			l.Release()
		})
	}
	filtered := func(fl *Filters) func(cv *Canvas, read bool) {
		return drawn(func(_ *Canvas, l *Layer) { ApplyFilters(l, region, fl, FilterShape{Box: region}) })
	}
	for name, paint := range map[string]func(cv *Canvas, read bool){
		"a backdrop blur":        backdrop(blur),
		"a backdrop refraction":  backdrop(refract),
		"a backdrop drop shadow": backdrop(shadow),
		"a snapshot scrolled": func(cv *Canvas, read bool) {
			cv.FillRect(markRect, markColor)
			if read {
				l := cv.ScratchSnapshot(region)
				defer l.Release()
				defer cv.Composite(l, region, Translate(0, 30), 1)
			}
			cv.FillRect(coverRect, coverColor)
		},
		"a blend mode": func(cv *Canvas, read bool) {
			cv.FillRect(markRect, markColor)
			if read {
				l := cv.ScratchLayer(region)
				l.Canvas().FillRect(region, RGBA(90, 200, 250, 180))
				cv.DrawLayer(l, region, BlendDifference)
				l.Release()
			}
			cv.FillRect(coverRect, coverColor)
		},
		"a layer drawn": drawn(func(cv *Canvas, l *Layer) { cv.DrawLayer(l, region, BlendNormal) }),
		"a layer drawn by a blend mode": drawn(func(cv *Canvas, l *Layer) {
			cv.DrawLayer(l, region, BlendMultiply)
		}),
		"a layer drawn at an offset": drawn(func(cv *Canvas, l *Layer) { cv.DrawCanvasDevice(l.Canvas(), 40, 35) }),
		"a layer turned":             drawn(func(cv *Canvas, l *Layer) { cv.Composite(l, region, Rotate(20), 1) }),
		"a layer in perspective": drawn(func(cv *Canvas, l *Layer) {
			cv.CompositeProjective(l, region, Affine3(Translate(3, 20)), 1)
		}),
		"a layer faded from": drawn(func(cv *Canvas, l *Layer) {
			to := cv.ScratchLayer(region)
			cv.CompositeCrossFade(l, to, region, 0.4)
			to.Release()
		}),
		"a layer faded to": drawn(func(cv *Canvas, l *Layer) {
			from := cv.ScratchLayer(region)
			cv.CompositeCrossFade(from, l, region, 0.4)
			from.Release()
		}),
		"a layer mixed into another": into(func(l, marked *Layer) { l.CrossFade(marked, region, 0.5) }),
		"a layer another is mixed into": drawn(func(cv *Canvas, l *Layer) {
			other := cv.ScratchLayer(region)
			l.CrossFade(other, region, 0.5)
			other.Release()
		}),
		"a mask layer": into(func(l, marked *Layer) { l.ApplyMaskLayer(marked, region, MaskAlpha) }),
		"a layer masked by another": drawn(func(cv *Canvas, l *Layer) {
			mask := cv.ScratchLayer(region)
			mask.Canvas().FillRect(region, RGBA(0, 0, 0, 200))
			l.ApplyMaskLayer(mask, region, MaskAlpha)
			mask.Release()
		}),
		"a layer masked by a path": drawn(func(_ *Canvas, l *Layer) {
			var p Path
			RoundedRectPath(&p, region, UniformCorners(12))
			l.ApplyPathMask(&p, region)
		}),
		"a layer blurred":      filtered(blur),
		"a layer refracted":    filtered(refract),
		"a layer's own shadow": filtered(shadow),
	} {
		t.Run(name, func(t *testing.T) {
			if played, marks := marksPlayed(t, func(cv *Canvas) { paint(cv, true) }); played != 1 || marks != 1 {
				t.Errorf("%d of %d marks played with a call reading them, want 1 of 1", played, marks)
			}
			if played, marks := marksPlayed(t, func(cv *Canvas) { paint(cv, false) }); played != 0 || marks != 1 {
				t.Errorf("%d of %d marks played with nothing reading them, want 0 of 1", played, marks)
			}
		})
	}
}

func TestALayerWhoseCompositeIsCoveredIsNotPainted(t *testing.T) {
	composites := map[string]func(cv *Canvas, l *Layer){
		"drawn":       func(cv *Canvas, l *Layer) { cv.DrawLayer(l, markRect, BlendNormal) },
		"composited":  func(cv *Canvas, l *Layer) { cv.Composite(l, markRect, Identity, 1) },
		"projected":   func(cv *Canvas, l *Layer) { cv.CompositeProjective(l, markRect, Affine3(Identity), 1) },
		"cross-faded": func(cv *Canvas, l *Layer) { cv.CompositeCrossFade(l, l, markRect, 0.5) },
	}
	for name, composite := range composites {
		played, marks := marksPlayed(t, func(cv *Canvas) {
			l := cv.ScratchLayer(markRect)
			l.Canvas().FillRect(markRect, markColor)
			composite(cv, l)
			l.Release()
			cv.FillRect(coverRect, coverColor)
		})
		if played != 0 || marks != 1 {
			t.Errorf("%s: %d of %d marks of a covered layer played, want 0 of 1", name, played, marks)
		}
	}
}

// A scratch layer drawn at an offset is read where the offset puts it, not
// where it lands.
func TestADamagedOffsetLayerPaintsWhatIsReadOfIt(t *testing.T) {
	paint := func(cv *Canvas) {
		prev := cv.PushClip(Rect{X: 60, Y: 60, W: 10, H: 10})
		defer cv.PopClip(prev)
		l := cv.ScratchLayer(Rect{X: 5, Y: 5, W: 50, H: 50})
		l.Canvas().FillRect(markRect, markColor)
		cv.DrawCanvasDevice(l.Canvas(), 40, 40)
		l.Release()
	}
	if played, marks := marksPlayed(t, paint); played != 1 || marks != 1 {
		t.Errorf("%d of %d marks played, want 1 of 1", played, marks)
	}
}

func TestDroppingWhatIsCoveredAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	rec := NewRecorder(hiddenW, hiddenH, DeviceScale{Num: 1, Denom: 1})
	l := rec.Recording()
	defer l.End()
	for i := range 40 {
		rec.RoundedRect(Rect{X: i, Y: i, W: 80 - i, H: 60 - i}, 6, coverColor)
		rec.FillRect(Rect{X: 100 - i, Y: 2, W: 10, H: 80}, markColor)
	}
	if n := testbuild.AllocsPerRun(20, func() {
		l.culled = false
		l.cull()
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
