package dv_test

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/dv"
)

type ffmpegFormat struct {
	name, size, rate, pixFmt string
	ratio                    image.YCbCrSubsampleRatio
	system                   dv.System
	frameBytes               int
	args                     []string
}

var ffmpegFormats = []ffmpegFormat{
	{"DV25 525", "720x480", "30000/1001", "yuv411p", image.YCbCrSubsampleRatio411, dv.System525, 120000, nil},
	{"DV25 625", "720x576", "25", "yuv420p", image.YCbCrSubsampleRatio420, dv.System625, 144000, nil},
	{"DVCPRO 625", "720x576", "25", "yuv411p", image.YCbCrSubsampleRatio411, dv.System625, 144000, nil},
	{"DVCPRO50 525", "720x480", "30000/1001", "yuv422p", image.YCbCrSubsampleRatio422, dv.System525, 240000, nil},
	{"DVCPRO50 625", "720x576", "25", "yuv422p", image.YCbCrSubsampleRatio422, dv.System625, 288000, nil},
	{"DV25 525 2-4-8", "720x480", "60000/1001", "yuv411p", image.YCbCrSubsampleRatio411, dv.System525, 120000, interlacedDCT},
	{"DV25 625 2-4-8", "720x576", "50", "yuv420p", image.YCbCrSubsampleRatio420, dv.System625, 144000, interlacedDCT},
	{"DVCPRO50 625 2-4-8", "720x576", "50", "yuv422p", image.YCbCrSubsampleRatio422, dv.System625, 288000, interlacedDCT},
	{"DVCPRO HD 1080-60i", "1280x1080", "30000/1001", "yuv422p", image.YCbCrSubsampleRatio422, dv.System1080i60, 480000, nil},
	{"DVCPRO HD 1080-50i", "1440x1080", "25", "yuv422p", image.YCbCrSubsampleRatio422, dv.System1080i50, 576000, nil},
	{"DVCPRO HD 720-60p", "960x720", "60000/1001", "yuv422p", image.YCbCrSubsampleRatio422, dv.System720p60, 240000, nil},
	{"DVCPRO HD 720-50p", "960x720", "50", "yuv422p", image.YCbCrSubsampleRatio422, dv.System720p50, 288000, nil},
	{"DVCPRO HD 1080-60i field DCT", "1280x1080", "60000/1001", "yuv422p", image.YCbCrSubsampleRatio422, dv.System1080i60, 480000, interlacedDCT},
	{"DVCPRO HD 1080-50i field DCT", "1440x1080", "50", "yuv422p", image.YCbCrSubsampleRatio422, dv.System1080i50, 576000, interlacedDCT},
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

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// matchFFmpeg checks p against the frame ffmpeg decoded at the start of
// raw, and returns the rest of raw.
func matchFFmpeg(t *testing.T, what string, p *image.YCbCr, raw []byte) []byte {
	t.Helper()
	planes := slices.Concat(p.Y, p.Cb, p.Cr)
	if len(raw) < len(planes) {
		t.Fatalf("%s: ffmpeg decoded %d bytes, short of a frame's %d", what, len(raw), len(planes))
	}
	worst, sum := 0, 0
	for j, v := range planes {
		d := int(v) - int(raw[j])
		d = max(d, -d)
		worst, sum = max(worst, d), sum+d
	}
	if mean := float64(sum) / float64(len(planes)); worst > 2 || mean > 0.05 {
		t.Errorf("%s: samples differ from ffmpeg's by up to %d, %.3f on average", what, worst, mean)
	}
	return raw[len(planes):]
}

func TestDecodesWhatFFmpegEncodes(t *testing.T) {
	needFFmpeg(t)
	for _, f := range ffmpegFormats {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			stream, raw := filepath.Join(dir, "v.dv"), filepath.Join(dir, "v.yuv")
			encode := []string{"-f", "lavfi", "-i", "testsrc2=size=" + f.size + ":rate=" + f.rate + ":duration=0.12", "-pix_fmt", f.pixFmt, "-c:v", "dvvideo"}
			ffmpeg(t, append(append(encode, f.args...), "-f", "dv", stream)...)
			ffmpeg(t, "-i", stream, "-f", "rawvideo", "-pix_fmt", f.pixFmt, raw)
			data, want := readFile(t, stream), readFile(t, raw)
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
				if p := fr.Picture; fr.Concealed != 0 || p.SubsampleRatio != f.ratio || fr.System != f.system {
					t.Fatalf("frame %d: a %v frame, %d concealed, sampling %v", i, fr.System, fr.Concealed, p.SubsampleRatio)
				}
				want = matchFFmpeg(t, fmt.Sprintf("frame %d", i), fr.Picture, want)
			}
		})
	}
}

// ffmpeg decodes the DVCPRO HD dvtest codes as Decode does, the second
// video frame of a 720-line DIF frame, in channels 2 and 3, included.
func TestFFmpegDecodesWhatTheTestEncoderCodes(t *testing.T) {
	needFFmpeg(t)
	type stream struct {
		name string
		data []byte
	}
	pair := append(encode(t, codings[12].picture(0), codings[12].options), encode(t, codings[13].picture(150), codings[13].options)...)
	streams := []stream{{"720-60p DIF frame", pair}}
	for _, i := range []int{7, 8, 10, 11, 12, 14} {
		streams = append(streams, stream{codings[i].String(), encode(t, codings[i].picture(0), codings[i].options)})
	}
	for _, s := range streams {
		data := s.data
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			stream, raw := filepath.Join(dir, "v.dv"), filepath.Join(dir, "v.yuv")
			if err := os.WriteFile(stream, data, 0o600); err != nil {
				t.Fatal(err)
			}
			ffmpeg(t, "-f", "dv", "-i", stream, "-f", "rawvideo", "-pix_fmt", "yuv422p", raw)
			want := readFile(t, raw)
			videoFrames, err := dv.AppendVideoFrames(nil, data)
			if err != nil {
				t.Fatal(err)
			}
			var d dv.Decoder
			for i, vf := range videoFrames {
				fr, err := d.Decode(vf)
				if err != nil {
					t.Fatalf("video frame %d: %v", i, err)
				}
				want = matchFFmpeg(t, fmt.Sprintf("video frame %d", i), fr.Picture, want)
			}
		})
	}
}
