package dv_test

import (
	"bytes"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/dv"
)

type ffmpegFormat struct {
	name, size, rate, pixFmt string
	ratio                    image.YCbCrSubsampleRatio
	frameBytes               int
	args                     []string
}

var ffmpegFormats = []ffmpegFormat{
	{"DV25 525", "720x480", "30000/1001", "yuv411p", image.YCbCrSubsampleRatio411, 120000, nil},
	{"DV25 625", "720x576", "25", "yuv420p", image.YCbCrSubsampleRatio420, 144000, nil},
	{"DVCPRO 625", "720x576", "25", "yuv411p", image.YCbCrSubsampleRatio411, 144000, nil},
	{"DVCPRO50 525", "720x480", "30000/1001", "yuv422p", image.YCbCrSubsampleRatio422, 240000, nil},
	{"DVCPRO50 625", "720x576", "25", "yuv422p", image.YCbCrSubsampleRatio422, 288000, nil},
	{"DV25 525 2-4-8", "720x480", "60000/1001", "yuv411p", image.YCbCrSubsampleRatio411, 120000, interlacedDCT},
	{"DV25 625 2-4-8", "720x576", "50", "yuv420p", image.YCbCrSubsampleRatio420, 144000, interlacedDCT},
	{"DVCPRO50 625 2-4-8", "720x576", "50", "yuv422p", image.YCbCrSubsampleRatio422, 288000, interlacedDCT},
}

var interlacedDCT = []string{"-vf", "tinterlace=interleave_top", "-flags", "+ildct"}

func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, stderr.Bytes())
	}
}

func TestDecodesWhatFFmpegEncodes(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	for _, f := range ffmpegFormats {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			stream, raw := filepath.Join(dir, "v.dv"), filepath.Join(dir, "v.yuv")
			encode := []string{"-f", "lavfi", "-i", "testsrc2=size=" + f.size + ":rate=" + f.rate + ":duration=0.12", "-pix_fmt", f.pixFmt, "-c:v", "dvvideo"}
			ffmpeg(t, append(append(encode, f.args...), "-f", "dv", stream)...)
			ffmpeg(t, "-i", stream, "-f", "rawvideo", "-pix_fmt", f.pixFmt, raw)
			data, err := os.ReadFile(stream)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			var d dv.Decoder
			frames := len(data) / f.frameBytes
			if frames == 0 || len(data)%f.frameBytes != 0 {
				t.Fatalf("%d bytes of %d-byte frames", len(data), f.frameBytes)
			}
			for i := range frames {
				fr, err := d.Decode(data[i*f.frameBytes : (i+1)*f.frameBytes])
				if err != nil {
					t.Fatalf("frame %d: %v", i, err)
				}
				p := fr.Picture
				if fr.Concealed != 0 || p.SubsampleRatio != f.ratio {
					t.Fatalf("frame %d: %d concealed, sampling %v", i, fr.Concealed, p.SubsampleRatio)
				}
				planes := append(append(append([]byte(nil), p.Y...), p.Cb...), p.Cr...)
				ref := want[i*len(planes) : (i+1)*len(planes)]
				worst, sum := 0, 0
				for j, v := range planes {
					d := int(v) - int(ref[j])
					d = max(d, -d)
					worst, sum = max(worst, d), sum+d
				}
				if mean := float64(sum) / float64(len(planes)); worst > 2 || mean > 0.05 {
					t.Errorf("frame %d: samples differ from ffmpeg's by up to %d, %.3f on average", i, worst, mean)
				}
			}
		})
	}
}
