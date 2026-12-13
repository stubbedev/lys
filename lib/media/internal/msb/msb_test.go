package msb

import (
	"math/rand/v2"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// bitAt is bit i of b, most significant first, zero past the end.
func bitAt(b []byte, i int) uint64 {
	if i < 0 || i >= 8*len(b) {
		return 0
	}
	return uint64(b[i>>3]>>(7-i&7)) & 1
}

func bitsAt(b []byte, pos int, k uint) uint64 {
	var v uint64
	for i := range int(k) {
		v = v<<1 | bitAt(b, pos+i)
	}
	return v
}

// Every read, peek, skip, seek, unary count and alignment, in any order
// and of any width, gives the bits a bit-by-bit reading gives, past the
// end zeros, the position counting on and Overrun set exactly once it
// passes the end.
func TestReadsAsBitByBit(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		b := make([]byte, rng.IntN(40))
		for i := range b {
			b[i] = byte(rng.Uint32())
			if rng.IntN(3) == 0 {
				b[i] = 0
			}
		}
		var r Reader
		r.Reset(b)
		pos := 0
		for range 300 {
			switch rng.IntN(7) {
			case 0:
				k := uint(rng.IntN(MaxPeek + 1))
				if got, want := r.Read(k), bitsAt(b, pos, k); got != want {
					t.Fatalf("Read(%d) at %d of %d bytes: %#x, want %#x", k, pos, len(b), got, want)
				}
				pos += int(k)
			case 1:
				k := uint(1 + rng.IntN(MaxPeek))
				want := int64(bitsAt(b, pos, k)<<(64-k)) >> (64 - k)
				if got := r.Signed(k); got != want {
					t.Fatalf("Signed(%d) at %d: %d, want %d", k, pos, got, want)
				}
				pos += int(k)
			case 2:
				k := uint(rng.IntN(MaxPeek + 1))
				if got, want := r.Peek(k), bitsAt(b, pos, k); got != want {
					t.Fatalf("Peek(%d) at %d: %#x, want %#x", k, pos, got, want)
				}
			case 3:
				k := uint(rng.IntN(200))
				r.Skip(k)
				pos += int(k)
			case 4:
				pos = rng.IntN(8*len(b) + 20)
				r.Seek(pos)
			case 5:
				want := 0
				for bitAt(b, pos+want) == 0 && pos+want < 8*len(b) {
					want++
				}
				got := r.Unary()
				if pos+want >= 8*len(b) {
					if !r.Overrun() {
						t.Fatalf("Unary at %d past the end of %d bytes left Overrun clear", pos, len(b))
					}
					pos = r.Pos()
					continue
				}
				if got != want {
					t.Fatalf("Unary at %d: %d, want %d", pos, got, want)
				}
				pos += want + 1
			case 6:
				r.Align()
				pos = (pos + 7) &^ 7
			}
			if r.Pos() != pos || r.Left() != 8*len(b)-pos || r.Overrun() != (pos > 8*len(b)) {
				t.Fatalf("at %d of %d bytes: Pos %d, Left %d, Overrun %v", pos, len(b), r.Pos(), r.Left(), r.Overrun())
			}
		}
	}
}

// A signed read sign-extends its bits.
func TestSignedReadsTwosComplement(t *testing.T) {
	var r Reader
	r.Reset([]byte{0xf0, 0x7f})
	if got := r.Signed(4); got != -1 {
		t.Errorf("1111: %d, want -1", got)
	}
	if got := r.Signed(4); got != 0 {
		t.Errorf("0000: %d, want 0", got)
	}
	if got := r.Signed(8); got != 0x7f {
		t.Errorf("01111111: %d, want 127", got)
	}
	if r.Overrun() || r.Signed(1) != 0 || !r.Overrun() {
		t.Error("a read past the end did not set Overrun")
	}
}
