package demux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	cafMagic         = "caff"
	cafVersion       = 1
	cafFileHeader    = 8
	cafChunkHeader   = 12
	cafDescSize      = 32
	cafEditCountSize = 4
	cafFloat         = 1
	cafLittleEndian  = 2
	cafALAC          = "alac"
)

// cafInfoTags are the info chunk's keys naming each tag.
var cafInfoTags = [...]struct {
	key string
	tag tag
}{{"title", tagTitle}, {"artist", tagArtist}, {"album", tagAlbum}}

// cafDesc is a CAF file's audio description chunk.
type cafDesc struct {
	rate            float64
	format          string
	flags           uint32
	bytesPerPacket  uint32
	framesPerPacket uint32
	channels        uint32
	bits            uint32
}

func parseCAFDesc(b []byte) (cafDesc, error) {
	if len(b) < cafDescSize {
		return cafDesc{}, fmt.Errorf("desc chunk of %d bytes: %w", len(b), ErrMalformed)
	}
	return cafDesc{
		rate:            math.Float64frombits(binary.BigEndian.Uint64(b)),
		format:          string(b[8:12]),
		flags:           binary.BigEndian.Uint32(b[12:]),
		bytesPerPacket:  binary.BigEndian.Uint32(b[16:]),
		framesPerPacket: binary.BigEndian.Uint32(b[20:]),
		channels:        binary.BigEndian.Uint32(b[24:]),
		bits:            binary.BigEndian.Uint32(b[28:]),
	}, nil
}

// sample is the coding of the description's samples, zero for one no
// decoder reads: linear PCM, a sample to a whole number of bytes and
// one frame a packet, or G.711, a sample to a byte.
func (d cafDesc) sample() lpcm.Format {
	if d.channels == 0 || d.framesPerPacket != 1 || d.bytesPerPacket%d.channels != 0 {
		return 0
	}
	size := d.bytesPerPacket / d.channels
	little := d.flags&cafLittleEndian != 0
	switch {
	case d.format == "ulaw" && size == 1:
		return lpcm.ULaw
	case d.format == "alaw" && size == 1:
		return lpcm.ALaw
	case d.format != "lpcm" || d.bits != 8*size:
		return 0
	case d.flags&cafFloat == 0 && little:
		return aiffInteger(int(size), lpcm.S8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE)
	case d.flags&cafFloat == 0:
		return aiffInteger(int(size), lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE)
	case size == 4 && little:
		return lpcm.F32LE
	case size == 4:
		return lpcm.F32BE
	case size == 8 && little:
		return lpcm.F64LE
	case size == 8:
		return lpcm.F64BE
	}
	return 0
}

// rateHz is the description's sample rate rounded to the nearest
// integer, -1 for one out of range.
func (d cafDesc) rateHz() int {
	if !(d.rate >= 1 && d.rate <= maxPCMRate) {
		return -1
	}
	return int(math.Round(d.rate))
}

// openCAF reads a Core Audio Format file: its desc chunk, which comes
// first, its data chunk, and the tags of its info chunk, and for Apple
// Lossless its magic cookie and packet table. A data chunk of size -1,
// the last, runs to the file's end.
func openCAF(src *source) (container, error) {
	head, err := src.view(0, cafFileHeader)
	if err != nil {
		return nil, err
	}
	if v := binary.BigEndian.Uint16(head[4:]); v != cafVersion {
		return nil, fmt.Errorf("CAF version %d: %w", v, ErrMalformed)
	}
	var meta metadata
	var desc *cafDesc
	var data *riffChunk
	var kuki, pakt []byte
	for off := int64(cafFileHeader); off < src.size; {
		h, err := src.view(off, cafChunkHeader)
		if err != nil {
			return nil, fmt.Errorf("chunk header at offset %d: %w", off, err)
		}
		c := riffChunk{id: string(h[:4]), data: off + cafChunkHeader, size: int64(binary.BigEndian.Uint64(h[4:]))} //nolint:gosec // -1 is the open size, others are checked
		if c.id == "data" && c.size == -1 {
			c.size = src.size - c.data
		}
		if c.size < 0 || c.size > src.size-c.data {
			return nil, fmt.Errorf("chunk %q of %d bytes at offset %d: %w", c.id, c.size, off, truncated(c.data, int(min(max(c.size, 0), maxPacketBytes)), src.size))
		}
		if desc == nil && c.id != "desc" {
			return nil, fmt.Errorf("chunk %q at offset %d before the desc chunk: %w", c.id, off, ErrMalformed)
		}
		switch c.id {
		case "desc":
			b, err := src.load(c.data, c.size, "desc chunk")
			if err != nil {
				return nil, err
			}
			d, err := parseCAFDesc(b)
			if err != nil {
				return nil, err
			}
			desc = &d
		case "data":
			if c.size < cafEditCountSize {
				return nil, fmt.Errorf("data chunk of %d bytes: %w", c.size, ErrMalformed)
			}
			data = &riffChunk{id: c.id, data: c.data + cafEditCountSize, size: c.size - cafEditCountSize}
		case "info":
			b, err := src.load(c.data, c.size, "info chunk")
			if err != nil {
				return nil, err
			}
			if err := meta.offerCAFInfo(b); err != nil {
				return nil, err
			}
		case "kuki":
			if kuki, err = src.load(c.data, c.size, "kuki chunk"); err != nil {
				return nil, err
			}
		case "pakt":
			if pakt, err = src.load(c.data, c.size, "pakt chunk"); err != nil {
				return nil, err
			}
		}
		off = c.data + c.size
	}
	if desc == nil || data == nil {
		return nil, fmt.Errorf("a CAF file without its desc and data chunks: %w", ErrMalformed)
	}
	if desc.format == cafALAC {
		return openCAFPackets(src, *desc, *data, kuki, pakt, meta)
	}
	return newPCMFile(src, pcmStream{
		codecName: desc.format,
		sample:    desc.sample(),
		rate:      desc.rateHz(),
		channels:  int(min(desc.channels, maxPCMChannels+1)),
		data:      data.data,
	}, data.size, meta)
}

// offerCAFInfo takes the tags of an info chunk: a count, then that many
// keys and values, each ending in a NUL.
func (m *metadata) offerCAFInfo(b []byte) error {
	if len(b) < 4 {
		return fmt.Errorf("info chunk of %d bytes: %w", len(b), ErrMalformed)
	}
	n := binary.BigEndian.Uint32(b)
	b = b[4:]
	next := func() ([]byte, bool) {
		i := bytes.IndexByte(b, 0)
		if i < 0 {
			return nil, false
		}
		s := b[:i]
		b = b[i+1:]
		return s, true
	}
	for range n {
		key, ok := next()
		value, ok2 := next()
		if !ok || !ok2 {
			return fmt.Errorf("info chunk: an entry without its NUL: %w", ErrMalformed)
		}
		for _, t := range cafInfoTags {
			if string(key) == t.key {
				m.offerTag(t.tag, validUTF8(value))
			}
		}
	}
	return nil
}
