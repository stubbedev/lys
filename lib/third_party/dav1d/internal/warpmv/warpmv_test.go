package warpmv

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

func ints(t *testing.T, l dsptest.Line, from, n int) []int {
	t.Helper()
	v := make([]int, n)
	for i := range v {
		v[i] = l.Int(t, from+i)
	}
	return v
}

func matrixOf(v []int) [6]int32 {
	var m [6]int32
	for i, x := range v {
		m[i] = int32(x)
	}
	return m
}

func TestGolden(t *testing.T) {
	counts := map[string]int{}
	for _, l := range dsptest.Lines(t, "testdata/warpmv.txt.gz") {
		counts[l.Fields[0]]++
		switch l.Fields[0] {
		case "shear":
			p := ints(t, l, 1, 9)
			wm := levels.WarpedMotionParams{Matrix: [6]int32{0, 0, int32(p[0]), int32(p[1]), int32(p[2]), int32(p[3])}}
			invalid := GetShearParams(&wm)
			want := [4]int16{int16(p[5]), int16(p[6]), int16(p[7]), int16(p[8])}
			if invalid != (p[4] == 1) || wm.Abcd != want {
				t.Errorf("%s: shear of %v: invalid %v, abcd %v; dav1d: %v, %v", l.Where, p[:4], invalid, wm.Abcd, p[4] == 1, want)
			}
		case "affine_mv2d":
			p := ints(t, l, 1, 12)
			wm := levels.WarpedMotionParams{Matrix: [6]int32{0, 0, int32(p[6]), int32(p[7]), int32(p[8]), int32(p[9])}}
			SetAffineMv2d(p[0], p[1], levels.Mv{Y: int16(p[2]), X: int16(p[3])}, &wm, p[4], p[5])
			if want := [6]int32{int32(p[10]), int32(p[11]), int32(p[6]), int32(p[7]), int32(p[8]), int32(p[9])}; wm.Matrix != want {
				t.Errorf("%s: matrix %v, dav1d %v", l.Where, wm.Matrix, want)
			}
		case "find_affine":
			np := l.Int(t, 1)
			p := ints(t, l, 2, 6)
			pts := make([][2][2]int, np)
			for i, v := 0, ints(t, l, 8, 4*np); i < np; i++ {
				pts[i] = [2][2]int{{v[4*i], v[4*i+1]}, {v[4*i+2], v[4*i+3]}}
			}
			res := ints(t, l, 8+4*np, 7)
			var wm levels.WarpedMotionParams
			invalid := FindAffineInt(pts, p[0], p[1], levels.Mv{Y: int16(p[2]), X: int16(p[3])}, &wm, p[4], p[5])
			if want := matrixOf(res[1:]); invalid != (res[0] == 1) || wm.Matrix != want {
				t.Errorf("%s: invalid %v, matrix %v; dav1d: %v, %v", l.Where, invalid, wm.Matrix, res[0] == 1, want)
			}
		default:
			t.Fatalf("%s: unknown function %q", l.Where, l.Fields[0])
		}
	}
	if counts["shear"] == 0 || counts["affine_mv2d"] == 0 || counts["find_affine"] == 0 {
		t.Fatalf("fixture lacks a function: %v", counts)
	}
}

func TestShearRejectsNonPositiveScale(t *testing.T) {
	for _, m2 := range []int32{0, -1, -0x10000} {
		wm := levels.WarpedMotionParams{Matrix: [6]int32{0, 0, m2, 0, 0, 0x10000}, Abcd: [4]int16{1, 2, 3, 4}}
		if !GetShearParams(&wm) {
			t.Errorf("matrix[2] = %d: accepted", m2)
		}
		if wm.Abcd != [4]int16{1, 2, 3, 4} {
			t.Errorf("matrix[2] = %d: shears changed to %v", m2, wm.Abcd)
		}
	}
}

func TestShearAcceptsIdentity(t *testing.T) {
	wm := levels.DefaultWMParams
	if GetShearParams(&wm) {
		t.Fatal("identity rejected")
	}
	if wm.Abcd != [4]int16{} {
		t.Errorf("identity shears %v", wm.Abcd)
	}
}

func TestFindAffineKeepsModelWithoutPoints(t *testing.T) {
	wm := levels.WarpedMotionParams{Matrix: [6]int32{1, 2, 3, 4, 5, 6}}
	if !FindAffineInt(nil, 2, 2, levels.Mv{}, &wm, 0, 0) {
		t.Fatal("a model fitted to no points")
	}
	if wm.Matrix != [6]int32{1, 2, 3, 4, 5, 6} {
		t.Errorf("matrix changed to %v", wm.Matrix)
	}
}
