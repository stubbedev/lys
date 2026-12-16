package demuxtest

import (
	"encoding/binary"

	"github.com/stubbedev/lys/lib/media/internal/ima"
)

type imaEncoder struct {
	predictor int
	stepIndex int
}

func (e *imaEncoder) start() uint16 {
	return uint16(int16(e.predictor))&0xff80 | uint16(e.stepIndex&0x7f) //nolint:gosec // the IMA header packs a 9-bit predictor and 7-bit index
}

func (e *imaEncoder) nibble(sample int16) byte {
	delta := int(sample) - e.predictor
	step := ima.Step[e.stepIndex]
	var nibble int
	if delta < 0 {
		nibble = 8
		delta = -delta
	}
	diff := delta + (step >> 3)
	if delta >= step {
		nibble |= 4
		delta -= step
	}
	step >>= 1
	if delta >= step {
		nibble |= 2
		delta -= step
	}
	step >>= 1
	if delta >= step {
		nibble |= 1
		delta -= step
	}
	diff -= delta
	if nibble&8 != 0 {
		e.predictor -= diff
	} else {
		e.predictor += diff
	}
	e.predictor = max(-32768, min(32767, e.predictor))
	e.stepIndex = max(0, min(len(ima.Step)-1, e.stepIndex+ima.Index[nibble&7]))
	return byte(nibble)
}

func encodeIMA4(samples []float64, channels int) ([][]byte, []uint32) {
	frames := len(samples) / channels
	states := make([]imaEncoder, channels)
	var packets [][]byte
	var durations []uint32
	for off := 0; off < frames; off += ima.Samples {
		packet := make([]byte, ima.Block*channels)
		for ch := range channels {
			block := packet[ch*ima.Block : (ch+1)*ima.Block]
			e := &states[ch]
			binary.BigEndian.PutUint16(block, e.start())
			for i := range ima.Samples / 2 {
				var lo, hi byte
				if f := off + 2*i; f < frames {
					lo = e.nibble(int16(integer(samples[f*channels+ch], 16))) //nolint:gosec // the encoder works in 16-bit samples
				}
				if f := off + 2*i + 1; f < frames {
					hi = e.nibble(int16(integer(samples[f*channels+ch], 16))) //nolint:gosec // the encoder works in 16-bit samples
				}
				block[2+i] = lo | hi<<4
			}
		}
		packets = append(packets, packet)
		durations = append(durations, ima.Samples)
	}
	return packets, durations
}
