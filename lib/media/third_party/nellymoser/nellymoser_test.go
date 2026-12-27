package nellymoser

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	return readFile(t, filepath.Join("testdata", name))
}

func floats(b []byte) []float32 {
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return f
}

// signsOf is what to negate for a decoder of blocks to give want, whose
// signs of the coefficients that are noise are another generator's: those of
// its MDCT, but for the last half's, which the next would be needed for.
func signsOf(blocks []byte, want []float32) func() bool {
	var signs []bool
	half := 0
	for ; len(blocks) > 0; blocks = blocks[BlockSize:] {
		powers := readPowers((*[BlockSize]byte)(blocks))
		widths := allocate(&powers)
		for range halves {
			for k, width := range widths {
				if width == 0 {
					signs = append(signs, half+2*halfSamples <= len(want) && coefficient(want[half:], k) < 0)
				}
			}
			half += halfSamples
		}
	}
	return func() bool {
		sign := signs[0]
		signs = signs[1:]
		return sign
	}
}

// coefficient is the sign and the size, unscaled, of coefficient k of the
// half whose samples start with those of want.
func coefficient(want []float32, k int) float64 {
	var sum float64
	for i, v := range want[:2*halfSamples] {
		at := float64(i) + 0.5
		phase := math.Pi / halfSamples * (at + halfSamples/2) * (float64(k) + 0.5)
		sum += float64(float64(v) * float64(gomath.Sin(math.Pi/(2*halfSamples)*at)*gomath.Cos(phase)))
	}
	return sum
}

// checkAgainst decodes blocks and compares all but the last half, whose
// signs want does not tell.
func checkAgainst(t *testing.T, blocks []byte, want []float32) {
	t.Helper()
	got, err := newDecoder(signsOf(blocks, want)).Decode(nil, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || len(got) != len(blocks)/BlockSize*BlockSamples {
		t.Fatalf("%d samples of %d blocks, ffmpeg %d", len(got), len(blocks)/BlockSize, len(want))
	}
	worst, differ := 0, 0
	for i, v := range got[:len(got)-halfSamples] {
		off := int(v) - int(pcm.FullScale(want[i]))
		if off != 0 {
			differ++
		}
		worst = max(worst, off, -off)
	}
	t.Logf("%d of %d samples differ, by %d at most", differ, len(got), worst)
	if worst > 1 {
		t.Errorf("a sample is %d off ffmpeg's", worst)
	}
}

func TestDecodesFixture(t *testing.T) {
	checkAgainst(t, fixture(t, "tones.asao"), floats(fixture(t, "tones.f32")))
}

func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, stderr.Bytes())
	}
}

func TestDecodesWhatFFmpegEncodes(t *testing.T) {
	for _, source := range []string{
		"sine=440:sample_rate=8000",
		"sine=1000:beep_factor=4:sample_rate=16000",
		"anoisesrc=r=8000:a=0.9:seed=1",
		"anoisesrc=r=11025:a=0.3:seed=2:c=pink",
		"anoisesrc=r=22050:a=0.001:seed=3",
		"aevalsrc=0.9*sin(2*PI*t*(200+900*t))*gt(sin(7*t)\\,0):s=44100",
		"aevalsrc=0:s=8000",
	} {
		t.Run(source, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			flv, blocks, want := filepath.Join(dir, "a.flv"), filepath.Join(dir, "blocks"), filepath.Join(dir, "f32")
			ffmpeg(t, "-f", "lavfi", "-i", source, "-t", "2", "-c:a", "nellymoser", flv)
			ffmpeg(t, "-i", flv, "-c", "copy", "-f", "data", "-map", "0:a", blocks, "-f", "f32le", want)
			checkAgainst(t, readFile(t, blocks), floats(readFile(t, want)))
		})
	}
}

func TestSoundComesOutDelayLate(t *testing.T) {
	blocks := fixture(t, "burst.asao")
	got, err := NewDecoder().Decode(nil, blocks)
	if err != nil {
		t.Fatal(err)
	}
	// The burst is samples 1024 to 1535 of the source.
	energy := func(from, to int) (sum float64) {
		for _, v := range got[from:to] {
			sum += math.Abs(float64(v))
		}
		return sum / float64(to-from)
	}
	const start, end = 1024 + Delay, 1536 + Delay
	inside, before, after := energy(start, end), energy(start-BlockSamples, start-32), energy(end+32, end+BlockSamples)
	if inside < 5000 || before > inside/4 || after > inside/4 {
		t.Errorf("mean level %.0f where the burst belongs, %.0f before and %.0f after", inside, before, after)
	}
}

// A decoder that starts a block early gives what one from the start does.
func TestConvergesInABlock(t *testing.T) {
	blocks := fixture(t, "tones.asao")
	quiet := func() bool { return false }
	d := newDecoder(quiet)
	whole, err := d.Decode(nil, blocks)
	if err != nil {
		t.Fatal(err)
	}
	d.Reset()
	const from = 5
	late, err := d.Decode(nil, blocks[from*BlockSize:])
	if err != nil {
		t.Fatal(err)
	}
	if whole = whole[from*BlockSamples:]; slices.Equal(late, whole) || !slices.Equal(late[Delay:], whole[Delay:]) {
		t.Errorf("a decoder that starts at block %d is not right from sample %d on alone", from, Delay)
	}
}

func TestAppendsAndAllocatesNothing(t *testing.T) {
	blocks := fixture(t, "tones.asao")
	d := NewDecoder()
	samples := make([]int16, 1, 1+len(blocks)/BlockSize*BlockSamples)
	samples[0] = 77
	if n := testbuild.AllocsPerRun(20, func() {
		got, err := d.Decode(samples[:1], blocks)
		if err != nil || len(got) != cap(samples) || got[0] != 77 {
			t.Fatalf("%d samples, the first %d: %v", len(got), got[0], err)
		}
	}); n != 0 {
		t.Errorf("%v allocations a packet", n)
	}
}

func TestRefusesAPacketOfNoWholeBlocks(t *testing.T) {
	for _, size := range []int{0, 1, BlockSize - 1, BlockSize + 1, 2*BlockSize - 1} {
		got, err := NewDecoder().Decode([]int16{5}, make([]byte, size))
		if !errors.Is(err, ErrInvalid) || len(got) != 1 {
			t.Errorf("%d bytes: %v and %d samples, want ErrInvalid and none", size, err, len(got)-1)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(fixture(f, "tones.asao")[:2*BlockSize])
	f.Add(bytes.Repeat([]byte{0xff}, BlockSize))
	f.Add(make([]byte, BlockSize))
	f.Fuzz(func(t *testing.T, packet []byte) {
		got, err := NewDecoder().Decode(nil, packet)
		if err != nil {
			return
		}
		if len(got) != len(packet)/BlockSize*BlockSamples {
			t.Fatalf("%d samples of %d bytes", len(got), len(packet))
		}
		for ; len(packet) > 0; packet = packet[BlockSize:] {
			powers, total := readPowers((*[BlockSize]byte)(packet)), 0
			for i, width := range allocate(&powers) {
				if total += width; width < 0 || width > widthLimit {
					t.Fatalf("coefficient %d in %d bits", i, width)
				}
			}
			if total > detailBits {
				t.Fatalf("%d bits in a half of %d", total, detailBits)
			}
		}
	})
}
