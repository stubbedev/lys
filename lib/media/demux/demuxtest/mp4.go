package demuxtest

import (
	"bytes"
	"encoding/binary"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

// mp4Track is the one track of an MP4 file to build: its handler, its
// sample entry box, its timescale, and its packets with the ticks each
// lasts.
type mp4Track struct {
	handler   string
	entry     []byte
	timescale uint32
	durations []uint32
	packets   [][]byte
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
	tkhd := fullBox("tkhd", make([]byte, 8), binary.BigEndian.AppendUint32(nil, id), make([]byte, 72))
	hdlr := fullBox("hdlr", make([]byte, 4), []byte(t.handler), make([]byte, 13))
	n := intconv.Must[uint32](len(t.packets))
	stbl := box("stbl", bytes.Join([][]byte{
		fullBox("stsd", []byte{0, 0, 0, 1}, t.entry),
		fullBox("stts", binary.BigEndian.AppendUint32(nil, runs), stts),
		fullBox("stsc", []byte{0, 0, 0, 1, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, n), []byte{0, 0, 0, 1}),
		fullBox("stsz", sampleSizes(t.packets)),
		fullBox("stco", []byte{0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](offset))),
	}, nil))
	mdia := box("mdia", bytes.Join([][]byte{mdhd, hdlr, box("minf", stbl)}, nil))
	return box("trak", append(tkhd, mdia...)), time.Duration(total) * time.Second / time.Duration(t.timescale)
}
