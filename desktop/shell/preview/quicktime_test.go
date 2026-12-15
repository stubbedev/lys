package preview

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// rleMOVFrame is one Apple Animation frame of w x h 24-bit pixels, each
// scanline a repeat of one colour.
func rleMOVFrame(w, h int, rgb [3]byte) []byte {
	body := make([]byte, 0, 6+h*6)
	body = append(body, 0, 0, 0, 0, 0, 0)
	for range h {
		body = append(body, 1, byte(-int8(w)), rgb[0], rgb[1], rgb[2], 0xff)
	}
	binary.BigEndian.PutUint32(body, uint32(len(body)))
	return body
}

// A QuickTime PNG, Animation or uncompressed video MOV shows in Quick
// Look as a video decoded on the CPU, seekable and playing.
func TestAQuickTimePNGRLEAndUncompressedVideoPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	const w, ht = 32, 16
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	v210Line := ((w + 47) / 48) * 128
	for _, c := range []struct {
		name   string
		codec  string
		depth  int
		frames [][]byte
	}{
		{"png.mov", "png ", 0, [][]byte{pngBuf.Bytes(), pngBuf.Bytes()}},
		{"rle.mov", "rle ", 24, [][]byte{rleMOVFrame(w, ht, [3]byte{10, 20, 30}), rleMOVFrame(w, ht, [3]byte{40, 50, 60})}},
		{"raw.mov", "raw ", 24, [][]byte{make([]byte, w*3*ht), make([]byte, w*3*ht)}},
		{"2vuy.mov", "2vuy", 24, [][]byte{make([]byte, w*2*ht)}},
		{"yuv2.mov", "yuv2", 24, [][]byte{make([]byte, w*2*ht)}},
		{"v210.mov", "v210", 24, [][]byte{make([]byte, v210Line*ht)}},
	} {
		clip := demuxtest.MOV(demuxtest.Video{Codec: c.codec, Width: w, Height: ht, Depth: c.depth, Frames: c.frames, Duration: 1, Timescale: 25})
		showIn(t, h, v, c.name, clip)
		stream := v.Stream()
		if v.Renderer() != Video || stream == nil {
			t.Errorf("%s shows as %v", c.name, v.Renderer())
			continue
		}
		if sw, sh := stream.Size(); sw != w || sh != ht || stream.DecodesOnGPU() || !stream.Seekable() || stream.Err() != nil {
			t.Errorf("%s plays at %dx%d, on the GPU %v, seekable %v: %v", c.name, sw, sh, stream.DecodesOnGPU(), stream.Seekable(), stream.Err())
		}
		v.Close()
	}
}
