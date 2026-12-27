package theora_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/ogg"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
}

func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, stderr.Bytes())
	}
}

// ffmpegPictures is the pictures ffmpeg decodes the file at path to.
func ffmpegPictures(t *testing.T, path string) []byte {
	t.Helper()
	raw := filepath.Join(t.TempDir(), "v.yuv")
	ffmpeg(t, "-i", path, "-fps_mode", "passthrough", "-f", "rawvideo", raw)
	return readFile(t, raw)
}

var ffmpegStreams = []struct {
	name, source, pixFmt string
	args                 []string
}{
	{"4:2:0", "testsrc2=size=176x144:rate=25", "yuv420p", []string{"-q:v", "6", "-g", "12"}},
	{"4:2:2 cropped", "testsrc2=size=178x146:rate=25", "yuv422p", []string{"-q:v", "3", "-g", "30"}},
	{"4:4:4", "testsrc2=size=200x100:rate=30000/1001", "yuv444p", []string{"-q:v", "8", "-g", "10"}},
	{"coarsest", "testsrc2=size=320x240:rate=25", "yuv420p", []string{"-q:v", "0", "-g", "64"}},
	{"finest, partial super blocks", "testsrc2=size=98x66:rate=25", "yuv420p", []string{"-q:v", "10", "-g", "64"}},
	{"bit rate", "testsrc2=size=640x360:rate=25", "yuv420p", []string{"-b:v", "300k", "-g", "64"}},
	{"zoom", "mandelbrot=size=320x240:rate=25", "yuv420p", []string{"-q:v", "4", "-g", "64"}},
	{"noise 4:4:4", "life=size=160x120:mold=10:rate=25:seed=1:death_color=red:life_color=blue", "yuv444p", []string{"-q:v", "2", "-g", "64"}},
	{"noise 4:2:2", "life=size=160x120:mold=10:rate=25:seed=2:death_color=red:life_color=blue", "yuv422p", []string{"-q:v", "2", "-g", "64"}},
}

func TestDecodesWhatFFmpegDecodes(t *testing.T) {
	needFFmpeg(t)
	for _, s := range ffmpegStreams {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "v.ogv")
			args := append([]string{"-f", "lavfi", "-i", s.source, "-t", "2", "-c:v", "libtheora", "-pix_fmt", s.pixFmt}, s.args...)
			ffmpeg(t, append(args, path)...)
			want := ffmpegPictures(t, path)
			var got []byte
			decode(t, readFile(t, path), func(p picture) {
				if !p.repeat {
					got = p.appendPlanes(got)
				}
			})
			if len(want) == 0 || !bytes.Equal(got, want) {
				t.Errorf("%d bytes of pictures, ffmpeg %d, different from %d on", len(got), len(want), firstDifference(got, want))
			}
		})
	}
}

// The picture region moved inside the coded frame, by its field in the
// identification header.
func TestCropsAsFFmpegDoes(t *testing.T) {
	needFFmpeg(t)
	const page, left = 28, 7 + 13
	data := fixture(t, "422.ogv")
	data[page+left], data[page+left+1] = 6, 2
	first := data[:page+42]
	binary.LittleEndian.PutUint32(first[22:], ogg.Checksum(first))
	path := filepath.Join(t.TempDir(), "v.ogv")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	var got []byte
	decode(t, data, func(p picture) { got = p.appendPlanes(got) })
	if want := ffmpegPictures(t, path); !bytes.Equal(got, want) {
		t.Errorf("%d bytes of pictures, ffmpeg %d, different from %d on", len(got), len(want), firstDifference(got, want))
	}
}
