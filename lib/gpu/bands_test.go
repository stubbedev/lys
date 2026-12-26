package gpu

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestBandsCoverWhatIsOutsideAHollowOnce(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	split := 0
	for range 600 {
		b := [4]float32{float32(rng.IntN(20)), float32(rng.IntN(20)), float32(rng.IntN(260)), float32(rng.IntN(260))}
		side := min(b[2]-b[0], b[3]-b[1])
		var rc [4]float32
		for i := range rc {
			rc[i] = max(0, side/2) * rng.Float32()
		}
		hollow := render.SolidOf(b, rc)
		area := render.Rect{X: rng.IntN(150), Y: rng.IntN(150), W: 1 + rng.IntN(150), H: 1 + rng.IntN(150)}
		quads, n := around(area, hollow)
		if n > 1 {
			split++
		}
		pixels := 0
		for y := area.Y - 1; y <= area.Y+area.H; y++ {
			for x := area.X - 1; x <= area.X+area.W; x++ {
				over := 0
				for _, q := range quads[:n] {
					if q.Contains(x, y) {
						over++
					}
				}
				pixels += over
				in := hollow.Wide.Contains(x, y) || hollow.Square.Contains(x, y) || hollow.Tall.Contains(x, y)
				if want := area.Contains(x, y); over > 1 || over == 1 && !want || over == 0 && want && !in {
					t.Fatalf("area %+v around %+v: (%d,%d), in the hollow %v, is under %d of %+v", area, hollow, x, y, in, over, quads[:n])
				}
			}
		}
		if whole := area.W * area.H; pixels+n*bandPixels > whole+bandPixels {
			t.Errorf("area %+v around %+v: %d quads of %d pixels cost more than the %d of one", area, hollow, n, pixels, whole)
		}
	}
	if split < 50 {
		t.Errorf("only %d of the areas were cut up", split)
	}
}

func TestAnAreaInsideAHollowTakesNoBand(t *testing.T) {
	hollow := render.SolidOf([4]float32{10, 10, 210, 160}, [4]float32{16, 16, 16, 16})
	for _, area := range []render.Rect{{X: 60, Y: 60, W: 9, H: 7}, {X: 10, Y: 40, W: 200, H: 80}, {X: 40, Y: 10, W: 100, H: 150}, {X: 11, Y: 30, W: 3, H: 3}} {
		if quads, n := around(area, hollow); n != 0 {
			t.Errorf("area %+v inside the hollow takes %+v", area, quads[:n])
		}
	}
	if _, n := around(render.Rect{X: 9, Y: 60, W: 9, H: 7}, hollow); n != 1 {
		t.Errorf("an area across the hollow's edge takes %d bands, want 1", n)
	}
}

func TestBandsAllocateNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	area, hollow := render.Rect{W: 600, H: 600}, render.SolidOf([4]float32{10, 10, 590, 590}, [4]float32{90, 90, 90, 90})
	bands := 0
	if n := testbuild.AllocsPerRun(20, func() { _, bands = around(area, hollow) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
	if bands != maxBands {
		t.Errorf("a large box with large corners takes %d bands, want all %d", bands, maxBands)
	}
}

// hollowShapes paints one translucent shape of each kind that goes around
// a hollow, over what earlier ones left: a pixel drawn twice or not at all
// shows.
func hollowShapes(cv *render.Canvas, r render.Rect, radii render.Corners, in render.Insets, sh render.BoxShadow) {
	a, b, c, d := render.RGBA(220, 40, 50, 120), render.RGBA(30, 90, 220, 180), render.RGBA(40, 200, 90, 90), render.RGBA(240, 220, 30, 255)
	cv.BoxShadow(r, radii, sh)
	sh.Inset = !sh.Inset
	cv.BoxShadow(r, radii, sh)
	cv.Shadow(r, radii.TopLeft, 1+sh.Blur, render.RGBA(0, 0, 0, 110))
	cv.RoundedBorderSides(r, radii, in, [4]render.Color{a, b, c, d})
}

func TestRenderHollowShapesMatchTheCPU(t *testing.T) {
	d := openDevice(t)
	uneven := render.Corners{TopLeft: 40, TopRight: 3, BottomRight: 18}
	scenes := []struct {
		name  string
		r     render.Rect
		radii render.Corners
		in    render.Insets
		sh    render.BoxShadow
	}{
		{"thin", render.Rect{X: 14, Y: 14, W: 170, H: 130}, render.UniformCorners(12), render.UniformInsets(1), render.BoxShadow{Y: 3, Blur: 8, Color: render.RGBA(0, 0, 0, 140)}},
		{"square corners", render.Rect{X: 14, Y: 14, W: 170, H: 130}, render.Corners{}, render.UniformInsets(2), render.BoxShadow{Spread: 5, Color: render.RGBA(200, 0, 0, 140)}},
		{"uneven", render.Rect{X: 14, Y: 14, W: 170, H: 130}, uneven, render.Insets{Top: 1, Right: 9, Bottom: 3, Left: 5}, render.BoxShadow{X: -5, Y: 7, Blur: 6, Spread: -2, Color: render.RGBA(0, 0, 200, 140)}},
		{"sides left out", render.Rect{X: 14, Y: 14, W: 170, H: 130}, uneven, render.Insets{Bottom: 2}, render.BoxShadow{X: 9, Spread: 1, Color: render.RGBA(0, 0, 0, 140)}},
		{"a circle", render.Rect{X: 20, Y: 14, W: 130, H: 130}, render.UniformCorners(65), render.UniformInsets(2), render.BoxShadow{Blur: 10, Color: render.RGBA(0, 0, 0, 140)}},
		{"smaller than its border", render.Rect{X: 40, Y: 40, W: 7, H: 60}, render.UniformCorners(3), render.UniformInsets(5), render.BoxShadow{Blur: 4, Color: render.RGBA(0, 0, 0, 140)}},
		{"small", render.Rect{X: 40, Y: 40, W: 24, H: 16}, render.UniformCorners(4), render.UniformInsets(1), render.BoxShadow{Blur: 4, Color: render.RGBA(0, 0, 0, 140)}},
		{"past the target", render.Rect{X: -30, Y: -20, W: 200, H: 220}, render.UniformCorners(20), render.UniformInsets(3), render.BoxShadow{Blur: 9, Color: render.RGBA(0, 0, 0, 140)}},
	}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, render.FractionalScale(132), render.FractionalScale(150), {Num: 2, Denom: 1}} {
		w, h := 200*sc.Num/sc.Denom, 160*sc.Num/sc.Denom
		for _, s := range scenes {
			shapes := func(cv *render.Canvas) { hollowShapes(cv, s.r, s.radii, s.in, s.sh) }
			ways := []struct {
				name  string
				paint func(cv *render.Canvas)
			}{
				{"plain", shapes},
				{"faded and brightened", func(cv *render.Canvas) {
					a, b := cv.PushAlpha(0.6), cv.PushBrightness(1.3)
					shapes(cv)
					cv.PopBrightness(b)
					cv.PopAlpha(a)
				}},
				{"clipped to a damage rect", func(cv *render.Canvas) {
					for _, clip := range []render.Rect{{X: 3, Y: 50, W: 60, H: 9}, {X: 60, Y: 60, W: 20, H: 20}, {X: 90, Y: 2, W: 9, H: 150}} {
						prev := cv.PushClip(clip)
						shapes(cv)
						cv.PopClip(prev)
					}
				}},
				{"under a rounded clip", func(cv *render.Canvas) {
					prev := cv.PushClipRounded(render.Rect{X: 6, Y: 9, W: 150, H: 120}, uneven)
					shapes(cv)
					cv.PopClipRounded(prev)
				}},
				{"in an opacity layer", func(cv *render.Canvas) {
					l := cv.ScratchLayer(cv.Rect())
					shapes(l.Canvas())
					prev := cv.PushAlpha(0.7)
					cv.DrawLayer(l, cv.Rect(), render.BlendNormal)
					cv.PopAlpha(prev)
					l.Release()
				}},
				{"rotated", func(cv *render.Canvas) {
					l := cv.ScratchLayer(cv.Rect())
					shapes(l.Canvas())
					cv.Composite(l, cv.Rect(), render.Rotate(17).About(float64(w)/2, float64(h)/2), 1)
					l.Release()
				}},
				{"scaled", func(cv *render.Canvas) {
					l := cv.ScratchLayer(cv.Rect())
					shapes(l.Canvas())
					cv.Composite(l, cv.Rect(), render.Scale(0.8, 0.9), 0.8)
					l.Release()
				}},
			}
			t.Run(fmt.Sprintf("%s at %d/%d", s.name, sc.Num, sc.Denom), func(t *testing.T) {
				parity(t, d, w, h, sc, len(ways), func(cv *render.Canvas, frame int) {
					cv.Clear(cv.Rect(), render.RGBA(90, 120, 150, 255))
					ways[frame].paint(cv)
				})
			})
		}
	}
}

func TestAHollowShapeShadesWhatItPaints(t *testing.T) {
	d := openDevice(t)
	const w, h = 1300, 1000
	tg := newTarget(t, d, w, h)
	panel := render.Rect{X: 50, Y: 50, W: 1200, H: 900}
	black := render.RGBA(0, 0, 0, 120)
	for _, tc := range []struct {
		name          string
		paint         func(cv *render.Canvas)
		pixels, prims int
	}{
		{"a thin border", func(cv *render.Canvas) {
			cv.RoundedBorder(panel, render.UniformCorners(12), render.UniformInsets(1), black)
		}, 5000, 8},
		{"a box shadow", func(cv *render.Canvas) {
			cv.BoxShadow(panel, render.UniformCorners(12), render.BoxShadow{Y: 4, Blur: 24, Color: black})
		}, 110000, 8},
		{"an inset shadow", func(cv *render.Canvas) {
			cv.BoxShadow(panel, render.UniformCorners(12), render.BoxShadow{Blur: 10, Color: black, Inset: true})
		}, 45000, 8},
		{"a shadow", func(cv *render.Canvas) { cv.Shadow(panel, 12, 24, black) }, 110000, 8},
		{"a large ring", func(cv *render.Canvas) {
			cv.RoundedBorder(render.Rect{X: 100, Y: 100, W: 800, H: 800}, render.UniformCorners(400), render.UniformInsets(4), black)
		}, 330000, 4},
		{"a button", func(cv *render.Canvas) {
			cv.RoundedBorder(render.Rect{X: 10, Y: 10, W: 80, H: 32}, render.UniformCorners(6), render.UniformInsets(1), black)
		}, 80 * 32, 1},
		{"a button's shadow", func(cv *render.Canvas) {
			cv.BoxShadow(render.Rect{X: 10, Y: 10, W: 60, H: 32}, render.UniformCorners(6), render.BoxShadow{Blur: 4, Color: black})
		}, 68 * 40, 1},
		{"damage inside each hollow", func(cv *render.Canvas) {
			prev := cv.PushClip(render.Rect{X: 400, Y: 300, W: 200, H: 200})
			cv.RoundedBorder(panel, render.UniformCorners(12), render.UniformInsets(1), black)
			cv.BoxShadow(panel, render.UniformCorners(12), render.BoxShadow{Y: 4, Blur: 24, Color: black})
			cv.BoxShadow(panel, render.UniformCorners(12), render.BoxShadow{Blur: 10, Color: black, Inset: true})
			cv.Shadow(panel, 12, 24, black)
			cv.PopClip(prev)
		}, 0, 0},
		{"damage across one side", func(cv *render.Canvas) {
			prev := cv.PushClip(render.Rect{X: 40, Y: 300, W: 200, H: 20})
			cv.RoundedBorder(panel, render.UniformCorners(12), render.UniformInsets(1), black)
			cv.PopClip(prev)
		}, 20, 1},
	} {
		rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		tc.paint(rec)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		if err := d.Finish(); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		st := d.LastFrameStats()
		if st.ShadedPixels > tc.pixels || st.Drawn != tc.prims {
			t.Errorf("%s shades %d pixels with %d primitives, want at most %d with %d", tc.name, st.ShadedPixels, st.Drawn, tc.pixels, tc.prims)
		}
		if want := min(1, tc.prims); st.Draws != want {
			t.Errorf("%s takes %d draw calls, want %d", tc.name, st.Draws, want)
		}
	}
}

func TestShadedPixelsCountsEveryQuadWhereItLands(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 100, 80)
	red := render.RGBA(200, 0, 0, 100)
	for _, tc := range []struct {
		name  string
		paint func(cv *render.Canvas)
		want  int
	}{
		{"nothing", func(*render.Canvas) {}, 0},
		{"overlapping rects", func(cv *render.Canvas) {
			cv.FillRect(render.Rect{X: 10, Y: 10, W: 20, H: 10}, red)
			cv.FillRect(render.Rect{X: 15, Y: 10, W: 20, H: 10}, red)
		}, 400},
		{"past the target", func(cv *render.Canvas) { cv.FillRect(render.Rect{X: 90, Y: 70, W: 50, H: 50}, red) }, 100},
		{"clipped", func(cv *render.Canvas) {
			prev := cv.PushClip(render.Rect{X: 10, Y: 10, W: 5, H: 5})
			cv.FillRect(cv.Rect(), red)
			cv.PopClip(prev)
		}, 25},
		{"a corner the shader leaves", func(cv *render.Canvas) {
			cv.RoundedRect(render.Rect{X: 10, Y: 10, W: 20, H: 20}, 10, red)
		}, 400},
		{"a layer and its composite", func(cv *render.Canvas) {
			r := render.Rect{X: 10, Y: 10, W: 20, H: 20}
			l := cv.ScratchLayer(r)
			l.Canvas().FillRect(render.Rect{X: 10, Y: 10, W: 20, H: 10}, red)
			cv.DrawLayer(l, r, render.BlendNormal)
			l.Release()
		}, 20*20 + 20*10 + 20*20},
	} {
		rec := render.NewRecorder(100, 80, render.DeviceScale{Num: 1, Denom: 1})
		tc.paint(rec)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		if err := d.Finish(); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if got := d.LastFrameStats().ShadedPixels; got != tc.want {
			t.Errorf("%s: %d pixels shaded, want %d", tc.name, got, tc.want)
		}
	}
}
