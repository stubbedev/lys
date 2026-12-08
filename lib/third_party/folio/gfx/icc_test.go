package gfx

import (
	"testing"

	"github.com/stubbedev/lys/lib/icc/icctest"
)

// A profile of a matrix converts by it, one of tables by its table, an
// sRGB one and an unreadable one by nothing.
func TestParseICCReadsMatricesAndTables(t *testing.T) {
	s := icctest.SRGBColorants
	srgb := icctest.Profile("RGB ", "XYZ ", icctest.Shaper(s[0], s[1], s[2], icctest.SRGBCurve())...)
	if ParseICC(srgb) != nil {
		t.Error("an sRGB profile converts")
	}
	if ParseICC([]byte("not a profile")) != nil {
		t.Error("bytes of no profile convert")
	}
	wide := icctest.Profile("RGB ", "XYZ ", icctest.Shaper(s[0], s[1], s[2], icctest.Gamma(1.8))...)
	if p := ParseICC(wide); p == nil || p.Components() != 3 {
		t.Fatalf("a gamma 1.8 RGB profile is %v", p)
	}
	invert := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 {
		return [3]float64{1 - in[0], 0.5, 0.5}
	}}
	p := ParseICC(icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: invert.Lut16()}))
	if p == nil {
		t.Fatal("a profile of a table does not convert")
	}
	if r, g, b := p.ToRGB([]float32{1, 0, 0}); r > 0.01 || g > 0.01 || b > 0.01 {
		t.Errorf("a red the table makes L 0 converts to %v %v %v, want black", r, g, b)
	}
}
