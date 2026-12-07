package ppmd

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// sevenZipRange is 7z's range decoder over a byte slice, the bytes
// past its end read as zeros.
type sevenZipRange struct {
	in        []byte
	code, rng uint32
}

func (r *sevenZipRange) next() uint32 {
	if len(r.in) == 0 {
		return 0
	}
	c := r.in[0]
	r.in = r.in[1:]
	return uint32(c)
}

func (r *sevenZipRange) normalize() {
	for r.rng < 1<<24 {
		r.code, r.rng = r.code<<8|r.next(), r.rng<<8
	}
}

func (r *sevenZipRange) Threshold(total uint32) uint32 {
	r.rng /= total
	return r.code / r.rng
}

func (r *sevenZipRange) Decode(start, size uint32) {
	r.code -= start * r.rng
	r.rng *= size
	r.normalize()
}

func (r *sevenZipRange) DecodeBit(size0, total uint32) uint32 {
	bound := r.rng / total * size0
	if r.code < bound {
		r.rng = bound
		r.normalize()
		return 0
	}
	r.code, r.rng = r.code-bound, r.rng-bound
	r.normalize()
	return 1
}

// The PPMd streams of lib/sevenzip's fixtures, which 7-Zip wrote: one
// archive of one file each, its packed stream after the 32-byte start
// header, with the model's order and memory and the SHA-256 of what
// the stream holds.
var streams = []struct {
	archive string
	packed  int
	order   int
	mem     uint32
	size    int
	sum     string
}{
	{"ppmd.7z", 262, 6, 1 << 17, 4390, "672b35ba3b1cfe1cd94bce34d0a59b2cc9b33b74dc83ac872c278b082173e683"},
	{"ppmd-restart.7z", 32347, 32, 1 << 20, 142110, "6ffb17a41af983b39039c7c9aa45e4dd12a8784ee0ed5fbab2bcba2e59ff5a9a"},
}

// decode decodes size symbols of the packed stream with a model of
// order and mem, stopping at the first that does not decode.
func decode(t *testing.T, m *Model, packed []byte, order int, mem uint32, size int) []byte {
	t.Helper()
	if packed[0] != 0 {
		t.Fatalf("a 7z PPMd stream starting with %#x", packed[0])
	}
	rc := &sevenZipRange{in: packed[1:], rng: 0xffffffff}
	for range 4 {
		rc.code = rc.code<<8 | rc.next()
	}
	m.Start(mem, order)
	out := make([]byte, 0, size)
	for len(out) < size {
		c := m.DecodeSymbol(rc)
		if c < 0 {
			break
		}
		out = append(out, byte(c))
	}
	return out
}

func packedOf(t *testing.T, name string, n int) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "sevenzip", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data[32 : 32+n]
}

// The model decodes what 7-Zip encoded, through a model that fills its
// memory and restarts, and a model started again decodes the same.
func TestTheModelDecodesWhatSevenZipEncoded(t *testing.T) {
	var m Model
	for _, s := range streams {
		packed := packedOf(t, s.archive, s.packed)
		for range 2 {
			out := decode(t, &m, packed, s.order, s.mem, s.size)
			if sum := sha256.Sum256(out); len(out) != s.size || hex.EncodeToString(sum[:]) != s.sum {
				t.Errorf("%s: %d of %d bytes, which do not match", s.archive, len(out), s.size)
			}
		}
	}
}

// A model of another order than the stream's decodes something else,
// and a damaged stream does not decode to what was encoded.
func TestAWrongModelOrStreamDecodesSomethingElse(t *testing.T) {
	s := streams[0]
	packed := packedOf(t, s.archive, s.packed)
	var m Model
	if out := decode(t, &m, packed, s.order+1, s.mem, s.size); sumOf(out) == s.sum {
		t.Error("a model of another order decoded the stream")
	}
	damaged := append([]byte(nil), packed...)
	damaged[len(damaged)/2] ^= 0x5a
	if out := decode(t, &m, damaged, s.order, s.mem, s.size); sumOf(out) == s.sum {
		t.Error("a damaged stream decoded whole")
	}
}

func sumOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
