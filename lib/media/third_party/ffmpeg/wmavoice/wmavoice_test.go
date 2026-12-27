// SPDX-License-Identifier: LGPL-2.1-or-later

package wmavoice

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/streamtest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func (f fixture) read(t testing.TB, extension string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", f.name+extension))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f fixture) open(t testing.TB) (ffmpeg.Sound, [][]byte) {
	t.Helper()
	format, packets, err := streamtest.Open(f.read(t, ".asf"), f.blockAlign)
	if err != nil {
		t.Fatal(err)
	}
	return format, packets
}

func newTestDecoder(t testing.TB, format ffmpeg.Sound) *Decoder {
	t.Helper()
	d, err := NewDecoder(format)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// decodeAll decodes packets and flushes; none may fail.
func decodeAll(t testing.TB, d *Decoder, packets [][]byte) []int16 {
	t.Helper()
	var pcm []int16
	for i, p := range packets {
		var err error
		if pcm, err = d.Decode(pcm, p); err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
	}
	return d.Flush(pcm)
}

// The samples are FFmpeg's but for the rounding of its transforms.
func TestDecodesAsFFmpeg(t *testing.T) {
	const tolerance = 1
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			format, packets := f.open(t)
			d := newTestDecoder(t, format)
			if d.SampleRate() != f.rate || d.Channels() != 1 {
				t.Errorf("%d Hz, %d channels", d.SampleRate(), d.Channels())
			}
			b := f.read(t, ".pcm")
			want := make([]int16, len(b)/2)
			if err := binary.Read(bytes.NewReader(b), binary.LittleEndian, want); err != nil {
				t.Fatal(err)
			}
			got := decodeAll(t, d, packets)
			if len(got) != len(want) {
				t.Fatalf("%d samples, FFmpeg gives %d", len(got), len(want))
			}
			for i, v := range got {
				if difference := int(v) - int(want[i]); max(difference, -difference) > tolerance {
					t.Fatalf("sample %d is %d, FFmpeg's %d", i, v, want[i])
				}
			}
		})
	}
}

// featured are longer streams of each fixture's features, for what needs no
// reference.
func featured(t *testing.T, test func(t *testing.T, format ffmpeg.Sound, packets [][]byte)) {
	const superframes, seed = 24, 7
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			f.superframes = superframes
			format, packets := f.stream(t, seed)
			test(t, format, packets)
		})
	}
}

// After a Reset a decoder is as good as new.
func TestReset(t *testing.T) {
	featured(t, func(t *testing.T, format ffmpeg.Sound, packets [][]byte) {
		used := newTestDecoder(t, format)
		for from := range packets {
			used.Reset()
			got := decodeAll(t, used, packets[from:])
			if want := decodeAll(t, newTestDecoder(t, format), packets[from:]); !slices.Equal(got, want) {
				t.Errorf("from packet %d: other samples than a new decoder's", from)
			}
		}
	})
}

// Flush gives the superframe the last block starts, once, and nothing of one
// whose end is missing.
func TestFlush(t *testing.T) {
	const seed = 7
	format, packets := fixtures[0].stream(t, seed)
	d := newTestDecoder(t, format)
	decodeInto(d, nil, packets)
	if n := len(d.Flush(nil)); n == 0 || n > superframeSize {
		t.Errorf("%d samples flushed", n)
	}
	if n := len(d.Flush(nil)); n != 0 {
		t.Errorf("%d samples flushed again", n)
	}
	decodeInto(d, nil, packets[:len(packets)-1])
	if n := len(d.Flush(nil)); n != 0 {
		t.Errorf("%d samples flushed of a superframe cut short", n)
	}
}

func TestDamagedPacketsAreErrInvalid(t *testing.T) {
	featured(t, func(t *testing.T, format ffmpeg.Sound, packets [][]byte) {
		d := newTestDecoder(t, format)
		failed := 0
		for i := range packets {
			damaged := slices.Clone(packets)
			damaged[i] = bytes.Clone(packets[i])
			for at := range damaged[i] {
				damaged[i][at] ^= 0x5a
			}
			d.Reset()
			for _, p := range damaged {
				if _, err := d.Decode(nil, p); err != nil {
					failed++
					if !errors.Is(err, ErrInvalid) && !errors.Is(err, errors.ErrUnsupported) {
						t.Errorf("packet %d damaged: %v", i, err)
					}
				}
			}
		}
		if failed == 0 {
			t.Error("no damage was found")
		}
	})
}

func TestDecodeRefuses(t *testing.T) {
	format, _ := fixtures[0].open(t)
	header := func(superframes, spill int) *streamtest.Bits {
		var b streamtest.Bits
		b.Put(0, 5)
		b.Put(uint64(superframes), 6)
		b.Put(uint64(spill), int(3+ceilLog2(format.BlockAlign)))
		return &b
	}
	tests := []struct {
		name string
		bits *streamtest.Bits
		size int
		want error
	}{
		{"part of a block", header(0, 0), format.BlockAlign - 1, ErrInvalid},
		{"more spill than the block has", header(0, 1<<11-1), format.BlockAlign, ErrInvalid},
		{"a count without end", &streamtest.Bits{B: bytes.Repeat([]byte{0xff}, format.BlockAlign)}, format.BlockAlign, ErrInvalid},
		{"Windows Media Audio Professional", header(2, 0), format.BlockAlign, errors.ErrUnsupported},
		{"no superframe", header(0, 0), format.BlockAlign, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			packet := append(test.bits.B, make([]byte, test.size-len(test.bits.B))...)
			pcm, err := newTestDecoder(t, format).Decode([]int16{1}, packet)
			if !errors.Is(err, test.want) || len(pcm) != 1 {
				t.Errorf("%d samples, %v, want %v", len(pcm), err, test.want)
			}
		})
	}
}

func TestNewDecoderRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(s *ffmpeg.Sound)
		want   error
	}{
		{"no extra data", func(s *ffmpeg.Sound) { s.Extra = nil }, ErrInvalid},
		{"no blocks", func(s *ffmpeg.Sound) { s.BlockAlign = 0 }, ErrInvalid},
		{"huge blocks", func(s *ffmpeg.Sound) { s.BlockAlign = maxBlockAlign + 1 }, ErrInvalid},
		{"no rate", func(s *ffmpeg.Sound) { s.SampleRate = 0 }, ErrInvalid},
		{"100 Hz", func(s *ffmpeg.Sound) { s.SampleRate = 100 }, errors.ErrUnsupported},
		{"a rate of few pitches", func(s *ffmpeg.Sound) { s.SampleRate = 7000 }, ErrInvalid},
		{"44100 Hz", func(s *ffmpeg.Sound) { s.SampleRate = 44100 }, errors.ErrUnsupported},
		{"denoising past the last strength", func(s *ffmpeg.Sound) {
			binary.LittleEndian.PutUint32(s.Extra[extraFlags:], flagPostfilter|12<<flagDenoiseShift)
		}, ErrInvalid},
		{"five frame types of codes of a length", func(s *ffmpeg.Sound) { clear(s.Extra[extraTree:]) }, ErrInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			format, _ := fixtures[0].open(t)
			test.change(&format)
			if d, err := NewDecoder(format); d != nil || !errors.Is(err, test.want) {
				t.Errorf("%v, want %v", err, test.want)
			}
		})
	}
}

// decodeInto appends what packets decode to but for what Flush gives.
func decodeInto(d *Decoder, pcm []int16, packets [][]byte) []int16 {
	d.Reset()
	for _, p := range packets {
		pcm, _ = d.Decode(pcm, p)
	}
	return pcm
}

func TestDecodeDoesNotAllocate(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, f := range fixtures {
		format, packets := f.open(t)
		d := newTestDecoder(t, format)
		var pcm []int16
		if n := testbuild.AllocsPerRun(5, func() { pcm = decodeInto(d, pcm[:0], packets) }); n != 0 {
			t.Errorf("%s: %v allocations", f.name, n)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, fixture := range fixtures {
		format, packets := fixture.open(f)
		f.Add(format.Extra, format.SampleRate, format.BlockAlign, slices.Concat(packets...))
	}
	f.Fuzz(func(t *testing.T, extra []byte, rate, blockAlign int, packet []byte) {
		d, err := NewDecoder(ffmpeg.Sound{SampleRate: rate, Channels: 1, BlockAlign: blockAlign, Extra: extra})
		if err != nil {
			if !errors.Is(err, ErrInvalid) && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatal(err)
			}
			return
		}
		for range 2 {
			pcm, err := d.Decode(nil, packet)
			if err != nil && !errors.Is(err, ErrInvalid) && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatal(err)
			}
			if pcm = d.Flush(pcm); len(pcm) > 2*maxPacketSamples {
				t.Fatalf("%d samples", len(pcm))
			}
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	for _, f := range fixtures {
		b.Run(f.name, func(b *testing.B) {
			format, packets := f.open(b)
			d := newTestDecoder(b, format)
			var pcm []int16
			for b.Loop() {
				pcm = decodeInto(d, pcm[:0], packets)
			}
			seconds := float64(len(pcm)) / float64(d.SampleRate())
			b.ReportMetric(b.Elapsed().Seconds()/float64(b.N)/seconds, "cpu-s/s")
		})
	}
}

func TestStabilizeOrdersLSPs(t *testing.T) {
	const highest = 0.9985 * math.Pi
	for _, test := range []struct {
		name     string
		in, want []float64
	}{
		{"in order", []float64{0.5, 1, 1.5}, []float64{0.5, 1, 1.5}},
		{"too low", []float64{-1, 1, 1.5}, []float64{0.0015 * math.Pi, 1, 1.5}},
		{"past pi", []float64{0.5, 3.14, 4}, []float64{0.5, highest, 3.14}},
	} {
		if stabilize(test.in); !slices.Equal(test.in, test.want) {
			t.Errorf("%s: %v, want %v", test.name, test.in, test.want)
		}
	}
}
