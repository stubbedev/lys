package demux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	riffMagic        = "RIFF"
	waveMagic        = "WAVE"
	riffHeaderSize   = 12
	chunkHeaderSize  = 8
	waveFormatPCM    = 0x0001
	waveFormatFloat  = 0x0003
	waveFormatALaw   = 0x0006
	waveFormatULaw   = 0x0007
	waveExtensible   = 0xfffe
	waveFmtSize      = 16
	waveExtFmtSize   = 40
	waveSubFormatAt  = 24
	waveUnknownSize  = math.MaxUint32
	waveInfoListType = "INFO"
)

// waveSubFormatTail is the GUID of a WAVE_FORMAT_EXTENSIBLE sub-format
// past the format tag its first two bytes hold.
const waveSubFormatTail = "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"

// waveInfoTags are the LIST INFO chunks naming each tag.
var waveInfoTags = [...]struct {
	id  string
	tag tag
}{{"INAM", tagTitle}, {"IART", tagArtist}, {"IPRD", tagAlbum}}

// waveFormat is a WAV file's fmt chunk.
type waveFormat struct {
	tag        uint16
	channels   int
	rate       int
	blockAlign int
}

// sample is the coding of the format's samples, zero for one no
// decoder reads: integers of the size a block gives each, unsigned in a
// byte and little-endian past it, floats, or G.711.
func (w waveFormat) sample() lpcm.Format {
	if w.channels < 1 || w.blockAlign%w.channels != 0 {
		return 0
	}
	size := w.blockAlign / w.channels
	switch {
	case w.tag == waveFormatPCM && size == 1:
		return lpcm.U8
	case w.tag == waveFormatPCM && size == 2:
		return lpcm.S16LE
	case w.tag == waveFormatPCM && size == 3:
		return lpcm.S24LE
	case w.tag == waveFormatPCM && size == 4:
		return lpcm.S32LE
	case w.tag == waveFormatFloat && size == 4:
		return lpcm.F32LE
	case w.tag == waveFormatFloat && size == 8:
		return lpcm.F64LE
	case w.tag == waveFormatALaw && size == 1:
		return lpcm.ALaw
	case w.tag == waveFormatULaw && size == 1:
		return lpcm.ULaw
	}
	return 0
}

func parseWaveFormat(b []byte) (waveFormat, error) {
	if len(b) < waveFmtSize {
		return waveFormat{}, fmt.Errorf("fmt chunk of %d bytes: %w", len(b), ErrMalformed)
	}
	w := waveFormat{
		tag:        binary.LittleEndian.Uint16(b),
		channels:   int(binary.LittleEndian.Uint16(b[2:])),
		rate:       int(binary.LittleEndian.Uint32(b[4:])),
		blockAlign: int(binary.LittleEndian.Uint16(b[12:])),
	}
	if w.tag == waveExtensible && len(b) >= waveExtFmtSize && string(b[waveSubFormatAt+2:waveSubFormatAt+16]) == waveSubFormatTail {
		w.tag = binary.LittleEndian.Uint16(b[waveSubFormatAt:])
	}
	return w, nil
}

// riffChunk is a chunk of a RIFF or IFF file: its ID, where its payload
// starts and how long it is.
type riffChunk struct {
	id   string
	data int64
	size int64
}

// next is where the chunk after c starts, past the byte that pads c to
// an even length.
func (c riffChunk) next() int64 { return c.data + c.size + c.size&1 }

// eachChunk calls fn with each chunk from off to the file's end, its
// size read in order; fn returning stop ends the walk. Fewer bytes than
// a chunk header at the end are padding. A chunk that runs past the
// file's end is malformed, unless open allows it, when it reaches the
// end.
func eachChunk(src *source, off int64, order binary.ByteOrder, open func(riffChunk, uint32) bool, fn func(riffChunk) (stop bool, err error)) error {
	for off+chunkHeaderSize <= src.size {
		h, err := src.view(off, chunkHeaderSize)
		if err != nil {
			return err
		}
		raw := order.Uint32(h[4:])
		c := riffChunk{id: string(h[:4]), data: off + chunkHeaderSize, size: int64(raw)}
		if c.size > src.size-c.data {
			if open == nil || !open(c, raw) {
				return fmt.Errorf("chunk %q of %d bytes at offset %d: %w", c.id, c.size, off, truncated(c.data, int(min(c.size, maxPacketBytes)), src.size))
			}
			c.size = src.size - c.data
		}
		stop, err := fn(c)
		if err != nil || stop {
			return err
		}
		off = c.next()
	}
	return nil
}

// openWAV reads a RIFF WAVE file: its fmt chunk, its data chunk, and
// the tags of a LIST INFO chunk and an ID3 chunk, wherever they lie. A
// data chunk of the unknown size a stream's writer leaves runs to the
// file's end.
func openWAV(src *source) (*pcmFile, error) {
	var meta metadata
	var format *waveFormat
	var data *riffChunk
	err := eachChunk(src, riffHeaderSize, binary.LittleEndian, func(c riffChunk, raw uint32) bool {
		return c.id == "data" && raw == waveUnknownSize
	}, func(c riffChunk) (bool, error) {
		switch c.id {
		case "fmt ":
			b, err := src.load(c.data, c.size, "fmt chunk")
			if err != nil {
				return false, err
			}
			w, err := parseWaveFormat(b)
			if err != nil {
				return false, err
			}
			format = &w
		case "data":
			if format == nil {
				return false, fmt.Errorf("data chunk at offset %d before the fmt chunk: %w", c.data-chunkHeaderSize, ErrMalformed)
			}
			data = &c
		case "LIST":
			b, err := src.load(c.data, c.size, "LIST chunk")
			if err != nil {
				return false, err
			}
			return false, meta.offerRIFFInfo(b)
		case "id3 ", "ID3 ":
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
	if format == nil || data == nil {
		return nil, fmt.Errorf("a WAVE file without its fmt and data chunks: %w", ErrMalformed)
	}
	return newPCMFile(src, pcmStream{
		codecName: fmt.Sprintf("WAVE format 0x%04x", format.tag),
		sample:    format.sample(),
		rate:      format.rate,
		channels:  format.channels,
		data:      data.data,
	}, data.size, meta)
}

// offerRIFFInfo takes the tags of a LIST chunk of type INFO; a list of
// another type names none.
func (m *metadata) offerRIFFInfo(b []byte) error {
	if len(b) < 4 || string(b[:4]) != waveInfoListType {
		return nil
	}
	for b = b[4:]; len(b) >= chunkHeaderSize; {
		id, size := string(b[:4]), int64(binary.LittleEndian.Uint32(b[4:]))
		if size > int64(len(b)-chunkHeaderSize) {
			return fmt.Errorf("INFO chunk %q of %d bytes in %d: %w", id, size, len(b)-chunkHeaderSize, ErrMalformed)
		}
		text := b[chunkHeaderSize : chunkHeaderSize+size]
		if i := bytes.IndexByte(text, 0); i >= 0 {
			text = text[:i]
		}
		for _, t := range waveInfoTags {
			if t.id == id {
				m.offerTag(t.tag, validUTF8(text))
			}
		}
		b = b[min(chunkHeaderSize+size+size&1, int64(len(b))):]
	}
	return nil
}
