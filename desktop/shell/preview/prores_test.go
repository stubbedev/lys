package preview

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/media/alac/alactest"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/prores"
	"github.com/stubbedev/lys/lib/media/prores/prorestest"
)

// A ProRes video shows in Quick Look as a video of its size, decoded on
// the CPU as no GPU decodes ProRes.
func TestAProResVideoPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	const w, ht = 64, 32
	p := prorestest.Picture{
		Width: w, Height: ht, Chroma: prores.Chroma422, Matrix: 1,
		Y: make([]uint16, w*ht), Cb: make([]uint16, w/2*ht), Cr: make([]uint16, w/2*ht),
	}
	for i := range p.Y {
		p.Y[i] = 502
	}
	for i := range p.Cb {
		p.Cb[i], p.Cr[i] = 512, 512
	}
	frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 1, SliceLog2: 2})
	if err != nil {
		t.Fatal(err)
	}
	clip := demuxtest.MOV(demuxtest.Video{Codec: "apch", Width: w, Height: ht, Frames: [][]byte{frame, frame}, Duration: 1, Timescale: 25})
	showIn(t, h, v, "clip.mp4", clip)
	stream := v.Stream()
	if v.Renderer() != Video || stream == nil {
		t.Fatalf("a ProRes clip shows as %v", v.Renderer())
	}
	if sw, sh := stream.Size(); sw != w || sh != ht || stream.DecodesOnGPU() || !stream.Seekable() || stream.Err() != nil {
		t.Errorf("the clip plays at %dx%d, on the GPU %v, seekable %v: %v", sw, sh, stream.DecodesOnGPU(), stream.Seekable(), stream.Err())
	}
	v.Close()
}

// A video whose sound has no decoder plays in Quick Look without sound,
// the reason logged, where before it showed its icon.
func TestAVideoWhoseSoundDoesNotDecodePlaysSilently(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	h := newHarness(t)
	v := h.view(nil)
	const w, ht = 64, 32
	p := prorestest.Picture{Width: w, Height: ht, Chroma: prores.Chroma422, Matrix: 1, Y: make([]uint16, w*ht), Cb: make([]uint16, w/2*ht), Cr: make([]uint16, w/2*ht)}
	frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 1, SliceLog2: 2})
	if err != nil {
		t.Fatal(err)
	}
	s := alactest.Stream{FrameLength: 1024, BitDepth: 16, Channels: 1, SampleRate: 8000}
	packet, err := alactest.Encode(s, alactest.Coding{Verbatim: true}, make([]int32, 960))
	if err != nil {
		t.Fatal(err)
	}
	sound := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: 8000, Channels: 1, FramesPerPacket: 1024, Frames: 960, Packets: [][]byte{packet}}
	clip := demuxtest.MOV(demuxtest.Video{Codec: "apch", Width: w, Height: ht, Frames: [][]byte{frame}, Duration: 1, Timescale: 25}, sound)
	copy(clip[bytes.Index(clip, []byte("alac")):], "samr")
	showIn(t, h, v, "clip.mp4", clip)
	if v.Renderer() != Video || v.Stream() == nil || v.Stream().HasAudio() {
		t.Errorf("a clip of sound with no decoder shows as %v saying %q", v.Renderer(), v.message.Text())
	}
	if !strings.Contains(logged.String(), "plays without sound") || !strings.Contains(logged.String(), "samr") {
		t.Errorf("the log says %q, want why the clip is silent", logged.String())
	}
	v.Close()
}
