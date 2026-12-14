package demux_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

func avcC(config []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(config)))
	return append(append(b, "avcC"...), config...)
}

func h264MOV(extensions []byte) []byte {
	return demuxtest.MOV(demuxtest.Video{Codec: "avc1", Width: 32, Height: 16, Frames: [][]byte{{0, 0, 0, 1, 0x65}}, Duration: 1, Timescale: 50, Extensions: extensions})
}

// A sample entry whose child atoms end in the four zero bytes QuickTime
// writes after them, as macOS screen recordings do, opens with its
// decoder configuration.
func TestSampleEntryEndsInQuickTimeTerminator(t *testing.T) {
	config := []byte{1, 0x4d, 0, 0x34, 0xff, 0xe0, 0}
	f := open(t, h264MOV(append(avcC(config), 0, 0, 0, 0)), "screen recording.mov")
	tr := f.Tracks()
	if len(tr) != 1 || tr[0].Codec != demux.H264 || !bytes.Equal(tr[0].Config, config) {
		t.Fatalf("tracks %+v, want H.264 configured by %x", tr, config)
	}
}

// Bytes after a sample entry's child atoms that are not exactly
// QuickTime's four zero bytes leave the file malformed.
func TestSampleEntryTrailerOtherThanTerminatorIsMalformed(t *testing.T) {
	config := []byte{1, 0x4d, 0, 0x34, 0xff, 0xe0, 0}
	for name, trailer := range map[string][]byte{
		"four non-zero bytes": {1, 2, 3, 4},
		"five zero bytes":     {0, 0, 0, 0, 0},
		"three zero bytes":    {0, 0, 0},
	} {
		b := h264MOV(append(avcC(config), trailer...))
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}
