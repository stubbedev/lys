// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Random streams of random formats decode to what FFmpeg decodes them to.
func TestRandomStreamsAsFFmpeg(t *testing.T) {
	const streams = 40
	for seed := range uint64(streams) {
		rng := rand.New(rand.NewPCG(seed, 5))
		for _, s := range []stream{randomStandard(rng, seed), randomPro(rng, seed)} {
			t.Run(s.name, func(t *testing.T) {
				if err := differs(decodeAll(t, s), referencePCM(t, s), s); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// What FFmpeg's encoder makes of a sweep decodes to what FFmpeg decodes it to,
// a frame after the sweep.
func TestEncodedStreamsAsFFmpeg(t *testing.T) {
	for _, codec := range []string{"wmav1", "wmav2"} {
		for _, rate := range []int{8000, 11025, 16000, 22050, 32000, 44100, 48000} {
			for channels := 1; channels <= 2; channels++ {
				for _, bitsPerSample := range []float64{0.3, 1, 3} {
					bitRate := max(int(bitsPerSample*float64(rate*channels)), leastEncodedRate)
					name := fmt.Sprintf("%s-%d-%d-%d", codec, rate, channels, bitRate)
					t.Run(name, func(t *testing.T) { compareEncoded(t, name, codec, rate, channels, bitRate) })
				}
			}
		}
	}
}

// leastEncodedRate is the lowest bit rate of FFmpeg's encoder.
const leastEncodedRate = 24000

func compareEncoded(t *testing.T, name, codec string, rate, channels, bitRate int) {
	t.Helper()
	const sweep = "aevalsrc=0.4*sin(900*t*(1+3*t))+0.1*sin(9000*t*t)*gt(mod(t\\,0.3)\\,0.2):d=1.5:s=%d"
	input := []string{"-f", "lavfi", "-i", fmt.Sprintf(sweep, rate), "-ac", strconv.Itoa(channels)}
	file := filepath.Join(t.TempDir(), "encoded.wav")
	runFFmpeg(t, append(input, "-c:a", codec, "-b:a", strconv.Itoa(bitRate), "-bitexact", file)...)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := parseWave(name, b)
	got := decodeAll(t, s)
	if err := differs(got, referencePCM(t, s), s); err != nil {
		t.Error(err)
	}
	source := samplesOf(runFFmpeg(t, append(input, "-f", "s16le", "-")...))
	frame := open(t, s).codec.(*standard).frameLength()
	if delay := delayOf(source, got, channels, 3*frame); delay != frame {
		t.Errorf("the sound is delayed by %d samples, want %d", delay, frame)
	}
}

// delayOf is the delay of up to most samples that likens got to source.
func delayOf(source, got []int16, channels, most int) int {
	best, delay := 0.0, 0
	for d := range most {
		sum := 0.0
		for i := 0; i < len(source) && i+d*channels < len(got); i += channels {
			sum += float64(source[i]) * float64(got[i+d*channels])
		}
		if sum > best {
			best, delay = sum, d
		}
	}
	return delay
}

func randomStandard(rng *rand.Rand, seed uint64) stream {
	version := V1 + Version(rng.IntN(2))
	flags := uint16(rng.IntN(32))
	if version == V1 || flags == brokenFlags {
		flags &^= flagBlockLengths
	}
	rates := []int{8000, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000}
	rate, channels := rates[rng.IntN(len(rates))], 1+rng.IntN(2)
	bitRate := int(float64(rate*channels) * (0.3 + 2*rng.Float64()))
	name := fmt.Sprintf("%v seed %d: %d Hz, %d channels, %d bits a second, flags %#x", version, seed, rate, channels, bitRate, flags)
	return standardStream(name, version, standardSound(version, rate, channels, bitRate, flags), 12, seed)
}

func randomPro(rng *rand.Rand, seed uint64) stream {
	masks := []uint32{4, 3, 7, 0x33, 0x37, 0x3f, 0x13f, 0xff, 0}
	mask, channels := masks[rng.IntN(len(masks))], 1+rng.IntN(maxProChannels)
	if mask != 0 {
		channels = 0
		for m := mask; m != 0; m &= m - 1 {
			channels++
		}
	}
	rates := []int{16000, 22050, 32000, 44100, 48000, 88200, 96000}
	rate, bits := rates[rng.IntN(len(rates))], []int{16, 20, 24}[rng.IntN(3)]
	flags := uint16(rng.IntN(4)<<1 | rng.IntN(4)<<6)
	halvings := rng.IntN(min(6, proFrameBits(rate, int(flags))-minBlockBits+1))
	flags |= uint16(halvings) << flagSubframesShift
	name := fmt.Sprintf("Pro seed %d: %d Hz, %d channels, speakers %#x, %d bits, flags %#x", seed, rate, channels, mask, bits, flags)
	return proStream(name, proSound(rate, bits, mask, channels, 300*channels+rng.IntN(1000), flags), 14, seed)
}
