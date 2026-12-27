package mp3

import (
	"bytes"
	"errors"
	"math/bits"
	"math/rand/v2"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/mpa"
	"github.com/stubbedev/lys/lib/testbuild"
)

// layer12Fixtures are streams of Layer I and II frames, each with
// FFmpeg's decode beside it; testdata/SOURCE.txt says how they were made.
// header is the frames', and written the ones the frameWriter writes, as
// FFmpeg encodes neither Layer I nor joint stereo.
var layer12Fixtures = []struct {
	name    string
	header  [4]byte
	written bool
}{
	{"layer2-stereo", [4]byte{0xff, 0xfd, 0xa4, 0x00}, false},
	{"layer2-mono", [4]byte{0xff, 0xfd, 0x48, 0xc0}, false},
	{"layer2-lsf", [4]byte{0xff, 0xf5, 0x80, 0x00}, false},
	{"layer1-joint", [4]byte{0xff, 0xff, 0xa0, 0x50}, true},
	{"layer1-lsf-mono", [4]byte{0xff, 0xf7, 0x84, 0xc0}, true},
	{"layer2-joint", [4]byte{0xff, 0xfd, 0xa0, 0x60}, true},
	{"layer2-low", [4]byte{0xff, 0xfd, 0x28, 0xc0}, true},
	{"layer2-lsf-joint", [4]byte{0xff, 0xf5, 0xc4, 0x40}, true},
}

const layer12Frames = 5

// frameWriter writes Layer I and II frames whose allocations, scale
// factors and samples are chosen at random, from the tables the decoder
// reads them by.
type frameWriter struct {
	bitWriter
	rng *rand.Rand
}

func (w *frameWriter) frame(t testing.TB, header [4]byte) []byte {
	t.Helper()
	h, err := mpa.Parse(header[:])
	if err != nil {
		t.Fatal(err)
	}
	runs, coded := allocations(h)
	joint := coded
	if h.Mode == mpa.JointStereo {
		joint = min(coded, 4*(h.ModeExt+1))
	}
	for {
		w.bitWriter = bitWriter{}
		w.fill(h, runs, coded, joint)
		if size := h.Size() - mpa.HeaderSize; len(w.b) <= size {
			return slices.Concat(header[:], w.b, make([]byte, size-len(w.b)))
		}
	}
}

func (w *frameWriter) fill(h mpa.Header, runs [4]allocation, coded, joint int) {
	channels := h.Channels()
	levels := make([][maxChannels]int, coded)
	run := 0
	for band := range coded {
		if band == runs[run].below {
			run++
		}
		row := runs[run].levels
		for ch := range channels {
			if ch > 0 && band >= joint {
				levels[band][ch] = levels[band][0]
				continue
			}
			choice := 0
			if w.rng.IntN(3) > 0 {
				choice = w.rng.IntN(min(len(row), 2+w.rng.IntN(len(row))))
			}
			w.put(choice, bits.Len(uint(len(row)-1)))
			levels[band][ch] = int(row[choice])
		}
	}
	shared := make([][maxChannels]int, coded)
	each := func(visit func(band, ch int)) {
		for band := range coded {
			for ch := range channels {
				if levels[band][ch] != 0 {
					visit(band, ch)
				}
			}
		}
	}
	each(func(band, ch int) {
		shared[band][ch] = 2
		if h.Layer == 2 {
			shared[band][ch] = w.rng.IntN(4)
			w.put(shared[band][ch], 2)
		}
	})
	each(func(band, ch int) {
		for _, own := range ownFactor[shared[band][ch]] {
			if own {
				w.put(12+w.rng.IntN(24), scaleFactorBits)
			}
		}
	})
	triples := 1
	if h.Layer == 2 {
		triples = tripleSlots
	}
	for range h.Samples() / subbands / triples {
		each(func(band, ch int) {
			if ch == 0 || band < joint {
				w.samples(levels[band][ch], triples)
			}
		})
	}
}

func (w *frameWriter) samples(levels, count int) {
	if count == tripleSlots && (levels == 3 || levels == 5 || levels == 9) {
		n := levels * levels * levels
		w.put(w.rng.IntN(n), bits.Len(uint(n-1)))
		return
	}
	for range count {
		w.put(w.rng.IntN(levels), bits.Len(uint(levels)))
	}
}

func writtenStream(t testing.TB, header [4]byte) []byte {
	t.Helper()
	w := frameWriter{rng: rand.New(rand.NewPCG(1, uint64(header[2])))}
	var b []byte
	for range layer12Frames {
		b = append(b, w.frame(t, header)...)
	}
	return b
}

// framesOf splits a stream of frames.
func framesOf(t testing.TB, b []byte) [][]byte {
	t.Helper()
	var frames [][]byte
	for len(b) > 0 {
		h, err := mpa.Parse(b)
		if err != nil || h.Size() > len(b) {
			t.Fatalf("frame %d: %v", len(frames), err)
		}
		frames = append(frames, b[:h.Size()])
		b = b[h.Size():]
	}
	return frames
}

func layer12Stream(t testing.TB, name string) ([][]byte, *Decoder) {
	t.Helper()
	b, err := os.ReadFile(fixture(t, name+".mp2"))
	if err != nil {
		t.Fatal(err)
	}
	frames := framesOf(t, b)
	h, err := mpa.Parse(frames[0])
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewDecoder(h.SampleRate, h.Channels())
	if err != nil {
		t.Fatal(err)
	}
	return frames, d
}

func TestLayersIAndIIMatchFFmpeg(t *testing.T) {
	for _, c := range layer12Fixtures {
		t.Run(c.name, func(t *testing.T) {
			frames, d := layer12Stream(t, c.name)
			if h, err := mpa.Parse(c.header[:]); err != nil || len(frames) != layer12Frames {
				t.Fatalf("%d frames of %+v, %v", len(frames), h, err)
			}
			const paddingBit = 2
			if head := frames[0][:mpa.HeaderSize]; head[1] != c.header[1] || head[2]&^paddingBit != c.header[2] || head[3]&^0x0f != c.header[3] {
				t.Fatalf("frames of header %02x, want %02x", head, c.header)
			}
			got := decodeAll(t, d, frames)
			want := readPCM(t, fixture(t, c.name+".pcm"))
			if len(got) != len(want) {
				t.Fatalf("%d samples, FFmpeg's decode has %d", len(got), len(want))
			}
			snr, worst := compare(want, got)
			t.Logf("SNR %.1f dB against FFmpeg, samples up to %d apart", snr, worst)
			if snr < 90 || worst > 2 {
				t.Errorf("SNR %.1f dB against FFmpeg, samples up to %d apart: want at least 90 dB and 2", snr, worst)
			}
		})
	}
}

func TestTheWrittenLayer12FixturesAreWhatTheWriterWrites(t *testing.T) {
	for _, c := range layer12Fixtures {
		if !c.written {
			continue
		}
		b := writtenStream(t, c.header)
		path := fixture(t, c.name+".mp2")
		if os.Getenv("LYS_MP3_REWRITE") != "" {
			if err := os.WriteFile(path, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if on, err := os.ReadFile(path); err != nil || !bytes.Equal(on, b) {
			t.Errorf("%s is not what the writer writes (%v); LYS_MP3_REWRITE=1 rewrites it", c.name, err)
		}
	}
}

// Every bitrate, rate and mode chooses its own allocation tables; each
// decodes as FFmpeg does.
func TestEveryLayer12HeaderMatchesFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg to compare with")
	}
	for _, b1 := range []byte{0xff, 0xfd, 0xf7, 0xf5} {
		for _, b2 := range []byte{0x10, 0x34, 0x38, 0x70, 0x94, 0xc8, 0xe0} {
			for _, b3 := range []byte{0x50, 0xc0} {
				header := [4]byte{0xff, b1, b2, b3}
				h, err := mpa.Parse(header[:])
				if err != nil {
					t.Fatal(err)
				}
				if h.Size() < 200 {
					continue
				}
				stream := writtenStream(t, header)
				decoder := map[int]string{1: "mp1float", 2: "mp2float"}[h.Layer]
				cmd := exec.Command(ffmpeg, "-v", "error", "-f", "mp3", "-c:a", decoder, "-i", "-", "-f", "s16le", "-")
				cmd.Stdin = bytes.NewReader(stream)
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("%02x: ffmpeg: %v", header, err)
				}
				d, err := NewDecoder(h.SampleRate, h.Channels())
				if err != nil {
					t.Fatal(err)
				}
				got, want := decodeAll(t, d, framesOf(t, stream)), pcmOf(out)
				if len(got) != len(want) {
					t.Fatalf("%02x: %d samples, FFmpeg's decode has %d", header, len(got), len(want))
				}
				if snr, worst := compare(want, got); worst > 2 {
					t.Errorf("%02x: %s at %d bit/s: SNR %.1f dB, samples up to %d apart, want 2", header, h.Name(), h.Bitrate, snr, worst)
				}
			}
		}
	}
}

func TestResetForgetsALayerIIStream(t *testing.T) {
	frames, d := layer12Stream(t, "layer2-stereo")
	want := decodeAll(t, d, frames)
	d.Reset()
	if got := decodeAll(t, d, frames); !slices.Equal(got, want) {
		t.Error("a second decode after a reset differs from the first")
	}
}

func TestDamagedLayer12FramesAreErrorsOrSound(t *testing.T) {
	const rounds = 2000
	rng := rand.New(rand.NewPCG(1, 2))
	for _, c := range layer12Fixtures {
		frames, d := layer12Stream(t, c.name)
		for range rounds {
			f := bytes.Clone(frames[rng.IntN(len(frames))])
			for range 1 + rng.IntN(8) {
				f[mpa.HeaderSize+rng.IntN(len(f)-mpa.HeaderSize)] = byte(rng.IntN(256))
			}
			if _, err := d.Decode(nil, f); err != nil && !errors.Is(err, ErrInvalidFrame) {
				t.Fatal(err)
			}
		}
	}
	full := bytes.Repeat([]byte{0xff}, len(silentFrame(t, 0xfd, 0x90)))
	copy(full, silentFrame(t, 0xfd, 0x90)[:mpa.HeaderSize])
	d, err := NewDecoder(44100, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := d.Decode([]int16{7}, full); !errors.Is(err, ErrInvalidFrame) || !slices.Equal(got, []int16{7}) {
		t.Errorf("a frame that codes more than it holds: %d samples, %v", len(got), err)
	}
}

func TestLayerIIDecodeAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	frames, d := layer12Stream(t, "layer2-stereo")
	dst := make([]int16, 0, 2*1152)
	if allocs := testbuild.AllocsPerRun(len(frames), func() {
		if _, err := d.Decode(dst[:0], frames[0]); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Errorf("Decode allocates %.1f times per frame, want 0", allocs)
	}
}
