// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"encoding/binary"
	"math/rand/v2"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// bitWriter writes a bitstream, the highest bit of each field first.
type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v uint32, size int) {
	for i := size - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.n/8] |= byte(v>>i&1) << (7 - w.n%8)
		w.n++
	}
}

func (w *bitWriter) flag(v bool) bool {
	bit := uint32(0)
	if v {
		bit = 1
	}
	w.put(bit, 1)
	return v
}

// append adds the bits of b from bit from up to bit to.
func (w *bitWriter) append(b []byte, from, to int) {
	for i := from; i < to; i++ {
		w.put(uint32(b[i/8]>>(7-i%8)&1), 1)
	}
}

func (w *bitWriter) align() {
	for w.n%8 != 0 {
		w.put(0, 1)
	}
}

// codeBook writes the symbols of a codebook.
type codeBook struct {
	codes   []uint32
	lengths []uint8
}

func bookOf(codes []lengthCode) codeBook {
	symbols := 0
	for _, c := range codes {
		symbols = max(symbols, int(c.symbol)+1)
	}
	b := codeBook{codes: make([]uint32, symbols), lengths: make([]uint8, symbols)}
	next := uint64(0)
	for _, c := range codes {
		b.codes[c.symbol], b.lengths[c.symbol] = uint32(next>>(32-c.length)), c.length
		next += 1 << (32 - c.length)
	}
	return b
}

func (b codeBook) put(w *bitWriter, symbol int) {
	if b.lengths[symbol] == 0 {
		panic("no code for the symbol")
	}
	w.put(b.codes[symbol], int(b.lengths[symbol]))
}

func (b codeBook) has(symbol int) bool {
	return symbol >= 0 && symbol < len(b.lengths) && b.lengths[symbol] != 0
}

// stream is a stream and the sound format a decoder of it is made with.
type stream struct {
	name    string
	version Version
	format  ffmpeg.Sound
	blocks  [][]byte
}

// joined is the blocks as one packet.
func (s stream) joined() []byte {
	var b []byte
	for _, block := range s.blocks {
		b = append(b, block...)
	}
	return b
}

const waveTagV1 = 0x160

// wave is the stream as a WAV file.
func (s stream) wave() []byte {
	data := s.joined()
	le := binary.LittleEndian
	f := s.format
	chunk := le.AppendUint16(nil, waveTagV1+uint16(s.version-V1))
	chunk = le.AppendUint16(chunk, uint16(f.Channels))
	chunk = le.AppendUint32(chunk, uint32(f.SampleRate))
	chunk = le.AppendUint32(chunk, uint32(f.ByteRate))
	chunk = le.AppendUint16(chunk, uint16(f.BlockAlign))
	chunk = le.AppendUint16(chunk, uint16(f.BitsPerSample))
	chunk = le.AppendUint16(chunk, uint16(len(f.Extra)))
	chunk = append(chunk, f.Extra...)
	out := append([]byte("RIFF"), 0, 0, 0, 0)
	out = append(out, "WAVEfmt "...)
	out = append(le.AppendUint32(out, uint32(len(chunk))), chunk...)
	out = append(append(out, "data"...), le.AppendUint32(nil, uint32(len(data)))...)
	out = append(out, data...)
	le.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

// parseWave is the stream of a WAV file.
func parseWave(name string, b []byte) stream {
	le := binary.LittleEndian
	s := stream{name: name}
	for at := 12; at+8 <= len(b); {
		size := int(le.Uint32(b[at+4:]))
		body := b[at+8 : min(at+8+size, len(b))]
		switch string(b[at : at+4]) {
		case "fmt ":
			s.version = V1 + Version(le.Uint16(body)-waveTagV1)
			s.format = ffmpeg.Sound{
				Channels: int(le.Uint16(body[2:])), SampleRate: int(le.Uint32(body[4:])),
				ByteRate: int(le.Uint32(body[8:])), BlockAlign: int(le.Uint16(body[12:])),
				BitsPerSample: int(le.Uint16(body[14:])), Extra: body[18 : 18+int(le.Uint16(body[16:]))],
			}
		case "data":
			for ; len(body) >= s.format.BlockAlign; body = body[s.format.BlockAlign:] {
				s.blocks = append(s.blocks, body[:s.format.BlockAlign])
			}
		}
		at += 8 + size + size%2
	}
	return s
}

func chance(rng *rand.Rand, percent int) bool { return rng.IntN(100) < percent }
