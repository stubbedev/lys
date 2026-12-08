package confined_test

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// shows fails unless img is w x h and of colour c at its middle, within
// a JPEG's error.
func shows(t *testing.T, name string, img image.Image, w, h int, c color.NRGBA) {
	t.Helper()
	if img.Bounds().Size() != image.Pt(w, h) {
		t.Fatalf("%s shows %v, want %dx%d", name, img.Bounds().Size(), w, h)
	}
	got := color.NRGBAModel.Convert(img.At(img.Bounds().Min.X+w/2, img.Bounds().Min.Y+h/2)).(color.NRGBA)
	for i, d := range []int{int(got.R) - int(c.R), int(got.G) - int(c.G), int(got.B) - int(c.B)} {
		if d > 8 || d < -8 {
			t.Fatalf("%s shows %v at its middle, want %v (channel %d)", name, got, c, i)
		}
	}
}

var (
	red   = color.NRGBA{220, 30, 30, 255}
	green = color.NRGBA{30, 200, 40, 255}
	blue  = color.NRGBA{30, 40, 210, 255}
)

// A camera raw file shows the largest picture of its photo it carries,
// as its camera rendered it, wherever its format keeps it: a TIFF
// structure's JPEG interchange format, JPEG strips and Panasonic's
// JpgFromRaw, through its next IFDs and SubIFDs (DNG, CR2, NEF, ARW,
// ORF, RW2 ...), passing over its sensor data in lossless JPEG; a RAF
// header's picture; an X3F image section; a CR3 track's sample or its
// preview box.
func TestACameraRawFileShowsItsLargestPicture(t *testing.T) {
	small, big := imagedecodetest.JPEG(16, 8, blue), imagedecodetest.JPEG(64, 40, red)
	for name, file := range map[string][]byte{
		"dng": imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{
			JPEG: small,
			Sub: []*imagedecodetest.RawIFD{
				{Compression: 7, Strip: big},
				{Compression: 7, Strip: imagedecodetest.LosslessJPEG()},
			},
		}),
		"cr2": imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{Compression: 6, Strip: big, Next: &imagedecodetest.RawIFD{JPEG: small}}),
		"nef": imagedecodetest.TIFFRaw("MM\x00*", &imagedecodetest.RawIFD{JPEG: small, Sub: []*imagedecodetest.RawIFD{{JPEG: big}}}),
		"orf": imagedecodetest.TIFFRaw("IIRO", &imagedecodetest.RawIFD{JPEG: big}),
		"rw2": imagedecodetest.TIFFRaw("IIU\x00", &imagedecodetest.RawIFD{RW2: big, JPEG: small}),
		"raf": imagedecodetest.RAF(big),
		"x3f": imagedecodetest.X3F(small, big),
		"cr3": imagedecodetest.CR3(big, small),
	} {
		img, err := confined.Decode(file, 1<<20)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		shows(t, name, img, 64, 40, red)
	}
	cr3, err := confined.Decode(imagedecodetest.CR3(small, imagedecodetest.JPEG(32, 20, green)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	shows(t, "cr3 by its preview", cr3, 32, 20, green)
}

// A raw file's picture is turned as its IFD0 says.
func TestACameraRawFilesPictureIsTurnedAsItsOrientationSays(t *testing.T) {
	img, err := confined.Decode(imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{Orientation: 6, JPEG: imagedecodetest.JPEG(64, 40, red)}), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	shows(t, "turned", img, 40, 64, red)
}

// A raw file carrying no picture of its photo but its sensor data is
// ErrNoPreview; one whose every picture is past the pixels allowed is
// ErrTooLarge; one whose structure leads past its bytes is ErrDamaged,
// or, its pictures lost, ErrNoPreview; never a panic.
func TestABrokenCameraRawFileFails(t *testing.T) {
	sensorOnly := imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{Compression: 7, Strip: imagedecodetest.LosslessJPEG()})
	if _, err := confined.Decode(sensorOnly, 1<<20); !errors.Is(err, confined.ErrNoPreview) {
		t.Errorf("a file of sensor data alone = %v, want ErrNoPreview", err)
	}
	big := imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{JPEG: imagedecodetest.JPEG(64, 40, red)})
	if _, err := confined.Decode(big, 64*40-1); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a picture past the pixels allowed = %v, want ErrTooLarge", err)
	}
	for name, file := range map[string][]byte{
		"ifd past the end": append([]byte("II*\x00"), 0xFF, 0xFF, 0x00, 0x00),
		"short":            []byte("II*\x00"),
		"raf header":       []byte("FUJIFILMCCD-RAW 0201"),
		"x3f no directory": []byte("FOVb\x00\x00\x00\x00\x00\x00\x00\x00"),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
	cut := big[:len(big)/2]
	if _, err := confined.Decode(cut, 1<<20); err == nil {
		t.Error("a raw file cut in half decoded")
	}
}

func FuzzRaw(f *testing.F) {
	small, big := imagedecodetest.JPEG(8, 8, blue), imagedecodetest.JPEG(16, 8, red)
	f.Add(imagedecodetest.TIFFRaw("II*\x00", &imagedecodetest.RawIFD{JPEG: small, Sub: []*imagedecodetest.RawIFD{{Compression: 7, Strip: big}}}))
	f.Add(imagedecodetest.TIFFRaw("MM\x00*", &imagedecodetest.RawIFD{Orientation: 8, Compression: 6, Strip: big, Next: &imagedecodetest.RawIFD{JPEG: small}}))
	f.Add(imagedecodetest.TIFFRaw("IIU\x00", &imagedecodetest.RawIFD{RW2: big}))
	f.Add(imagedecodetest.RAF(big))
	f.Add(imagedecodetest.X3F(small, big))
	f.Add(imagedecodetest.CR3(big, small))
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
