package preview

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// A Motion JPEG AVI shows in Quick Look as a video of its size, decoded
// on the CPU; it is named as a video type the test's MIME database
// knows, the content telling the container.
func TestAMotionJPEGAVIPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 24)), nil); err != nil {
		t.Fatal(err)
	}
	clip := demuxtest.AVI(demuxtest.Video{Codec: "MJPG", Width: 40, Height: 24, Frames: [][]byte{b.Bytes(), b.Bytes()}, Duration: 1, Timescale: 25}, demuxtest.AVIOptions{})
	showIn(t, h, v, "clip.mp4", clip)
	stream := v.Stream()
	if v.Renderer() != Video || stream == nil {
		t.Fatalf("a Motion JPEG AVI shows as %v", v.Renderer())
	}
	if sw, sh := stream.Size(); sw != 40 || sh != 24 || stream.DecodesOnGPU() || !stream.Seekable() || stream.Err() != nil {
		t.Errorf("the clip plays at %dx%d, on the GPU %v, seekable %v: %v", sw, sh, stream.DecodesOnGPU(), stream.Seekable(), stream.Err())
	}
	v.Close()
}
