package demuxtest

import (
	"bytes"
	"encoding/binary"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/demux"
)

// Packets is a stream of coded packets to build a file of: Apple
// Lossless, its magic cookie, its rate and channels, its packets of
// FramesPerPacket frames each but the last, which holds what is left
// of Frames, and the tags to name it by.
type Packets struct {
	Cookie          []byte
	Rate, Channels  int
	Packets         [][]byte
	FramesPerPacket int
	Frames          int
	Tags            demux.Tags
}

// ALACCAF is a CAF file of p: its desc, its cookie in a kuki chunk, its
// packet table and data chunks.
func ALACCAF(p Packets) []byte {
	f := cafHead(cafDesc(p.Rate, "alac", 0, 0, p.FramesPerPacket, p.Channels, 0))
	f = append(f, cafChunk("kuki", p.Cookie)...)
	f = append(f, cafInfo(p.Tags)...)
	pakt := binary.BigEndian.AppendUint64(nil, intconv.Must[uint64](len(p.Packets)))
	pakt = binary.BigEndian.AppendUint64(pakt, intconv.Must[uint64](p.Frames))
	pakt = binary.BigEndian.AppendUint32(pakt, 0)
	pakt = binary.BigEndian.AppendUint32(pakt, intconv.Must[uint32](len(p.Packets)*p.FramesPerPacket-p.Frames))
	for _, packet := range p.Packets {
		pakt = appendVarint(pakt, len(packet))
	}
	f = append(f, cafChunk("pakt", pakt)...)
	return append(f, cafChunk("data", append(make([]byte, 4), bytes.Join(p.Packets, nil)...))...)
}

// appendVarint appends n as a packet table codes it: seven bits a byte,
// most significant first, every byte but the last with its top bit set.
func appendVarint(b []byte, n int) []byte {
	var groups []byte
	for {
		groups = append(groups, intconv.Must[byte](n&0x7f))
		n >>= 7
		if n == 0 {
			break
		}
	}
	for i, c := range slices.Backward(groups) {
		if i > 0 {
			c |= 0x80
		}
		b = append(b, c)
	}
	return b
}

// ALACM4A is an MP4 (M4A) file of p: one sound track whose alac sample
// entry holds the cookie, its packets one chunk in the mdat after the
// moov, and its tags in an item list.
func ALACM4A(p Packets) []byte {
	ftyp := box("ftyp", []byte("M4A \x00\x00\x00\x00M4A mp42isom"))
	moov := alacMoov(p, 0)
	offset := len(ftyp) + len(moov) + 8
	moov = alacMoov(p, offset)
	return bytes.Join([][]byte{ftyp, moov, box("mdat", bytes.Join(p.Packets, nil))}, nil)
}

func alacMoov(p Packets, offset int) []byte {
	duration := intconv.Must[uint32](p.Frames)
	rate := intconv.Must[uint32](p.Rate)
	mvhd := fullBox("mvhd", binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(make([]byte, 8), rate), duration), make([]byte, 80))
	tkhd := fullBox("tkhd", make([]byte, 8), []byte{0, 0, 0, 1}, make([]byte, 72))
	mdhd := fullBox("mdhd", binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(make([]byte, 8), rate), duration), make([]byte, 4))
	hdlr := fullBox("hdlr", make([]byte, 4), []byte("soun"), make([]byte, 13))
	entry := make([]byte, 6)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = append(entry, make([]byte, 8)...)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](p.Channels))
	entry = binary.BigEndian.AppendUint16(entry, 16)
	entry = append(entry, make([]byte, 4)...)
	entry = binary.BigEndian.AppendUint32(entry, min(rate, 0xffff)<<16)
	entry = append(entry, fullBox("alac", p.Cookie)...)
	stsd := fullBox("stsd", []byte{0, 0, 0, 1}, box("alac", entry))
	n := len(p.Packets)
	last := p.Frames - (n-1)*p.FramesPerPacket
	stts := fullBox("stts", binary.BigEndian.AppendUint32(nil, 2),
		binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](n-1)), intconv.Must[uint32](p.FramesPerPacket)),
		binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 1), intconv.Must[uint32](last)))
	stsc := fullBox("stsc", []byte{0, 0, 0, 1, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](n)), []byte{0, 0, 0, 1})
	stsz := fullBox("stsz", sampleSizes(p.Packets))
	stco := fullBox("stco", []byte{0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](offset)))
	stbl := box("stbl", bytes.Join([][]byte{stsd, stts, stsc, stsz, stco}, nil))
	mdia := box("mdia", bytes.Join([][]byte{mdhd, hdlr, box("minf", stbl)}, nil))
	moov := bytes.Join([][]byte{mvhd, box("trak", append(tkhd, mdia...))}, nil)
	if ilst := alacItems(p.Tags); ilst != nil {
		meta := fullBox("meta", fullBox("hdlr", make([]byte, 4), []byte("mdir"), make([]byte, 13)), box("ilst", ilst))
		moov = append(moov, box("udta", meta)...)
	}
	return box("moov", moov)
}

// sampleSizes is an stsz box's payload past its version and flags: the
// one size of packets all of a size, as muxers write it, else each
// packet's.
func sampleSizes(packets [][]byte) []byte {
	n := intconv.Must[uint32](len(packets))
	if len(packets) > 0 && !slices.ContainsFunc(packets, func(p []byte) bool { return len(p) != len(packets[0]) }) {
		return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](len(packets[0]))), n)
	}
	sizes := binary.BigEndian.AppendUint32(make([]byte, 4), n)
	for _, packet := range packets {
		sizes = binary.BigEndian.AppendUint32(sizes, intconv.Must[uint32](len(packet)))
	}
	return sizes
}

// alacItems is an item list naming tags in UTF-8, nil for no tags.
func alacItems(tags demux.Tags) []byte {
	var ilst []byte
	for _, e := range [...]struct{ item, value string }{{"\xa9nam", tags.Title}, {"\xa9ART", tags.Artist}, {"\xa9alb", tags.Album}} {
		if e.value != "" {
			ilst = append(ilst, box(e.item, box("data", append([]byte{0, 0, 0, 1, 0, 0, 0, 0}, e.value...)))...)
		}
	}
	return ilst
}

// box is an ISO BMFF box of typ holding payload.
func box(typ string, payload []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](8+len(payload)))
	return append(append(b, typ...), payload...)
}

// fullBox is a full box of typ, version and flags zero, holding parts.
func fullBox(typ string, parts ...[]byte) []byte {
	return box(typ, append([]byte{0, 0, 0, 0}, bytes.Join(parts, nil)...))
}
