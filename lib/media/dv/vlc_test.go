package dv

import (
	"strings"
	"testing"
)

func TestCodewordsArePrefixFree(t *testing.T) {
	escapes := []string{"1111110", "1111111"}
	all := make([]string, 0, len(codewords)+len(escapes))
	for _, c := range codewords {
		all = append(all, c.bits)
	}
	all = append(all, escapes...)
	for i, a := range all {
		for j, b := range all {
			if i != j && strings.HasPrefix(b, a) {
				t.Errorf("%s is a prefix of %s", a, b)
			}
		}
	}
}

func TestDecodesEscapes(t *testing.T) {
	for _, c := range []struct {
		word         uint32
		avail        int
		want         symbol
		complete, ok bool
	}{
		{0b1111110_000110_000, 16, symbol{bits: 13, run: 6}, true, true},
		{0b1111110_111101_000, 13, symbol{bits: 13, run: 61}, true, true},
		{0b1111110_000101_000, 16, symbol{bits: 13, run: 5}, true, false},
		{0b1111110_111110_000, 16, symbol{bits: 13, run: 62}, true, false},
		{0b1111111_00010111_1, 16, symbol{bits: 16, level: -23}, true, true},
		{0b1111111_11111111_0, 16, symbol{bits: 16, level: 255}, true, true},
		{0b1111111_00010110_0, 16, symbol{bits: 16, level: 22}, true, false},
		{0b1111111_00000000_0, 15, symbol{bits: 16}, false, true},
		{0b0110_000000000000, 4, symbol{bits: 4, endsBlock: true}, true, true},
		{0b00_1_0000000000000, 3, symbol{bits: 3, level: -1}, true, true},
		{0b00_1_0000000000000, 2, symbol{bits: 3, level: -1}, false, true},
	} {
		got, complete, ok := decodeSymbol(c.word, c.avail)
		if complete != c.complete || ok != c.ok || (complete && ok && got != c.want) {
			t.Errorf("%016b of %d bits: %+v complete %v valid %v, want %+v %v %v", c.word, c.avail, got, complete, ok, c.want, c.complete, c.ok)
		}
	}
}
