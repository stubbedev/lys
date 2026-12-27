// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The tests that need FFmpeg run with the path of its program in ffmpegEnv.
// With fixturesEnv set too TestMakeFixtures writes testdata.
const (
	ffmpegEnv   = "LYS_WMA_FFMPEG"
	fixturesEnv = "LYS_WMA_MAKE_FIXTURES"
)

// generated are the streams of testdata made by the writers of this package,
// which between them use every tool of the formats.
func generated() []stream {
	const (
		coded     = flagCodedExponents
		reservoir = flagReservoir
		lengths   = flagBlockLengths
		shortest  = lengths | blockLengthsMask<<blockLengthsShift
		prefix    = flagLengthPrefix
		dynamic   = flagDynamicRange
	)
	subframes := func(halvings uint16) uint16 { return halvings << flagSubframesShift }
	return []stream{
		standardStream("v1-curve-noise", V1, standardSound(V1, 16000, 2, 24000, 0), 12, 1),
		standardStream("v1-reservoir", V1, standardSound(V1, 44100, 2, 48000, coded|reservoir), 4, 2),
		standardStream("v2-curve-lengths", V2, standardSound(V2, 16000, 1, 16000, reservoir|shortest), 6, 3),
		standardStream("v2-noise-lengths", V2, standardSound(V2, 44100, 2, 48000, coded|reservoir|shortest), 3, 4),
		standardStream("v2-plain-lengths", V2, standardSound(V2, 32000, 2, 64000, coded|reservoir|lengths), 3, 5),
		standardStream("v2-8000", V2, standardSound(V2, 8000, 1, 8000, coded|reservoir|lengths), 8, 12),
		proStream("pro-stereo", proSound(44100, 16, 3, 2, 900, prefix|dynamic|subframes(4)), 7, 7),
		proStream("pro-surround", proSound(48000, 24, 0x3f, 6, 1200, prefix|dynamic|subframes(3)|flagShortestFrames), 8, 8),
		proStream("pro-eight", proSound(96000, 24, 0, 8, 1000, prefix|subframes(5)|flagShorterFrames), 4, 9),
		proStream("pro-unprefixed", proSound(22050, 16, 4, 1, 600, subframes(2)), 10, 10),
	}
}

// runFFmpeg returns what FFmpeg writes to its output, or skips the test when
// there is no FFmpeg to run.
func runFFmpeg(t *testing.T, args ...string) []byte {
	t.Helper()
	program := os.Getenv(ffmpegEnv)
	if program == "" {
		t.Skip("no " + ffmpegEnv)
	}
	cmd := exec.CommandContext(t.Context(), program, append([]string{"-v", "error"}, args...)...)
	var complaints bytes.Buffer
	cmd.Stderr = &complaints
	out, err := cmd.Output()
	if err != nil || complaints.Len() > 0 {
		t.Fatalf("ffmpeg %q: %v: %s", args, err, complaints.Bytes())
	}
	return out
}

// referencePCM is what FFmpeg decodes a stream to, all of it.
func referencePCM(t *testing.T, s stream) []int16 {
	t.Helper()
	file := filepath.Join(t.TempDir(), "stream.wav")
	if err := os.WriteFile(file, s.wave(), 0o600); err != nil {
		t.Fatal(err)
	}
	return samplesOf(runFFmpeg(t, "-flags2", "+skip_manual", "-flags", "bitexact", "-i", file, "-f", "s16le", "-"))
}

func samplesOf(b []byte) []int16 {
	samples := make([]int16, len(b)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return samples
}

// excerptStep is how many frames apart the ones testdata has of the PCM are, a
// prime, to have every part of the blocks of a stream.
const excerptStep = 97

func excerpt(samples []int16, channels int) []int16 {
	var out []int16
	for at := 0; at+channels <= len(samples); at += excerptStep * channels {
		out = append(out, samples[at:at+channels]...)
	}
	return out
}

func TestMakeFixtures(t *testing.T) {
	if os.Getenv(fixturesEnv) == "" {
		t.Skip("no " + fixturesEnv)
	}
	for _, s := range generated() {
		if err := os.WriteFile(filepath.Join("testdata", s.name+".wav"), s.wave(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range fixtures(t) {
		var b []byte
		for _, v := range excerpt(referencePCM(t, s), s.format.Channels) {
			b = binary.LittleEndian.AppendUint16(b, uint16(v))
		}
		if err := os.WriteFile(filepath.Join("testdata", s.name+".s16"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// fixtures are the streams of testdata.
func fixtures(t testing.TB) []stream {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "*.wav"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no streams in testdata: %v", err)
	}
	var out []stream
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(file)
		out = append(out, parseWave(name[:len(name)-len(".wav")], b))
	}
	return out
}
