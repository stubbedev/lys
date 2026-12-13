package render

import (
	"bytes"
	"image"
	"image/color"
	"maps"
	"slices"
	"testing"
)

// roundedCalls are drawing calls of every kind a rounded clip keeps to,
// each reaching past the clip's corners.
func roundedCalls(t *testing.T) map[string]func(cv *Canvas) {
	t.Helper()
	face := fixtureFace(t)
	red, blue := RGBA(220, 40, 50, 255), RGBA(30, 90, 220, 180)
	img := image.NewRGBA(image.Rect(0, 0, 7, 5))
	for y := range 5 {
		for x := range 7 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(30 * x), G: uint8(40 * y), B: 90, A: 255})
		}
	}
	icon, err := IconFromImage(img, 12, 9)
	if err != nil {
		t.Fatal(err)
	}
	grad := Linear(30, GradientStop{Color: blue}, GradientStop{Pos: 1, Color: RGBA(240, 240, 60, 120)})
	path := &Path{}
	path.MoveTo(0, 2)
	path.CubeTo(30, -10, 50, 50, 64, 40)
	path.LineTo(3, 44)
	path.Close()
	return map[string]func(cv *Canvas){
		"fill":     func(cv *Canvas) { cv.FillRect(Rect{W: 64, H: 48}, blue) },
		"opaque":   func(cv *Canvas) { cv.FillRect(Rect{W: 64, H: 48}, red) },
		"rounded":  func(cv *Canvas) { cv.RoundedRect(Rect{X: 1, Y: 1, W: 60, H: 44}, 5, blue) },
		"corners":  func(cv *Canvas) { cv.RoundedRectCorners(Rect{X: 2, Y: 0, W: 58, H: 47}, UniformCorners(3), red) },
		"border":   func(cv *Canvas) { cv.RoundedBorder(Rect{W: 64, H: 48}, UniformCorners(6), UniformInsets(3), blue) },
		"gradient": func(cv *Canvas) { cv.PaintGradient(Rect{W: 64, H: 48}, Corners{}, grad) },
		"cover":    func(cv *Canvas) { cv.DrawImageCover(img, Rect{W: 64, H: 48}, Corners{}) },
		"image":    func(cv *Canvas) { cv.DrawImageRect(img, Rect{X: -2, Y: -1, W: 30, H: 24}) },
		"icon":     func(cv *Canvas) { icon.DrawRotated(cv, 1, 1, 20) },
		"line":     func(cv *Canvas) { cv.Line(0, 0, 63, 47, 3, red) },
		"arc":      func(cv *Canvas) { cv.Arc(10, 10, 12, 4, 0, 6.2, blue) },
		"path":     func(cv *Canvas) { cv.FillPath(path, blue) },
		"shadow":   func(cv *Canvas) { cv.Shadow(Rect{X: 4, Y: 4, W: 50, H: 36}, 4, 6, RGBA(0, 0, 0, 150)) },
		"box shadow": func(cv *Canvas) {
			cv.BoxShadow(Rect{X: 6, Y: 6, W: 50, H: 30}, UniformCorners(4), BoxShadow{Y: 3, Blur: 8, Spread: 6, Color: RGBA(0, 0, 0, 160)})
		},
		"text": func(cv *Canvas) {
			face.DrawAligned(cv, "Wg", Rect{X: -3, Y: -4, W: 40, H: 30}, 24, RGBA(240, 240, 240, 255), AlignStart)
		},
		"faded": func(cv *Canvas) {
			prev := cv.PushAlpha(0.6)
			b := cv.PushBrightness(1.3)
			cv.FillRect(Rect{W: 64, H: 48}, blue)
			cv.PopBrightness(b)
			cv.PopAlpha(prev)
		},
	}
}

// roundedScene is the rounded clip the tests draw under, inside a
// backdrop it shows through.
func roundedScene(cv *Canvas) (Rect, Corners) {
	cv.Clear(cv.Rect(), RGBA(16, 18, 24, 255))
	return Rect{X: 3, Y: 2, W: 56, H: 42}, Corners{TopLeft: 10, TopRight: 4, BottomRight: 13, BottomLeft: 0}
}

// One call under a rounded clip gives the pixels the call drawn on a
// layer, masked to the rounded box and blended back would give: each
// pixel scaled by the box's coverage of it.
func TestARoundedClipScalesACallByTheBoxsCoverage(t *testing.T) {
	for _, sc := range [][2]int{{1, 1}, {3, 2}} {
		w, h := 64*sc[0]/sc[1], 48*sc[0]/sc[1]
		for name, call := range roundedCalls(t) {
			got := NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, DeviceScale{Num: sc[0], Denom: sc[1]})
			r, radii := roundedScene(got)
			prev := got.PushClipRounded(r, radii)
			call(got)
			got.PopClipRounded(prev)

			want := NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, DeviceScale{Num: sc[0], Denom: sc[1]})
			roundedScene(want)
			region := want.MapRect(r)
			l := want.ScratchLayer(region)
			call(l.Canvas())
			l.applyRoundedMask(r, radii, region)
			want.DrawLayer(l, region, BlendNormal)
			l.Release()
			if !bytes.Equal(got.data, want.data) {
				t.Errorf("%s at %d/%d: the rounded clip's pixels differ from the masked layer's", name, sc[0], sc[1])
			}
		}
	}
}

// A recorded rounded clip plays back as the raster canvas draws it.
func TestARecordedRoundedClipPlaysAsTheRasterDrawsIt(t *testing.T) {
	const w, h = 96, 72
	calls := roundedCalls(t)
	names := slices.Sorted(maps.Keys(calls))
	paint := func(cv *Canvas) {
		r, radii := roundedScene(cv)
		prev := cv.PushClipRounded(r, radii)
		for _, name := range names {
			calls[name](cv)
		}
		cv.PopClipRounded(prev)
		cv.FillRect(Rect{X: 40, Y: 30, W: 20, H: 10}, RGBA(255, 255, 255, 255))
	}
	direct := NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, DeviceScale{Num: 3, Denom: 2})
	paint(direct)
	rec := NewRecorder(w, h, DeviceScale{Num: 3, Denom: 2})
	paint(rec)
	played := NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, DeviceScale{Num: 3, Denom: 2})
	rec.Recording().Raster(played)
	if !bytes.Equal(direct.data, played.data) {
		t.Error("the recorded rounded clip plays back other pixels than the raster canvas drew")
	}
}

// Popping a rounded clip draws unclipped again, and a rect clip pushed
// inside one narrows it without lifting the rounding.
func TestARoundedClipPopsAndNarrows(t *testing.T) {
	cv := NewScaled(make([]byte, Stride(20)*20), Stride(20), 20, 20, DeviceScale{Num: 1, Denom: 1})
	prev := cv.PushClipRounded(Rect{W: 20, H: 20}, UniformCorners(8))
	inner := cv.PushClip(Rect{W: 10, H: 10})
	cv.FillRect(Rect{W: 20, H: 20}, RGBA(255, 0, 0, 255))
	cv.PopClip(inner)
	if got := cv.get(0, 0); got != 0 {
		t.Errorf("the rounded corner under a narrowed clip holds %v, want nothing", got)
	}
	if got := cv.get(11, 11); got != 0 {
		t.Errorf("a pixel past the narrowed clip holds %v, want nothing", got)
	}
	cv.PopClipRounded(prev)
	cv.FillRect(Rect{W: 20, H: 20}, RGBA(0, 0, 255, 255))
	if got := cv.get(0, 0); got != RGBA(0, 0, 255, 255) {
		t.Errorf("the corner after the pop holds %v, want the fill", got)
	}
}

// What no rounded clip can keep to fails loudly: a clear, a blend by
// another mode, a rounded clip inside another.
func TestWhatARoundedClipCannotKeepToPanics(t *testing.T) {
	for name, call := range map[string]func(cv *Canvas){
		"clear":  func(cv *Canvas) { cv.Clear(Rect{W: 8, H: 8}, RGBA(1, 2, 3, 255)) },
		"nested": func(cv *Canvas) { cv.PushClipRounded(Rect{W: 8, H: 8}, UniformCorners(2)) },
		"multiply": func(cv *Canvas) {
			l := cv.ScratchLayer(Rect{W: 8, H: 8})
			cv.DrawLayer(l, Rect{W: 8, H: 8}, BlendMultiply)
		},
	} {
		for _, rec := range []bool{false, true} {
			cv := NewScaled(make([]byte, Stride(16)*16), Stride(16), 16, 16, DeviceScale{Num: 1, Denom: 1})
			if rec {
				cv = NewRecorder(16, 16, DeviceScale{Num: 1, Denom: 1})
			}
			cv.PushClipRounded(Rect{W: 16, H: 16}, UniformCorners(4))
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("%s under a rounded clip (recording %v) did not panic", name, rec)
					}
				}()
				call(cv)
			}()
		}
	}
}
