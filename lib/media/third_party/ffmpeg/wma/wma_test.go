// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func open(t testing.TB, s stream) *Decoder {
	t.Helper()
	d, err := NewDecoder(s.version, s.format)
	if err != nil {
		t.Fatalf("%s: %v", s.name, err)
	}
	return d
}

func decodeAll(t testing.TB, s stream) []int16 {
	t.Helper()
	d := open(t, s)
	var out []int16
	for i, block := range s.blocks {
		var err error
		if out, err = d.Decode(out, block); err != nil {
			t.Fatalf("%s: block %d: %v", s.name, i, err)
		}
	}
	return d.Flush(out)
}

// tolerance is how far a sample may be from FFmpeg's, whose floats are rounded
// in another order. Those of loud random spectra lie further apart in a float32.
const tolerance = 1

// lead is how many samples of a channel the decoder puts out before FFmpeg's
// first.
func lead(d *Decoder) int {
	switch c := d.codec.(type) {
	case *standard:
		if c.reservoir {
			return -frameOf(d)
		}
		return 0
	default:
		return 2 * frameOf(d)
	}
}

// aligned are the samples of the two decoders that are of the same time.
func aligned(got, want []int16, d *Decoder) (ours, theirs []int16, err error) {
	skip := lead(d) * d.Channels()
	if skip > len(got) || -skip > len(want) {
		return nil, nil, fmt.Errorf("%d samples and FFmpeg's %d are too few to compare", len(got), len(want))
	}
	got, want = got[max(0, skip):], want[max(0, -skip):]
	if len(got) != len(want) {
		return nil, nil, fmt.Errorf("%d samples, want %d", len(got), len(want))
	}
	if c, ok := d.codec.(*standard); ok && len(c.sizes) > 1 {
		// FFmpeg ends on what it has left of older frames when the last block is
		// a short one.
		end := max(0, len(got)-frameOf(d)*d.Channels()/2)
		got, want = got[:end], want[:end]
	}
	return got, want, nil
}

func differs(got, want []int16, s stream) error {
	d, err := NewDecoder(s.version, s.format)
	if err != nil {
		return err
	}
	got, want, err = aligned(got, want, d)
	if err != nil {
		return err
	}
	return farApart(got, want)
}

func farApart(got, want []int16) error {
	for i := range want {
		if e := int(got[i]) - int(want[i]); e > tolerance || e < -tolerance {
			return fmt.Errorf("sample %d of %d is %d, want %d", i, len(want), got[i], want[i])
		}
	}
	return nil
}

func TestDecodesAsFFmpeg(t *testing.T) {
	for _, s := range fixtures(t) {
		t.Run(s.name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", s.name+".s16"))
			if err != nil {
				t.Fatal(err)
			}
			want := samplesOf(b)
			d := open(t, s)
			channels, first := d.Channels(), lead(d)
			got := decodeAll(t, s)
			end := len(got)
			if _, ok := d.codec.(*standard); ok {
				end -= frameOf(d) * channels / 2
			}
			compared, sounding := 0, 0
			for i := 0; i+channels <= len(want); i += channels {
				at := (i/channels*excerptStep + first) * channels
				if at < 0 || at+channels > end {
					continue
				}
				if err := farApart(got[at:at+channels], want[i:i+channels]); err != nil {
					t.Fatalf("frame %d: %v", at/channels, err)
				}
				compared++
				if slices.ContainsFunc(want[i:i+channels], func(v int16) bool { return v > 50 || v < -50 }) {
					sounding++
				}
			}
			if whole := (end/channels - max(0, first)) / excerptStep; compared < whole {
				t.Errorf("compared %d frames of the %d there should be", compared, whole)
			}
			if sounding < compared/4 {
				t.Errorf("%d of %d frames sound", sounding, compared)
			}
		})
	}
}

func TestPacketsOfSeveralBlocks(t *testing.T) {
	for _, s := range fixtures(t) {
		want := decodeAll(t, s)
		d := open(t, s)
		got, err := d.Decode([]int16{7}, s.joined())
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got = d.Flush(got); got[0] != 7 || !slices.Equal(got[1:], want) {
			t.Errorf("%s: one packet of every block decodes to something else than a packet of each", s.name)
		}
	}
}

// Frames that take more than two blocks are whole.
func TestProFramesOverManyBlocks(t *testing.T) {
	const short, long = 128, 255
	sound := proSound(44100, 16, 3, 2, short, flagLengthPrefix|3<<flagSubframesShift)
	e := newProWriter(sound, 3)
	var frames []bitWriter
	longest := 0
	for range 40 {
		e.frame(1 << e.sizeBits)
		frames = append(frames, e.w)
		longest = max(longest, e.w.n)
	}
	if longest < 8*short*3/2 {
		t.Fatalf("the longest frame has %d bits", longest)
	}
	var decoded [2][]int16
	for i, blockAlign := range []int{short, long} {
		sound.BlockAlign = blockAlign
		decoded[i] = decodeAll(t, stream{version: Pro, format: sound, blocks: e.pack(frames, blockAlign)})
	}
	if len(decoded[0]) == 0 || !slices.Equal(decoded[0], decoded[1]) {
		t.Error("the frames decode to something else in short blocks than in long ones")
	}
}

// After a reset every packet gives as many samples as it otherwise does, sound
// again from the third frame.
func TestResetDecodesFromAnyPacket(t *testing.T) {
	for _, s := range fixtures(t) {
		d := open(t, s)
		if c, ok := d.codec.(*standard); ok && c.noisy {
			// Noise goes on from where it was.
			continue
		}
		perBlock := make([][]int16, len(s.blocks))
		for i, block := range s.blocks {
			perBlock[i] = mustDecode(t, d, block)
		}
		const from = 1
		d.Reset()
		var got, want []int16
		for i, block := range s.blocks[from:] {
			samples := mustDecode(t, d, block)
			if len(samples) != len(perBlock[from+i]) && i > 0 {
				t.Errorf("%s: block %d gives %d samples after a reset, not %d", s.name, from+i, len(samples), len(perBlock[from+i]))
			}
			got, want = append(got, samples...), append(want, perBlock[from+i]...)
		}
		// What the packet completes of frames before it can only be guessed at.
		fades := preRollFrames * frameOf(d) * d.Channels()
		got = got[min(fades, len(got)):]
		if len(got) == 0 || len(got) > len(want) || !slices.Equal(got, want[len(want)-len(got):]) {
			t.Errorf("%s: the last %d samples after a reset are not those of the stream", s.name, len(got))
		}
	}
}

// Only the block a stream opens with has frames before the sound, however like
// it the header of another is.
func TestResetTellsTheOpeningBlock(t *testing.T) {
	for _, s := range fixtures(t) {
		d := open(t, s)
		if c, ok := d.codec.(*standard); ok && !c.reservoir {
			continue
		}
		first := len(mustDecode(t, d, s.blocks[0]))
		alike := slices.Clone(s.blocks[0])
		alike[openingBytes-1] ^= 1
		d.Reset()
		// What the change breaks decodes to silence of the same length.
		other, _ := d.Decode(nil, alike)
		if len(other) == first {
			t.Errorf("%s: a block like the first gives %d samples, as the first does", s.name, first)
		}
		d.Reset()
		if again := len(mustDecode(t, d, s.blocks[0])); again != first {
			t.Errorf("%s: the first block gives %d samples and after a reset %d", s.name, first, again)
		}
	}
}

// preRollFrames is how many frames after a reset are not whole.
const preRollFrames = 2

func frameOf(d *Decoder) int {
	switch c := d.codec.(type) {
	case *standard:
		return c.frameLength()
	case *pro:
		return c.frameLength()
	}
	panic("no such codec")
}

func mustDecode(t *testing.T, d *Decoder, packet []byte) []int16 {
	t.Helper()
	samples, err := d.Decode(nil, packet)
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

// A damaged packet gives an error and the packets after it decode, the second
// of them on to what they otherwise do.
func TestDamagedPacketsAreLeft(t *testing.T) {
	damages := []struct {
		name   string
		damage func(block []byte) []byte
	}{
		{"noise after the header", func(b []byte) []byte {
			for i := 4; i < len(b); i++ {
				b[i] = byte(i*i*31 + i>>3)
			}
			return b
		}},
		{"ones", func(b []byte) []byte {
			for i := range b[1:] {
				b[1+i] = 0xff
			}
			return b
		}},
		{"short", func(b []byte) []byte { return b[:len(b)-1] }},
	}
	for _, s := range fixtures(t) {
		d := open(t, s)
		if c, ok := d.codec.(*standard); ok && (c.noisy || !c.reservoir) || len(s.blocks) < 4 {
			continue
		}
		whole := open(t, s)
		var want []int16
		for _, block := range s.blocks {
			want = mustDecode(t, whole, block)
		}
		for _, c := range damages {
			t.Run(s.name+"/"+c.name, func(t *testing.T) {
				d := open(t, s)
				failed := false
				var got []int16
				for i, block := range s.blocks {
					if i == 1 {
						block = c.damage(slices.Clone(block))
					}
					var err error
					got, err = d.Decode(nil, block)
					if err != nil && !errors.Is(err, ErrInvalid) && !errors.Is(err, errors.ErrUnsupported) {
						t.Errorf("block %d: error %v is of no kind", i, err)
					}
					failed = failed || err != nil
				}
				if !failed {
					t.Error("no error for the damage")
				}
				if !slices.Equal(got, want) {
					t.Error("the last packet decodes to something else")
				}
			})
		}
	}
}

func TestFormatsRefused(t *testing.T) {
	good := proSound(48000, 24, 0x3f, 6, 3000, flagLengthPrefix)
	tests := []struct {
		name    string
		version Version
		format  ffmpeg.Sound
		change  func(*ffmpeg.Sound)
		want    error
	}{
		{"no version", 0, good, nil, errors.ErrUnsupported},
		{"unknown version", Pro + 1, good, nil, errors.ErrUnsupported},
		{"no rate", V2, good, func(s *ffmpeg.Sound) { s.SampleRate = 0 }, ErrInvalid},
		{"no channels", V2, good, func(s *ffmpeg.Sound) { s.Channels = 0 }, ErrInvalid},
		{"no block size", V2, good, func(s *ffmpeg.Sound) { s.BlockAlign = 0 }, ErrInvalid},
		{"negative block size", Pro, good, func(s *ffmpeg.Sound) { s.BlockAlign = -1 }, ErrInvalid},
		{"six channels in version 2", V2, good, nil, errors.ErrUnsupported},
		{"96 kHz in version 1", V1, good, func(s *ffmpeg.Sound) { s.Channels, s.SampleRate = 2, 96000 }, errors.ErrUnsupported},
		{"short extra data", Pro, good, func(s *ffmpeg.Sound) { s.Extra = s.Extra[:proExtraSize-1] }, errors.ErrUnsupported},
		{"huge blocks", Pro, good, func(s *ffmpeg.Sound) { s.BlockAlign = 1 << 30 }, errors.ErrUnsupported},
		{"nine channels", Pro, proSound(48000, 24, 0, 9, 3000, 0), nil, errors.ErrUnsupported},
		{"no bits", Pro, proSound(48000, 0, 0x3f, 6, 3000, 0), nil, errors.ErrUnsupported},
		{"more speakers than channels", Pro, proSound(48000, 24, 0x3f, 2, 3000, 0), nil, errors.ErrUnsupported},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			format := c.format
			if c.change != nil {
				c.change(&format)
			}
			format.ByteRate = max(format.ByteRate, 4000)
			if _, err := NewDecoder(c.version, format); !errors.Is(err, c.want) {
				t.Errorf("error %v, want %v", err, c.want)
			}
		})
	}
	if _, err := NewDecoder(Pro, good); err != nil {
		t.Errorf("the good format: %v", err)
	}
}

func TestLayout(t *testing.T) {
	for _, c := range []struct {
		version  Version
		format   ffmpeg.Sound
		speakers uint32
	}{
		{V1, standardSound(V1, 22050, 2, 32000, 0), 0},
		{Pro, proSound(48000, 24, 0x3f, 6, 3000, 0), 0x3f},
		{Pro, proSound(48000, 24, 0, 4, 3000, 0), 0},
	} {
		c.format.BlockAlign = max(c.format.BlockAlign, 100)
		d, err := NewDecoder(c.version, c.format)
		if err != nil {
			t.Fatal(err)
		}
		if d.Channels() != c.format.Channels || d.SampleRate() != c.format.SampleRate || d.Speakers() != c.speakers {
			t.Errorf("%v: %d channels at %d Hz to speakers %#x", c.version, d.Channels(), d.SampleRate(), d.Speakers())
		}
	}
}

func TestDecodingAllocatesNothing(t *testing.T) {
	for _, s := range fixtures(t) {
		d, packet := open(t, s), s.joined()
		out := mustDecode(t, d, packet)
		if n := testbuild.AllocsPerRun(5, func() {
			d.Reset()
			if _, err := d.Decode(out[:0], packet); err != nil {
				t.Error(err)
			}
		}); n != 0 {
			t.Errorf("%s: %v allocations", s.name, n)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, s := range fixtures(f) {
		if packet := s.joined(); len(packet) < 8000 {
			f.Add(uint8(s.version), s.format.SampleRate, s.format.Channels, s.format.ByteRate, s.format.BlockAlign, s.format.Extra, packet)
		}
	}
	f.Fuzz(func(t *testing.T, version uint8, rate, channels, byteRate, blockAlign int, extra, packet []byte) {
		d, err := NewDecoder(Version(version), ffmpeg.Sound{SampleRate: rate, Channels: channels, ByteRate: byteRate, BlockAlign: blockAlign, BitsPerSample: 16, Extra: extra})
		if err != nil {
			if !errors.Is(err, ErrInvalid) && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("error %v is of no kind", err)
			}
			return
		}
		half := len(packet) / 2
		for _, packet := range [][]byte{packet[:half], packet[half:], packet} {
			out, err := d.Decode(nil, packet)
			if err != nil && !errors.Is(err, ErrInvalid) && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("error %v is of no kind", err)
			}
			if len(out)%d.Channels() != 0 || len(out) > 2*maxPacketSamples*d.Channels() {
				t.Fatalf("%d samples of %d channels", len(out), d.Channels())
			}
		}
		if out := d.Flush(nil); len(out)%d.Channels() != 0 {
			t.Fatalf("%d samples of %d channels to end", len(out), d.Channels())
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	for _, s := range fixtures(b) {
		b.Run(s.name, func(b *testing.B) {
			d, packet := open(b, s), s.joined()
			var out []int16
			for b.Loop() {
				d.Reset()
				var err error
				if out, err = d.Decode(out[:0], packet); err != nil {
					b.Fatal(err)
				}
			}
			seconds := float64(len(out)/d.Channels()) / float64(d.SampleRate())
			b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N)/seconds, "µs/s-of-audio")
		})
	}
}
