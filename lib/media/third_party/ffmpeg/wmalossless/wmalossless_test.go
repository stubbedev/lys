// SPDX-License-Identifier: LGPL-2.1-or-later

package wmalossless

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/streamtest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func (f fixture) open(t testing.TB) (ffmpeg.Sound, [][]byte) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", f.name+".asf"))
	if err != nil {
		t.Fatal(err)
	}
	format, packets, err := streamtest.Open(b, f.blockAlign)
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

func TestDecodesAsFFmpeg(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			format, packets := f.open(t)
			d := newTestDecoder(t, format)
			if d.SampleRate() != f.rate || d.Channels() != f.channels || d.ChannelMask() != uint32(f.mask) {
				t.Errorf("%d Hz, %d channels of mask %#x", d.SampleRate(), d.Channels(), d.ChannelMask())
			}
			var pcm bytes.Buffer
			if err := binary.Write(&pcm, binary.LittleEndian, decodeAll(t, d, packets)); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(pcm.Bytes())
			if got := hex.EncodeToString(sum[:]); got != f.sum {
				t.Errorf("%d bytes of PCM of SHA-256 %s, FFmpeg's is %s", pcm.Len(), got, f.sum)
			}
		})
	}
}

// featured are longer streams of each fixture's features, for what needs no
// reference.
func featured(t *testing.T, test func(t *testing.T, format ffmpeg.Sound, packets [][]byte, whole []int16)) {
	const frames, seed = 24, 7
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			f.frames = frames
			packets := f.packets(t, seed)
			test(t, f.format(), packets, decodeAll(t, newTestDecoder(t, f.format()), packets))
		})
	}
}

// missesOnly is whether got is whole but for frames of size samples that
// are missing.
func missesOnly(got, whole []int16, size int) bool {
	for len(got) > 0 {
		if len(whole) == 0 {
			return false
		}
		if n := min(size, len(whole)); len(got) >= n && slices.Equal(got[:n], whole[:n]) {
			got = got[n:]
		}
		whole = whole[min(size, len(whole)):]
	}
	return true
}

// After a Reset samples are missing, but none is wrong.
func TestResetLeavesTheSamplesLossless(t *testing.T) {
	featured(t, func(t *testing.T, format ffmpeg.Sound, packets [][]byte, whole []int16) {
		d := newTestDecoder(t, format)
		fromMiddle := 0
		for from := range packets {
			d.Reset()
			got := decodeAll(t, d, packets[from:])
			if from == 0 && len(got) != len(whole) {
				t.Errorf("%d samples from the start, not %d", len(got), len(whole))
			}
			if from > 0 {
				fromMiddle += len(got)
			}
			if !missesOnly(got, whole, d.samplesPerFrame*d.channels) {
				t.Errorf("from packet %d of %d: other samples", from, len(packets))
			}
		}
		if fromMiddle == 0 {
			t.Error("no samples from any packet but the first")
		}
	})
}

// A lost packet costs samples but changes none.
func TestLostPacketsLeaveTheOthersLossless(t *testing.T) {
	featured(t, func(t *testing.T, format ffmpeg.Sound, packets [][]byte, whole []int16) {
		d := newTestDecoder(t, format)
		for lost := 1; lost < len(packets)-1; lost++ {
			d.Reset()
			var before []int16
			for _, p := range packets[:lost] {
				before, _ = d.Decode(before, p)
			}
			after := decodeAll(t, d, packets[lost+1:])
			if !slices.Equal(before, whole[:len(before)]) || !missesOnly(after, whole[len(before):], d.samplesPerFrame*d.channels) {
				t.Errorf("without packet %d of %d: other samples", lost, len(packets))
			}
		}
	})
}

// A damaged packet fails, or decodes to something, and the packets after it
// go on.
func TestDamagedPacketsAreErrInvalid(t *testing.T) {
	featured(t, func(t *testing.T, format ffmpeg.Sound, packets [][]byte, _ []int16) {
		d := newTestDecoder(t, format)
		failed := 0
		for i := range packets {
			damaged := slices.Clone(packets)
			damaged[i] = bytes.Clone(packets[i])
			for at := len(damaged[i]) / 3; at < len(damaged[i]); at += 7 {
				damaged[i][at] ^= 0xff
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

func TestShortBlocksAreErrInvalid(t *testing.T) {
	format, _ := fixtures[0].open(t)
	d := newTestDecoder(t, format)
	for _, packet := range [][]byte{{0}, {0xff, 0xff}} {
		if pcm, err := d.Decode([]int16{1}, packet); !errors.Is(err, ErrInvalid) || len(pcm) != 1 {
			t.Errorf("%x: %d samples, %v", packet, len(pcm), err)
		}
	}
	if pcm, err := d.Decode(nil, nil); err != nil || len(pcm) != 0 {
		t.Errorf("an empty packet: %d samples, %v", len(pcm), err)
	}
}

func TestNewDecoderRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(s *ffmpeg.Sound)
		want   error
	}{
		{"no extra data", func(s *ffmpeg.Sound) { s.Extra = nil }, errors.ErrUnsupported},
		{"no blocks", func(s *ffmpeg.Sound) { s.BlockAlign = 0 }, ErrInvalid},
		{"huge blocks", func(s *ffmpeg.Sound) { s.BlockAlign = maxBlockAlign + 1 }, ErrInvalid},
		{"no rate", func(s *ffmpeg.Sound) { s.SampleRate = 0 }, ErrInvalid},
		{"no channels", func(s *ffmpeg.Sound) {
			s.Channels = 0
			clear(s.Extra[extraMask:extraFlags])
		}, ErrInvalid},
		{"nine channels", func(s *ffmpeg.Sound) {
			s.Channels = 9
			clear(s.Extra[extraMask:extraFlags])
		}, errors.ErrUnsupported},
		{"a mask of nine speakers", func(s *ffmpeg.Sound) { s.Extra[extraMask], s.Extra[extraMask+1] = 0xff, 1 }, errors.ErrUnsupported},
		{"20 bits", func(s *ffmpeg.Sound) { s.Extra[extraBits] = 20 }, ErrInvalid},
		{"64 subframes", func(s *ffmpeg.Sound) { s.Extra[extraFlags] = 6 << flagSubframeShift }, ErrInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			format := fixtures[0].format()
			test.change(&format)
			if d, err := NewDecoder(format); d != nil || !errors.Is(err, test.want) {
				t.Errorf("%v, want %v", err, test.want)
			}
		})
	}
}

// What FFmpeg asks for a sample of, or decodes wrong, is unsupported.
func TestUnsupportedTools(t *testing.T) {
	tests := []struct {
		name  string
		flags int
		// tile are the bits of the first subframe.
		tile []bool
	}{
		{"arithmetic coding", quarter, []bool{true, true}},
		{"linear prediction", quarter | flagV3RTM, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := fixture{rate: 8000, channels: 1, bitDepth: 16, flags: test.flags | flagLengthPrefix, blockAlign: 100}
			d := newTestDecoder(t, f.format())
			var b streamtest.Bits
			b.Put(0, sequenceBits+2+int(d.sizeBits))
			b.Put(700, int(d.sizeBits))
			b.Put(0, 2)
			for _, bit := range test.tile {
				b.Flag(bit)
			}
			if test.tile == nil {
				const seekable, tools, filter, scales, notRaw, coded, predicted = 0b1, 0, 0, 0, 0, 1, 1
				b.Put(seekable, 1)
				b.Put(tools, 4)
				b.Put(filter, 1+3+7+4)
				b.Put(scales, 3+8)
				b.Put(notRaw, 1)
				b.Put(coded, 1)
				b.Put(predicted, 1)
			}
			packet := append(b.B, make([]byte, f.blockAlign-len(b.B))...)
			if pcm, err := d.Decode(nil, packet); !errors.Is(err, errors.ErrUnsupported) || len(pcm) != 0 {
				t.Errorf("%d samples, %v", len(pcm), err)
			}
		})
	}
}

// silence is a block of as many frames of digital silence as fit, each of
// about thirty bits.
func silence(d *Decoder) []byte {
	var b streamtest.Bits
	b.Put(0, sequenceBits+2+int(d.sizeBits))
	for first := true; b.N+200 < 8*d.blockAlign; first = false {
		var frame streamtest.Bits
		frame.Put(1, 1)
		frame.Put(0, 1)
		if frame.Flag(first) {
			frame.Put(0, 4)
			frame.Put(0, d.channels*(3+7+4)+1)
			frame.Put(0, 3+8)
		}
		frame.Put(0, 1+d.channels)
		frame.Put(0, 1)
		b.Put(uint64(int(d.sizeBits)+frame.N+2), int(d.sizeBits))
		b.Copy(frame.B, 0, frame.N)
		b.Put(1, 2)
	}
	return append(b.B, make([]byte, d.blockAlign-len(b.B))...)
}

// What a packet can make Decode allocate is bounded.
func TestPacketsOfTooMuchSilenceAreErrInvalid(t *testing.T) {
	for _, test := range []struct {
		blockAlign int
		want       error
	}{{1000, nil}, {1 << 16, ErrInvalid}} {
		f := fixture{rate: 44100, channels: 2, bitDepth: 16, flags: flagLengthPrefix, blockAlign: test.blockAlign}
		d := newTestDecoder(t, f.format())
		pcm, err := d.Decode(nil, silence(d))
		if !errors.Is(err, test.want) {
			t.Errorf("a block of %d bytes: %v, want %v", test.blockAlign, err, test.want)
		}
		if len(pcm) == 0 || len(pcm) > maxPacketSamples || slices.ContainsFunc(pcm, func(v int16) bool { return v != 0 }) {
			t.Errorf("a block of %d bytes: %d samples, or not silent", test.blockAlign, len(pcm))
		}
	}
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
		f.Add(format.Extra, format.SampleRate, format.Channels, format.BlockAlign, slices.Concat(packets...))
	}
	f.Fuzz(func(t *testing.T, extra []byte, rate, channels, blockAlign int, packet []byte) {
		d, err := NewDecoder(ffmpeg.Sound{SampleRate: rate, Channels: channels, BlockAlign: blockAlign, Extra: extra})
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
			if pcm = d.Flush(pcm); len(pcm)%d.Channels() != 0 || len(pcm) > 2*maxPacketSamples {
				t.Fatalf("%d samples of %d channels", len(pcm), d.Channels())
			}
		}
	})
}

// BenchmarkDecode decodes a stream of random syntax, whose filters are as
// long as an encoder's and whose residues are short.
func BenchmarkDecode(b *testing.B) {
	for _, f := range fixtures {
		b.Run(f.name, func(b *testing.B) {
			format, packets := f.open(b)
			d := newTestDecoder(b, format)
			var pcm []int16
			for b.Loop() {
				pcm = decodeInto(d, pcm[:0], packets)
			}
			seconds := float64(len(pcm)) / float64(d.Channels()*d.SampleRate())
			b.ReportMetric(b.Elapsed().Seconds()/float64(b.N)/seconds, "cpu-s/s")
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
