// SPDX-License-Identifier: LGPL-2.1-or-later

package wmavoice

import (
	"encoding/binary"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/streamtest"
)

const (
	// fixturesEnv names a directory TestMakeFixtures writes the streams of
	// testdata to.
	fixturesEnv = "LYS_WMAVOICE_MAKE_FIXTURES"
	waveFormat  = 0x000a
)

// fixture is a stream of testdata: random syntax of the features named.
type fixture struct {
	name                    string
	rate, blockAlign, flags int
	residual                bool
	superframes             int
}

const fullDenoise = 11 << flagDenoiseShift

var fixtures = []fixture{
	{"plain", 8000, 150, 0, false, 4},
	{"residual", 11025, 150, flagLSP16 | flagLSPDefaults, true, 4},
	{"filtered", 8000, 180, flagPostfilter | flagDenoiseTilt | 9<<flagDCShift | 5<<flagDenoiseShift | flagLSPQuantizer, true, 4},
	{"wide", 16000, 200, flagPostfilter | flagLSP16 | fullDenoise, false, 4},
	{"wideresidual", 22050, 250, flagPostfilter | flagLSP16 | flagLSPQuantizer | flagLSPDefaults | flagDenoiseTilt | 3<<flagDenoiseShift, true, 4},
}

// format is the fixture's, its frame types given codes at random.
func (f fixture) format(rnd *rand.Rand) ffmpeg.Sound {
	var tree streamtest.Bits
	for _, place := range rnd.Perm(typesPerLength*typeLengths + 1)[:frameTypes] {
		tree.Put(uint64(place/typesPerLength), 3)
	}
	extra := make([]byte, extraSize)
	binary.LittleEndian.PutUint32(extra[extraFlags:], uint32(f.flags))
	copy(extra[extraTree:], tree.B)
	return ffmpeg.Sound{SampleRate: f.rate, Channels: 1, BlockAlign: f.blockAlign, Extra: extra}
}

// clone is a decoder that goes on from where d is.
func clone(d *Decoder) *Decoder {
	c := *d
	if d.filter != nil {
		filter := *d.filter
		c.filter = &filter
	}
	return &c
}

// superframe draws bits until they are a superframe that neither clips nor
// is nearly silent, which it appends to w, and returns the decoder past it.
func superframe(w *streamtest.Bits, rnd *rand.Rand, d *Decoder) *Decoder {
	const loudest, quietest = 28000, 200
	for {
		var bits streamtest.Bits
		bits.Put(1, 1)
		if bits.Flag(rnd.IntN(4) == 0) {
			bits.Put(uint64(rnd.IntN(superframeSize+1)), 12)
		}
		for bits.N < maxSpillBits {
			bits.Put(uint64(rnd.Uint32()), min(32, maxSpillBits-bits.N))
		}
		next := clone(d)
		var r msb.Reader
		r.Reset(bits.B)
		pcm, err := next.decodeSuperframe(nil, &r, bits.N)
		if err != nil || len(pcm) == 0 || slices.Max(pcm) > loudest || slices.Min(pcm) < -loudest || slices.Max(pcm) < quietest {
			continue
		}
		w.Copy(bits.B, 0, r.Pos())
		return next
	}
}

// stream is the fixture for seed.
func (f fixture) stream(t testing.TB, seed uint64) (ffmpeg.Sound, [][]byte) {
	rnd := rand.New(rand.NewPCG(seed, waveFormat))
	format := f.format(rnd)
	d, err := NewDecoder(format)
	if err != nil {
		t.Fatal(err)
	}
	d.limit, d.lsp.residual = superframeSize, f.residual
	var w streamtest.Bits
	starts := make([]int, f.superframes+1)
	for i := range f.superframes {
		d = superframe(&w, rnd, d)
		starts[i+1] = w.N
	}
	const counted = 6
	room := 8*f.blockAlign - 4 - 1 - counted - int(d.spillSize)
	var packets [][]byte
	for at := 0; at < w.N; {
		end := min(at+room, w.N)
		first, _ := slices.BinarySearch(starts, at)
		past, _ := slices.BinarySearch(starts, end)
		var b streamtest.Bits
		b.Put(rnd.Uint64(), 4)
		b.Flag(f.residual)
		b.Put(uint64(past-first), counted)
		b.Put(uint64(starts[first]-at), int(d.spillSize))
		b.Copy(w.B, at, end)
		block := append(b.B, make([]byte, f.blockAlign-len(b.B))...)
		if len(packets) > 0 && rnd.IntN(3) == 0 {
			packets[len(packets)-1] = append(packets[len(packets)-1], block...)
		} else {
			packets = append(packets, block)
		}
		at = end
	}
	return format, packets
}

func TestMakeFixtures(t *testing.T) {
	dir := os.Getenv(fixturesEnv)
	if dir == "" {
		t.Skip(fixturesEnv + " names no directory")
	}
	for i, f := range fixtures {
		format, packets := f.stream(t, uint64(i))
		if err := os.WriteFile(filepath.Join(dir, f.name+".asf"), streamtest.ASF(waveFormat, format, packets), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
