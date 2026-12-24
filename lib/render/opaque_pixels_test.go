package render_test

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
)

func TestAListDroppingWhatFillsCoverPaintsWhatPaintingItAllDoes(t *testing.T) {
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, render.FractionalScale(150)} {
		w, h := 120*sc.Num/sc.Denom, 90*sc.Num/sc.Denom
		stride := render.Stride(w)
		rec := render.NewRecorder(w, h, sc)
		defer rec.Recording().End()
		for seed := range uint64(150) {
			want, got := make([]byte, stride*h), make([]byte, stride*h)
			gputest.PaintCovered(render.NewScaled(want, stride, w, h, sc), seed)
			rec.ResetRecorder(w, h, sc)
			gputest.PaintCovered(rec, seed)
			rec.Recording().Raster(render.NewScaled(got, stride, w, h, sc))
			if !bytes.Equal(want, got) {
				t.Errorf("frame %d at %d/%d differs from one painting everything", seed, sc.Num, sc.Denom)
			}
		}
	}
}
