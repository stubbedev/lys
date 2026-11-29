package jpeg

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"path/filepath"
	"testing"

	"github.com/stubbedev/memory-go"
)

// boxDown is img averaged over each s x s block, the edge blocks over
// what of them lies inside, rounded half up.
func boxDown(img image.Image, s int) *image.RGBA {
	b := img.Bounds()
	full := image.NewRGBA(b)
	draw.Draw(full, b, img, b.Min, draw.Src)
	out := image.NewRGBA(image.Rect(0, 0, (b.Dx()+s-1)/s, (b.Dy()+s-1)/s))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum [4]int
			n := 0
			for yy := y * s; yy < min((y+1)*s, b.Dy()); yy++ {
				for xx := x * s; xx < min((x+1)*s, b.Dx()); xx++ {
					o := full.PixOffset(b.Min.X+xx, b.Min.Y+yy)
					for c := range 4 {
						sum[c] += int(full.Pix[o+c])
					}
					n++
				}
			}
			o := out.PixOffset(x, y)
			for c := range 4 {
				out.Pix[o+c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
	return out
}

// planes are img's channels as gray images in the resolution each is
// stored at: a YCbCr image's three planes, a gray image itself, and any
// other image's R, G, B and A at full resolution.
func planes(img image.Image) []*image.Gray {
	switch v := img.(type) {
	case *image.Gray:
		return []*image.Gray{v}
	case *image.YCbCr:
		r := v.Rect
		cw, ch := chromaSize(r.Dx(), r.Dy(), v.SubsampleRatio)
		return []*image.Gray{
			{Pix: v.Y, Stride: v.YStride, Rect: image.Rect(0, 0, r.Dx(), r.Dy())},
			{Pix: v.Cb, Stride: v.CStride, Rect: image.Rect(0, 0, cw, ch)},
			{Pix: v.Cr, Stride: v.CStride, Rect: image.Rect(0, 0, cw, ch)},
		}
	}
	b := img.Bounds()
	rgba := image.NewRGBA(b)
	draw.Draw(rgba, b, img, b.Min, draw.Src)
	out := make([]*image.Gray, 4)
	for c := range out {
		g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
		for i := range g.Pix {
			g.Pix[i] = rgba.Pix[4*i+c]
		}
		out[c] = g
	}
	return out
}

// scaledDiff is the mean and largest difference between the channels of
// a scaled decode and those of the full decode averaged over each block
// of the scale, each channel in the resolution it is stored at. A
// partial block at a channel's right or bottom edge averages the
// encoder's padding too, so the comparison leaves those out.
func scaledDiff(t *testing.T, data []byte, shift uint) (mean float64, largest int) {
	t.Helper()
	var mem memory.Shared
	full, pix, err := Decode(bytes.NewReader(data), &mem)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := memory.FreeSlice(&mem, pix); err != nil {
			t.Fatal(err)
		}
	}()
	scaled, spix, err := DecodeScaled(bytes.NewReader(data), &mem, shift)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := memory.FreeSlice(&mem, spix); err != nil {
			t.Fatal(err)
		}
	}()
	s := 1 << shift
	if fb, want := full.Bounds(), image.Rect(0, 0, (full.Bounds().Dx()+s-1)/s, (full.Bounds().Dy()+s-1)/s); scaled.Bounds() != want {
		t.Fatalf("1/%d of %v: decoded %v, want %v", s, fb, scaled.Bounds(), want)
	}
	fp, sp := planes(full), planes(scaled)
	if len(fp) != len(sp) {
		t.Fatalf("the scaled decode has %d channels, the full %d", len(sp), len(fp))
	}
	total, n := 0, 0
	for c := range fp {
		want := boxDown(fp[c], s)
		inner := image.Rect(0, 0, fp[c].Rect.Dx()/s, fp[c].Rect.Dy()/s)
		for y := range inner.Dy() {
			for x := range inner.Dx() {
				d := int(sp[c].GrayAt(x, y).Y) - int(want.Pix[want.PixOffset(x, y)])
				d = max(d, -d)
				total += d
				n++
				largest = max(largest, d)
			}
		}
	}
	return float64(total) / float64(max(n, 1)), largest
}

// A scaled decode is the full decode averaged over each block, within
// the transform's tolerance, at every scale and for every test image:
// baseline and progressive, every subsampling, gray, RGB and CMYK.
func TestDecodeScaledIsTheFullDecodeAveraged(t *testing.T) {
	names, err := filepath.Glob(filepath.Join("testdata", "*.jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range names {
		name := filepath.Base(path)
		data := readTestdata(t, name)
		if _, _, err := Decode(bytes.NewReader(data), new(memory.Shared)); err != nil {
			continue
		}
		for shift := uint(1); shift <= MaxShift; shift++ {
			t.Run(fmt.Sprintf("%s/1:%d", name, 1<<shift), func(t *testing.T) {
				mean, largest := scaledDiff(t, data, shift)
				t.Logf("%s mean %.2f largest %d", t.Name(), mean, largest)
				if mean > scaledMeanTolerance || largest > scaledLargestTolerance {
					t.Errorf("differs from the averaged full decode by %.2f on average and %d at most, tolerance %.1f and %d", mean, largest, scaledMeanTolerance, scaledLargestTolerance)
				}
			})
		}
	}
}

// The tolerances of a scaled decode against the averaged full one.
const (
	scaledMeanTolerance    = 2.5
	scaledLargestTolerance = 40
)

func TestDecodeScaledRefusesAScalePastAnEighth(t *testing.T) {
	data := readTestdata(t, "video-001.jpeg")
	var mem memory.Shared
	if _, _, err := DecodeScaled(bytes.NewReader(data), &mem, MaxShift+1); err == nil {
		t.Error("a scale-down by 16 decoded")
	}
	assertNothingHeld(t, &mem)
}
