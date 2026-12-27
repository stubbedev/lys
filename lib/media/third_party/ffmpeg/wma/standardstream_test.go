// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"encoding/binary"
	"math/rand/v2"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// standardWriter writes random streams of version 1 or 2 that use every tool
// of their format.
type standardWriter struct {
	standardFormat
	rng *rand.Rand
	// w is the frame being written, in a byte's phase of its block.
	w bitWriter
	// next is the size of the next block and previous that of the last.
	next, previous int
	begun          bool
	exponents      codeBook
	gains          codeBook
	// density is the percentage of coefficients the coded ones are about.
	density int
}

func standardSound(version Version, rate, channels, bitRate int, flags uint16) ffmpeg.Sound {
	s := ffmpeg.Sound{SampleRate: rate, Channels: channels, ByteRate: bitRate / 8, BitsPerSample: 16}
	extra := make([]byte, 4)
	if version == V2 {
		extra = make([]byte, 6)
	}
	binary.LittleEndian.PutUint16(extra[len(extra)-2:], flags)
	s.Extra = extra
	return s
}

// standardStream is a random stream of so many blocks. Those of a stream with a
// reservoir are of about three frames.
func standardStream(name string, version Version, sound ffmpeg.Sound, blocks int, seed uint64) stream {
	sound.BlockAlign = 1
	f, err := parseStandard(version, sound)
	if err != nil {
		panic(err)
	}
	perFrame := sound.ByteRate * f.frameLength() / sound.SampleRate
	sound.BlockAlign = max(perFrame, 80)
	if f.reservoir {
		sound.BlockAlign = max(3*perFrame, 100)
	}
	e := &standardWriter{
		standardFormat: f,
		rng:            rand.New(rand.NewPCG(seed, 1)),
		exponents:      codeBook{codes: exponentCodes, lengths: exponentLengths},
		gains:          bookOf(highGainCodes),
	}
	s := stream{name: name, version: version, format: sound}
	if !f.reservoir {
		for range blocks {
			e.frame(8*sound.BlockAlign, 0, !e.begun)
			s.blocks = append(s.blocks, append(e.w.b, make([]byte, sound.BlockAlign-len(e.w.b))...))
		}
		return s
	}
	s.blocks = e.reservoirBlocks(sound.BlockAlign, blocks)
	return s
}

// reservoirBlocks packs frames into blocks they continue over.
func (e *standardWriter) reservoirBlocks(blockAlign, blocks int) [][]byte {
	const mostFrames = 15
	var out [][]byte
	var rest bitWriter
	for number := range blocks {
		b := bitWriter{}
		b.put(uint32(number%16), 4)
		b.put(0, 4)
		b.put(uint32(rest.n), int(e.offsetBits))
		b.append(rest.b, 0, rest.n)
		rest = bitWriter{}
		frames := 1
		for restart := true; b.n < 8*blockAlign; restart = false {
			phase := b.n % 8
			e.frame(min(4*blockAlign, 1<<e.offsetBits-1), phase, restart)
			end := b.n - phase + e.w.n
			room := min(end, 8*blockAlign)
			b.append(e.w.b, phase, phase+room-b.n)
			if end > 8*blockAlign {
				rest.append(e.w.b, e.w.n-(end-room), e.w.n)
				break
			}
			if frames++; frames > mostFrames {
				panic("more frames than a block can count")
			}
		}
		b.b[0] |= byte(frames)
		out = append(out, b.b)
	}
	return out
}

// frame writes a frame of at most limit bits to w, starting at bit phase.
func (e *standardWriter) frame(limit, phase int, restart bool) {
	before := *e
	for e.density = 10 + e.rng.IntN(60); ; e.density = e.density * 2 / 3 {
		next, previous := before.next, before.previous
		e.next, e.previous, e.w = next, previous, bitWriter{}
		e.w.put(0, phase)
		e.blocks(restart)
		if e.w.n-phase <= limit {
			e.begun = true
			return
		}
		if e.density == 0 {
			panic("the smallest frame is over the limit")
		}
	}
}

func (e *standardWriter) blocks(restart bool) {
	frame := e.frameLength()
	for at := 0; at < frame; {
		shift := e.next
		at += frame >> shift
		next := 0
		if e.sizeBits > 0 {
			// The next block has to fit the rest of its frame, aligned to its
			// own length.
			for next = e.rng.IntN(len(e.sizes)); at%(frame>>next) != 0; next++ {
			}
			if restart {
				e.w.put(uint32(e.previous), int(e.sizeBits))
				e.w.put(uint32(shift), int(e.sizeBits))
			}
			e.w.put(uint32(next), int(e.sizeBits))
		}
		e.block(shift, at == frame>>shift)
		restart, e.previous, e.next = false, shift, next
	}
}

// block writes a block. The first of a frame has every channel and its
// exponents, for those after it to keep.
func (e *standardWriter) block(shift int, first bool) {
	size, w, rng := &e.sizes[shift], &e.w, e.rng
	midSide := e.channelCount == 2 && w.flag(chance(rng, 50))
	coded := make([]bool, e.channelCount)
	any := false
	for i := range coded {
		coded[i] = w.flag(first || chance(rng, 80))
		any = any || coded[i]
	}
	if !any {
		return
	}
	gain := 1 + rng.IntN(70)
	w.put(uint32(gain-1), 7)
	noise := make([][]bool, e.channelCount)
	if e.noisy {
		for i := range coded {
			for range size.noiseBands {
				noise[i] = append(noise[i], coded[i] && w.flag(chance(rng, 50)))
			}
		}
		for i := range coded {
			e.noiseGains(noise[i])
		}
	}
	if shift == 0 || w.flag(first || chance(rng, 30)) {
		for i := range coded {
			if coded[i] {
				e.envelope(size)
			}
		}
	}
	for i := range coded {
		if coded[i] {
			n := size.end - e.start
			for j, noisy := range noise[i] {
				if noisy {
					n -= size.noiseBands[j]
				}
			}
			book := 0
			if i == 1 && midSide {
				book = 1
			}
			e.levels(&spectralCodebooks[e.codebook][book], n, int(levelBits(gain)))
		}
		if e.version == V1 && e.channelCount == 2 {
			w.align()
		}
	}
}

func (e *standardWriter) noiseGains(noise []bool) {
	first := true
	for _, noisy := range noise {
		switch {
		case !noisy:
		case first:
			e.w.put(uint32(e.rng.IntN(90)), 7)
			first = false
		default:
			e.gains.put(&e.w, highGainBias-4+e.rng.IntN(9))
		}
	}
}

func (e *standardWriter) envelope(size *blockSize) {
	if !e.codedExponents {
		for _, values := range lspCodebook {
			e.w.put(uint32(e.rng.IntN(len(values))), log2(len(values)))
		}
		return
	}
	exponent, bands := firstExponentV2, len(size.bands)
	if e.version == V1 {
		v := e.rng.IntN(32)
		e.w.put(uint32(v), 5)
		exponent = v + firstExponentV1
		bands--
	}
	for range bands {
		change := e.rng.IntN(13) - 6
		if exponent+change < 0 || exponent+change > 60 {
			change = -change
		}
		exponent += change
		e.exponents.put(&e.w, change+exponentBias)
	}
}

// levels writes n coefficients.
func (e *standardWriter) levels(book *spectralCodebook, n, levelBits int) {
	w, rng := &e.w, e.rng
	codes := codeBook{codes: book.codes, lengths: book.lengths}
	for at := 0; at < n; at++ {
		if rng.IntN(400) == 0 || e.density < 3 {
			codes.put(w, 1)
			return
		}
		run := rng.IntN(max(1, 200/e.density))
		if at+run >= n {
			codes.put(w, 1)
			return
		}
		if chance(rng, 3) {
			codes.put(w, 0)
			w.put(uint32(rng.IntN(1<<levelBits)), levelBits)
			w.put(uint32(run), e.frameBits)
		} else {
			level := rng.IntN(min(len(book.runs), 1+rng.IntN(12)))
			if book.runs[level] == 0 {
				level = 0
			}
			symbol := 2
			for _, runs := range book.runs[:level] {
				symbol += int(runs)
			}
			run = min(run, int(book.runs[level])-1)
			codes.put(w, symbol+run)
		}
		w.put(uint32(rng.IntN(2)), 1)
		at += run
	}
}
