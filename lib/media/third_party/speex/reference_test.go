// SPDX-License-Identifier: BSD-3-Clause

package speex

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/media/third_party/speex/speexhead"
)

// referenceEnv names testdata/reference.c, built.
const referenceEnv = "LYS_SPEEX_REFERENCE"

// reference is what libspeex decodes a stream to before it rounds.
func reference(t testing.TB, s stream) []float32 {
	t.Helper()
	tool := os.Getenv(referenceEnv)
	if tool == "" {
		t.Skipf("%s does not name the reference decoder", referenceEnv)
	}
	in := slices.Clone(s.header)
	for _, p := range s.packets {
		in = append(binary.LittleEndian.AppendUint16(in, uint16(len(p))), p...)
	}
	cmd := exec.Command(tool)
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	samples := make([]float32, len(out)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(out[4*i:]))
	}
	return samples
}

func rounded(samples []float32) []int16 {
	out := make([]int16, len(samples))
	for i, v := range samples {
		out[i] = pcm.Int16(v)
	}
	return out
}

// Frames of every kind in any order decode to what libspeex decodes them to.
func TestRandomStreamsAsLibspeex(t *testing.T) {
	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 7))
		mode, channels := speexhead.Mode(seed%3), 1+int(seed/3%2)
		s := randomStream(rng, mode, channels)
		want := rounded(reference(t, s))
		got := decodeAll(t, s.decoder(t), s.packets)
		if len(got) != len(want) {
			t.Fatalf("stream %d of %s: %d samples, want %d", seed, mode, len(got), len(want))
		}
		if most, at := farthest(got, want); most != 0 {
			t.Errorf("stream %d of %s, %d channels: sample %d is %d, want %d", seed, mode, channels, at, got[at], want[at])
		}
	}
}

// synthetic is a sweep with bursts of noise and pauses in it, as WAVE.
func synthetic(rate, channels, milliseconds int) []byte {
	rng := rand.New(rand.NewPCG(9, 9))
	n := rate * milliseconds / 1000
	var data []byte
	phase := 0.0
	for i := range n {
		at := float64(i) / float64(rate)
		phase += (150 + 2500*at) / float64(rate)
		v := 9000*math.Sin(2*math.Pi*phase) + 5000*math.Sin(6*math.Pi*phase)
		switch step := int(at*1000) / 60 % 5; step {
		case 2:
			v = 6000 * (2*rng.Float64() - 1)
		case 3:
			v = 0
		}
		for c := range channels {
			data = binary.LittleEndian.AppendUint16(data, uint16(int16(v/float64(1+2*c))))
		}
	}
	h := append([]byte("RIFF"), make([]byte, 40)...)
	copy(h[8:], "WAVEfmt ")
	put := binary.LittleEndian
	put.PutUint32(h[4:], uint32(36+len(data)))
	put.PutUint32(h[16:], 16)
	put.PutUint16(h[20:], 1)
	put.PutUint16(h[22:], uint16(channels))
	put.PutUint32(h[24:], uint32(rate))
	put.PutUint32(h[28:], uint32(rate*channels*2))
	put.PutUint16(h[32:], uint16(2*channels))
	put.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	put.PutUint32(h[40:], uint32(len(data)))
	return append(h, data...)
}

// encoding is a stream for speexenc to make.
type encoding struct {
	name     string
	mode     speexhead.Mode
	channels int
	options  []string
}

func (e encoding) encode(t testing.TB, milliseconds int) []byte {
	t.Helper()
	if _, err := exec.LookPath("speexenc"); err != nil {
		t.Skip("speexenc is not installed")
	}
	dir := t.TempDir()
	wav, spx := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.spx")
	if err := os.WriteFile(wav, synthetic(8000<<e.mode, e.channels, milliseconds), 0o600); err != nil {
		t.Fatal(err)
	}
	flags := [...]string{"--narrowband", "--wideband", "--ultra-wideband"}
	args := append([]string{flags[e.mode]}, e.options...)
	if out, err := exec.Command("speexenc", append(args, wav, spx)...).CombinedOutput(); err != nil {
		t.Fatalf("speexenc %q: %v\n%s", args, err, out)
	}
	b, err := os.ReadFile(spx)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// makeEnv names the directory TestMakeFixtures writes to.
const makeEnv = "LYS_SPEEX_MAKE_FIXTURES"

// TestMakeFixtures makes testdata, with speexenc and the reference decoder.
func TestMakeFixtures(t *testing.T) {
	dir := os.Getenv(makeEnv)
	if dir == "" {
		t.Skipf("%s does not name where to write them", makeEnv)
	}
	write := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pin := func(name string, s stream) {
		b, err := binary.Append(nil, binary.LittleEndian, everyPinned(rounded(reference(t, s))))
		if err != nil {
			t.Fatal(err)
		}
		write(name+".s16", b)
	}
	for name, s := range randomFixtures() {
		pin(name, s)
	}
	const milliseconds = 300
	for _, e := range []encoding{
		{"narrowband-0", speexhead.Narrowband, 1, []string{"--quality", "0"}},
		{"narrowband-2", speexhead.Narrowband, 1, []string{"--quality", "2"}},
		{"narrowband-6", speexhead.Narrowband, 1, []string{"--quality", "6"}},
		{"narrowband-10-frames", speexhead.Narrowband, 1, []string{"--quality", "10", "--nframes", "4"}},
		{"narrowband-vbr", speexhead.Narrowband, 1, []string{"--quality", "4", "--vbr", "--dtx"}},
		{"wideband-1", speexhead.Wideband, 1, []string{"--quality", "1"}},
		{"wideband-6", speexhead.Wideband, 1, []string{"--quality", "6"}},
		{"wideband-10", speexhead.Wideband, 1, []string{"--quality", "10"}},
		{"wideband-stereo-vbr", speexhead.Wideband, 2, []string{"--quality", "8", "--vbr"}},
		{"ultra-wideband-3-frames", speexhead.UltraWideband, 1, []string{"--quality", "3", "--nframes", "3"}},
		{"ultra-wideband-9-stereo", speexhead.UltraWideband, 2, []string{"--quality", "9"}},
	} {
		b := e.encode(t, milliseconds)
		write(e.name+".spx", b)
		pin(e.name, parseOgg(b))
	}
}

// speexenc's streams of every mode and quality decode to what libspeex and its
// speexdec decode them to.
func TestEncodedStreamsAsSpeexdec(t *testing.T) {
	var encodings []encoding
	for mode := speexhead.Narrowband; mode <= speexhead.UltraWideband; mode++ {
		add := func(name string, channels int, options ...string) {
			encodings = append(encodings, encoding{fmt.Sprintf("%s-%s", mode, name), mode, channels, options})
		}
		for quality := range 11 {
			q := strconv.Itoa(quality)
			add("quality-"+q, 1, "--quality", q)
			add("vbr-"+q, 1, "--quality", q, "--vbr", "--dtx")
		}
		add("vad", 1, "--quality", "5", "--vad", "--dtx")
		add("stereo", 2, "--quality", "7")
		add("stereo-frames", 2, "--quality", "4", "--nframes", "3", "--vbr")
		add("frames", 1, "--quality", "8", "--nframes", "7")
	}
	for _, e := range encodings {
		t.Run(e.name, func(t *testing.T) { compareEncoded(t, e) })
	}
}

func compareEncoded(t *testing.T, e encoding) {
	// speexdec rounds halves up, and a stereo stream twice, the second time
	// towards zero.
	tolerance := e.channels
	b := e.encode(t, 1500)
	s := parseOgg(b)
	d := s.decoder(t)
	got := decodeAll(t, d, s.packets)

	want := speexdec(t, b)
	// speexdec leaves out the delay of the encoder, which the granule position
	// of the first page says when there is another, and with it its own.
	skip := 0
	for _, p := range s.packets[:s.first.packets] {
		skip += d.header.PacketSamples(p)
	}
	if skip -= int(s.first.granule); skip > 0 && !s.first.last {
		skip += d.Delay()
	} else {
		skip = 0
	}
	shown := got[skip*e.channels:]
	if len(shown) < len(want) || len(want) < 8000<<e.mode {
		t.Fatalf("%d samples, want at least the %d of speexdec", len(shown), len(want))
	}
	most, at := farthest(shown, want)
	if most > tolerance {
		t.Errorf("sample %d is %d, speexdec's %d", at, shown[at], want[at])
	}
	if os.Getenv(referenceEnv) != "" {
		if most, at := farthest(got, rounded(reference(t, s))); most != 0 {
			t.Errorf("sample %d differs from libspeex's by %d", at, most)
		}
	}
}

func speexdec(t testing.TB, spx []byte) []int16 {
	t.Helper()
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.spx"), filepath.Join(dir, "out.raw")
	if err := os.WriteFile(in, spx, 0o600); err != nil {
		t.Fatal(err)
	}
	if text, err := exec.Command("speexdec", in, out).CombinedOutput(); err != nil {
		t.Fatalf("speexdec: %v\n%s", err, text)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return samplesOf(b)
}
