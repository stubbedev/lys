package widget

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// glassOver paints a 120x80 glass card, saturated and blurred, over
// a backdrop drawn by under, with and without the glass class.
func glassOver(t *testing.T, under func(cv *render.Canvas)) (glass, plain []byte) {
	t.Helper()
	loadCSS(t, `.frost { backdrop-filter: blur(6px) saturate(1.8) contrast(1.4); border-radius: 8px; }`)
	paint := func(withGlass bool) []byte {
		card := NewBox(Column, 0, 0)
		card.SetSizeRequest(80, 40)
		if withGlass {
			card.AddClass("frost")
		}
		root := NewBox(Column, 20, 20).Append(card, false)
		SizeWithin(root, Size{W: 120, H: 80})
		root.Arrange(render.Rect{W: 120, H: 80})
		buf := make([]byte, render.Stride(120)*80)
		cv := render.NewScaled(buf, render.Stride(120), 120, 80, render.DeviceScale{Num: 3, Denom: 2})
		under(cv)
		root.Paint(cv)
		return buf
	}
	return paint(true), paint(false)
}

func TestAGlassCardOverATransparentBackdropPaintsWhatAPlainOneDoes(t *testing.T) {
	glass, plain := glassOver(t, func(*render.Canvas) {})
	if !bytes.Equal(glass, plain) {
		for i := range glass {
			if glass[i] != plain[i] {
				t.Fatalf("a backdrop filter over transparent pixels changed them: byte %d (%d,%d) is %d, plain %d", i, i%render.Stride(120)/4, i/render.Stride(120), glass[i], plain[i])
			}
		}
	}
}

func TestAGlassCardOverAPaintedBackdropStillFiltersIt(t *testing.T) {
	glass, plain := glassOver(t, func(cv *render.Canvas) {
		cv.FillRect(render.Rect{X: 30, Y: 25, W: 30, H: 10}, render.RGB(200, 40, 40))
	})
	if bytes.Equal(glass, plain) {
		t.Error("a backdrop filter over a painted backdrop left it as it was")
	}
}

// glassOps records the glass card over a transparent clear, with what
// under draws first, and counts the ops.
func glassOps(t *testing.T, under func(cv *render.Canvas)) int {
	t.Helper()
	loadCSS(t, `.frost { backdrop-filter: blur(6px) saturate(1.8) contrast(1.4); border-radius: 8px; }`)
	card := NewBox(Column, 0, 0)
	card.SetSizeRequest(80, 40)
	card.AddClass("frost")
	root := NewBox(Column, 20, 20).Append(card, false)
	SizeWithin(root, Size{W: 120, H: 80})
	root.Arrange(render.Rect{W: 120, H: 80})
	rec := render.NewRecorder(180, 120, render.DeviceScale{Num: 3, Denom: 2})
	rec.ClearDevice(rec.Rect(), 0)
	under(rec)
	root.Paint(rec)
	l := rec.Recording()
	defer l.End()
	return l.Len()
}

// On the GPU path too, a glass card over a surface it cleared records
// no backdrop work (a snapshot, filters, a mask, a layer drawn back):
// an OSD or a notification over its transparent surface draws in one
// pass. Over something painted it still records it.
func TestAGlassCardOverAClearedSurfaceRecordsNoBackdrop(t *testing.T) {
	clear := glassOps(t, func(*render.Canvas) {})
	painted := glassOps(t, func(cv *render.Canvas) {
		cv.FillRect(render.Rect{X: 30, Y: 25, W: 30, H: 10}, render.RGB(200, 40, 40))
	})
	if clear > 1 {
		t.Errorf("a glass card over a cleared surface recorded %d ops, want only the clear", clear)
	}
	if painted < clear+5 {
		t.Errorf("a glass card over a painted backdrop recorded %d ops, want its backdrop work", painted)
	}
}
