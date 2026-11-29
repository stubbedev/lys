package levels

import "testing"

func TestScansArePermutations(t *testing.T) {
	for sz := range NRectTxSizes {
		d := TxfmDimensions[sz]
		n := min(int(d.W)*4, 32) * min(int(d.H)*4, 32)
		scan := Scans[sz]
		if len(scan) != n {
			t.Fatalf("size %d: scan has %d entries, want %d", sz, len(scan), n)
		}
		seen := make([]bool, n)
		for i, rc := range scan {
			if int(rc) >= n || seen[rc] {
				t.Fatalf("size %d: scan[%d] = %d repeats or is out of range", sz, i, rc)
			}
			seen[rc] = true
		}
	}
}

func TestLastNonzeroColFromEOB(t *testing.T) {
	cases := []struct {
		sz        TxfmSize
		eob, want int
	}{
		{Tx4x4, 0, 0},
		{Tx4x4, 1, 0},
		{Tx4x4, 2, 1},
		{Tx4x4, 15, 3},
		{Rtx8x4, 0, 0},
		{Tx64x64, 1023, 31},
		{Rtx16x64, 511, 31},
	}
	for _, c := range cases {
		if got := LastNonzeroColFromEOB[c.sz][c.eob]; int(got) != c.want {
			t.Errorf("LastNonzeroColFromEOB[%d][%d] = %d, want %d", c.sz, c.eob, got, c.want)
		}
	}
	for sz := range NRectTxSizes {
		col := LastNonzeroColFromEOB[sz]
		for i := 1; i < len(col); i++ {
			if col[i] < col[i-1] {
				t.Fatalf("size %d: column falls from %d to %d at eob %d", sz, col[i-1], col[i], i)
			}
		}
	}
}

func TestTxfmDimensionsAreConsistent(t *testing.T) {
	for sz, d := range TxfmDimensions {
		if 1<<d.Lw != d.W || 1<<d.Lh != d.H || d.Min != min(d.Lw, d.Lh) || d.Max != max(d.Lw, d.Lh) {
			t.Errorf("size %d: inconsistent %+v", sz, d)
		}
	}
}
