package qrcode

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
)

// onWhite is a white picture of w by h with img at at, none for nil.
func onWhite(w, h int, img image.Image, at image.Point) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	if img != nil {
		draw.Draw(out, image.Rectangle{Min: at, Max: at.Add(img.Bounds().Size())}, img, img.Bounds().Min, draw.Src)
	}
	return out
}

func made(t testing.TB, payload string, side int) *image.Gray {
	t.Helper()
	img, err := Encode(payload, side)
	if err != nil {
		t.Fatal(err)
	}
	if side := img.Rect.Dx(); side != img.Rect.Dy() {
		t.Fatalf("the code is %d by %d", side, img.Rect.Dy())
	}
	return img
}

func TestACodeReadsAsTheTextItWasMadeOf(t *testing.T) {
	for name, payload := range map[string]string{
		"an address": "https://example.org/lys?x=1",
		"a card":     "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Zoë Ærø 李\r\nEND:VCARD\r\n",
	} {
		img := made(t, payload, 300)
		if side := img.Rect.Dx(); side > 300 || side < 150 {
			t.Errorf("%s: %d wide in a room of 300", name, side)
		}
		got, err := Decode(onWhite(400, 340, img, image.Pt(30, 20)))
		if err != nil || got != payload {
			t.Errorf("%s reads as %q, %v", name, got, err)
		}
	}
}

func TestWhatIsNoCodeIsRefused(t *testing.T) {
	if _, err := Decode(onWhite(400, 300, nil, image.Point{})); !errors.Is(err, ErrNoCode) {
		t.Errorf("an empty picture = %v, want ErrNoCode", err)
	}
	if _, err := Encode(strings.Repeat("a long card ", 1000), 300); !errors.Is(err, ErrTooLong) {
		t.Errorf("a text of 12000 = %v, want ErrTooLong", err)
	}
}

func BenchmarkDecode(b *testing.B) {
	img := onWhite(400, 300, made(b, "https://example.org/lys", 160), image.Pt(120, 70))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Decode(img); err != nil {
			b.Fatal(err)
		}
	}
}

func TestLuminanceMatchesGozxingsOwnForTranslucentPixelsInASubImage(t *testing.T) {
	big := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range big.Pix {
		big.Pix[i] = byte(i*131 + i/7)
	}
	for i := 3; i < len(big.Pix); i += 4 {
		big.Pix[i] = max(big.Pix[i], big.Pix[i-1], big.Pix[i-2], big.Pix[i-3])
	}
	sub, ok := big.SubImage(image.Rect(5, 4, 33, 21)).(*image.RGBA)
	if !ok {
		t.Fatal("an RGBA sub-image is not an RGBA")
	}
	want := gozxing.NewLuminanceSourceFromImage(sub).GetMatrix()
	got := luminance(sub)
	if !slices.Equal(got, want) {
		t.Fatalf("luminance differs from gozxing's: %d bytes, want %d", len(got), len(want))
	}
	whole := gozxing.NewLuminanceSourceFromImage(big).GetMatrix()
	if slices.Equal(got, whole[:len(got)]) {
		t.Fatal("the sub-image's luminance is the whole image's, not its own")
	}
}
