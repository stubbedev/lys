package demuxtest

import (
	"encoding/binary"

	"github.com/stubbedev/lys/lib/intconv"
)

// Video is a stream of coded frames to build a file of: the MP4 sample
// entry type naming its codec ("apch" for ProRes 422 HQ, say), its
// frame size, its frames, each lasting Duration ticks of a clock at
// Timescale Hz, its track header's display matrix (zero for the
// identity) and its edit list. Extensions follow the sample entry's
// visual header as they are: its child atoms, and whatever QuickTime
// ends them with.
type Video struct {
	Codec         string
	Width, Height int
	Frames        [][]byte
	Duration      uint32
	Timescale     uint32
	Matrix        [9]uint32
	Edits         []Edit
	Extensions    []byte
	Depth         int
}

// SoundTrack is one sound track of a MOV file to build: Apple Lossless
// packets or an audio sample entry.
type SoundTrack interface {
	track() mp4Track
}

// MOV is a QuickTime file of v: a video track whose visual sample entry
// names the codec and the frame size, its frames one chunk in the mdat
// after the moov, and each of sounds after it.
func MOV(v Video, sounds ...SoundTrack) []byte {
	tracks := []mp4Track{videoTrack(v)}
	for _, s := range sounds {
		tracks = append(tracks, s.track())
	}
	return mp4File("qt  ", tracks, nil)
}

// MOVAudio is a QuickTime file of sounds alone.
func MOVAudio(sounds ...SoundTrack) []byte {
	tracks := make([]mp4Track, len(sounds))
	for i, s := range sounds {
		tracks[i] = s.track()
	}
	return mp4File("qt  ", tracks, nil)
}

func videoTrack(v Video) mp4Track {
	entry := make([]byte, 6)
	entry = binary.BigEndian.AppendUint16(entry, 1)
	entry = append(entry, make([]byte, 16)...)
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](v.Width))
	entry = binary.BigEndian.AppendUint16(entry, intconv.Must[uint16](v.Height))
	entry = binary.BigEndian.AppendUint32(entry, 0x00480000)
	entry = binary.BigEndian.AppendUint32(entry, 0x00480000)
	entry = append(entry, 0, 0, 0, 0, 0, 1)
	entry = append(entry, make([]byte, 32)...)
	depth := v.Depth
	if depth == 0 {
		switch v.Codec {
		case "raw ":
			depth = 24
		case "rle ":
			depth = 32
		case "2vuy", "yuv2", "v210":
			depth = 24
		}
	}
	entry = binary.BigEndian.AppendUint16(entry, intconv.Clamp[uint16](depth))
	entry = append(entry, 0xff, 0xff)
	entry = append(entry, v.Extensions...)
	durations := make([]uint32, len(v.Frames))
	for i := range durations {
		durations[i] = v.Duration
	}
	return mp4Track{handler: "vide", entry: box(v.Codec, entry), timescale: v.Timescale, durations: durations, packets: v.Frames, matrix: v.Matrix, edits: v.Edits}
}

// VideoTrack is the video track of v as a track to compose into a file.
func VideoTrack(v Video) Track {
	t := videoTrack(v)
	return Track{Handler: t.handler, Entry: t.entry, Timescale: t.timescale, Durations: t.durations, Packets: t.packets, Matrix: t.matrix, Edits: t.edits}
}
