package confined_test

import (
	"errors"
	"fmt"
	"image"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// gray is a picture of grays, red, green and blue alike from img's red,
// its alpha img's, quantised to bits a pixel where they are fewer than 24.
func gray(img *image.NRGBA, bits int) *image.NRGBA {
	out := image.NewNRGBA(img.Bounds())
	for i := 0; i < len(img.Pix); i += 4 {
		v := img.Pix[i]
		if bits == 1 {
			v = 0
			if img.Pix[i] >= 128 {
				v = 255
			}
		}
		a := byte(255)
		if img.Pix[i+3] < 128 {
			a = 0
		}
		copy(out.Pix[i:], []byte{v, v, v, a})
	}
	return out
}

// A Windows icon or cursor shows its largest picture: a PNG, or a bitmap
// of 32 bits a pixel with its alpha, or of 24, 8 or 1 with its mask's
// transparency.
func TestAWindowsIconShowsItsLargestPicture(t *testing.T) {
	big := imagedecodetest.Gradient(48, 48)
	small := imagedecodetest.Gradient(16, 16)
	got, err := confined.Decode(imagedecodetest.ICO(false, imagedecodetest.DIB(small, 32), imagedecodetest.PNG(big)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "png", got, big, true, 0)
	for _, bits := range []int{32, 24, 8, 1} {
		name := fmt.Sprintf("a %d-bit cursor", bits)
		got, err := confined.Decode(imagedecodetest.ICO(true, imagedecodetest.DIB(small, 16), imagedecodetest.DIB(big, bits)), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := big
		switch bits {
		case 24:
			want = gray(big, 24)
			for i := 0; i < len(want.Pix); i += 4 {
				copy(want.Pix[i:], []byte{big.Pix[i], big.Pix[i+1], big.Pix[i+2]})
			}
		case 8, 1:
			want = gray(big, bits)
		}
		samePixels(t, name, got, want, true, 0)
	}
}

// An Apple icon file shows its largest picture, a PNG, JPEG 2000 or
// RLE-packed RGB element (with its mask), past an element that does
// not hold the picture it begins.
func TestAnAppleIconShowsItsLargestPicture(t *testing.T) {
	img := imagedecodetest.Gradient(128, 128)
	rgb, mask := imagedecodetest.ICNSRLE(img)
	got, err := confined.Decode(imagedecodetest.ICNS(
		imagedecodetest.ICNSElement{Type: "ic09", Data: []byte("\x00\x00\x00\x0cjP  \r\n\x87\n")},
		imagedecodetest.ICNSElement{Type: "icp4", Data: imagedecodetest.PNG(imagedecodetest.Gradient(16, 16))},
		imagedecodetest.ICNSElement{Type: "it32", Data: rgb},
		imagedecodetest.ICNSElement{Type: "t8mk", Data: mask},
	), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "it32", got, img, true, 0)
	png256 := imagedecodetest.Gradient(256, 256)
	got, err = confined.Decode(imagedecodetest.ICNS(
		imagedecodetest.ICNSElement{Type: "it32", Data: rgb},
		imagedecodetest.ICNSElement{Type: "ic08", Data: imagedecodetest.PNG(png256)},
	), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "ic08", got, png256, true, 0)
	jp2 := imagedecodetest.Gradient(300, 300)
	got, err = confined.Decode(imagedecodetest.ICNS(
		imagedecodetest.ICNSElement{Type: "ic08", Data: imagedecodetest.PNG(png256)},
		imagedecodetest.ICNSElement{Type: "ic10", Data: imagedecodetest.JP2(300, 300, planes(jp2, 4, 8), imagedecodetest.JP2Options{Colour: 16, Levels: 3, Channels: []imagedecodetest.JP2Channel{{Type: 0, Assoc: 1}, {Type: 0, Assoc: 2}, {Type: 0, Assoc: 3}, {Type: 1, Assoc: 0}}})},
	), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "ic10", got, jp2, true, 0)
}

// An icon past the pixels allowed, or whose directory or elements lead
// past its bytes, fails.
func TestABrokenIconFails(t *testing.T) {
	ico := imagedecodetest.ICO(false, imagedecodetest.PNG(imagedecodetest.Gradient(48, 48)))
	if _, err := confined.Decode(ico, 48*48-1); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("an icon past the pixels allowed = %v, want ErrTooLarge", err)
	}
	for name, file := range map[string][]byte{
		"a directory past the end": {0, 0, 1, 0, 9, 0},
		"an icon cut short":        ico[:len(ico)-20],
		"an element past the end":  append([]byte("icns\x00\x00\x00\x40ic08\x00\x00\x01\x00"), make([]byte, 16)...),
		"no picture":               imagedecodetest.ICNS(imagedecodetest.ICNSElement{Type: "info", Data: []byte("x")}),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
	if confined.Is([]byte{0, 0, 3, 0, 1, 0}) || confined.Is([]byte{0, 0, 1, 0, 0, 0}) {
		t.Error("a head of no icon is told as one")
	}
}

func FuzzIcon(f *testing.F) {
	img := imagedecodetest.Gradient(8, 8)
	rgb, mask := imagedecodetest.ICNSRLE(imagedecodetest.Gradient(16, 16))
	f.Add(imagedecodetest.ICO(false, imagedecodetest.DIB(img, 32), imagedecodetest.PNG(img)))
	f.Add(imagedecodetest.ICO(true, imagedecodetest.DIB(img, 1), imagedecodetest.DIB(img, 8)))
	f.Add(imagedecodetest.ICNS(imagedecodetest.ICNSElement{Type: "is32", Data: rgb}, imagedecodetest.ICNSElement{Type: "s8mk", Data: mask}))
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
