package gpu

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
)

// newTarget is a w x h offscreen target on d.
func newTarget(t *testing.T, d *Device, w, h int) *Target {
	t.Helper()
	tg, err := d.NewOffscreen(w, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tg.Close)
	return tg
}

// A frame renders into a dmabuf target, handed back to its consumer,
// and the next frame draws over what the last left.
func TestRenderIntoDmabuf(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.Modifiers(fourcc.ARGB8888)
	if err != nil {
		t.Fatal(err)
	}
	tg, err := d.NewTarget(32, 16, fourcc.ARGB8888, mods)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	rec := render.NewRecorder(32, 16, render.DeviceScale{Num: 1, Denom: 1})
	rec.Clear(rec.Rect(), render.RGBA(10, 20, 30, 255))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	rec.ResetRecorder(32, 16, render.DeviceScale{Num: 1, Denom: 1})
	rec.FillRect(render.Rect{X: 16, W: 16, H: 16}, render.RGBA(200, 0, 0, 255))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	img, err := tg.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(4, 4); c != (color.RGBA{10, 20, 30, 255}) {
		t.Errorf("the first frame's pixel reads %v after the second", c)
	}
	if c := img.RGBAAt(20, 4); c != (color.RGBA{200, 0, 0, 255}) {
		t.Errorf("the second frame's pixel reads %v", c)
	}
}

// parity renders paint's recording on the GPU and on the CPU and fails
// on any pixel whose premultiplied bytes differ by more than the
// over-blends render.Blends counts there: the GPU's shaders run the
// CPU's arithmetic step for step, and only its blender rounds its own
// way.
func parity(t *testing.T, d *Device, w, h int, scale render.DeviceScale, frames int, paint func(cv *render.Canvas, frame int)) {
	t.Helper()
	parityWithin(t, d, 0, w, h, scale, frames, paint)
}

// parityWithin is parity allowing each premultiplied channel to differ
// by base more.
func parityWithin(t *testing.T, d *Device, base int, w, h int, scale render.DeviceScale, frames int, paint func(cv *render.Canvas, frame int)) {
	t.Helper()
	tg := newTarget(t, d, w, h)
	rec := render.NewRecorder(w, h, scale)
	buf := make([]byte, render.Stride(w)*h)
	direct := render.NewScaled(buf, render.Stride(w), w, h, scale)
	blends := render.NewBlends(w, h, scale)
	t.Cleanup(blends.Close)
	for frame := range frames {
		rec.ResetRecorder(w, h, scale)
		paint(rec, frame)
		blends.Play(rec.Recording())
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatalf("frame %d: %v", frame, err)
		}
		paint(direct, frame)
		got, err := tg.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		if err := gputest.Compare(got, gputest.ARGB8888{Pix: buf, Stride: render.Stride(w)}, image.Pt(w, h), gputest.Bound{Base: base, Blends: blends}); err != nil {
			t.Errorf("frame %d at %d/%d: %v", frame, scale.Num, scale.Denom, err)
		}
	}
}

// TestRenderNativeShapes pins the shapes the GPU draws itself against
// the CPU's pixels.
func TestRenderNativeShapes(t *testing.T) {
	d := openDevice(t)
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 160*sc.Num/sc.Denom, 120*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			cv.FillRect(render.Rect{X: 2, Y: 2, W: 30, H: 12}, red)
			cv.FillRect(render.Rect{X: 20, Y: 8, W: 30, H: 12}, blue)
			cv.RoundedRect(render.Rect{X: 56, Y: 2, W: 24, H: 14}, 5, blue)
			cv.RoundedRectCorners(render.Rect{X: 84, Y: 2, W: 40, H: 30}, render.Corners{TopLeft: 12, TopRight: 2, BottomRight: 8}, red)
			cv.RoundedBorderSides(render.Rect{X: 2, Y: 40, W: 60, H: 40}, render.UniformCorners(10), render.Insets{Top: 2, Right: 3, Bottom: 4, Left: 1}, [4]render.Color{red, blue, red, blue})
			prev := cv.PushAlpha(0.6)
			b := cv.PushBrightness(1.4)
			cv.RoundedRectCorners(render.Rect{X: 70, Y: 40, W: 40, H: 30}, render.UniformCorners(9), blue)
			cv.PopBrightness(b)
			cv.PopAlpha(prev)
			clip := cv.PushClip(render.Rect{X: 115, Y: 45, W: 20, H: 20})
			cv.RoundedRect(render.Rect{X: 110, Y: 40, W: 40, H: 40}, 12, red)
			cv.PopClip(clip)
			cv.Shadow(render.Rect{X: 8, Y: 90, W: 40, H: 18}, 6, 5, render.RGBA(0, 0, 0, 150))
			prev = cv.PushAlpha(0.7)
			b = cv.PushBrightness(1.2)
			cv.Shadow(render.Rect{X: 64, Y: 88, W: 30, H: 22}, 0, 9, render.RGBA(30, 60, 200, 200))
			cv.PopBrightness(b)
			cv.PopAlpha(prev)
			var path render.Path
			path.MoveTo(104.3, 84.2)
			path.CubeTo(130, 70, 150, 110, 156.7, 92.5)
			path.LineTo(120.1, 118.6)
			path.Close()
			path.MoveTo(112, 92)
			path.LineTo(118, 100)
			path.LineTo(110, 104)
			cv.FillPath(&path, blue)
			prev = cv.PushAlpha(0.5)
			b = cv.PushBrightness(1.3)
			clip = cv.PushClip(render.Rect{X: 130, Y: 80, W: 30, H: 30})
			cv.FillPath(path.Offset(-4, 3), red)
			cv.PopClip(clip)
			cv.PopBrightness(b)
			cv.PopAlpha(prev)
		})
	}
}

// TestRenderFallbacksAndLayers pins the calls drawn as CPU sprites,
// the layer composites and the layer calls run on the CPU.
func TestRenderFallbacksAndLayers(t *testing.T) {
	d := openDevice(t)
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 2, Denom: 1}} {
		w, h := 160*sc.Num/sc.Denom, 140*sc.Num/sc.Denom
		keptBy := map[bool]*render.Layer{}
		parity(t, d, w, h, sc, 2, func(cv *render.Canvas, frame int) {
			recorded := cv.Recording() != nil
			kept := keptBy[recorded]
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			cv.Line(2, 4, 60, 20, 2, red)
			cv.Line(70, 30, 70, 30, 3, blue)
			cv.Line(100, 2, 102, 40, 1, red)
			cv.Arc(130, 20, 12, 3, 0.4, 2.2, blue)
			cv.Arc(130, 20, 6, 2, 0, 7, red)
			cv.Arc(150, 40, 9, 4, -2.5, 4.4, red)
			cv.BoxShadow(render.Rect{X: 70, Y: 6, W: 40, H: 20}, render.UniformCorners(6), render.BoxShadow{Y: 3, Blur: 8, Color: render.RGBA(0, 0, 0, 160)})
			cv.PaintGradient(render.Rect{X: 2, Y: 30, W: 60, H: 20}, render.UniformCorners(4), render.Linear(90, render.GradientStop{Color: red}, render.GradientStop{Pos: 1, Color: blue}))
			face.DrawAligned(cv, "GPU text", render.Rect{X: 70, Y: 30, W: 80, H: 20}, 14, render.RGBA(240, 240, 240, 255), render.AlignStart)
			region := cv.MapRect(render.Rect{X: 2, Y: 56, W: 80, H: 40})
			if frame == 0 || kept == nil {
				kept = cv.Layer(kept, region)
				keptBy[recorded] = kept
				kc := kept.Canvas()
				kc.RoundedRectCorners(render.Rect{X: 6, Y: 60, W: 50, H: 30}, render.UniformCorners(8), red)
				face.DrawAligned(kc, "kept", render.Rect{X: 10, Y: 64, W: 40, H: 16}, 11, render.RGBA(255, 255, 255, 255), render.AlignStart)
			}
			cv.Composite(kept, region, render.Rotate(10).About(float64(region.X+region.W/2), float64(region.Y+region.H/2)), 0.8)
			cv.DrawLayer(kept, region, render.BlendNormal)
			area := cv.MapRect(render.Rect{X: 90, Y: 56, W: 60, H: 40})
			snap := cv.ScratchSnapshot(area)
			a := cv.ScratchLayer(area)
			a.Canvas().DrawCanvasDevice(snap.Canvas(), 0, 0)
			var fl render.Filters
			fl.Append(render.FilterOp{Kind: render.FilterBlur, Amount: 3})
			render.ApplyFilters(a, area, &fl, render.FilterShape{})
			cv.DrawLayer(a, area, render.BlendMultiply)
			a.Release()
			snap.Release()
		})
	}
}

// A glyph atlas that fills mid-frame draws what it holds, empties and
// refills: text needing more than a page still matches the CPU.
func TestRenderGlyphAtlasRefills(t *testing.T) {
	d := openDevice(t)
	d.masks.limit = 48
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	parity(t, d, 200, 120, render.DeviceScale{Num: 1, Denom: 1}, 2, func(cv *render.Canvas, _ int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		for i, line := range []string{"The quick brown fox", "jumps over the lazy", "dog 0123456789 QWXZ"} {
			face.DrawAligned(cv, line, render.Rect{X: 4, Y: 4 + 34*i, W: 190, H: 30}, float64(18+4*i), render.RGBA(240, 240, 240, 255), render.AlignStart)
		}
	})
	if len(d.masks.slots) == 0 {
		t.Error("the atlas holds nothing after drawing text")
	}
}

// Images draw as the CPU draws them: still images from their slots on
// the atlas page, scaled, one to one, into a rect and as a cover, clipped and
// faded; any other image from its pixels as they are at the draw, so
// one changed in place between frames shows its change.
func TestRenderImages(t *testing.T) {
	d := openDevice(t)
	img := image.NewRGBA(image.Rect(0, 0, 7, 5))
	paintImg := func(shift int) {
		for y := range 5 {
			for x := range 7 {
				a := uint8(255 - 30*((x+shift)%7))
				img.SetRGBA(x, y, color.RGBA{R: uint8(int(a) * x / 7), G: uint8(int(a) * y / 5), B: a / 2, A: a})
			}
		}
	}
	paintImg(0)
	still := render.NewStillImage(&image.RGBA{Pix: bytes.Clone(img.Pix), Stride: img.Stride, Rect: img.Rect})
	ic, err := render.IconFromImage(img, 7, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 120*sc.Num/sc.Denom, 90*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 2, func(cv *render.Canvas, frame int) {
			if cv.Recording() != nil {
				paintImg(frame)
			}
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			for row, src := range []image.Image{still, img} {
				y := 2 + 60*row
				sub := src.(interface {
					SubImage(image.Rectangle) image.Image
				}).SubImage(image.Rect(2, 1, 6, 4))
				cv.DrawImage(src, 2, y)
				cv.DrawImage(sub, 14, y)
				cv.DrawImageDevice(src, 30, y+2)
				cv.DrawImageRect(src, render.Rect{X: 44, Y: y, W: 30, H: 20})
				cv.DrawImageCover(src, render.Rect{X: 78, Y: y, W: 30, H: 18}, render.UniformCorners(6))
				prev := cv.PushAlpha(0.5)
				clip := cv.PushClip(render.Rect{X: 0, Y: y + 22, W: 60, H: 6})
				cv.DrawImageRect(src, render.Rect{X: 4, Y: y + 20, W: 50, H: 12})
				cv.PopClip(clip)
				cv.PopAlpha(prev)
			}
			ic.Draw(cv, 80, 30)
			ic.DrawRotated(cv, 92, 30, 33)
			ic.DrawXformed(cv, 104, 30, render.Scale(1.6, 1.2).Mul(render.Rotate(-70)))
		})
	}
}

// A still image keeps one texture however often it is drawn, even as a
// sub-image taken anew each frame, as the image widget draws one.
func TestRenderStillImageKeepsItsTexture(t *testing.T) {
	d := openDevice(t)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	tg := newTarget(t, d, 32, 32)
	rec := render.NewRecorder(32, 32, render.DeviceScale{Num: 1, Denom: 1})
	for range 4 {
		rec.ResetRecorder(32, 32, render.DeviceScale{Num: 1, Denom: 1})
		rec.DrawImageDevice(render.StillImage{RGBA: img}.SubImage(image.Rect(1, 1, 7, 7)), 4, 4)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(d.images.byImage); n != 1 {
		t.Errorf("%d textures for one still sub-image drawn four times, want 1", n)
	}
}

// A versioned image keeps one texture and shows its new pixels each
// time its version moves, held over frames where it stays.
func TestRenderVersionedImageUpdatesItsTexture(t *testing.T) {
	d := openDevice(t)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	parity(t, d, 40, 24, render.DeviceScale{Num: 1, Denom: 1}, 4, func(cv *render.Canvas, frame int) {
		v := render.VersionedImage{RGBA: img, Version: uint64(frame / 2)}
		for i := range img.Pix {
			img.Pix[i] = uint8(30*int(v.Version) + 11*i)
		}
		cv.Clear(cv.Rect(), render.RGBA(0, 0, 0, 255))
		cv.DrawImageDevice(v, 2, 2)
		cv.DrawImageRect(v, render.Rect{X: 14, Y: 2, W: 20, H: 18})
	})
	if n := len(d.images.byImage); n != 1 {
		t.Errorf("%d textures for one versioned image, want 1", n)
	}
}

// Gradients draw natively: linear, radial and conic geometry, the
// extend modes, hard stops, rounded clips and opacity, as the CPU
// paints them.
func TestRenderGradients(t *testing.T) {
	d := openDevice(t)
	red, blue, clear := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180), render.RGBA(0, 0, 0, 0)
	stops := []render.GradientStop{{Pos: 0, Color: red}, {Pos: 0.4, Color: blue}, {Pos: 0.4, Color: clear}, {Pos: 1, Color: red}}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 160*sc.Num/sc.Denom, 70*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			cv.PaintGradient(render.Rect{X: 2, Y: 2, W: 50, H: 30}, render.UniformCorners(8), render.Linear(70, stops...))
			cv.PaintGradient(render.Rect{X: 56, Y: 2, W: 50, H: 30}, render.Corners{}, render.Radial(stops...))
			cone := render.Gradient{Kind: render.GradientConic, CenterX: 0.4, CenterY: 0.6, Angle: 30, Stops: stops}
			cv.PaintGradient(render.Rect{X: 110, Y: 2, W: 46, H: 30}, render.UniformCorners(23), cone)
			// A repeat's hard edge, where t sits exactly on a period
			// boundary, takes either band by rounding on both sides: a
			// span whole rows land on would differ by a band there.
			rep := render.Linear(0, render.GradientStop{Pos: 0.1, Color: red}, render.GradientStop{Pos: 0.35, Color: blue})
			rep.Extend = render.ExtendRepeat
			prev := cv.PushAlpha(0.6)
			cv.PaintGradient(render.Rect{X: 2, Y: 36, W: 70, H: 30}, render.UniformCorners(4), rep)
			cv.PopAlpha(prev)
			rep.Extend = render.ExtendReflect
			circle := render.Gradient{Kind: render.GradientRadial, CenterX: 0.3, CenterY: 0.5, Circle: true, Size: render.ClosestSide, Stops: rep.Stops, Extend: render.ExtendReflect}
			cv.PaintGradient(render.Rect{X: 76, Y: 36, W: 80, H: 30}, render.Corners{}, circle)
		})
	}
}

// Color filter lists apply natively, as the CPU applies them: the
// fixed-point functions on premultiplied pixels and the float32 ones on
// straight colors, alone and chained, over translucent content.
func TestRenderColorFilters(t *testing.T) {
	d := openDevice(t)
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	lists := [][]render.FilterOp{
		{{Kind: render.FilterContrast, Amount: 1.7}},
		{{Kind: render.FilterInvert, Amount: 0.8}},
		{{Kind: render.FilterOpacity, Amount: 0.45}},
		{{Kind: render.FilterSaturate, Amount: 2.5}, {Kind: render.FilterHueRotate, Amount: 75}},
		{{Kind: render.FilterSepia, Amount: 0.7}, {Kind: render.FilterBrightness, Amount: 1.3}, {Kind: render.FilterGrayscale, Amount: 0.4}},
	}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 200*sc.Num/sc.Denom, 50*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			for i, ops := range lists {
				box := render.Rect{X: 4 + 39*i, Y: 4, W: 36, H: 40}
				region := cv.MapRect(box)
				l := cv.ScratchLayer(region)
				lc := l.Canvas()
				lc.RoundedRectCorners(box, render.UniformCorners(6), render.RGBA(180, 60, 40, 200))
				lc.FillRect(render.Rect{X: box.X + 4, Y: box.Y + 20, W: 28, H: 12}, render.RGBA(20, 90, 200, 140))
				face.DrawAligned(lc, "Fx", render.Rect{X: box.X + 6, Y: box.Y + 4, W: 30, H: 14}, 12, render.RGBA(240, 240, 240, 255), render.AlignStart)
				var fl render.Filters
				for _, op := range ops {
					fl.Append(op)
				}
				render.ApplyFilters(l, region, &fl, render.FilterShape{})
				cv.DrawLayer(l, region, render.BlendNormal)
				l.Release()
			}
		})
	}
}

// Cross-fades, mask layers and path masks rework layers in place on the
// GPU, as the CPU does.
func TestRenderLayerMasks(t *testing.T) {
	d := openDevice(t)
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 200*sc.Num/sc.Denom, 50*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			for i := range 5 {
				box := render.Rect{X: 4 + 39*i, Y: 4, W: 36, H: 40}
				region := cv.MapRect(box)
				a, b := cv.ScratchLayer(region), cv.ScratchLayer(region)
				a.Canvas().RoundedRectCorners(box, render.UniformCorners(8), red)
				b.Canvas().PaintGradient(box, render.Corners{}, render.Linear(30, render.GradientStop{Color: blue}, render.GradientStop{Pos: 1, Color: render.RGBA(240, 240, 60, 120)}))
				switch i {
				case 0, 1:
					a.CrossFade(b, region, []float64{0.3, 0.82}[i])
				case 2:
					a.ApplyMaskLayer(b, region, render.MaskAlpha)
				case 3:
					a.ApplyMaskLayer(b, region, render.MaskLuminance)
				default:
					p := &render.Path{}
					render.RoundedRectPath(p, render.Rect{X: box.X + 3, Y: box.Y + 5, W: 30, H: 28}, render.UniformCorners(11))
					a.ApplyPathMask(p, region)
				}
				cv.DrawLayer(a, region, render.BlendNormal)
				b.Release()
				a.Release()
			}
		})
	}
}

// Blurs run on the GPU by render's integer plan: full-resolution box
// passes, and heavier ones area-averaged down, passed and sampled back,
// mixed with color steps, as the CPU blurs them.
func TestRenderBlurs(t *testing.T) {
	d := openDevice(t)
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	lists := [][]render.FilterOp{
		{{Kind: render.FilterBlur, Amount: 3}},
		{{Kind: render.FilterBlur, Amount: 14}},
		{{Kind: render.FilterSaturate, Amount: 1.8}, {Kind: render.FilterBlur, Amount: 40}},
		{{Kind: render.FilterBlur, Amount: 7}, {Kind: render.FilterContrast, Amount: 1.4}},
	}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 260*sc.Num/sc.Denom, 90*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			for i, ops := range lists {
				box := render.Rect{X: 8 + 63*i, Y: 8, W: 51, H: 73}
				var fl render.Filters
				for _, op := range ops {
					fl.Append(op)
				}
				region := cv.MapRect(fl.Extent().Grow(box)).Intersect(cv.Rect())
				l := cv.ScratchLayer(region)
				lc := l.Canvas()
				lc.RoundedRectCorners(box, render.UniformCorners(9), render.RGBA(180, 60, 40, 220))
				lc.FillRect(render.Rect{X: box.X + 6, Y: box.Y + 30, W: 30, H: 14}, render.RGBA(20, 90, 200, 160))
				face.DrawAligned(lc, "Blur", render.Rect{X: box.X + 4, Y: box.Y + 4, W: 44, H: 18}, 14, render.RGBA(240, 240, 240, 255), render.AlignStart)
				render.ApplyFilters(l, region, &fl, render.FilterShape{})
				cv.DrawLayer(l, region, render.BlendNormal)
				l.Release()
			}
		})
	}
}

// Image textures stay within their limit: new still images drawn frame
// after frame evict the least recently drawn, never one this frame
// draws, and the frames still match the CPU.
func TestRenderImageTexturesStayBounded(t *testing.T) {
	d := openDevice(t)
	d.images.limit = 8
	imgs := make([]render.StillImage, 30)
	for i := range imgs {
		img := image.NewRGBA(image.Rect(0, 0, 3, 3))
		for p := range img.Pix {
			img.Pix[p] = uint8(40 + 7*i + p)
		}
		imgs[i] = render.StillImage{RGBA: img}
	}
	parity(t, d, 64, 16, render.DeviceScale{Num: 1, Denom: 1}, 10, func(cv *render.Canvas, frame int) {
		cv.Clear(cv.Rect(), render.RGBA(0, 0, 0, 255))
		for k := range 3 {
			cv.DrawImageDevice(imgs[(3*frame+k)%len(imgs)], 4*k, 4)
		}
		cv.DrawImageDevice(imgs[0], 40, 4)
	})
	if n := len(d.images.byImage); n > 8 {
		t.Errorf("%d image textures kept, limit 8", n)
	}
}

// Drop shadows draw on the GPU as the CPU draws them: offsets either
// way, sharp or blurred, one whose silhouette outgrows the filter
// surfaces (they grow), and one wider than the device makes images
// (through the CPU).
func TestRenderDropShadows(t *testing.T) {
	d := openDevice(t)
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	shadows := []render.DropShadow{
		{DX: 4, DY: 6, Blur: 0, Color: render.RGBA(0, 0, 0, 160)},
		{DX: -3.5, DY: 2.7, Blur: 5, Color: render.RGBA(20, 200, 90, 255)},
		{DX: 0, DY: -4, Blur: 12, Color: render.RGBA(0, 0, 0, 90)},
		{DX: 200, DY: 0, Blur: 2, Color: render.RGBA(200, 30, 30, 200)},
		{DX: -40000, DY: 1, Blur: 0, Color: render.RGBA(0, 0, 0, 255)},
	}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 320*sc.Num/sc.Denom, 90*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(230, 232, 236, 255))
			for i, s := range shadows {
				box := render.Rect{X: 14 + 63*i, Y: 16, W: 40, H: 56}
				var fl render.Filters
				fl.Append(render.FilterOp{Kind: render.FilterDropShadow, Shadow: s})
				fl.Append(render.FilterOp{Kind: render.FilterSaturate, Amount: 1.4})
				region := cv.MapRect(fl.Extent().Grow(box)).Intersect(cv.Rect())
				l := cv.ScratchLayer(region)
				lc := l.Canvas()
				lc.RoundedRectCorners(box, render.UniformCorners(8), render.RGBA(180, 60, 40, 200))
				face.DrawAligned(lc, "Sh", render.Rect{X: box.X + 4, Y: box.Y + 20, W: 34, H: 18}, 14, render.RGBA(30, 30, 240, 255), render.AlignStart)
				render.ApplyFilters(l, region, &fl, render.FilterShape{})
				cv.DrawLayer(l, region, render.BlendNormal)
				l.Release()
			}
		})
	}
}

// Brightness rounds every channel value as the CPU does.
func TestRenderBrightnessRounding(t *testing.T) {
	d := openDevice(t)
	parity(t, d, 256, 4, render.DeviceScale{Num: 1, Denom: 1}, 1, func(cv *render.Canvas, _ int) {
		for y, f := range []float64{1.3, 0.7, 1.1, 2.9} {
			b := cv.PushBrightness(f)
			for v := range 256 {
				cv.FillRect(render.Rect{X: v, Y: y, W: 1, H: 1}, render.RGB(uint8(v), uint8(255-v), uint8(v/2)))
			}
			cv.PopBrightness(b)
		}
	})
}

// Grain draws on the GPU as the CPU draws it: rounded, offset either
// way, under opacity and brightness.
func TestRenderGrain(t *testing.T) {
	d := openDevice(t)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 200*sc.Num/sc.Denom, 80*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(120, 130, 140, 255))
			cv.PaintGrain(render.Rect{X: 4, Y: 4, W: 90, H: 70}, render.UniformCorners(14), 0.3, 4, 4)
			prev := cv.PushAlpha(0.6)
			b := cv.PushBrightness(1.3)
			cv.PaintGrain(render.Rect{X: 100, Y: 6, W: 94, H: 66}, render.Corners{TopLeft: 20, BottomRight: 9}, 1.4, -37, 211)
			cv.PopBrightness(b)
			cv.PopAlpha(prev)
		})
	}
}

// Closing a device frees its layers' surfaces, a kept layer's too, and
// a layer it backed records on the next device into one of that
// device's own.
func TestLayerOutlivesItsDevice(t *testing.T) {
	const w, h = 64, 48
	red := render.RGBA(220, 40, 50, 255)
	region := render.Rect{X: 4, Y: 4, W: 40, H: 30}
	paint := func(cv *render.Canvas, kept *render.Layer) *render.Layer {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		kept = cv.Layer(kept, region)
		kept.Canvas().RoundedRectCorners(render.Rect{X: 8, Y: 8, W: 30, H: 20}, render.UniformCorners(6), red)
		cv.DrawLayer(kept, region, render.BlendNormal)
		return kept
	}
	first := openDevice(t)
	tg := newTarget(t, first, w, h)
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	kept := paint(rec, nil)
	if err := first.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	ls := kept.Backing().(*layerSurface)
	tg.Close()
	first.Close()
	if ls.s.memory != 0 {
		t.Error("closing the device left a kept layer's surface")
	}
	var kepts [2]*render.Layer
	kepts[1] = kept
	parity(t, openDevice(t), w, h, render.DeviceScale{Num: 1, Denom: 1}, 2, func(cv *render.Canvas, _ int) {
		i := 0
		if cv.Recording() != nil {
			i = 1
		}
		kepts[i] = paint(cv, kepts[i])
	})
}

// Tiled image and gradient layers draw natively as the CPU paints them:
// repeating with and without gaps, a lone tile, fractional positions,
// a rounded clip and opacity, at two device scales (#314).
func TestRenderTiles(t *testing.T) {
	d := openDevice(t)
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range img.Pix {
		img.Pix[i] = uint8(31*i + 40)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	still := render.NewStillImage(img)
	pad := render.NewStillImage(image.NewRGBA(image.Rect(0, 0, 5, 2)))
	stops := []render.GradientStop{{Pos: 0, Color: render.RGBA(220, 40, 50, 255)}, {Pos: 1, Color: render.RGBA(30, 90, 220, 160)}}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 180*sc.Num/sc.Denom, 80*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			cv.DrawImageDevice(pad, 0, 0)
			cv.PaintImageTiles(still, render.Tile{X: 3.25, Y: 2.5, W: 7.5, H: 5, RepeatX: true, RepeatY: true}, render.Rect{X: 2, Y: 2, W: 50, H: 34}, render.UniformCorners(9))
			cv.PaintImageTiles(still, render.Tile{X: 60, Y: 4, W: 9, H: 6, GapX: 3.5, GapY: 2, RepeatX: true, RepeatY: true}, render.Rect{X: 56, Y: 2, W: 50, H: 34}, render.Corners{})
			cv.PaintImageTiles(still, render.Tile{X: 120, Y: 6, W: 20, H: 14}, render.Rect{X: 110, Y: 2, W: 60, H: 34}, render.UniformCorners(4))
			prev := cv.PushAlpha(0.6)
			cv.PaintGradientTiles(render.Linear(30, stops...), render.Tile{X: 4, Y: 42, W: 13.5, H: 11, GapX: 2, RepeatX: true, RepeatY: true}, render.Rect{X: 2, Y: 40, W: 80, H: 36}, render.UniformCorners(7))
			cv.PopAlpha(prev)
			cv.PaintGradientTiles(render.Radial(stops...), render.Tile{X: 90, Y: 44, W: 16, H: 12, RepeatX: true}, render.Rect{X: 88, Y: 40, W: 80, H: 36}, render.Corners{})
		})
		if len(d.frame.stats.sprites) != 0 {
			t.Errorf("tiles drew as CPU sprites: %v", d.frame.stats.sprites)
		}
	}
}

// Every blend mode composites a layer over the backdrop on the GPU, as
// the CPU does, byte for byte: translucent and antialiased layer pixels
// over a varied, partly translucent backdrop, at an opacity, with no
// readback (#316).
func TestRenderBlendModes(t *testing.T) {
	d := openDevice(t)
	stops := []render.GradientStop{{Pos: 0, Color: render.RGBA(240, 30, 60, 255)}, {Pos: 0.5, Color: render.RGBA(30, 200, 90, 140)}, {Pos: 1, Color: render.RGBA(40, 70, 250, 220)}}
	back := []render.GradientStop{{Pos: 0, Color: render.RGBA(250, 240, 20, 255)}, {Pos: 1, Color: render.RGBA(20, 30, 120, 90)}}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 64*sc.Num/sc.Denom, 40*sc.Num/sc.Denom
		for m := render.BlendMultiply; m <= render.BlendLuminosity; m++ {
			parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
				cv.Clear(cv.Rect(), 0)
				cv.PaintGradient(render.Rect{W: 64, H: 40}, render.Corners{}, render.Linear(90, back...))
				region := cv.MapRect(render.Rect{X: 4, Y: 4, W: 56, H: 32})
				l := cv.ScratchLayer(region)
				lc := l.Canvas()
				lc.PaintGradient(render.Rect{X: 4, Y: 4, W: 56, H: 16}, render.UniformCorners(6), render.Linear(0, stops...))
				lc.RoundedRect(render.Rect{X: 10, Y: 18, W: 30, H: 16}, 8, render.RGBA(120, 220, 250, 200))
				prev := cv.PushAlpha(0.8)
				cv.DrawLayer(l, region, m)
				cv.PopAlpha(prev)
				l.Release()
			})
			if d.frame.stats.readbacks != 0 || len(d.frame.stats.sprites) != 0 {
				t.Errorf("%s at %d/%d: %d readbacks, sprites %v", m, sc.Num, sc.Denom, d.frame.stats.readbacks, d.frame.stats.sprites)
			}
		}
	}
}

// -lys-refract() bends a layer's bezel on the GPU as the CPU does, byte
// for byte, rounded corners, the region's transparent edge and a pixel
// equally far from two edges included, with no readback (#315).
func TestRenderRefract(t *testing.T) {
	d := openDevice(t)
	stripes := []render.GradientStop{{Pos: 0, Color: render.RGBA(230, 60, 70, 255)}, {Pos: 0.33, Color: render.RGBA(230, 60, 70, 255)}, {Pos: 0.33, Color: render.RGBA(60, 180, 140, 255)}, {Pos: 0.66, Color: render.RGBA(60, 180, 140, 255)}, {Pos: 0.66, Color: render.RGBA(80, 120, 250, 200)}, {Pos: 1, Color: render.RGBA(80, 120, 250, 200)}}
	even := render.FilterShape{Box: render.Rect{X: 10, Y: 8, W: 70, H: 44}, Radii: render.UniformCorners(14)}
	uneven := render.FilterShape{Box: render.Rect{X: 14, Y: 4, W: 51, H: 43}, Radii: render.Corners{TopLeft: 21, TopRight: 29, BottomRight: 39, BottomLeft: 38}}
	for _, tc := range []struct {
		sc            render.DeviceScale
		shape         render.FilterShape
		amount, bezel float64
	}{
		{render.DeviceScale{Num: 1, Denom: 1}, even, 6, 9},
		{render.DeviceScale{Num: 3, Denom: 2}, even, 6, 9},
		{render.DeviceScale{Num: 1, Denom: 1}, uneven, 8, 40},
	} {
		sc := tc.sc
		w, h := 90*sc.Num/sc.Denom, 60*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 1, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			g := render.Linear(60, stripes...)
			g.Extend = render.ExtendRepeat
			cv.PaintGradient(render.Rect{W: 90, H: 60}, render.Corners{}, g)
			area := cv.MapRect(tc.shape.Box)
			snap := cv.ScratchSnapshot(area)
			l := cv.ScratchLayer(area)
			l.Canvas().DrawCanvasDevice(snap.Canvas(), 0, 0)
			var fl render.Filters
			fl.Append(render.FilterOp{Kind: render.FilterRefract, Amount: tc.amount, Bezel: tc.bezel})
			render.ApplyFilters(l, area, &fl, tc.shape)
			cv.DrawLayer(l, area, render.BlendNormal)
			l.Release()
			snap.Release()
		})
		if d.frame.stats.readbacks != 0 {
			t.Errorf("refract of %v at %d/%d read back %d times", tc.shape.Box, sc.Num, sc.Denom, d.frame.stats.readbacks)
		}
	}
}

// A carry brings a target up to date from another: the rects copied
// take the source's pixels, everything else keeps its own, for exported
// targets (the source read in place, as if on screen) and offscreen
// ones alike (#14).
func TestRenderCarriesRectsBetweenTargets(t *testing.T) {
	d := openDevice(t)
	newTarget := map[string]func() (*Target, error){
		"offscreen": func() (*Target, error) { return d.NewOffscreen(32, 16) },
	}
	if d.Exports() {
		mods, err := d.Modifiers(fourcc.ARGB8888)
		if err != nil {
			t.Fatal(err)
		}
		newTarget["exported"] = func() (*Target, error) { return d.NewTarget(32, 16, fourcc.ARGB8888, mods) }
	}
	for name, open := range newTarget {
		t.Run(name, func(t *testing.T) {
			fill := func(col render.Color) *Target {
				tg, err := open()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(tg.Close)
				rec := render.NewRecorder(32, 16, render.DeviceScale{Num: 1, Denom: 1})
				rec.Clear(rec.Rect(), col)
				if err := d.Render(rec.Recording(), tg); err != nil {
					t.Fatal(err)
				}
				return tg
			}
			src, dst := fill(render.RGBA(200, 0, 0, 255)), fill(render.RGBA(0, 0, 200, 255))
			empty := render.NewRecorder(32, 16, render.DeviceScale{Num: 1, Denom: 1})
			before := d.submitted
			carry := Carry{From: src, Rects: []image.Rectangle{image.Rect(0, 0, 8, 16), image.Rect(24, 4, 40, 8)}}
			if err := d.Render(empty.Recording(), dst, carry); err != nil {
				t.Fatal(err)
			}
			if n := d.submitted - before; n != 1 || d.frame.stats.segments != 1 {
				t.Errorf("a frame with a carry made %d submissions over %d segments, want 1 and 1", n, d.frame.stats.segments)
			}
			img, err := dst.ReadPixels()
			if err != nil {
				t.Fatal(err)
			}
			red, blue := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}
			for _, c := range []struct {
				x, y int
				want color.RGBA
			}{{2, 8, red}, {28, 6, red}, {16, 8, blue}, {28, 12, blue}} {
				if got := img.RGBAAt(c.x, c.y); got != c.want {
					t.Errorf("(%d,%d) = %v, want %v", c.x, c.y, got, c.want)
				}
			}
			if err := d.Render(empty.Recording(), dst, Carry{From: dst, Rects: []image.Rectangle{image.Rect(0, 0, 4, 4)}}); err == nil {
				t.Error("a carry from the frame's own target went through")
			}
		})
	}
}

// A carry from a target of another size, as a window resized carries its
// last frame, copies what both hold at their origin and leaves the rest
// of the frame's target as it was.
func TestRenderCarriesFromATargetOfAnotherSize(t *testing.T) {
	d := openDevice(t)
	fill := func(w, h int, col render.Color) *Target {
		tg, err := d.NewOffscreen(w, h)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tg.Close)
		rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		rec.Clear(rec.Rect(), col)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		return tg
	}
	small, big := fill(16, 8, render.RGBA(200, 0, 0, 255)), fill(32, 16, render.RGBA(0, 0, 200, 255))
	empty := render.NewRecorder(32, 16, render.DeviceScale{Num: 1, Denom: 1})
	if err := d.Render(empty.Recording(), big, Carry{From: small, Rects: []image.Rectangle{image.Rect(0, 0, 32, 16)}}); err != nil {
		t.Fatal(err)
	}
	img, err := big.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	red, blue := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{{0, 0, red}, {15, 7, red}, {16, 7, blue}, {15, 8, blue}, {31, 15, blue}} {
		if got := img.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("(%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func scrollScene(rec *render.Canvas, w, scroll int) {
	rec.Clear(rec.Rect(), render.RGB(240, 240, 240))
	for row := range 40 {
		y := row*16 - scroll
		rec.FillRectDevice(render.Rect{X: 4, Y: y, W: w - 8, H: 8}, render.RGB(uint8(row*6), 80, uint8(240-row*5)))
	}
}

func TestAShiftedCarryScrollsLikeAFullRepaint(t *testing.T) {
	d := openDevice(t)
	const w, h, step = 96, 64, 9
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	t.Cleanup(rec.Recording().End)
	strip := render.Rect{Y: h - step, W: w, H: step}
	for name, previous := range map[string]func(self *Target) *Target{
		"the target itself": func(self *Target) *Target { return self },
		"the previous buffer": func(*Target) *Target {
			other := newTarget(t, d, w, h)
			rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
			scrollScene(rec, w, 0)
			if err := d.Render(rec.Recording(), other); err != nil {
				t.Fatal(err)
			}
			return other
		},
	} {
		t.Run(name, func(t *testing.T) {
			tg := newTarget(t, d, w, h)
			rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
			scrollScene(rec, w, 0)
			if err := d.Render(rec.Recording(), tg); err != nil {
				t.Fatal(err)
			}
			from := previous(tg)
			rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
			prev := rec.PushClipDevice(strip)
			scrollScene(rec, w, step)
			rec.PopClip(prev)
			before := d.submitted
			carry := Carry{From: from, Rects: []image.Rectangle{image.Rect(0, 0, w, h-step)}, Offset: image.Pt(0, step)}
			if err := d.Render(rec.Recording(), tg, carry); err != nil {
				t.Fatal(err)
			}
			if n := d.submitted - before; n != 1 {
				t.Errorf("%d submissions, want 1", n)
			}
			if a := d.args.passBegin.RenderArea; int(a.Offset.Y) != h-step || int(a.Extent.Height) != step {
				t.Errorf("the frame painted %+v, want the exposed strip", a)
			}
			got, err := tg.ReadPixels()
			if err != nil {
				t.Fatal(err)
			}
			whole := newTarget(t, d, w, h)
			rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
			scrollScene(rec, w, step)
			if err := d.Render(rec.Recording(), whole); err != nil {
				t.Fatal(err)
			}
			want, err := whole.ReadPixels()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Error("the scrolled frame differs from a full repaint")
			}
		})
	}
}

func TestCarriesApplyInOrderAndDisjointOnesCostNoBarrier(t *testing.T) {
	d := openDevice(t)
	const w, h = 32, 16
	fill := func(col render.Color) *Target {
		tg := newTarget(t, d, w, h)
		rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		defer rec.Recording().End()
		rec.Clear(rec.Rect(), col)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		return tg
	}
	red, green, dst := fill(render.RGB(200, 0, 0)), fill(render.RGB(0, 200, 0)), fill(render.RGB(0, 0, 200))
	empty := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	t.Cleanup(empty.Recording().End)
	run := func(carries ...Carry) *image.RGBA {
		t.Helper()
		if err := d.Render(empty.Recording(), dst, carries...); err != nil {
			t.Fatal(err)
		}
		px, err := dst.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		return px
	}
	px := run(Carry{From: red, Rects: []image.Rectangle{image.Rect(0, 0, 8, 8)}}, Carry{From: green, Rects: []image.Rectangle{image.Rect(8, 0, 16, 8)}})
	if n := d.frame.stats.carryBarriers; n != 0 {
		t.Errorf("disjoint carries placed %d barriers", n)
	}
	if px.RGBAAt(4, 4) != (color.RGBA{200, 0, 0, 255}) || px.RGBAAt(12, 4) != (color.RGBA{0, 200, 0, 255}) {
		t.Errorf("disjoint carries drew %v and %v", px.RGBAAt(4, 4), px.RGBAAt(12, 4))
	}
	px = run(Carry{From: red, Rects: []image.Rectangle{image.Rect(0, 0, 20, 16)}}, Carry{From: green, Rects: []image.Rectangle{image.Rect(10, 0, 32, 16)}})
	if n := d.frame.stats.carryBarriers; n != 1 {
		t.Errorf("overlapping carries placed %d barriers, want 1", n)
	}
	if got := px.RGBAAt(15, 8); got != (color.RGBA{0, 200, 0, 255}) {
		t.Errorf("the overlap holds %v, want the second carry's", got)
	}
	if got := px.RGBAAt(5, 8); got != (color.RGBA{200, 0, 0, 255}) {
		t.Errorf("the first carry's own part holds %v", got)
	}
}

func TestALayerReusedInTheNextListCompositesOnTheGPU(t *testing.T) {
	d := openDevice(t)
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 96*sc.Num/sc.Denom, 72*sc.Num/sc.Denom
		var kept [2]*render.Layer
		var reused [2][]bool
		parity(t, d, w, h, sc, 3, func(cv *render.Canvas, frame int) {
			i := 0
			if cv.Recording() != nil {
				i = 1
			}
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			region := cv.MapRect(render.Rect{X: 4, Y: 4, W: 50, H: 36})
			ok := cv.ReuseLayer(kept[i], region)
			reused[i] = append(reused[i], ok)
			if !ok {
				kept[i] = cv.Layer(kept[i], region)
				kc := kept[i].Canvas()
				kc.RoundedRectCorners(render.Rect{X: 6, Y: 6, W: 40, H: 26}, render.UniformCorners(8), red)
				kc.FillRect(render.Rect{X: 26, Y: 16, W: 26, H: 22}, blue)
			}
			cv.Composite(kept[i], region, render.Rotate(float64(4*frame)).About(30, 22), 0.85)
			area := cv.MapRect(render.Rect{X: 2, Y: 40, W: 90, H: 30})
			s := cv.ScratchLayer(area)
			s.Canvas().Composite(kept[i], region, render.Translate(float64(40*sc.Num/sc.Denom), float64(36*sc.Num/sc.Denom)), 1)
			cv.DrawLayer(s, cv.MapRect(render.Rect{X: 2, Y: 50, W: 90, H: 12}), render.BlendNormal)
			s.Release()
		})
		for i, got := range reused {
			if want := []bool{false, true, true}; fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("scale %d/%d canvas %d: ReuseLayer %v, want %v", sc.Num, sc.Denom, i, got, want)
			}
		}
	}
}

func TestALayerOfAClosedDeviceIsNotReused(t *testing.T) {
	const w, h = 32, 24
	region := render.Rect{X: 2, Y: 2, W: 20, H: 16}
	d := openDevice(t)
	tg := newTarget(t, d, w, h)
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	kept := rec.Layer(nil, region)
	kept.Canvas().FillRect(region, render.RGBA(220, 40, 50, 255))
	rec.Composite(kept, region, render.Identity, 1)
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	if !rec.ReuseLayer(kept, region) {
		t.Fatal("a layer the device holds was not reused")
	}
	rec.ResetRecorder(w*2, h, render.DeviceScale{Num: 1, Denom: 1})
	if rec.ReuseLayer(kept, region) {
		t.Error("a layer held for another target size was reused")
	}
	tg.Close()
	d.Close()
	rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	if rec.ReuseLayer(kept, region) {
		t.Error("a layer of a closed device was reused")
	}
}

// A draw that covers no pixel of its target (a layer composited off
// the target, as a fully hidden Revealer composites its child)
// records nothing: a render pass over no area is invalid.
func TestADrawCoveringNothingIsDropped(t *testing.T) {
	d := openDevice(t)
	red := render.RGBA(220, 40, 50, 255)
	kept := map[bool]*render.Layer{}
	parity(t, d, 64, 48, render.DeviceScale{Num: 1, Denom: 1}, 1, func(cv *render.Canvas, _ int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		cv.FillRect(render.Rect{X: 40, Y: 20, W: 8, H: 8}, red)
		region := render.Rect{X: 4, Y: 4, W: 20, H: 10}
		l := cv.Layer(kept[cv.Recording() != nil], region)
		kept[cv.Recording() != nil] = l
		l.Canvas().FillRect(region, red)
		cv.Composite(l, region, render.Translate(-200, 0), 1)
	})
}

func TestRenderDrawsWhatAFullOpaqueCoverHidesAsTheCPUDoes(t *testing.T) {
	d := openDevice(t)
	red, blue, green := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180), render.RGBA(20, 200, 60, 255)
	shapes := func(cv *render.Canvas, dx int) {
		cv.FillRect(render.Rect{X: 4 + dx, Y: 4, W: 40, H: 20}, red)
		cv.RoundedRect(render.Rect{X: 20 + dx, Y: 12, W: 50, H: 30}, 8, blue)
		cv.Line(2, 50, 90, 60, 3, red)
	}
	scenes := []func(cv *render.Canvas){
		func(cv *render.Canvas) {
			shapes(cv, 0)
			cv.Clear(cv.Rect(), green)
			shapes(cv, 10)
		},
		func(cv *render.Canvas) {
			shapes(cv, 0)
			cv.FillRect(cv.Rect(), render.RGBA(0, 0, 40, 120))
		},
		func(cv *render.Canvas) {
			shapes(cv, 5)
			prev := cv.PushAlpha(0.5)
			cv.FillRect(cv.Rect(), green)
			cv.PopAlpha(prev)
		},
		func(cv *render.Canvas) {
			shapes(cv, 0)
			b := cv.PushBrightness(1.3)
			cv.FillRect(cv.Rect(), green)
			cv.PopBrightness(b)
			shapes(cv, 20)
		},
		func(cv *render.Canvas) {
			shapes(cv, 0)
			cv.Clear(cv.Rect(), 0)
			cv.FillRect(render.Rect{X: 30, Y: 30, W: 20, H: 20}, blue)
		},
		func(cv *render.Canvas) {
			shapes(cv, 0)
			area := cv.MapRect(render.Rect{X: 10, Y: 10, W: 50, H: 30})
			snap := cv.ScratchSnapshot(area)
			cv.Clear(cv.Rect(), green)
			cv.DrawLayer(snap, area, render.BlendNormal)
			snap.Release()
		},
		func(cv *render.Canvas) {
			shapes(cv, 0)
			clip := cv.PushClip(render.Rect{X: 8, Y: 8, W: 30, H: 30})
			cv.Clear(cv.Rect(), green)
			cv.PopClip(clip)
		},
		func(cv *render.Canvas) {
			region := cv.MapRect(render.Rect{X: 6, Y: 6, W: 40, H: 30})
			l := cv.ScratchLayer(region)
			l.Canvas().RoundedRect(render.Rect{X: 8, Y: 8, W: 36, H: 26}, 6, red)
			shapes(cv, 0)
			cv.Clear(cv.Rect(), green)
			cv.Composite(l, region, render.Translate(20, 10), 0.9)
			l.Release()
		},
		func(cv *render.Canvas) {
			shapes(cv, 0)
			region := cv.MapRect(render.Rect{X: 10, Y: 10, W: 40, H: 30})
			l := cv.ScratchLayer(region)
			l.Canvas().FillRect(render.Rect{X: 10, Y: 10, W: 40, H: 30}, blue)
			cv.DrawLayer(l, region, render.BlendMultiply)
			l.Release()
			cv.FillRect(cv.Rect(), green)
			cv.FillRect(render.Rect{X: 40, Y: 40, W: 30, H: 10}, blue)
		},
		func(cv *render.Canvas) {
			shapes(cv, 15)
		},
	}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		parity(t, d, 96*sc.Num/sc.Denom, 72*sc.Num/sc.Denom, sc, len(scenes), func(cv *render.Canvas, frame int) {
			scenes[frame](cv)
		})
	}
}

func TestARecordingEndingInAFullOpaqueClearCostsTheClearAlone(t *testing.T) {
	d := openDevice(t)
	const size, rects = 64, 64
	tg := newTarget(t, d, size, size)
	rec := render.NewRecorder(size, size, render.DeviceScale{Num: 1, Denom: 1})
	all := render.Rect{W: size, H: size}
	green := render.RGBA(0, 255, 0, 255)
	drawn := func(units int, cleared bool) int {
		t.Helper()
		rec.ResetRecorder(size, size, render.DeviceScale{Num: 1, Denom: 1})
		for i := range units {
			rec.RoundedRect(all, 8, render.RGBA(uint8(i), 0, 0, 255))
		}
		if cleared {
			rec.Clear(all, green)
		}
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		return d.frame.stats.drawn
	}
	busy := drawn(rects, false)
	alone := drawn(0, true)
	hidden := drawn(rects, true)
	if busy < rects {
		t.Fatalf("%d rounded rects drew %d primitives", rects, busy)
	}
	if hidden != alone {
		t.Errorf("%d rounded rects hidden by a full opaque clear drew %d primitives, the clear alone %d", rects, hidden, alone)
	}
	if got := readTarget(t, tg).RGBAAt(size/2, size/2); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("the hidden rects then the clear left %v", got)
	}
}

// A snapshot taken inside a kept layer smaller than the region it asks
// for copies only what the layer holds, as on the CPU: a notification
// card's exit snapshots the backdrop under its card inside the
// revealer's layer.
func TestRenderSnapshotOfASmallerLayerCopiesWhatItHolds(t *testing.T) {
	d := openDevice(t)
	kept, snaps := map[bool]*render.Layer{}, map[bool]*render.Layer{}
	parity(t, d, 120, 90, render.DeviceScale{Num: 1, Denom: 1}, 2, func(cv *render.Canvas, _ int) {
		recorded := cv.Recording() != nil
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		card := render.Rect{X: 18, Y: 18, W: 60, H: 40}
		a := cv.Layer(kept[recorded], card)
		kept[recorded] = a
		ac := a.Canvas()
		ac.RoundedRect(card, 8, render.RGBA(220, 40, 50, 255))
		wide := render.Rect{X: 0, Y: 18, W: 100, H: 50}
		snap := ac.Snapshot(snaps[recorded], wide)
		snaps[recorded] = snap
		cv.DrawLayer(snap, wide, render.BlendNormal)
	})
}

// A layer kept from a larger frame composites onto a smaller one moved
// by a translation, as on the CPU: what it draws comes from all of the
// layer, past the smaller frame's edge too, as a window that shrank
// fades out the frame it kept about its centre.
func TestALayerKeptFromALargerFrameCompositesWhole(t *testing.T) {
	d := openDevice(t)
	const bigW, bigH, w, h = 64, 48, 32, 24
	scene := func(cv *render.Canvas) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		for i := range 8 {
			cv.FillRect(render.Rect{X: 8 * i, Y: 6 * i, W: 8, H: 6}, render.RGBA(uint8(30*i), 200, uint8(240-30*i), 255))
		}
	}
	whole := render.Rect{W: bigW, H: bigH}
	shift := render.Translate(-(bigW-w)/2, -(bigH-h)/2)

	rec := render.NewRecorder(bigW, bigH, render.DeviceScale{Num: 1, Denom: 1})
	scene(rec)
	kept := rec.Snapshot(nil, whole)
	if err := d.Render(rec.Recording(), newTarget(t, d, bigW, bigH)); err != nil {
		t.Fatal(err)
	}
	small := newTarget(t, d, w, h)
	rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	rec.Clear(rec.Rect(), render.RGBA(0, 0, 0, 255))
	rec.Composite(kept, whole, shift, 1)
	if err := d.Render(rec.Recording(), small); err != nil {
		t.Fatal(err)
	}
	got := readTarget(t, small)

	buf := make([]byte, render.Stride(bigW)*bigH)
	big := render.New(buf, render.Stride(bigW), bigW, bigH)
	scene(big)
	cpuKept := big.Snapshot(nil, whole)
	want := make([]byte, render.Stride(w)*h)
	cpu := render.New(want, render.Stride(w), w, h)
	cpu.Clear(cpu.Rect(), render.RGBA(0, 0, 0, 255))
	cpu.Composite(cpuKept, whole, shift, 1)

	for y := range h {
		for x := range w {
			c := render.ColorFromBytes(want[y*render.Stride(w)+x*4:])
			if g, wc := got.RGBAAt(x, y), (color.RGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()}); g != wc {
				t.Fatalf("(%d, %d): gpu %v, cpu %v", x, y, g, wc)
			}
		}
	}
	if c := render.ColorFromBytes(want[(h-1)*render.Stride(w)+(w-1)*4:]); c.G() != 200 {
		t.Errorf("the smaller frame's far corner shows %v, want the kept layer's diagonal from past its edge", c)
	}
}

// A page cross-fade draws in one pass, under the canvas's clip,
// opacity and brightness, the pixels the CPU blends.
func TestRenderCompositeCrossFadeMatchesTheCPUInOnePass(t *testing.T) {
	d := openDevice(t)
	pages := map[bool][2]*render.Layer{}
	parity(t, d, 160, 120, render.DeviceScale{Num: 3, Denom: 2}, 3, func(cv *render.Canvas, frame int) {
		recorded := cv.Recording() != nil
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		whole := cv.Rect()
		ps := pages[recorded]
		if frame == 0 {
			for i, col := range [2]render.Color{render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)} {
				ps[i] = cv.Layer(ps[i], whole)
				pc := ps[i].Canvas()
				pc.RoundedRect(render.Rect{X: 8 + 20*i, Y: 10, W: 70, H: 50}, 9, col)
				pc.FillRect(render.Rect{X: 4, Y: 64, W: 90, H: 12}, render.RGBA(240, 240, 240, 255))
			}
			pages[recorded] = ps
		}
		prevClip := cv.PushClip(render.Rect{X: 2, Y: 4, W: 96, H: 70})
		prevAlpha := cv.PushAlpha([]float64{1, 0.7, 0.4}[frame])
		prevBright := cv.PushBrightness([]float64{1, 1.2, 0.8}[frame])
		cv.CompositeCrossFade(ps[0], ps[1], whole, []float64{0.25, 0.5, 0.9}[frame])
		cv.PopBrightness(prevBright)
		cv.PopAlpha(prevAlpha)
		cv.PopClip(prevClip)
	})
	if st := d.LastFrameStats(); st.Passes != 1 {
		t.Errorf("a cross-fade frame over kept pages took %d passes, want 1", st.Passes)
	}
}

// A still picture drawn through a map, scaled and moved, turned, from a
// sub-image with its own origin and under an opacity, matches the CPU,
// the scaled and moved one within the fixed-point sample's 1 per
// channel, and its texture uploads once: the frames after draw it again
// without an upload.
func TestRenderImageMappedMatchesTheCPUAndUploadsOnce(t *testing.T) {
	d := openDevice(t)
	rgba := image.NewRGBA(image.Rect(0, 0, 48, 36))
	for y := range 36 {
		for x := range 48 {
			a := uint8(255 - 3*x)
			rgba.SetRGBA(x, y, color.RGBA{R: uint8(5*x) / 2 * a / 255, G: uint8(7*y) * a / 255, B: uint8(x*y) * a / 255, A: a})
		}
	}
	still := render.NewStillImage(rgba)
	sub := still.SubImage(image.Rect(8, 6, 40, 30))
	parityWithin(t, d, gputest.AxisSampleDiff, 160, 120, render.DeviceScale{Num: 3, Denom: 2}, 3, func(cv *render.Canvas, frame int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		z := []float64{1, 1.37, 0.71}[frame]
		cv.DrawImageMapped(still, render.Rect{W: 48, H: 36}, render.Translate(10.5, 6).Mul(render.Scale(z, z)))
		prev := cv.PushAlpha(0.6)
		cv.DrawImageMapped(sub, render.Rect{X: 8, Y: 6, W: 32, H: 24}, render.Translate(120, 40).Mul(render.Rotate(15)).Mul(render.Scale(z, z*1.2)))
		cv.PopAlpha(prev)
	})
	if st := d.LastFrameStats(); st.TextureUploads != 0 {
		t.Errorf("a frame zooming a kept picture uploaded %d textures, want none", st.TextureUploads)
	}
}

// fixtureFont is a font of the render package's fixtures, its path
// under their testdata.
func fixtureFont(t *testing.T, path string) *render.Typeface {
	t.Helper()
	data, err := os.ReadFile("../render/testdata/" + path)
	if err != nil {
		t.Fatal(err)
	}
	tf, err := render.LoadFont(data)
	if err != nil {
		t.Fatal(err)
	}
	return tf
}

// A retained canvas draws from its texture as the CPU blits it, faded,
// clipped and at a fractional scale, before and after a draw changes
// part of it.
func TestRenderRetainedCanvas(t *testing.T) {
	d := openDevice(t)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 160*sc.Num/sc.Denom, 100*sc.Num/sc.Denom
		src := render.NewRetainedCanvas(90*sc.Num/sc.Denom, 60*sc.Num/sc.Denom, sc)
		src.Draw(render.Rect{W: 90, H: 60}, func(cv *render.Canvas) {
			cv.RoundedRect(render.Rect{X: 4, Y: 4, W: 80, H: 50}, 8, render.RGBA(30, 90, 200, 200))
		})
		parity(t, d, w, h, sc, 3, func(cv *render.Canvas, frame int) {
			if frame == 2 {
				src.Draw(render.Rect{X: 20, Y: 10, W: 30, H: 20}, func(cv *render.Canvas) {
					cv.FillRect(render.Rect{X: 20, Y: 10, W: 30, H: 20}, render.RGB(240, 200, 20))
				})
			}
			cv.Clear(cv.Rect(), render.RGB(16, 18, 24))
			at := cv.MapRect(render.Rect{X: 6, Y: 6})
			cv.DrawRetained(src, at.X, at.Y)
			prev := cv.PushAlpha(0.5)
			clip := cv.PushClip(render.Rect{X: 70, Y: 40, W: 60, H: 40})
			at = cv.MapRect(render.Rect{X: 60, Y: 30})
			cv.DrawRetained(src, at.X, at.Y)
			cv.PopClip(clip)
			cv.PopAlpha(prev)
		})
	}
}

// Black-and-white bitmap strikes draw from the mask atlas as the CPU
// tints them, at the strike's size and scaled, faded and clipped.
func TestRenderBlackAndWhiteStrikes(t *testing.T) {
	d := openDevice(t)
	face := fixtureFont(t, "bitmap/mono-strike.otb")
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 160*sc.Num/sc.Denom, 80*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 2, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			face.Shape("WoW", 12).Draw(cv, 4, 20, render.RGB(240, 240, 240))
			prev := cv.PushAlpha(0.5)
			face.Shape("oWo", 20).Draw(cv, 40, 30, render.RGB(240, 120, 40))
			cv.PopAlpha(prev)
			clip := cv.PushClip(render.Rect{X: 4, Y: 40, W: 30, H: 14})
			face.Shape("WW", 24).Draw(cv, 4, 66, render.RGB(240, 240, 240))
			cv.PopClip(clip)
		})
	}
}

// Color glyphs, COLR, OT-SVG and sbix, draw from their rasters as the
// CPU blends them, faded, brightened and clipped.
func TestRenderColorGlyphs(t *testing.T) {
	d := openDevice(t)
	faces := []*render.Typeface{fixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf"), fixtureFont(t, "color/twemoji_smiley-picosvg.ttf"), fixtureFont(t, "color/twemoji_smiley-sbix.ttf")}
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		w, h := 200*sc.Num/sc.Denom, 110*sc.Num/sc.Denom
		parity(t, d, w, h, sc, 2, func(cv *render.Canvas, _ int) {
			cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
			for i, face := range faces {
				x := 4 + 64*i
				face.Shape("\U0001F601", 28).Draw(cv, x, 34, render.RGB(240, 240, 240))
				prev := cv.PushAlpha(0.5)
				bright := cv.PushBrightness(1.3)
				face.Shape("\U0001F601", 20).Draw(cv, x+30, 30, render.RGB(240, 240, 240))
				cv.PopBrightness(bright)
				cv.PopAlpha(prev)
				clip := cv.PushClip(render.Rect{X: x, Y: 60, W: 40, H: 22})
				face.Shape("\U0001F601", 40).Draw(cv, x, 100, render.RGB(240, 240, 240))
				cv.PopClip(clip)
			}
		})
	}
}

func TestALongDiagonalLineDrawsAlongItselfAsTheCPUDoes(t *testing.T) {
	d := openDevice(t)
	const w, h = 300, 300
	red := render.RGBA(220, 40, 50, 255)
	parity(t, d, w, h, render.DeviceScale{Num: 3, Denom: 2}, 1, func(cv *render.Canvas, _ int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		cv.Line(2, 3, 195, 190, 2, red)
		cv.Line(10, 150, 190, 140, 3, red)
		cv.Line(100, 10, 101, 195, 1, red)
	})
	area := 0
	for q := range lineQuads(render.LineOf(2, 3, 195, 190, 2, render.DeviceScale{Num: 3, Denom: 2}), render.Rect{W: w, H: h}) {
		area += q.W * q.H
	}
	if area == 0 || area > w*h/10 {
		t.Errorf("the diagonal draws quads of %d pixels, want a tenth of its %d px box at most", area, w*h)
	}
}
