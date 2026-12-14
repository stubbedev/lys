package demuxtest

import (
	"encoding/binary"

	"github.com/stubbedev/lys/lib/intconv"
)

// Video is a stream of coded frames to build a file of: the MP4 sample
// entry type naming its codec ("apch" for ProRes 422 HQ, say), its
// frame size, and its frames, each lasting Duration ticks of a clock at
// Timescale Hz. Extensions follow the sample entry's visual header as
// they are: its child atoms, and whatever QuickTime ends them with.
type Video struct {
	Codec         string
	Width, Height int
	Frames        [][]byte
	Duration      uint32
	Timescale     uint32
	Extensions    []byte
}

// MOV is a QuickTime file of v: a video track whose visual sample entry
// names the codec and the frame size, its frames one chunk in the mdat
// after the moov, and the ALAC sound of each of sounds after it.
func MOV(v Video, sounds ...Packets) []byte {
	entry := make([]byte, 6)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = append(entry, make([]byte, 16)...)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](v.Width))
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](v.Height))
	entry = binary.BigEndian.AppendUint32(entry, 0x00480000)
	entry = binary.BigEndian.AppendUint32(entry, 0x00480000)
	entry = append(entry, 0, 0, 0, 0, 0, 1)
	entry = append(entry, make([]byte, 32)...)
	entry = append(entry, 0, 0x18, 0xff, 0xff)
	entry = append(entry, v.Extensions...)
	durations := make([]uint32, len(v.Frames))
	for i := range durations {
		durations[i] = v.Duration
	}
	tracks := []mp4Track{{handler: "vide", entry: box(v.Codec, entry), timescale: v.Timescale, durations: durations, packets: v.Frames}}
	for _, s := range sounds {
		tracks = append(tracks, s.track())
	}
	return mp4File("qt  ", tracks, nil)
}
