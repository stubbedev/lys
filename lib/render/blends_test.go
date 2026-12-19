package render

import "testing"

type fakeBacking struct{}

func (fakeBacking) Holds(int, int, Rect) bool { return true }
func (fakeBacking) Free()                     {}

func TestBlendsCountTheOverBlendsAtEachPixel(t *testing.T) {
	opaque, half := RGBA(200, 40, 30, 255), RGBA(20, 90, 200, 128)
	tests := []struct {
		name  string
		paint func(cv *Canvas)
		want  int
	}{
		{"an opaque fill over a painted pixel", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			cv.FillRect(cv.Rect(), RGBA(1, 2, 3, 255))
		}, 0},
		{"a translucent fill over nothing", func(cv *Canvas) { cv.FillRect(cv.Rect(), half) }, 0},
		{"a translucent fill over a painted pixel", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			cv.FillRect(cv.Rect(), half)
		}, 1},
		{"two translucent fills stacked", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			cv.FillRect(cv.Rect(), half)
			cv.FillRect(cv.Rect(), half)
		}, 2},
		{"a copy over stacked fills", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			cv.FillRect(cv.Rect(), half)
			cv.Clear(cv.Rect(), half)
		}, 0},
		{"an opaque fill over stacked fills", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			cv.FillRect(cv.Rect(), half)
			cv.FillRect(cv.Rect(), opaque)
		}, 0},
		{"a translucent layer with a blend in it over a painted pixel", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			l := cv.ScratchLayer(cv.Rect())
			l.Canvas().FillRect(cv.Rect(), opaque)
			l.Canvas().FillRect(cv.Rect(), half)
			prev := cv.PushAlpha(0.5)
			cv.DrawLayer(l, cv.Rect(), BlendNormal)
			cv.PopAlpha(prev)
			l.Release()
		}, 2},
		{"an opaque layer with a blend in it over a painted pixel", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			l := cv.ScratchLayer(cv.Rect())
			l.Canvas().FillRect(cv.Rect(), opaque)
			l.Canvas().FillRect(cv.Rect(), half)
			cv.DrawLayer(l, cv.Rect(), BlendNormal)
			l.Release()
		}, 1},
		{"a multiply of an exact layer over an exact backdrop", func(cv *Canvas) {
			cv.FillRect(cv.Rect(), opaque)
			l := cv.ScratchLayer(cv.Rect())
			l.Canvas().FillRect(cv.Rect(), half)
			cv.DrawLayer(l, cv.Rect(), BlendMultiply)
			l.Release()
		}, 0},
	}
	for _, tt := range tests {
		rec := NewRecorder(4, 3, DeviceScale{Num: 1, Denom: 1})
		tt.paint(rec)
		b := NewBlends(4, 3, DeviceScale{Num: 1, Denom: 1})
		b.Play(rec.Recording())
		for y := range 3 {
			for x := range 4 {
				if got := b.At(x, y); got != tt.want {
					t.Errorf("%s: (%d, %d) holds %d blends, want %d", tt.name, x, y, got, tt.want)
				}
			}
		}
		b.Close()
	}
}

func TestBlendsCountOnlyThePixelsADrawReaches(t *testing.T) {
	rec := NewRecorder(4, 1, DeviceScale{Num: 1, Denom: 1})
	rec.FillRect(Rect{W: 4, H: 1}, RGBA(200, 40, 30, 255))
	rec.FillRect(Rect{X: 1, W: 2, H: 1}, RGBA(20, 90, 200, 128))
	b := NewBlends(4, 1, DeviceScale{Num: 1, Denom: 1})
	defer b.Close()
	b.Play(rec.Recording())
	for x, want := range []int{0, 1, 1, 0} {
		if got := b.At(x, 0); got != want {
			t.Errorf("(%d, 0) holds %d blends, want %d", x, got, want)
		}
	}
}

func TestBlendsCarryAKeptLayerAcrossFrames(t *testing.T) {
	scale := DeviceScale{Num: 1, Denom: 1}
	b := NewBlends(2, 2, scale)
	defer b.Close()
	rec := NewRecorder(2, 2, scale)
	l := rec.Layer(nil, rec.Rect())
	l.Canvas().FillRect(rec.Rect(), RGBA(200, 40, 30, 255))
	l.Canvas().FillRect(rec.Rect(), RGBA(20, 90, 200, 128))
	b.Play(rec.Recording())
	l.SetBacking(fakeBacking{})
	rec.ResetRecorder(2, 2, scale)
	rec.FillRect(rec.Rect(), RGBA(10, 10, 10, 255))
	rec.DrawLayer(l, rec.Rect(), BlendNormal)
	b.Play(rec.Recording())
	if got := b.At(1, 1); got != 1 {
		t.Errorf("the kept layer's blend reaches the next frame as %d blends, want 1", got)
	}
	if _, ok := l.Backing().(fakeBacking); !ok {
		t.Errorf("the layer is backed by %T after the replay, want the backing another player gave it", l.Backing())
	}
}

func TestStretchIsHowFarABlendModeCarriesItsInputs(t *testing.T) {
	src, dst := RGBA(120, 220, 250, 200), RGBA(250, 240, 20, 255)
	if got := stretch(BlendMultiply, src, dst, 0, 0); got != 0 {
		t.Errorf("exact inputs stretch to %d, want 0", got)
	}
	if got := stretch(BlendMultiply, src, dst, 1, 0); got < 1 {
		t.Errorf("a source off by one stretches a multiply to %d, want at least 1", got)
	}
	grey := RGBA(128, 129, 128, 255)
	if got := stretch(BlendHue, grey, dst, 1, 0); got < 2 {
		t.Errorf("a near-grey source off by one stretches a hue to %d, want at least 2", got)
	}
}

func TestBlendsLeaveALayerWithoutABackingWithoutOne(t *testing.T) {
	scale := DeviceScale{Num: 1, Denom: 1}
	b := NewBlends(2, 2, scale)
	defer b.Close()
	rec := NewRecorder(2, 2, scale)
	l := rec.Layer(nil, rec.Rect())
	l.Canvas().FillRect(rec.Rect(), RGBA(200, 40, 30, 255))
	rec.DrawLayer(l, rec.Rect(), BlendNormal)
	b.Play(rec.Recording())
	if l.Backing() != nil {
		t.Errorf("a layer no player had backed is backed by %T after the replay", l.Backing())
	}
}
