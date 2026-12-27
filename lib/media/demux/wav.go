package demux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/media/internal/riffwave"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	rf64Magic        = "RF64"
	bw64Magic        = "BW64"
	waveMagic        = "WAVE"
	ds64ID           = "ds64"
	ds64Size         = 28
	ds64EntrySize    = 12
	riffHeaderSize   = 12
	chunkHeaderSize  = 8
	waveFormatPCM    = 0x0001
	waveFormatFloat  = 0x0003
	waveFormatALaw   = 0x0006
	waveFormatULaw   = 0x0007
	waveFmtSize      = 16
	waveExtFmtSize   = 40
	waveChannelsAt   = 20
	waveSubFormatAt  = 24
	waveUnknownSize  = math.MaxUint32
	waveInfoListType = "INFO"
)

// waveInfoTags are the LIST INFO chunks naming each tag.
var waveInfoTags = [...]struct {
	id  string
	tag tag
}{{"INAM", tagTitle}, {"IART", tagArtist}, {"IPRD", tagAlbum}}

// isWAV reports whether a file's first 12 bytes start a RIFF, RF64 or
// BW64 WAVE file.
func isWAV(head []byte) bool {
	switch string(head[:4]) {
	case filemagic.RIFF, rf64Magic, bw64Magic:
		return string(head[8:12]) == waveMagic
	}
	return false
}

// waveFormat is a WAV file's fmt chunk.
type waveFormat struct {
	tag        uint16
	channels   int
	rate       int
	byteRate   int
	blockAlign int
	bits       int
	speakers   Speakers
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
		byteRate:   int(binary.LittleEndian.Uint32(b[8:])),
		blockAlign: int(binary.LittleEndian.Uint16(b[12:])),
		bits:       int(binary.LittleEndian.Uint16(b[14:])),
	}
	if w.tag != riffwave.Extensible || len(b) < waveExtFmtSize {
		return w, nil
	}
	w.speakers = Speakers(binary.LittleEndian.Uint32(b[waveChannelsAt:]))
	if string(b[waveSubFormatAt+2:waveSubFormatAt+16]) == riffwave.SubFormatTail {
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

// chunkSizer is the size of a chunk whose header gives raw, and
// whether a chunk of that size may run past the file's end, when it
// reaches the end.
type chunkSizer func(id string, raw uint32) (size int64, open bool)

// headerSize is the size a chunk's header gives, which never runs past
// the file's end.
func headerSize(_ string, raw uint32) (int64, bool) { return int64(raw), false }

// eachChunk calls fn with each chunk from off to the file's end, its
// size read in order and given by sizeOf; fn returning stop ends the
// walk. Fewer bytes than a chunk header at the end are padding. A chunk
// that runs past the file's end is malformed, unless sizeOf lets it,
// when it reaches the end.
func eachChunk(src *source, off int64, order binary.ByteOrder, sizeOf chunkSizer, fn func(riffChunk) (stop bool, err error)) error {
	for off+chunkHeaderSize <= src.size {
		h, err := src.view(off, chunkHeaderSize)
		if err != nil {
			return err
		}
		id := string(h[:4])
		size, open := sizeOf(id, order.Uint32(h[4:]))
		c := riffChunk{id: id, data: off + chunkHeaderSize, size: size}
		if c.size > src.size-c.data {
			if !open {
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

// ds64 is the 64-bit sizes the ds64 chunk of an RF64 or BW64 file gives
// the chunks whose headers hold waveUnknownSize: the data chunk's and
// those its table lists.
type ds64 struct {
	data  int64
	table map[string]int64
}

// parseDS64 reads a ds64 chunk: the sizes of the RIFF and data chunks
// and the sample count, then a table of other chunks' sizes.
func parseDS64(b []byte) (ds64, error) {
	malformed := func(what string) error {
		return fmt.Errorf("ds64 chunk of %d bytes: %s: %w", len(b), what, ErrMalformed)
	}
	if len(b) < ds64Size {
		return ds64{}, malformed("short of its sizes")
	}
	d := ds64{data: int64(binary.LittleEndian.Uint64(b[8:]))} //nolint:gosec // a negative size is checked below
	if d.data < 0 {
		return ds64{}, malformed("a data chunk past 2⁶³ bytes")
	}
	n := binary.LittleEndian.Uint32(b[24:])
	entries := b[ds64Size:]
	if int64(n) > int64(len(entries)/ds64EntrySize) {
		return ds64{}, malformed(fmt.Sprintf("a table of %d entries", n))
	}
	d.table = make(map[string]int64, n)
	for e := range n {
		at := entries[e*ds64EntrySize:]
		size := int64(binary.LittleEndian.Uint64(at[4:])) //nolint:gosec // a negative size is checked here
		if size < 0 {
			return ds64{}, malformed(fmt.Sprintf("chunk %q past 2⁶³ bytes", at[:4]))
		}
		d.table[string(at[:4])] = size
	}
	return d, nil
}

// size is the size of a chunk whose header gives raw: the ds64 chunk's
// for the data chunk and those its table lists when raw is
// waveUnknownSize, else raw.
func (d ds64) size(id string, raw uint32) (int64, bool) {
	if raw != waveUnknownSize {
		return int64(raw), false
	}
	if id == "data" {
		return d.data, false
	}
	if size, ok := d.table[id]; ok {
		return size, false
	}
	return int64(raw), false
}

// streamedSize is the size of a chunk of a RIFF WAVE file whose header
// gives raw: a data chunk of the unknown size a stream's writer leaves
// runs to the file's end.
func streamedSize(id string, raw uint32) (int64, bool) {
	return int64(raw), id == "data" && raw == waveUnknownSize
}

// openWAV reads a RIFF WAVE file, or with rf64 set an RF64 or BW64 file,
// whose first chunk, ds64, sizes the chunks past 4 GiB: its fmt chunk,
// its data chunk, and the tags of a LIST INFO chunk and an ID3 chunk,
// wherever they lie. A RIFF data chunk of the unknown size a stream's
// writer leaves runs to the file's end.
func openWAV(src *source, rf64 bool) (container, error) {
	var meta metadata
	var format *waveFormat
	var fmtChunk []byte
	var data *riffChunk
	off, sizeOf := int64(riffHeaderSize), chunkSizer(streamedSize)
	if rf64 {
		h, err := src.view(off, chunkHeaderSize)
		if err != nil {
			return nil, fmt.Errorf("the ds64 chunk: %w", err)
		}
		if string(h[:4]) != ds64ID {
			return nil, fmt.Errorf("chunk %q where an RF64 file's ds64 chunk belongs: %w", h[:4], ErrMalformed)
		}
		size := int64(binary.LittleEndian.Uint32(h[4:]))
		b, err := src.load(off+chunkHeaderSize, size, "ds64 chunk")
		if err != nil {
			return nil, err
		}
		d, err := parseDS64(b)
		if err != nil {
			return nil, err
		}
		off, sizeOf = riffChunk{data: off + chunkHeaderSize, size: size}.next(), d.size
	}
	err := eachChunk(src, off, binary.LittleEndian, sizeOf, func(c riffChunk) (bool, error) {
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
			format, fmtChunk = &w, b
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
	switch format.tag {
	case aviMP2, aviMP3:
		return newMP3File(src, data.data, data.data+data.size, meta)
	case waveFormatWMA1, waveFormatWMA2, waveFormatWMAPro, waveFormatLossless, waveFormatVoice9, waveFormatVoice10:
		track, err := waveTrack(fmtChunk)
		if err != nil {
			return nil, err
		}
		return newBlockFile(src, track, *data, meta)
	}
	return newPCMFile(src, pcmStream{
		codecName: fmt.Sprintf("WAVE format 0x%04x", format.tag),
		sample:    format.sample(),
		rate:      format.rate,
		channels:  format.channels,
		speakers:  format.speakers,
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
