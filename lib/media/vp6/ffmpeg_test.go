package vp6

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
}

// ffmpegPictures is the pictures ffmpeg decodes packets to.
func ffmpegPictures(t *testing.T, flavour vp6head.Flavour, packets [][]byte) []byte {
	t.Helper()
	dir := t.TempDir()
	coded, raw := filepath.Join(dir, "v.flv"), filepath.Join(dir, "v.yuv")
	if err := os.WriteFile(coded, flash(flavour, packets), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-i", coded, "-fps_mode", "passthrough", "-pix_fmt", "yuv420p", "-f", "rawvideo", raw)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil || stderr.Len() > 0 {
		t.Fatalf("ffmpeg: %v: %s", err, stderr.Bytes())
	}
	pictures, err := os.ReadFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	return pictures
}

// flavours are how the streams are handed to ffmpeg, and as what.
var flavours = []struct {
	name    string
	flavour vp6head.Flavour
	store   func([][]byte) [][]byte
}{
	{"VP6F", vp6head.Flash, func(p [][]byte) [][]byte { return p }},
	{"VP6A", vp6head.FlashAlpha, withAlpha},
}

func TestDecodesMadeUpStreamsAsFFmpegDoes(t *testing.T) {
	needFFmpeg(t)
	for _, f := range flavours {
		for _, s := range streams {
			t.Run(f.name+" "+s.name, func(t *testing.T) {
				t.Parallel()
				packets := f.store(s.packets())
				want := ffmpegPictures(t, f.flavour, packets)
				got := decodeAll(t, f.flavour, packets)
				size := len(got[0])
				if len(want) != size*len(got) {
					t.Fatalf("ffmpeg decodes %d bytes of pictures, not %d of %d", len(want), len(got), size)
				}
				for n := range got {
					if !bytes.Equal(got[n], want[n*size:][:size]) {
						t.Fatalf("picture %d of %d is not ffmpeg's", n, len(got))
					}
				}
			})
		}
	}
}
