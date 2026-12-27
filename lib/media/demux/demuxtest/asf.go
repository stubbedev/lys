package demuxtest

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
)

// The GUIDs of the objects an ASF file is written with.
const (
	ASFExtendedContent   = "D2D0A440-E307-11D2-97F0-00A0C95EA850"
	ASFMetadataLibrary   = "44231C94-9498-49D1-A141-1D134E457054"
	ASFContentEncryption = "2211B3FB-BD23-11D2-B4B7-00A0C955FC6E"

	asfHeader             = "75B22630-668E-11CF-A6D9-00AA0062CE6C"
	asfData               = "75B22636-668E-11CF-A6D9-00AA0062CE6C"
	asfSimpleIndex        = "33000890-E5B1-11CF-89F4-00A0C90349CB"
	asfFileProperties     = "8CABDCA1-A947-11CF-8EE4-00C00C205365"
	asfStreamProperties   = "B7DC0791-A9B7-11CF-8EE6-00C00C205365"
	asfHeaderExtension    = "5FBF03B5-A92E-11CF-8EE3-00C00C205365"
	asfExtendedStream     = "14E6A5CB-C672-4332-8399-A96952065B5A"
	asfContentDescription = "75B22633-668E-11CF-A6D9-00AA0062CE6C"
	asfReserved1          = "ABD3D211-A9BA-11CF-8EE6-00C00C205365"
	asfAudio              = "F8699E40-5B4D-11CF-A8FD-00805F5C442B"
	asfVideo              = "BC19EFC0-5B4D-11CF-A8FD-00805F5C442B"
	asfNoCorrection       = "20FB5700-5B55-11CF-A8FD-00805F5C442B"
	asfAudioSpread        = "BFC3CD50-618F-11CF-8BB2-00AA00B4E220"
)

const (
	asfTick = 100 * time.Nanosecond
	// asfPacketHead and asfPayloadHead are the headers this writer puts
	// before a packet's payloads and before each payload's data.
	asfPacketHead     = 3 + 2 + 2 + 6 + 1
	asfPayloadHead    = 1 + 1 + 4 + 1 + 8 + 2
	asfCompressedHead = 1 + 1 + 4 + 1 + 1 + 2
)

// ASFStream is a stream of an ASF file: of video when it has a FourCC, of
// sound with the format tag Wave else, Extra the codec's own bytes.
type ASFStream struct {
	Number         byte
	FourCC         string
	Width, Height  int
	Wave           uint16
	Rate, Channels int
	ByteRate       int
	BlockAlign     int
	Extra          []byte
	// Spread, when set, scrambles the stream's objects over that many
	// virtual packets of SpreadPacket bytes in chunks of BlockAlign.
	Spread, SpreadPacket int
	// Nested writes the stream's properties inside its extended stream
	// properties, as streams of a rarer kind are.
	Nested bool
}

// ASFObject is a media object: a frame, or a piece of sound.
type ASFObject struct {
	Stream byte
	Time   time.Duration
	Key    bool
	Data   []byte
}

// ASFOptions are how an ASF file is laid out.
type ASFOptions struct {
	// PacketSize is the data packets' size.
	PacketSize int
	// Preroll is added to the times of the objects, Offset too, the
	// clock a broadcast starts at.
	Preroll, Offset time.Duration
	// Broadcast leaves the number of packets, the length and the data's
	// size out, as a live recording does.
	Broadcast bool
	// Compressed packs runs of objects of up to 255 bytes evenly spaced
	// as compressed payloads.
	Compressed bool
	// Index is the interval of a simple index of the first video stream,
	// zero for none.
	Index time.Duration
	// Title and Author fill the content description.
	Title, Author string
	// Objects are further header objects.
	Objects [][]byte
}

// ASFGUID is a GUID as an ASF file stores it.
func ASFGUID(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil {
		panic(err)
	}
	for _, part := range [...][]byte{b[:4], b[4:6], b[6:8]} {
		for i, j := 0, len(part)-1; i < j; i, j = i+1, j-1 {
			part[i], part[j] = part[j], part[i]
		}
	}
	return b
}

// ASFHeaderObject is an object of the kind guid names.
func ASFHeaderObject(guid string, body []byte) []byte {
	b := binary.LittleEndian.AppendUint64(ASFGUID(guid), uint64(24+len(body)))
	return append(b, body...)
}

// ASFText is s in UTF-16, NUL-terminated.
func ASFText(s string) []byte {
	var b []byte
	for _, u := range append(utf16.Encode([]rune(s)), 0) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// ASFAttribute is a descriptor of the extended content description: its
// name, its type (0 text, 1 bytes, 3 a 32-bit number) and its value.
type ASFAttribute struct {
	Name  string
	Type  uint16
	Value []byte
}

// ASFAttributes is the extended content description of attributes.
func ASFAttributes(attributes ...ASFAttribute) []byte {
	le := binary.LittleEndian
	b := le.AppendUint16(nil, intconv.Must[uint16](len(attributes)))
	for _, a := range attributes {
		name := ASFText(a.Name)
		b = append(le.AppendUint16(b, intconv.Must[uint16](len(name))), name...)
		b = le.AppendUint16(b, a.Type)
		b = append(le.AppendUint16(b, intconv.Must[uint16](len(a.Value))), a.Value...)
	}
	return ASFHeaderObject(ASFExtendedContent, b)
}

// ASFPicture is the value of a WM/Picture attribute.
func ASFPicture(kind byte, mime string, data []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{kind}, intconv.Must[uint32](len(data)))
	return bytes.Join([][]byte{b, ASFText(mime), ASFText("a picture"), data}, nil)
}

func (s ASFStream) properties() []byte {
	le := binary.LittleEndian
	kind, correction := asfVideo, asfNoCorrection
	var specific, spread []byte
	if s.FourCC != "" {
		for _, v := range [...]int{s.Width, s.Height} {
			specific = le.AppendUint32(specific, intconv.Must[uint32](v))
		}
		size := 40 + len(s.Extra)
		specific = le.AppendUint16(append(specific, 2), intconv.Must[uint16](size))
		for _, v := range [...]int{size, s.Width, s.Height} {
			specific = le.AppendUint32(specific, intconv.Must[uint32](v))
		}
		specific = append(specific, 1, 0, 24, 0)
		specific = append(append(specific, s.FourCC...), make([]byte, 20)...)
		specific = append(specific, s.Extra...)
	} else {
		kind, correction = asfAudio, asfAudioSpread
		specific = le.AppendUint16(le.AppendUint16(nil, s.Wave), intconv.Must[uint16](s.Channels))
		specific = le.AppendUint32(specific, intconv.Must[uint32](s.Rate))
		specific = le.AppendUint32(specific, intconv.Must[uint32](s.ByteRate))
		specific = le.AppendUint16(specific, intconv.Must[uint16](s.BlockAlign))
		specific = le.AppendUint16(specific, 8*intconv.Must[uint16](s.BlockAlign/s.Channels))
		specific = append(le.AppendUint16(specific, intconv.Must[uint16](len(s.Extra))), s.Extra...)
		spread = []byte{intconv.Must[uint8](max(s.Spread, 1))}
		spread = le.AppendUint16(spread, intconv.Must[uint16](max(s.SpreadPacket, s.BlockAlign)))
		spread = le.AppendUint16(spread, intconv.Must[uint16](s.BlockAlign))
		spread = append(spread, 1, 0, 0)
	}
	b := append(ASFGUID(kind), ASFGUID(correction)...)
	b = append(b, make([]byte, 8)...)
	b = le.AppendUint32(b, intconv.Must[uint32](len(specific)))
	b = le.AppendUint32(b, intconv.Must[uint32](len(spread)))
	b = append(le.AppendUint16(b, uint16(s.Number)), 0, 0, 0, 0)
	b = ASFHeaderObject(asfStreamProperties, append(append(b, specific...), spread...))
	if !s.Nested {
		return b
	}
	extended := le.AppendUint16(make([]byte, 48), uint16(s.Number))
	extended = append(extended, make([]byte, 10)...)
	extended = append(extended, 1, 0, 1, 0)
	name := ASFText("nested")
	extended = append(le.AppendUint16(append(extended, 0, 0), intconv.Must[uint16](len(name))), name...)
	extended = append(extended, make([]byte, 16+2)...)
	extended = append(le.AppendUint32(extended, 3), 1, 2, 3)
	return ASFHeaderObject(asfExtendedStream, append(extended, b...))
}

// spreadOut scrambles an object of the stream as its spread says.
func (s ASFStream) spreadOut(b []byte) []byte {
	if s.Spread < 2 {
		return b
	}
	out := make([]byte, 0, len(b))
	columns := s.SpreadPacket / s.BlockAlign
	for row := range s.Spread {
		for column := range columns {
			at := (column*s.Spread + row) * s.BlockAlign
			out = append(out, b[at:at+s.BlockAlign]...)
		}
	}
	return out
}

// asfPacker fills data packets with payloads.
type asfPacker struct {
	size     int
	packets  [][]byte
	payloads []byte
	count    byte
}

func (p *asfPacker) room() int { return p.size - asfPacketHead - len(p.payloads) }

func (p *asfPacker) flush(at time.Duration) {
	if p.count == 0 {
		return
	}
	le := binary.LittleEndian
	b := []byte{0x82, 0, 0, 1 | 2<<3, 0x5d}
	b = le.AppendUint16(b, intconv.Must[uint16](p.room()))
	b = le.AppendUint32(b, intconv.Must[uint32](at.Milliseconds()))
	b = append(b, 0, 0, p.count|2<<6)
	b = append(b, p.payloads...)
	p.packets = append(p.packets, append(b, make([]byte, p.size-len(b))...))
	p.payloads, p.count = p.payloads[:0], 0
}

func (p *asfPacker) add(payload []byte) {
	p.payloads = append(p.payloads, payload...)
	p.count++
}

// compress packs the run of small objects of one stream, evenly spaced,
// that starts objects, as a compressed payload, and returns how many it
// took.
func (p *asfPacker) compress(objects []ASFObject, number byte, shift time.Duration) int {
	first := objects[0]
	var delta time.Duration
	var data []byte
	n := 0
	for i, o := range objects {
		if i == 1 {
			delta = o.Time - first.Time
		}
		if o.Stream != first.Stream || o.Key != first.Key || len(o.Data) > 255 || o.Time != first.Time+time.Duration(i)*delta || delta > 255*time.Millisecond ||
			asfCompressedHead+len(data)+1+len(o.Data) > p.room() {
			break
		}
		data = append(append(data, intconv.Must[uint8](len(o.Data))), o.Data...)
		n++
	}
	if n == 0 {
		return 0
	}
	le := binary.LittleEndian
	b := []byte{asfStreamByte(first), number}
	b = le.AppendUint32(b, intconv.Must[uint32]((first.Time + shift).Milliseconds()))
	b = append(b, 1, intconv.Must[uint8](delta.Milliseconds()))
	b = le.AppendUint16(b, intconv.Must[uint16](len(data)))
	p.add(append(b, data...))
	return n
}

func asfStreamByte(o ASFObject) byte {
	if o.Key {
		return o.Stream | 0x80
	}
	return o.Stream
}

// ASF is an ASF file of streams and their objects, in the order given.
func ASF(streams []ASFStream, objects []ASFObject, o ASFOptions) []byte {
	le := binary.LittleEndian
	byNumber := map[byte]ASFStream{}
	video := byte(0)
	for _, s := range streams {
		byNumber[s.Number] = s
		if s.FourCC != "" && video == 0 {
			video = s.Number
		}
	}
	shift := o.Preroll + o.Offset
	packer := asfPacker{size: o.PacketSize}
	numbers := map[byte]byte{}
	type key struct {
		at     time.Duration
		packet int
	}
	var keys []key
	end := time.Duration(0)
	for i := 0; i < len(objects); {
		object := objects[i]
		end = max(end, object.Time)
		if packer.room() <= asfPayloadHead || packer.count == 63 {
			packer.flush(object.Time)
		}
		if object.Stream == video && object.Key {
			keys = append(keys, key{object.Time, len(packer.packets)})
		}
		number := numbers[object.Stream]
		if o.Compressed {
			if n := packer.compress(objects[i:], number, shift); n > 0 {
				numbers[object.Stream] += intconv.Must[uint8](n)
				i += n
				continue
			}
		}
		numbers[object.Stream]++
		data := byNumber[object.Stream].spreadOut(object.Data)
		for at := 0; at < len(data); {
			if packer.room() <= asfPayloadHead || packer.count == 63 {
				packer.flush(object.Time)
			}
			n := min(len(data)-at, packer.room()-asfPayloadHead)
			b := []byte{asfStreamByte(object), number}
			b = append(le.AppendUint32(b, intconv.Must[uint32](at)), 8)
			b = le.AppendUint32(b, intconv.Must[uint32](len(data)))
			b = le.AppendUint32(b, intconv.Must[uint32]((object.Time + shift).Milliseconds()))
			b = le.AppendUint16(b, intconv.Must[uint16](n))
			packer.add(append(b, data[at:at+n]...))
			at += n
		}
		i++
	}
	packer.flush(end)

	flags, count, play := uint32(2), uint64(len(packer.packets)), uint64((end+o.Preroll)/asfTick) //nolint:gosec // times are positive
	if o.Broadcast {
		flags, count, play = 1, 0, 0
	}
	properties := make([]byte, 16+8+8)
	properties = le.AppendUint64(properties, count)
	properties = le.AppendUint64(properties, play)
	properties = le.AppendUint64(properties, play)
	properties = le.AppendUint64(properties, intconv.Must[uint64](o.Preroll.Milliseconds()))
	for _, v := range [...]uint32{flags, intconv.Must[uint32](o.PacketSize), intconv.Must[uint32](o.PacketSize), 0} {
		properties = le.AppendUint32(properties, v)
	}
	header := [][]byte{ASFHeaderObject(asfFileProperties, properties)}
	var nested []byte
	for _, s := range streams {
		if s.Nested {
			nested = append(nested, s.properties()...)
		} else {
			header = append(header, s.properties())
		}
	}
	extension := append(ASFGUID(asfReserved1), 6, 0)
	extension = append(le.AppendUint32(extension, intconv.Must[uint32](len(nested))), nested...)
	header = append(header, ASFHeaderObject(asfHeaderExtension, extension))
	if o.Title != "" || o.Author != "" {
		title, author := ASFText(o.Title), ASFText(o.Author)
		b := le.AppendUint16(nil, intconv.Must[uint16](len(title)))
		b = append(le.AppendUint16(b, intconv.Must[uint16](len(author))), make([]byte, 6)...)
		header = append(header, ASFHeaderObject(asfContentDescription, append(append(b, title...), author...)))
	}
	header = append(header, o.Objects...)
	all := append(le.AppendUint32(nil, intconv.Must[uint32](len(header))), 1, 2)
	all = append(all, bytes.Join(header, nil)...)
	file := ASFHeaderObject(asfHeader, all)

	data := append(le.AppendUint64(make([]byte, 16), count), 1, 1)
	data = ASFHeaderObject(asfData, append(data, bytes.Join(packer.packets, nil)...))
	if o.Broadcast {
		clear(data[16:24])
	}
	file = append(file, data...)
	if o.Index > 0 {
		index := le.AppendUint64(make([]byte, 16), uint64(o.Index/asfTick))
		entries := int(end/o.Index) + 1
		index = le.AppendUint32(append(index, 1, 0, 0, 0), intconv.Must[uint32](entries))
		for i := range entries {
			packet := 0
			for _, k := range keys {
				if k.at <= time.Duration(i)*o.Index {
					packet = k.packet
				}
			}
			index = append(le.AppendUint32(index, intconv.Must[uint32](packet)), 1, 0)
		}
		file = append(file, ASFHeaderObject(asfSimpleIndex, index)...)
	}
	return file
}
