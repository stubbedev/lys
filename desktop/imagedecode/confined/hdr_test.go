package confined_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// hdrPixels is a w x h picture of linear light from img, scaled by
// exposure, its alpha img's.
func hdrPixels(img *image.NRGBA, exposure float32) []imagedecodetest.HDRPixel {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	out := make([]imagedecodetest.HDRPixel, w*h)
	for i := range out {
		p := img.Pix[4*i:]
		out[i] = imagedecodetest.HDRPixel{
			R: float32(p[0]) / 255 * exposure,
			G: float32(p[1]) / 255 * exposure,
			B: float32(p[2]) / 255 * exposure,
			A: float32(p[3]) / 255,
		}
	}
	return out
}

// noise is a w x h picture of pseudo-random linear light, of more
// distinct values than PIZ's 14-bit wavelet holds.
func noise(w, h int) []imagedecodetest.HDRPixel {
	out := make([]imagedecodetest.HDRPixel, w*h)
	s := uint32(1)
	next := func() float32 {
		s = s*1664525 + 1013904223
		return float32(s>>8) / (1 << 24) * 8
	}
	for i := range out {
		out[i] = imagedecodetest.HDRPixel{R: next(), G: next(), B: next(), A: 1}
	}
	return out
}

func nrgba(t *testing.T, img image.Image) *image.NRGBA {
	t.Helper()
	n, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("a %T picture, want *image.NRGBA", img)
	}
	return n
}

// A picture of one gray shows as middle gray whatever its exposure, and
// a brighter pixel as a brighter one.
func TestAHighDynamicRangePictureIsToneMappedToMiddleGray(t *testing.T) {
	for _, exposure := range []float32{1.0 / 64, 1, 4096} {
		gray := make([]imagedecodetest.HDRPixel, 16)
		for i := range gray {
			gray[i] = imagedecodetest.HDRPixel{R: exposure, G: exposure, B: exposure, A: 1}
		}
		img, err := confined.Decode(imagedecodetest.EXR(4, 4, gray, false, true, imagedecodetest.EXRNone), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := color.NRGBAModel.Convert(img.At(2, 2)), (color.NRGBA{109, 109, 109, 255}); got != want {
			t.Errorf("a gray of %v shows as %v, want %v", exposure, got, want)
		}
	}
	ramp := []imagedecodetest.HDRPixel{{R: 0.01, G: 0.01, B: 0.01}, {R: 0.5, G: 0.5, B: 0.5}, {R: 30, G: 30, B: 30}, {R: 3000, G: 3000, B: 3000}}
	img, err := confined.Decode(imagedecodetest.EXR(4, 1, ramp, false, true, imagedecodetest.EXRNone), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	n := nrgba(t, img)
	for x := 1; x < 4; x++ {
		if n.Pix[4*x] <= n.Pix[4*(x-1)] {
			t.Errorf("pixel %d of %d is no brighter than pixel %d of %d", x, n.Pix[4*x], x-1, n.Pix[4*(x-1)])
		}
	}
	if n.Pix[4*3] == 255 && n.Pix[4*2] == 255 {
		t.Error("the brightest pixels clip alike")
	}
}

// An OpenEXR picture of half or float channels decodes alike in every
// compression, over chunks of many lines and a last one cut short, its
// alpha kept.
func TestAnOpenEXRPictureDecodesInEveryCompression(t *testing.T) {
	img := imagedecodetest.Gradient(37, 40)
	pixels := hdrPixels(img, 6)
	for _, float := range []bool{false, true} {
		want, err := confined.Decode(imagedecodetest.EXR(37, 40, pixels, true, float, imagedecodetest.EXRNone), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		w := nrgba(t, want)
		for i := 0; i < len(w.Pix); i += 4 {
			if w.Pix[i+3] != img.Pix[i+3] {
				t.Fatalf("alpha %d is %d, want %d", i/4, w.Pix[i+3], img.Pix[i+3])
			}
		}
		for _, c := range []int{imagedecodetest.EXRRLE, imagedecodetest.EXRZIPS, imagedecodetest.EXRZIP, imagedecodetest.EXRPIZ} {
			name := fmt.Sprintf("compression %d, float %v", c, float)
			got, err := confined.Decode(imagedecodetest.EXR(37, 40, pixels, true, float, c), 1<<20)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			samePixels(t, name, got, w, true, 0)
		}
	}
}

// PIZ decodes a chunk of more distinct values than its 14-bit wavelet
// holds through its 16-bit one.
func TestAnOpenEXRPictureOfManyValuesDecodesThroughPIZ(t *testing.T) {
	pixels := noise(256, 32)
	want, err := confined.Decode(imagedecodetest.EXR(256, 32, pixels, false, true, imagedecodetest.EXRNone), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	got, err := confined.Decode(imagedecodetest.EXR(256, 32, pixels, false, true, imagedecodetest.EXRPIZ), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "piz", got, nrgba(t, want), true, 0)
}

// An OpenEXR picture of luminance and chroma, the chroma sampled every
// second column and line, shows as the picture of the same light in
// red, green and blue does, its chroma upsampled and told against the
// primaries it names (Rec. 709 where it names none), in every
// compression.
func TestAnOpenEXRPictureOfLuminanceAndChromaShows(t *testing.T) {
	const w, h = 42, 38
	pixels := hdrPixels(imagedecodetest.Gradient(w, h), 2)
	for i := range pixels {
		pixels[i].R += 0.1
		pixels[i].G += 0.1
		pixels[i].B += 0.1
	}
	want, err := confined.Decode(imagedecodetest.EXR(w, h, pixels, true, false, imagedecodetest.EXRNone), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []int{imagedecodetest.EXRNone, imagedecodetest.EXRRLE, imagedecodetest.EXRZIP, imagedecodetest.EXRPIZ} {
		for name, primaries := range map[string]imagedecodetest.EXRPrimaries{"rec709": imagedecodetest.Rec709, "aces": imagedecodetest.ACES} {
			got, err := confined.Decode(imagedecodetest.EXRLumaChroma(w, h, pixels, c, primaries), 1<<20)
			if err != nil {
				t.Fatalf("%s, compression %d: %v", name, c, err)
			}
			samePixels(t, fmt.Sprintf("%s, compression %d", name, c), got, nrgba(t, want), true, 3)
		}
	}
}

// An OpenEXR picture whose red, green, blue, luminance or alpha is
// sampled more sparsely than every pixel, or whose chroma is sampled
// otherwise than every one or two columns and lines alike, is a form
// of the format unsupported; one whose primaries give no luminance, or
// whose window does not span whole samples, is damaged.
func TestAnOpenEXRPictureOfOtherSamplingIsUnsupported(t *testing.T) {
	pixels := hdrPixels(imagedecodetest.Gradient(8, 8), 1)
	for i := range pixels {
		pixels[i].G += 0.1
	}
	sampled := func(file []byte, channel string, xs, ys uint32) []byte {
		file = bytes.Clone(file)
		at := bytes.Index(file, []byte("\x00"+channel+"\x00")) + len(channel) + 2 + 8
		binary.LittleEndian.PutUint32(file[at:], xs)
		binary.LittleEndian.PutUint32(file[at+4:], ys)
		return file
	}
	rgb := imagedecodetest.EXR(8, 8, pixels, true, false, imagedecodetest.EXRNone)
	yc := imagedecodetest.EXRLumaChroma(8, 8, pixels, imagedecodetest.EXRNone, imagedecodetest.Rec709)
	for name, file := range map[string][]byte{
		"red sampled every second column": sampled(rgb, "R", 2, 1),
		"alpha sampled every second line": sampled(rgb, "A", 1, 2),
		"luminance sampled 2x2":           sampled(yc, "Y", 2, 2),
		"chroma sampled 4x4":              sampled(sampled(yc, "RY", 4, 4), "BY", 4, 4),
		"chroma sampled unlike":           sampled(yc, "RY", 1, 1),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("%s = %v, want ErrUnsupported", name, err)
		}
	}
	flat := imagedecodetest.EXRLumaChroma(8, 8, pixels, imagedecodetest.EXRNone, imagedecodetest.EXRPrimaries{
		Chromaticities: [8]float32{0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3127, 0.329},
		Weights:        imagedecodetest.Rec709.Weights,
	})
	if _, err := confined.Decode(flat, 1<<20); !errors.Is(err, confined.ErrDamaged) {
		t.Errorf("primaries of no luminance = %v, want ErrDamaged", err)
	}
	for _, size := range []image.Point{{7, 8}, {8, 7}} {
		odd := imagedecodetest.EXRLumaChroma(size.X, size.Y, hdrPixels(imagedecodetest.Gradient(size.X, size.Y), 1), imagedecodetest.EXRNone, imagedecodetest.Rec709)
		if _, err := confined.Decode(odd, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("chroma sampled 2x2 over %v pixels = %v, want ErrDamaged", size, err)
		}
	}
}

// A Radiance picture decodes alike run-length encoded or flat, and as
// the OpenEXR picture of its light does, but for its shared exponent's
// rounding.
func TestARadiancePictureDecodes(t *testing.T) {
	img := imagedecodetest.Gradient(40, 9)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	pixels := hdrPixels(img, 3)
	exr, err := confined.Decode(imagedecodetest.EXR(40, 9, pixels, false, true, imagedecodetest.EXRNone), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, rle := range []bool{false, true} {
		got, err := confined.Decode(imagedecodetest.Radiance(40, 9, pixels, rle), 1<<20)
		if err != nil {
			t.Fatalf("rle %v: %v", rle, err)
		}
		samePixels(t, fmt.Sprintf("rle %v", rle), got, nrgba(t, exr), true, 3)
	}
}

// An OpenEXR picture tiled, deep or of many parts, or of a compression
// it does not decode, is a form of the format unsupported; one of more
// channels than a pixel's bytes allow is too large.
func TestAnOpenEXRPictureOfAnotherFormIsUnsupported(t *testing.T) {
	exr := imagedecodetest.EXR(4, 4, hdrPixels(imagedecodetest.Gradient(4, 4), 1), true, true, imagedecodetest.EXRZIP)
	compression := []byte("compression\x00compression\x00\x01\x00\x00\x00")
	at := bytes.Index(exr, compression) + len(compression)
	for name, flags := range map[string]byte{"tiled": 0x02, "deep": 0x08, "multi-part": 0x10} {
		file := bytes.Clone(exr)
		file[5] |= flags
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("a %s picture = %v, want ErrUnsupported", name, err)
		}
	}
	for _, c := range []byte{5, 6, 7, 8, 9} {
		file := bytes.Clone(exr)
		file[at] = c
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("a picture of compression %d = %v, want ErrUnsupported", c, err)
		}
	}
	file := bytes.Clone(exr)
	file[5] |= 0x04
	if _, err := confined.Decode(file, 1<<20); err != nil {
		t.Errorf("a picture of long names = %v", err)
	}
	var many []byte
	for i := range 65 {
		many = append(many, fmt.Sprintf("C%d\x00\x02\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x00\x01\x00\x00\x00", i)...)
	}
	file = append(bytes.Clone(exr[:8]), "channels\x00chlist\x00"...)
	file = binary.LittleEndian.AppendUint32(file, uint32(len(many)+1))
	file = append(append(file, many...), 0)
	file = append(file, exr[bytes.Index(exr, []byte("compression\x00")):]...)
	if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a picture of 65 float channels = %v, want ErrTooLarge", err)
	}
}

// A high dynamic range picture past the pixels allowed, or of a header,
// size, chunk or run past its bytes, fails.
func TestABrokenHighDynamicRangePictureFails(t *testing.T) {
	pixels := hdrPixels(imagedecodetest.Gradient(16, 16), 1)
	exr := imagedecodetest.EXR(16, 16, pixels, false, false, imagedecodetest.EXRZIP)
	hdr := imagedecodetest.Radiance(16, 16, pixels, true)
	for name, file := range map[string][]byte{"exr": exr, "hdr": hdr} {
		if _, err := confined.Decode(file, 16*16-1); !errors.Is(err, confined.ErrTooLarge) {
			t.Errorf("%s past the pixels allowed = %v, want ErrTooLarge", name, err)
		}
	}
	piz := imagedecodetest.EXR(16, 16, pixels, false, false, imagedecodetest.EXRPIZ)
	for name, file := range map[string][]byte{
		"an EXR cut short":             exr[:len(exr)-10],
		"a PIZ EXR cut short":          piz[:len(piz)-3],
		"an EXR header of no end":      exr[:40],
		"a Radiance header of no end":  []byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n"),
		"a Radiance picture of XYZ":    []byte("#?RADIANCE\nFORMAT=32-bit_rle_xyze\n\n-Y 1 +X 1\n\x80\x80\x80\x80"),
		"a Radiance size askew":        []byte("#?RADIANCE\n\n+X 1 -Y 1\n\x80\x80\x80\x80"),
		"a Radiance picture cut short": hdr[:len(hdr)-5],
		"a Radiance run past its row":  []byte("#?RADIANCE\n\n-Y 1 +X 8\n\x02\x02\x00\x08\x89\x01"),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
}

func FuzzHDR(f *testing.F) {
	pixels := hdrPixels(imagedecodetest.Gradient(8, 8), 2)
	for _, c := range []int{imagedecodetest.EXRNone, imagedecodetest.EXRRLE, imagedecodetest.EXRZIP, imagedecodetest.EXRPIZ} {
		f.Add(imagedecodetest.EXR(8, 8, pixels, c%2 == 0, c > 2, c))
	}
	f.Add(imagedecodetest.EXRLumaChroma(8, 8, pixels, imagedecodetest.EXRPIZ, imagedecodetest.ACES))
	f.Add(imagedecodetest.Radiance(8, 8, pixels, true))
	f.Add(imagedecodetest.Radiance(8, 8, pixels, false))
	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := confined.Decode(data, 1<<16)
		if err != nil {
			return
		}
		if b := img.Bounds(); b.Dx()*b.Dy() > 1<<16 {
			t.Fatalf("a %v picture past the %d pixels allowed", b, 1<<16)
		}
	})
}
