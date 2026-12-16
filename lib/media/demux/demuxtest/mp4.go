package demuxtest

import (
	"bytes"
	"encoding/binary"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

// Edit is one entry of a track's edit list: its duration in the
// movie's timescale and the media time it starts at, -1 for an empty
// edit.
type Edit struct {
	Duration  uint32
	MediaTime int32
}

// Track is one track of a MOV file to build: its handler, its sample
// entry box, its timescale, its packets with the ticks each lasts, its
// track header's flags and matrix, and its edit list. Flags is zero for
// enabled in the movie; Matrix is zero for the identity.
type Track struct {
	Handler   string
	Entry     []byte
	Timescale uint32
	Durations []uint32
	Packets   [][]byte
	Flags     uint32
	Matrix    [9]uint32
	Edits     []Edit
	// Keyframes marks the packets a decoder can start at; nil marks
	// every packet a keyframe.
	Keyframes []bool
}

// MOVTracks is a QuickTime file of tracks.
func MOVTracks(tracks ...Track) []byte {
	trs := make([]mp4Track, len(tracks))
	for i, t := range tracks {
		trs[i] = mp4Track{handler: t.Handler, entry: t.Entry, timescale: t.Timescale, durations: t.Durations, packets: t.Packets, flags: t.Flags, matrix: t.Matrix, edits: t.Edits, keyframes: t.Keyframes}
	}
	return mp4File("qt  ", trs, nil)
}

// mp4Track is one track of an MP4 file to build: its handler, its
// sample entry box, its timescale, its packets with the ticks each
// lasts, its track header's flags and matrix, and its edit list.
type mp4Track struct {
	handler   string
	entry     []byte
	timescale uint32
	durations []uint32
	packets   [][]byte
	flags     uint32
	matrix    [9]uint32
	edits     []Edit
	keyframes []bool
}

// mp4File is an ISO BMFF file of brand holding tracks, each track's
// packets one chunk in the mdat after the moov, in turn, and udta in the
// moov.
func mp4File(brand string, tracks []mp4Track, udta []byte) []byte {
	ftyp := box("ftyp", []byte(brand+"\x00\x00\x00\x00"+brand+"isom"))
	moov := movie(tracks, 0, udta)
	moov = movie(tracks, len(ftyp)+len(moov)+8, udta)
	var data []byte
	for _, t := range tracks {
		data = append(data, bytes.Join(t.packets, nil)...)
	}
	return bytes.Join([][]byte{ftyp, moov, box("mdat", data)}, nil)
}

// movieScale is the movie header's clock, in Hz.
const movieScale = 1_000_000

// movie is the moov box of tracks, their chunks from offset on.
func movie(tracks []mp4Track, offset int, udta []byte) []byte {
	var traks []byte
	var longest time.Duration
	for i, t := range tracks {
		trak, d := t.trak(uint32(i+1), offset)
		traks = append(traks, trak...)
		longest = max(longest, d)
		for _, p := range t.packets {
			offset += len(p)
		}
	}
	mvhd := fullBox("mvhd", make([]byte, 8), binary.BigEndian.AppendUint32(nil, movieScale), binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](longest.Microseconds())), make([]byte, 80))
	return box("moov", bytes.Join([][]byte{mvhd, traks, udta}, nil))
}

// trak is the track box of t, of id, its chunk at offset, and how long
// it lasts.
func (t mp4Track) trak(id uint32, offset int) ([]byte, time.Duration) {
	var total uint32
	var stts []byte
	runs := uint32(0)
	for i, d := range t.durations {
		total += d
		if i > 0 && d == t.durations[i-1] {
			binary.BigEndian.PutUint32(stts[len(stts)-8:], binary.BigEndian.Uint32(stts[len(stts)-8:])+1)
			continue
		}
		stts = binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(stts, 1), d)
		runs++
	}
	header := func(typ string, rest int) []byte {
		return fullBox(typ, binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(make([]byte, 8), t.timescale), total), make([]byte, rest))
	}
	mdhd := header("mdhd", 4)
	flags := t.flags
	if flags == 0 {
		flags = 3
	}
	matrix := t.matrix
	if matrix == ([9]uint32{}) {
		matrix = [9]uint32{0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000}
	}
	var mat []byte
	for _, v := range matrix {
		mat = binary.BigEndian.AppendUint32(mat, v)
	}
	tkhd := box("tkhd", bytes.Join([][]byte{
		{0, byte(flags >> 16), byte(flags >> 8), byte(flags)},
		make([]byte, 8),
		binary.BigEndian.AppendUint32(nil, id),
		make([]byte, 8),
		make([]byte, 8),
		make([]byte, 8),
		mat,
		make([]byte, 8),
	}, nil))
	var edts []byte
	if len(t.edits) > 0 {
		elst := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](len(t.edits)))
		for _, e := range t.edits {
			elst = binary.BigEndian.AppendUint32(elst, e.Duration)
			elst = binary.BigEndian.AppendUint32(elst, uint32(e.MediaTime)) //nolint:gosec // edit times are non-negative and fit the box
			elst = binary.BigEndian.AppendUint32(elst, 0x00010000)
		}
		edts = box("edts", fullBox("elst", elst))
	}
	hdlr := fullBox("hdlr", make([]byte, 4), []byte(t.handler), make([]byte, 13))
	n := intconv.Must[uint32](len(t.packets))
	tables := [][]byte{
		fullBox("stsd", []byte{0, 0, 0, 1}, t.entry),
		fullBox("stts", binary.BigEndian.AppendUint32(nil, runs), stts),
		fullBox("stsc", []byte{0, 0, 0, 1, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, n), []byte{0, 0, 0, 1}),
		fullBox("stsz", sampleSizes(t.packets)),
		fullBox("stco", []byte{0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](offset))),
	}
	if t.keyframes != nil {
		var stss []byte
		count := uint32(0)
		for i, k := range t.keyframes {
			if k {
				stss = binary.BigEndian.AppendUint32(stss, uint32(i+1))
				count++
			}
		}
		tables = append(tables, fullBox("stss", binary.BigEndian.AppendUint32(nil, count), stss))
	}
	stbl := box("stbl", bytes.Join(tables, nil))
	mdia := box("mdia", bytes.Join([][]byte{mdhd, hdlr, box("minf", stbl)}, nil))
	return box("trak", bytes.Join([][]byte{tkhd, edts, mdia}, nil)), time.Duration(total) * time.Second / time.Duration(t.timescale)
}
