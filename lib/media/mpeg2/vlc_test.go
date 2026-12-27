package mpeg2

import (
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// Every code of a table reads back as its value, whatever follows it, so
// no two codes overlap.
func TestEveryCodeReadsBack(t *testing.T) {
	tables := sharedTables()
	for _, c := range []struct {
		name  string
		codes []code
		table *vlc
	}{
		{"address increment", incrementCodes[:], &tables.increment},
		{"I macroblock type", typeCodesI[:], &tables.types[codingI]},
		{"P macroblock type", typeCodesP[:], &tables.types[codingP]},
		{"B macroblock type", typeCodesB[:], &tables.types[codingB]},
		{"coded block pattern", patternCodes[:], &tables.pattern},
		{"motion code", motionCodes[:], &tables.motion},
		{"luma DC size", dcSizeLumaCodes[:], &tables.dcSizeLuma},
		{"chroma DC size", dcSizeChromaCodes[:], &tables.dcSizeChroma},
	} {
		for _, code := range c.codes {
			for _, tail := range []int{0, 0xffff} {
				var w streamWriter
				w.code(code.bits)
				w.put(tail, 16)
				var r msb.Reader
				r.Reset(w.b)
				if v, ok := c.table.next(&r); !ok || v != int(code.value) || r.Pos() != len(code.bits) {
					t.Errorf("%s %s: %d (%t) in %d bits, want %d", c.name, code.bits, v, ok, r.Pos(), code.value)
				}
			}
		}
	}
	for i, codes := range [][]coefCode{coefCodes0[:], coefCodes1[:]} {
		for _, code := range codes {
			for _, tail := range []int{0, 0xffff} {
				var w streamWriter
				w.code(code.bits)
				w.put(tail, 16)
				var r msb.Reader
				r.Reset(w.b)
				e := tables.coef[i].lookup(r.Peek(coefBits))
				if want := (coefEntry{length: uint8(len(code.bits)), run: code.run, level: code.level, kind: coefLevel}); e != want {
					t.Errorf("coefficient table %d, %s: %+v, want %+v", i, code.bits, e, want)
				}
			}
		}
	}
}

func TestWhatNoCodeBeginsIsNone(t *testing.T) {
	tables := sharedTables()
	var r msb.Reader
	r.Reset(make([]byte, 4))
	if v, ok := tables.increment.next(&r); ok {
		t.Errorf("an address increment of %d in zeros", v)
	}
	for i := range tables.coef {
		if e := tables.coef[i].lookup(0); e.kind != coefNone {
			t.Errorf("table %d has a coefficient in zeros: %+v", i, e)
		}
	}
}

func TestDCDifferences(t *testing.T) {
	for _, c := range []struct{ v, size, want int }{
		{0, 0, 0}, {0, 1, -1}, {1, 1, 1}, {0, 3, -7}, {3, 3, -4}, {4, 3, 4}, {7, 3, 7}, {0, 11, -2047}, {2047, 11, 2047},
	} {
		if got := dcDifference(c.v, c.size); got != c.want {
			t.Errorf("%d in %d bits is %d, want %d", c.v, c.size, got, c.want)
		}
	}
}
