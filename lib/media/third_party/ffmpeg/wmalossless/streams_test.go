// SPDX-License-Identifier: LGPL-2.1-or-later

package wmalossless

import (
	"encoding/binary"
	"math/bits"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/streamtest"
)

const (
	// fixturesEnv names a directory TestMakeFixtures writes the streams of
	// testdata to.
	fixturesEnv = "LYS_WMALOSSLESS_MAKE_FIXTURES"
	waveFormat  = 0x0163
)

// fixture is a stream of testdata: random syntax of the features named.
type fixture struct {
	name                 string
	rate, channels, mask int
	bitDepth, flags      int
	blockAlign, frames   int
	// sum is the SHA-256 of the 16-bit PCM FFmpeg decodes it to.
	sum string
}

var fixtures = []fixture{
	{"plain", 8000, 2, 3, 16, quarter | upTo4, 300, 16, "ef11e116b9b5a84f4042ce1384a70c4b1fc9527f05499d9a2a22bf02309af2cf"},
	{"prefixed", 8000, 2, 3, 16, quarter | upTo4 | flagLengthPrefix, 520, 8, "4cbdfb7f4f396cc8053064991a1a5f0b51b6e6ef0f54d63b96332820f3c54ab7"},
	{"mono", 11025, 1, 4, 16, quarter | upTo16 | flagDynamicRange, 150, 20, "d6322cffc28e40592a53947536aef2c827872efa1f67366571bcbe35945c03ea"},
	{"deep", 8000, 2, 3, 24, quarter | upTo32 | flagV3RTM, 700, 10, "258bfa622f76e7e486d0ef84e3e1f87dabd91f447cb9f549fb10c6a3d009c8cb"},
	{"deepprefixed", 8000, 2, 0, 24, quarter | flagLengthPrefix | flagDynamicRange, 1050, 10, "a95fcff6ac3517544b0ba4c1e40227eaf270d4eb4d20eb94d13e6b653800d449"},
	{"surround", 8000, 6, 0x3f, 16, quarter | upTo16 | flagV3RTM, 900, 4, "110e3ec8d1d0e81754594bf1c7b4ada3f53e2f1728d2e77c1e33a97cf7d0d7ba"},
	{"surroundprefixed", 8000, 8, 0x63f, 24, quarter | upTo4 | flagV3RTM | flagLengthPrefix, 4100, 4, "1eceb13287ebcad42c19e22b3e0327d830f462e206f8ea0c8678517df29bf2b4"},
	{"long", 22050, 2, 3, 16, upTo32 | flagV3RTM, 1000, 1, "eafb2eead2aac96f31347e8eee4d893567387c2fb3653704b0c3383d429969b9"},
}

// The flags of the subframes a frame has at most.
const (
	upTo4  = 2 << flagSubframeShift
	upTo16 = 4 << flagSubframeShift
	upTo32 = 5 << flagSubframeShift
	// quarter makes frames of 128 samples at the lowest rates.
	quarter = flagFrameLength
)

func (f fixture) format() ffmpeg.Sound {
	extra := make([]byte, extraSize)
	binary.LittleEndian.PutUint16(extra[extraBits:], uint16(f.bitDepth))
	binary.LittleEndian.PutUint32(extra[extraMask:], uint32(f.mask))
	binary.LittleEndian.PutUint16(extra[extraFlags:], uint16(f.flags))
	return ffmpeg.Sound{SampleRate: f.rate, Channels: f.channels, BlockAlign: f.blockAlign, Extra: extra}
}

// writer writes frames of random syntax. It keeps what the lengths of the
// codes depend on; dec reads back how a frame splits.
type writer struct {
	streamtest.Bits
	rnd    *rand.Rand
	dec    *Decoder
	stereo bool
	scale  uint
	mean   [maxChannels]uint32
}

func (w *writer) random(size int) int {
	v := w.rnd.Uint64() >> (64 - size)
	w.Put(v, size)
	return int(v)
}

func (w *writer) chance(percent int) bool { return w.Flag(w.rnd.IntN(100) < percent) }

// tiling draws bits until they split a frame.
func (w *writer) tiling() {
	const longest = 64
	b := make([]byte, longest)
	for {
		for i := range b {
			b[i] = byte(w.rnd.Uint32())
		}
		w.dec.frame.open(b, 0, 8*len(b))
		if w.dec.readTiling() == nil && w.dec.frame.left() >= 0 {
			w.Copy(b, 0, w.dec.frame.read())
			return
		}
	}
}

func (w *writer) frame(first, last bool) {
	d := w.dec
	start := w.N
	if d.lengthPrefixed {
		w.Put(0, int(d.sizeBits))
	}
	w.tiling()
	if d.dynamicRange {
		w.random(drcBits)
	}
	if first || last || w.rnd.IntN(8) == 0 {
		w.Flag(true)
		if w.Flag(first) {
			w.random(bits.Len(uint(d.samplesPerFrame)))
		}
		if w.Flag(last) {
			w.Put(uint64(w.rnd.IntN(d.samplesPerFrame)), bits.Len(uint(d.samplesPerFrame)))
		}
	} else {
		w.Flag(false)
	}
	for whole := false; !whole; {
		var from, to int
		from, to, _, whole = d.nextSubframe()
		w.subframe(to-from, first || w.loud() || from == 0 && w.rnd.IntN(4) == 0 || w.rnd.IntN(12) == 0)
		first = false
	}
	if d.lengthPrefixed {
		var length streamtest.Bits
		length.Put(uint64(w.N-start+2), int(d.sizeBits))
		for i := range length.N {
			at := start + i
			w.B[at/8] |= length.B[i/8] >> (7 - i%8) & 1 << (7 - at%8)
		}
		w.random(1)
	}
	w.Flag(!last)
}

// loud is whether residues have grown to where frames outgrow a block.
func (w *writer) loud() bool {
	const loudest = 1 << 11
	return slices.Max(w.mean[:])>>(w.scale+1) > loudest
}

func (w *writer) subframe(n int, seekable bool) {
	d := w.dec
	if w.Flag(seekable) {
		w.parameters()
	}
	raw := w.chance(4)
	var coded [maxChannels]bool
	if !raw {
		for c := range d.channels {
			coded[c] = w.chance(85)
		}
		if d.v3RTM {
			w.Flag(false)
		}
	}
	padding := 0
	if w.chance(20) {
		padding = w.rnd.IntN(int(d.bitDepth))
		w.Put(uint64(padding), maxPaddingBits)
	}
	for c := range d.channels {
		switch {
		case raw:
			for range n {
				w.random(int(d.bitDepth) - padding)
			}
		case coded[c]:
			w.residues(c, n, seekable)
		}
	}
}

func (w *writer) parameters() {
	d := w.dec
	w.mean = [maxChannels]uint32{}
	w.Flag(false)
	filterAC := w.chance(40)
	w.stereo = w.chance(50)
	mix := w.chance(50)
	if filterAC {
		order := w.random(4) + 1
		scale := w.random(4)
		for range order {
			w.random(scale)
		}
	}
	if mix {
		width := (w.random(4) + 1) * 2 * d.channels
		scale := w.random(4)
		if w.chance(20) {
			size := w.random(int(ceilLog2(scale+1))) + 2
			for range d.channels*width + d.channels*(d.channels-1)/2 {
				w.random(size)
			}
		}
	}
	sent := w.chance(30)
	for range d.channels {
		count := w.random(3) + 1
		orders, scales := make([]int, count), make([]int, count)
		for i := range orders {
			// FFmpeg knows no 16-bit stream of an odd number of steps.
			steps := 1 + w.rnd.IntN(maxOrder/orderStep>>w.rnd.IntN(5))
			if d.bitDepth == 16 && steps%2 != 0 {
				steps++
			}
			orders[i] = steps * orderStep
			w.Put(uint64(steps-1), 7)
		}
		for i := range scales {
			scales[i] = w.random(4)
		}
		for i := range orders {
			if !sent {
				break
			}
			taps := w.random(int(ceilLog2(orders[i]))) + 1
			size := w.random(int(ceilLog2(scales[i]+1))) + 2
			for range taps {
				w.random(size)
			}
		}
	}
	w.scale = uint(w.random(3))
	if w.rnd.IntN(4) == 0 {
		w.random(8)
	} else {
		w.Put(0, 8)
	}
}

func (w *writer) residues(c, n int, seekable bool) {
	d := w.dec
	if w.chance(20) {
		w.random(bits.Len(uint(n)) - 1)
	}
	if seekable {
		mean := uint32(w.rnd.IntN(64))
		w.Put(uint64(mean), int(d.bitDepth))
		w.mean[c] = mean << (w.scale + 1)
		size := int(d.bitDepth)
		if w.stereo {
			size++
		}
		w.random(size)
		n--
	}
	for range n {
		run := uint32(bits.TrailingZeros32(w.rnd.Uint32() | 1<<20))
		if w.rnd.IntN(200) == 0 {
			run += escapedRun
		}
		for range run {
			w.Flag(true)
		}
		w.Flag(false)
		if run >= escapedRun {
			size := w.rnd.IntN(10)
			w.Put(uint64(size), 5)
			run += uint32(w.random(size + 1))
		}
		mean, value := (w.mean[c]+1<<w.scale)>>(w.scale+1), run
		if mean > 1 {
			size := bits.Len32(mean - 1)
			value = run<<size + uint32(w.random(size))
		}
		w.mean[c] += value - w.mean[c]>>w.scale
	}
}

// packets is the stream of the fixture for seed.
func (f fixture) packets(t testing.TB, seed uint64) [][]byte {
	d, err := NewDecoder(f.format())
	if err != nil {
		t.Fatal(err)
	}
	w := writer{rnd: rand.New(rand.NewPCG(seed, waveFormat)), dec: d}
	ends := make([]int, f.frames)
	for i := range ends {
		w.frame(i == 0, i == len(ends)-1)
		ends[i] = w.N
	}
	var packets [][]byte
	for at, sequence, whole := 0, 0, true; at < w.N; sequence++ {
		var b streamtest.Bits
		b.Put(uint64(sequence), sequenceBits)
		b.Put(uint64(w.rnd.IntN(2))<<1, 2)
		room := 8*f.blockAlign - b.N - int(d.sizeBits)
		spill := 0
		if !whole {
			spill = min(ends[0]-at, room)
		}
		b.Put(uint64(spill), int(d.sizeBits))
		end := min(at+room, w.N)
		b.Copy(w.B, at, end)
		at = end
		for len(ends) > 0 && ends[0] < at {
			ends = ends[1:]
		}
		whole = ends[0] == at
		if whole {
			ends = ends[1:]
		}
		block := append(b.B, make([]byte, f.blockAlign-len(b.B))...)
		if len(packets) > 0 && w.rnd.IntN(3) == 0 {
			packets[len(packets)-1] = append(packets[len(packets)-1], block...)
		} else {
			packets = append(packets, block)
		}
	}
	return packets
}

func TestMakeFixtures(t *testing.T) {
	dir := os.Getenv(fixturesEnv)
	if dir == "" {
		t.Skip(fixturesEnv + " names no directory")
	}
	for i, f := range fixtures {
		file := streamtest.ASF(waveFormat, f.format(), f.packets(t, uint64(i)))
		if err := os.WriteFile(filepath.Join(dir, f.name+".asf"), file, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
