// Package demuxtest builds the files of uncompressed sound demux reads,
// for tests: WAV, AIFF/AIFF-C and CAF, their samples in any coding the
// container holds and their tags in its own chunks or an ID3v2 tag.
package demuxtest

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Sound is a sound to build a file of.
type Sound struct {
	Coding   lpcm.Format
	Rate     int
	Channels int
	// Samples are interleaved a frame at a time, full scale 1.
	Samples []float64
	Tags    demux.Tags
	// ID3 puts the tags in an ID3v2 chunk rather than the container's
	// own: WAV and AIFF hold one.
	ID3 bool
	// RF64 writes a WAV file as RF64, its RIFF and data chunks sized
	// by a ds64 chunk.
	RF64 bool
	// Speakers, when set, writes a WAV file's format as
	// WAVE_FORMAT_EXTENSIBLE placing its channels so.
	Speakers demux.Speakers
}

const (
	chunkHeader       = 8
	ds64Size          = 28
	unknownSize       = math.MaxUint32
	waveExtensible    = 0xfffe
	waveExtensionSize = 22
	// waveSubFormatTail is the GUID of a WAVE_FORMAT_EXTENSIBLE
	// sub-format past the format tag its first two bytes hold.
	waveSubFormatTail = "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
)

// ToneRate is the rate Tone is sampled at.
const ToneRate = 8000

// Tone is the sound of the media fixtures: one second of mono at
// ToneRate, a 220 Hz tone at a tenth of full scale that turns into a
// 440 Hz one at half of it at 500 ms.
func Tone() []float64 {
	s := make([]float64, ToneRate)
	for i := range s {
		t := float64(i) / ToneRate
		if i >= ToneRate/2 {
			s[i] = 0.5 * gomath.Sin(2*math.Pi*440*t)
		} else {
			s[i] = 0.1 * gomath.Sin(2*math.Pi*220*t)
		}
	}
	return s
}

// Encode codes samples of full scale 1 in f, rounding and clipping.
func Encode(f lpcm.Format, samples []float64) []byte {
	b := make([]byte, 0, len(samples)*f.Size())
	for _, v := range samples {
		v = max(-1, min(v, 1))
		switch f {
		case lpcm.U8:
			b = appendBits(b, intconv.Uint64Bits(integer(v, 8)+128), 1, false)
		case lpcm.S8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE:
			b = appendBits(b, intconv.Uint64Bits(integer(v, 8*f.Size())), f.Size(), false)
		case lpcm.S16BE, lpcm.S24BE, lpcm.S32BE:
			b = appendBits(b, intconv.Uint64Bits(integer(v, 8*f.Size())), f.Size(), true)
		case lpcm.F32LE, lpcm.F32BE:
			b = appendBits(b, uint64(math.Float32bits(float32(v))), 4, f == lpcm.F32BE)
		case lpcm.F64LE, lpcm.F64BE:
			b = appendBits(b, math.Float64bits(v), 8, f == lpcm.F64BE)
		case lpcm.ULaw:
			b = append(b, ulaw(intconv.Must[int16](integer(v, 16))))
		case lpcm.ALaw:
			b = append(b, alaw(intconv.Must[int16](integer(v, 16))))
		default:
			panic(fmt.Sprintf("demuxtest: coding %v", f))
		}
	}
	return b
}

// appendBits appends the low size bytes of x to b, most significant
// first if big.
func appendBits(b []byte, x uint64, size int, big bool) []byte {
	for i := range size {
		shift := 8 * i
		if big {
			shift = 8 * (size - 1 - i)
		}
		b = append(b, byte(x>>shift&0xff))
	}
	return b
}

// integer is v of full scale 1 as a two's complement integer of n bits,
// rounded and clipped.
func integer(v float64, n int) int64 {
	scale := math.Ldexp(1, n-1)
	return int64(max(-scale, min(math.Round(v*scale), scale-1)))
}

// ulaw is the G.711 μ-law coding of a 16-bit sample.
func ulaw(s16 int16) byte {
	const bias, clip = 0x84, 32635
	s, sign := int(s16), 0
	if s < 0 {
		s, sign = -s, 0x80
	}
	s = min(s, clip) + bias
	exp := 7
	for mask := 0x4000; s&mask == 0 && exp > 0; mask >>= 1 {
		exp--
	}
	return ^intconv.Must[byte](sign | exp<<4 | (s>>(exp+3))&0x0f)
}

// alaw is the G.711 A-law coding of a 16-bit sample.
func alaw(s16 int16) byte {
	s, mask := int(s16)>>3, 0xd5
	if s < 0 {
		s, mask = -s-1, 0x55
	}
	seg := 0
	for seg < 8 && s > 0x1f<<seg|(1<<seg-1) {
		seg++
	}
	if seg >= 8 {
		return intconv.Must[byte](0x7f ^ mask)
	}
	v := seg << 4
	if seg < 2 {
		v |= s >> 1 & 0x0f
	} else {
		v |= s >> seg & 0x0f
	}
	return intconv.Must[byte](v ^ mask)
}

// ID3v2 is an ID3v2.4 tag naming tags in UTF-8 text frames.
func ID3v2(tags demux.Tags) []byte {
	var body []byte
	for _, f := range [...]struct{ id, text string }{{"TIT2", tags.Title}, {"TPE1", tags.Artist}, {"TALB", tags.Album}} {
		if f.text == "" {
			continue
		}
		body = append(body, f.id...)
		body = append(body, syncsafe(1+len(f.text))...)
		body = append(body, 0, 0, 3)
		body = append(body, f.text...)
	}
	tag := append([]byte("ID3\x04\x00\x00"), syncsafe(len(body))...)
	return append(tag, body...)
}

func syncsafe(n int) []byte {
	return []byte{intconv.Must[byte](n >> 21 & 0x7f), intconv.Must[byte](n >> 14 & 0x7f), intconv.Must[byte](n >> 7 & 0x7f), intconv.Must[byte](n & 0x7f)}
}

// chunk is a RIFF or IFF chunk of id holding b, padded to an even
// length.
func chunk(order binary.AppendByteOrder, id string, b []byte) []byte {
	c := append([]byte(id), order.AppendUint32(nil, intconv.Must[uint32](len(b)))...)
	c = append(c, b...)
	if len(b)%2 != 0 {
		c = append(c, 0)
	}
	return c
}

// WAV is a RIFF WAVE file of s: integers, floats or G.711 little-endian
// as WAV codes them, its tags in a LIST INFO chunk or an ID3 chunk
// after the data.
func WAV(s Sound) ([]byte, error) {
	var tag uint16
	switch s.Coding {
	case lpcm.U8, lpcm.S16LE, lpcm.S24LE, lpcm.S32LE:
		tag = 1
	case lpcm.F32LE, lpcm.F64LE:
		tag = 3
	case lpcm.ALaw:
		tag = 6
	case lpcm.ULaw:
		tag = 7
	default:
		return nil, fmt.Errorf("demuxtest: WAV holds no %v", s.Coding)
	}
	size := s.Coding.Size()
	fmtChunk := binary.LittleEndian.AppendUint16(nil, tag)
	fmtChunk = binary.LittleEndian.AppendUint16(fmtChunk, intconv.Must[uint16](s.Channels))
	fmtChunk = binary.LittleEndian.AppendUint32(fmtChunk, intconv.Must[uint32](s.Rate))
	fmtChunk = binary.LittleEndian.AppendUint32(fmtChunk, intconv.Must[uint32](s.Rate*s.Channels*size))
	fmtChunk = binary.LittleEndian.AppendUint16(fmtChunk, intconv.Must[uint16](s.Channels*size))
	fmtChunk = binary.LittleEndian.AppendUint16(fmtChunk, intconv.Must[uint16](8*size))
	if s.Speakers != 0 {
		binary.LittleEndian.PutUint16(fmtChunk, waveExtensible)
		fmtChunk = binary.LittleEndian.AppendUint16(fmtChunk, waveExtensionSize)
		fmtChunk = binary.LittleEndian.AppendUint16(fmtChunk, intconv.Must[uint16](8*size))
		fmtChunk = binary.LittleEndian.AppendUint32(fmtChunk, uint32(s.Speakers))
		fmtChunk = binary.LittleEndian.AppendUint16(fmtChunk, tag)
		fmtChunk = append(fmtChunk, waveSubFormatTail...)
	}
	samples := Encode(s.Coding, s.Samples)
	data := chunk(binary.LittleEndian, "data", samples)
	var ds64 []byte
	if s.RF64 {
		binary.LittleEndian.PutUint32(data[4:], unknownSize)
		ds64 = make([]byte, ds64Size)
		binary.LittleEndian.PutUint64(ds64[8:], intconv.Must[uint64](len(samples)))
		binary.LittleEndian.PutUint64(ds64[16:], intconv.Must[uint64](len(s.Samples)/s.Channels))
		ds64 = chunk(binary.LittleEndian, "ds64", ds64)
	}
	body := append([]byte("WAVE"), ds64...)
	body = append(body, chunk(binary.LittleEndian, "fmt ", fmtChunk)...)
	body = append(body, data...)
	switch {
	case s.ID3:
		body = append(body, chunk(binary.LittleEndian, "id3 ", ID3v2(s.Tags))...)
	case s.Tags != (demux.Tags{}):
		info := []byte("INFO")
		for _, f := range [...]struct{ id, text string }{{"INAM", s.Tags.Title}, {"IART", s.Tags.Artist}, {"IPRD", s.Tags.Album}} {
			if f.text != "" {
				info = append(info, chunk(binary.LittleEndian, f.id, append([]byte(f.text), 0))...)
			}
		}
		body = append(body, chunk(binary.LittleEndian, "LIST", info)...)
	}
	if !s.RF64 {
		return chunk(binary.LittleEndian, "RIFF", body), nil
	}
	binary.LittleEndian.PutUint64(body[4+chunkHeader:], intconv.Must[uint64](len(body)))
	rf64 := binary.LittleEndian.AppendUint32([]byte("RF64"), unknownSize)
	return append(rf64, body...), nil
}

// aiffCompression is the AIFF-C compression type of a coding, "NONE"
// for the big-endian integers plain AIFF holds.
func aiffCompression(f lpcm.Format) (string, error) {
	switch f {
	case lpcm.S8, lpcm.S16BE, lpcm.S24BE, lpcm.S32BE:
		return "NONE", nil
	case lpcm.S16LE, lpcm.S24LE, lpcm.S32LE:
		return "sowt", nil
	case lpcm.U8:
		return "raw ", nil
	case lpcm.F32BE:
		return "fl32", nil
	case lpcm.F64BE:
		return "fl64", nil
	case lpcm.ULaw:
		return "ulaw", nil
	case lpcm.ALaw:
		return "alaw", nil
	}
	return "", fmt.Errorf("demuxtest: AIFF holds no %v", f)
}

// extended is n as an IEEE 754 80-bit extended float.
func extended(n int) []byte {
	m := intconv.Must[uint64](n)
	l := bits.Len64(m)
	b := binary.BigEndian.AppendUint16(nil, intconv.Must[uint16](16383+l-1))
	return binary.BigEndian.AppendUint64(b, m<<(64-l))
}

// AIFF is an AIFF file of s, plain for big-endian integers and AIFF-C
// for any other coding, its tags in NAME and AUTH chunks or an ID3
// chunk.
func AIFF(s Sound) ([]byte, error) {
	compression, err := aiffCompression(s.Coding)
	if err != nil {
		return nil, err
	}
	aifc := compression != "NONE"
	sampleBits := 8 * s.Coding.Size()
	if s.Coding == lpcm.ULaw || s.Coding == lpcm.ALaw {
		sampleBits = 16
	}
	comm := binary.BigEndian.AppendUint16(nil, intconv.Must[uint16](s.Channels))
	comm = binary.BigEndian.AppendUint32(comm, intconv.Must[uint32](len(s.Samples)/s.Channels))
	comm = binary.BigEndian.AppendUint16(comm, intconv.Must[uint16](sampleBits))
	comm = append(comm, extended(s.Rate)...)
	form := []byte("AIFF")
	if aifc {
		form = []byte("AIFC")
		comm = append(comm, compression...)
		comm = append(comm, 0, 0)
		form = append(form, chunk(binary.BigEndian, "FVER", []byte{0xa2, 0x80, 0x51, 0x40})...)
	}
	form = append(form, chunk(binary.BigEndian, "COMM", comm)...)
	switch {
	case s.ID3:
		form = append(form, chunk(binary.BigEndian, "ID3 ", ID3v2(s.Tags))...)
	default:
		if s.Tags.Title != "" {
			form = append(form, chunk(binary.BigEndian, "NAME", []byte(s.Tags.Title))...)
		}
		if s.Tags.Artist != "" {
			form = append(form, chunk(binary.BigEndian, "AUTH", []byte(s.Tags.Artist))...)
		}
	}
	form = append(form, chunk(binary.BigEndian, "SSND", append(make([]byte, 8), Encode(s.Coding, s.Samples)...))...)
	return chunk(binary.BigEndian, "FORM", form), nil
}

// CAF is a Core Audio Format file of s, its tags in an info chunk.
func CAF(s Sound) ([]byte, error) {
	size := s.Coding.Size()
	format, flags := "lpcm", uint32(0)
	switch s.Coding {
	case lpcm.U8:
		return nil, fmt.Errorf("demuxtest: CAF holds no %v", s.Coding)
	case lpcm.ULaw:
		format = "ulaw"
	case lpcm.ALaw:
		format = "alaw"
	case lpcm.F32LE, lpcm.F64LE:
		flags = 3
	case lpcm.F32BE, lpcm.F64BE:
		flags = 1
	case lpcm.S16LE, lpcm.S24LE, lpcm.S32LE:
		flags = 2
	}
	f := cafHead(cafDesc(s.Rate, format, flags, size*s.Channels, 1, s.Channels, 8*size))
	f = append(f, cafInfo(s.Tags)...)
	return append(f, cafChunk("data", append(make([]byte, 4), Encode(s.Coding, s.Samples)...))...), nil
}

// cafHead is a CAF file's header and its desc chunk.
func cafHead(desc []byte) []byte {
	return append([]byte("caff\x00\x01\x00\x00"), cafChunk("desc", desc)...)
}

// cafDesc is a CAF desc chunk's payload.
func cafDesc(rate int, format string, flags uint32, bytesPerPacket, framesPerPacket, channels, bits int) []byte {
	desc := binary.BigEndian.AppendUint64(nil, math.Float64bits(float64(rate)))
	desc = append(desc, format...)
	desc = binary.BigEndian.AppendUint32(desc, flags)
	for _, v := range [...]int{bytesPerPacket, framesPerPacket, channels, bits} {
		desc = binary.BigEndian.AppendUint32(desc, intconv.Must[uint32](v))
	}
	return desc
}

// cafInfo is a CAF info chunk naming tags, nothing for no tags.
func cafInfo(tags demux.Tags) []byte {
	if tags == (demux.Tags{}) {
		return nil
	}
	var info []byte
	n := uint32(0)
	for _, e := range [...]struct{ key, value string }{{"title", tags.Title}, {"artist", tags.Artist}, {"album", tags.Album}} {
		if e.value != "" {
			info = append(append(append(append(info, e.key...), 0), e.value...), 0)
			n++
		}
	}
	return cafChunk("info", append(binary.BigEndian.AppendUint32(nil, n), info...))
}

func cafChunk(id string, b []byte) []byte {
	c := binary.BigEndian.AppendUint64([]byte(id), intconv.Must[uint64](len(b)))
	return append(c, b...)
}
