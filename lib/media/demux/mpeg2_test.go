package demux_test

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

func TestCamcorderSampleEntriesAreMPEG2(t *testing.T) {
	for entry, want := range map[string]demux.Codec{
		"m2v1": demux.MPEG2, "mp2v": demux.MPEG2, "mpg1": demux.MPEG2, "m1v ": demux.MPEG2,
		"hdv3": demux.MPEG2, "xdvb": demux.MPEG2, "xd5c": demux.MPEG2, "mx5p": demux.MPEG2,
		"xavc": demux.Unknown, "mx6p": demux.Unknown,
	} {
		b := demuxtest.MOV(demuxtest.Video{Codec: entry, Width: 16, Height: 16, Frames: [][]byte{{0, 0, 1, 0xb3}}, Duration: 1, Timescale: 25})
		f, err := demux.Open(bytes.NewReader(b), int64(len(b)), entry)
		if err != nil {
			t.Fatalf("%s: %v", entry, err)
		}
		if got := f.Tracks()[0].Codec; got != want {
			t.Errorf("%q is %v, want %v", entry, got, want)
		}
	}
}
