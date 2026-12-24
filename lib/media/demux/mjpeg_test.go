package demux_test

import (
	"bytes"
	"testing"

	"github.com/stubbedev/lys/lib/internal/matroska"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// Motion JPEG in MOV, under each sample entry type QuickTime names it
// by, and in Matroska is a Motion JPEG track whose packets are the
// pictures as stored.
func TestReadsMotionJPEG(t *testing.T) {
	frames := [][]byte{[]byte("\xff\xd8one\xff\xd9"), []byte("\xff\xd8two\xff\xd9")}
	v := demuxtest.Video{Width: 32, Height: 16, Frames: frames, Duration: 1, Timescale: 25}
	files := map[string][]byte{matroska.CodecMJPEG: demuxtest.MotionJPEGMKV(v)}
	for _, tag := range []string{"jpeg", "mjpa", "AVDJ", "dmb1"} {
		v.Codec = tag
		files[tag] = demuxtest.MOV(v)
	}
	for name, data := range files {
		f := open(t, data, name)
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Video || tr[0].Codec != demux.MJPEG || tr[0].CodecName != name || tr[0].Width != 32 || tr[0].Height != 16 {
			t.Fatalf("%s: tracks %+v", name, tr)
		}
		for i, p := range packets(t, f) {
			if !bytes.Equal(p.Data, frames[i]) || !p.Key {
				t.Errorf("%s: packet %d is %q (key %v)", name, i, p.Data, p.Key)
			}
		}
	}
}
