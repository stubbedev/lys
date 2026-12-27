package media

import (
	"encoding/binary"
	"image"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// The frames of WMV3 depend on the size and sequence header the container
// states: the fixture's, an RCV file of 36 header bytes and 8 before each
// frame, moved into ASF.
func TestWMV3PlaysFromASF(t *testing.T) {
	rcv, err := os.ReadFile("../../lib/media/vc1/testdata/simple.rcv")
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	count, height, width := int(le.Uint32(rcv)&0xffffff), int(le.Uint32(rcv[12:])), int(le.Uint32(rcv[16:]))
	stream := demuxtest.ASFStream{Number: 1, FourCC: "WMV3", Width: width, Height: height, Extra: rcv[8:12]}
	var frames []demuxtest.ASFObject
	for b := rcv[36:]; len(b) > 0; {
		n := int(le.Uint32(b) & 0xffffff)
		frames = append(frames, demuxtest.ASFObject{Stream: 1, Time: time.Duration(len(frames)) * 40 * time.Millisecond, Key: len(frames) == 0, Data: b[8 : 8+n]})
		b = b[8+n:]
	}
	if len(frames) != count {
		t.Fatalf("%d frames in an RCV file of %d", len(frames), count)
	}
	src := openSoundAt(t, writeSound(t, "clip.wmv", demuxtest.ASF([]demuxtest.ASFStream{stream}, frames, demuxtest.ASFOptions{PacketSize: 500}), nil))
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := range frames {
		if at, err := framesOf(t, src).ReadFrame(dst); err != nil || at != frames[i].Time {
			t.Fatalf("frame %d at %v: %v, want %v", i, at, err, frames[i].Time)
		}
	}
}
