package wedge

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

var blockDims = map[levels.BlockSize][2]int{
	levels.BS32x32: {32, 32}, levels.BS32x16: {32, 16}, levels.BS32x8: {32, 8},
	levels.BS16x32: {16, 32}, levels.BS16x16: {16, 16}, levels.BS16x8: {16, 8},
	levels.BS8x32: {8, 32}, levels.BS8x16: {8, 16}, levels.BS8x8: {8, 8},
}

// planeSize is the number of mask samples a block of size bs reads in
// layout c's chroma planes.
func planeSize(c levels.MaskLayout, bs levels.BlockSize) int {
	w, h := blockDims[bs][0], blockDims[bs][1]
	if c != levels.MaskLayout444 {
		w >>= 1
	}
	if c == levels.MaskLayout420 {
		h >>= 1
	}
	return w * h
}

func digest(t *testing.T, where string, m []uint8, n int) uint32 {
	t.Helper()
	if len(m) < n {
		t.Fatalf("%s: mask holds %d samples, the block reads %d", where, len(m), n)
	}
	h := dsptest.NewHash()
	for _, v := range m[:n] {
		h.Byte(v)
	}
	return h.Fold()
}

func TestMasksGolden(t *testing.T) {
	m := Get()
	for _, l := range dsptest.Lines(t, "testdata/wedge.txt.gz") {
		c, bs := levels.MaskLayout(l.Int(t, 1)), levels.BlockSize(l.Int(t, 2))
		var got, want uint32
		switch l.Fields[0] {
		case "wedge":
			sign, idx := l.Int(t, 3), l.Int(t, 4)
			got = digest(t, l.Where, m.WedgeMask(c, bs, sign, idx), planeSize(c, bs))
			if ii := m.IIMask(c, bs, levels.InterIntraWedge, levels.IIDCPred, idx); sign == 0 && &ii[0] != &m.WedgeMask(c, bs, 0, idx)[0] {
				t.Errorf("%s: the wedge inter-intra mask is not wedge %d of sign 0", l.Where, idx)
			}
			want = l.Hex32(t, 5)
		case "ii":
			mode := levels.InterIntraPredMode(l.Int(t, 3))
			got = digest(t, l.Where, m.IIMask(c, bs, levels.InterIntraBlend, mode, 0), planeSize(c, bs))
			want = l.Hex32(t, 4)
		default:
			t.Fatalf("%s: unknown mask %q", l.Where, l.Fields[0])
		}
		if got != want {
			t.Errorf("%s: %v: digest %08x, dav1d's C gives %08x", l.Where, l.Fields[:len(l.Fields)-1], got, want)
		}
	}
}

func TestMasksAbsentForSizesWithoutThem(t *testing.T) {
	m := Get()
	for _, bs := range []levels.BlockSize{levels.BS64x64, levels.BS16x64, levels.BS16x4, levels.BS8x4, levels.BS4x4} {
		if w := m.WedgeMask(levels.MaskLayout444, bs, 0, 0); w != nil {
			t.Errorf("block size %d has a wedge mask of %d samples", bs, len(w))
		}
	}
	for _, bs := range []levels.BlockSize{levels.BS64x64, levels.BS32x8, levels.BS8x32, levels.BS16x4, levels.BS4x4} {
		if ii := m.IIMask(levels.MaskLayout420, bs, levels.InterIntraBlend, levels.IISmoothPred, 0); ii != nil {
			t.Errorf("block size %d has an inter-intra mask of %d samples", bs, len(ii))
		}
	}
}

func TestGetBuildsOnce(t *testing.T) {
	first, second := Get(), Get()
	if first != second {
		t.Error("Get built the masks twice")
	}
}
