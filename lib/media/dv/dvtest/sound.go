package dvtest

import (
	"encoding/binary"

	"github.com/stubbedev/lys/lib/intconv"
)

// Sound is a stereo pair of a frame's sound.
type Sound struct {
	// Channel is the DIF channel it is recorded in, and Half which of the
	// channel's two pairs it is, when it is Nonlinear12.
	Channel, Half int
	Nonlinear12   bool
	// Rate is 48000, 44100 or 32000, and Least the fewest samples a
	// frame of that rate and the frame's system holds.
	Rate, Least int
	// Codes are the recorded samples, interleaved: linear 16-bit, or
	// 12-bit codes in the low bits.
	Codes []int16
}

// AddSound records s in the DIF frame, of ten or twelve DIF sequences a
// channel, from the recorder's side of BT.1618-1 § 1.6.2: the sample
// each place of an audio block holds.
func AddSound(frame []byte, sequences int, s Sound) {
	channel := frame[s.Channel*sequences*sequenceBlocks*blockBytes:]
	tracks := sequences / 2
	bits, qu := 2, byte(0)
	if s.Nonlinear12 {
		bits, qu = 3, 1
	}
	smp := map[int]byte{48000: 0, 44100: 1, 32000: 2}[s.Rate]
	samples := len(s.Codes) / 2
	stype := map[int]byte{1: 0, 2: 2, 4: 3}[len(frame)/(sequences*sequenceBlocks*blockBytes)]
	for t := range sequences {
		half := t / tracks
		if s.Nonlinear12 && half != s.Half {
			continue
		}
		for a := range 9 {
			block := channel[(t*sequenceBlocks+6+a*16)*blockBytes:][:blockBytes]
			if a == 3-3*(t%2) {
				system := byte(0xc0)
				if sequences == system625.sequences {
					system |= 0x20
				}
				copy(block[3:], []byte{0x50, 0xc0 | intconv.Must[byte](samples-s.Least), 0x00, system | stype, 0xc0 | smp<<3 | qu})
			}
			phase := a / 3
			for k := range 72 / bits {
				group := (t%tracks + 2*(tracks-phase)) % tracks
				n := 3*(tracks*(3*k+a%3)+group) + phase
				if n >= samples {
					continue
				}
				at := block[8+k*bits:]
				if s.Nonlinear12 {
					x, y := uint16(s.Codes[2*n]), uint16(s.Codes[2*n+1])                     //nolint:gosec // two's complement
					at[0], at[1], at[2] = byte(x>>4), byte(y>>4), byte(x&0xf)<<4|byte(y&0xf) //nolint:gosec // the bits of 12
					continue
				}
				binary.BigEndian.PutUint16(at, uint16(s.Codes[2*n+half])) //nolint:gosec // two's complement
			}
		}
	}
}
