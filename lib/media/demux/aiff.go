package demux

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	formMagic     = "FORM"
	aiffMagic     = "AIFF"
	aifcMagic     = "AIFC"
	aiffCommSize  = 18
	aifcCommSize  = 22
	aiffSSNDSize  = 8
	extendedBias  = 16383
	extendedShift = 63
)

// aiffCoding is the sample coding an AIFF-C compression type names for
// samples of size bytes, zero for one no decoder reads. Plain AIFF is
// "NONE": big-endian integers, left-justified in their bytes.
func aiffCoding(compression string, size int) lpcm.Format {
	switch compression {
	case "NONE", "twos":
		return aiffInteger(size, lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE)
	case "sowt":
		return aiffInteger(size, lpcm.S8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE)
	case "raw ":
		return aiffInteger(size, lpcm.U8, 0, 0, 0)
	case "in24":
		return lpcm.S24BE
	case "in32":
		return lpcm.S32BE
	case "fl32", "FL32":
		return lpcm.F32BE
	case "fl64", "FL64":
		return lpcm.F64BE
	case "ulaw", "ULAW":
		return lpcm.ULaw
	case "alaw", "ALAW":
		return lpcm.ALaw
	}
	return 0
}

// aiffInteger is the coding of integers of size bytes among the codings
// of one to four.
func aiffInteger(size int, s8, s16, s24, s32 lpcm.Format) lpcm.Format {
	switch size {
	case 1:
		return s8
	case 2:
		return s16
	case 3:
		return s24
	case 4:
		return s32
	}
	return 0
}

// extended is an IEEE 754 80-bit extended float, a sample rate, rounded
// to the nearest integer; a negative, infinite or out-of-range one is
// -1.
func extended(b []byte) int {
	exp := int(binary.BigEndian.Uint16(b))
	mantissa := binary.BigEndian.Uint64(b[2:])
	if exp&0x8000 != 0 || exp == 0x7fff {
		return -1
	}
	v := math.Ldexp(float64(mantissa), exp-extendedBias-extendedShift)
	if v > maxPCMRate {
		return -1
	}
	return int(math.Round(v))
}

// openAIFF reads an AIFF or, aifc set, an AIFF-C file: its COMM and SSND
// chunks, and the tags of its NAME, AUTH and ID3 chunks.
func openAIFF(src *source, aifc bool) (*pcmFile, error) {
	var meta metadata
	var comm []byte
	var ssnd *riffChunk
	err := eachChunk(src, riffHeaderSize, binary.BigEndian, headerSize, func(c riffChunk) (bool, error) {
		switch c.id {
		case "COMM":
			b, err := src.load(c.data, c.size, "COMM chunk")
			if err != nil {
				return false, err
			}
			comm = b
		case "SSND":
			ssnd = &c
		case "NAME", "AUTH":
			b, err := src.load(c.data, c.size, c.id+" chunk")
			if err != nil {
				return false, err
			}
			t := tagTitle
			if c.id == "AUTH" {
				t = tagArtist
			}
			meta.offerTag(t, latin1(b))
		case "ID3 ", "id3 ":
			b, err := src.load(c.data, c.size, "ID3 chunk")
			if err != nil {
				return false, err
			}
			return false, meta.offerID3(b)
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	want := aiffCommSize
	if aifc {
		want = aifcCommSize
	}
	if len(comm) < want {
		return nil, fmt.Errorf("COMM chunk of %d bytes, want %d: %w", len(comm), want, ErrMalformed)
	}
	channels := int(binary.BigEndian.Uint16(comm))
	frames := int64(binary.BigEndian.Uint32(comm[2:]))
	bits := int(binary.BigEndian.Uint16(comm[6:]))
	compression := "NONE"
	if aifc {
		compression = string(comm[aiffCommSize : aiffCommSize+4])
	}
	if bits < 1 || bits > 64 {
		return nil, fmt.Errorf("COMM chunk: %d bits a sample: %w", bits, ErrMalformed)
	}
	s := pcmStream{
		codecName: compression,
		sample:    aiffCoding(compression, (bits+7)/8),
		rate:      extended(comm[8:18]),
		channels:  channels,
		frames:    frames,
	}
	if frames > 0 && s.sample.Valid() {
		if ssnd == nil || ssnd.size < aiffSSNDSize {
			return nil, fmt.Errorf("%d frames without an SSND chunk to hold them: %w", frames, ErrMalformed)
		}
		head, err := src.view(ssnd.data, aiffSSNDSize)
		if err != nil {
			return nil, err
		}
		s.data = ssnd.data + aiffSSNDSize + int64(binary.BigEndian.Uint32(head))
		if need := frames * int64(s.sample.Size()) * int64(max(channels, 1)); need > ssnd.data+ssnd.size-s.data {
			return nil, fmt.Errorf("%d frames in an SSND chunk of %d bytes: %w", frames, ssnd.size, ErrMalformed)
		}
	}
	return newPCMFile(src, s, 0, meta)
}
