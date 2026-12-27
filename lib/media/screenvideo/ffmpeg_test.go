package screenvideo_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
}

func ffmpeg(t *testing.T, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, stderr.Bytes())
	}
	return out
}

// checkAgainstFFmpeg compares the pictures of the FLV file at path.
func checkAgainstFFmpeg(t *testing.T, version byte, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := decode(t, version, packetsOf(t, data))
	want := ffmpeg(t, "-i", path, "-an", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	if len(want) == 0 || !bytes.Equal(got, want) {
		t.Errorf("%d bytes of pictures, unlike the %d of ffmpeg", len(got), len(want))
	}
}

func TestDecodesWhatFFmpegEncodes(t *testing.T) {
	needFFmpeg(t)
	for _, codec := range []struct {
		name    string
		version byte
	}{{"flashsv", version1}, {"flashsv2", version2}} {
		for _, source := range []string{
			"testsrc2=size=64x64:rate=25",
			"testsrc2=size=150x86:rate=25",
			"testsrc2=size=641x357:rate=25",
			"testsrc=size=1021x33:rate=25",
			"color=navy:size=320x240:rate=25",
			"mandelbrot=size=333x222:rate=25",
			"life=size=200x130:mold=10:rate=25:seed=1:death_color=red:life_color=blue",
		} {
			t.Run(codec.name+" "+source, func(t *testing.T) {
				t.Parallel()
				path := filepath.Join(t.TempDir(), "v.flv")
				ffmpeg(t, "-f", "lavfi", "-i", source, "-t", "1", "-c:v", codec.name, "-g", "9", path)
				checkAgainstFFmpeg(t, codec.version, path)
			})
		}
	}
}

func TestDecodesHandmadeStreamsAsFFmpegDoes(t *testing.T) {
	needFFmpeg(t)
	for _, s := range streams {
		if s.beyondFFmpeg {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "v.flv")
			if err := os.WriteFile(path, flv(version2, s.packets), 0o600); err != nil {
				t.Fatal(err)
			}
			checkAgainstFFmpeg(t, version2, path)
		})
	}
}

// flv is an FLV file of packets, 40 ms apart.
func flv(version byte, packets []packet) []byte {
	const (
		videoFlag  = 1
		keyframe   = 1 << 4
		interFrame = 2 << 4
	)
	var tags []demuxtest.FLVTag
	for i, p := range packets {
		kind := byte(interFrame)
		if p.key {
			kind = keyframe
		}
		tags = append(tags, demuxtest.FLVTag{
			Type: demuxtest.FLVVideo,
			Time: time.Duration(i) * 40 * time.Millisecond,
			Data: append([]byte{kind | version}, p.data...),
		})
	}
	return demuxtest.FLV(videoFlag, tags)
}
