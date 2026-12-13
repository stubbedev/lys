package confined

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/third_party/libraw"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// arwPattern is a test raw image of values below top, varying fast
// enough across a cRAW block to need its steps shifted.
func arwPattern(w, h int, top uint16) []uint16 {
	s := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			s[y*w+x] = uint16((x*37 + y*101 + x*y%53) % int(top))
		}
	}
	return s
}

func arwOptions(storage int) imagedecodetest.ARWOptions {
	o := imagedecodetest.ARWOptions{Model: "ILCE-7M3", Storage: storage, W: 64, H: 32, Black: []uint16{512, 510, 511, 513}, WB: []uint16{2600, 1024, 1024, 1700}, White: []uint16{16300}, Key: 0x12345678}
	o.Samples = arwPattern(o.W, o.H, 16384)
	if storage == imagedecodetest.ARWCompressed {
		o.Samples = arwPattern(o.W, o.H, 2048)
	}
	return o
}

func sonySamples(t *testing.T, data []byte) dngRaw {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(sonySource)
	if !ok {
		t.Fatalf("the raw source is a %T, want Sony's", src)
	}
	raw, err := s.samples(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// An ARW's raw samples read as LibRaw 0.22.3 reads them
// (unprocessed_raw, LibRaw's dcraw -D -4): 16-bit and lossless JPEG
// samples as stored, cRAW through its tone curve, or without one at
// twice its value, the sum and samples LibRaw gives pinned.
func TestARWSamplesReadAsLibRawReadsThem(t *testing.T) {
	for _, storage := range []int{imagedecodetest.ARWUncompressed, imagedecodetest.ARWLossless} {
		o := arwOptions(storage)
		if raw := sonySamples(t, imagedecodetest.ARW(o)); !slices.Equal(raw.samples, o.Samples) {
			t.Errorf("storage %d: the samples differ from those stored", storage)
		}
	}
	for _, c := range []struct {
		curve []uint16
		sum   int
		picks []int
	}{
		{[]uint16{8000, 10400, 12900, 14100}, 7473646, []int{0, 0, 331, 1798, 662, 9972, 993, 1412, 1324, 5804, 1655, 998, 1986, 2640}},
		{nil, 4095984, []int{0, 0, 331, 1798, 662, 3642, 993, 1412, 1324, 3238, 1655, 998, 1986, 2320}},
	} {
		o := arwOptions(imagedecodetest.ARWCompressed)
		o.Curve = c.curve
		raw := sonySamples(t, imagedecodetest.ARW(o))
		sum := 0
		for _, v := range raw.samples {
			sum += int(v)
		}
		if sum != c.sum {
			t.Errorf("curve %v: the samples sum to %d, LibRaw's to %d", c.curve, sum, c.sum)
		}
		for i := 0; i < len(c.picks); i += 2 {
			if got := raw.samples[c.picks[i]]; int(got) != c.picks[i+1] {
				t.Errorf("curve %v: sample %d is %d, LibRaw's %d", c.curve, c.picks[i], got, c.picks[i+1])
			}
		}
	}
}

// The encrypted SR2 block gives the black levels by colour, the white
// level and the white balance, as LibRaw reads them (black 510 and
// cblack 2 0 3 1 in RGBG order, raw-identify).
func TestTheSR2BlockGivesLevelsAndBalance(t *testing.T) {
	data := imagedecodetest.ARW(arwOptions(imagedecodetest.ARWUncompressed))
	src, err := rawTIFF{b: data, bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, _ := src.(sonySource)
	sr2, err := s.sr2()
	if err != nil {
		t.Fatal(err)
	}
	l := s.levels(dngRaw{w: 64, h: 32}, sr2, cameraOfMaker(t, "Sony", "ILCE-7M3"))
	if l.black != [4]float64{512, 510, 511, 513} || l.white != 16300 {
		t.Errorf("the levels are %+v, want black 512 510 511 513 and white 16300", l)
	}
	if wb, ok := splitBalance(sr2.balance()); !ok || wb != [3]float64{2600, 1024, 1700} {
		t.Errorf("the balance is %v, %v", wb, ok)
	}
	if got := sonyDecrypt(imagedecodetest.SonyEncrypt([]byte("lys-sony-sr2-key"), 7), 7); string(got) != "lys-sony-sr2-key" {
		t.Errorf("decrypting the encrypted is %q", got)
	}
}

// A grey the white balance makes neutral develops grey, at the raw
// image's full size where the preview is smaller; a camera the colour
// table lacks shows its preview, the log saying why, and with no preview
// is ErrUnsupported.
func TestAnARWDevelops(t *testing.T) {
	o := arwOptions(imagedecodetest.ARWUncompressed)
	wb := [4]float64{2600, 1024, 1024, 1700}
	for y := range o.H {
		for x := range o.W {
			o.Samples[y*o.W+x] = uint16(float64(o.Black[(y&1)*2+x&1]) + 3000*1024/wb[(y&1)*2+x&1])
		}
	}
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})
	img, err := Decode(imagedecodetest.ARW(o), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 32 {
		t.Fatalf("the developed picture is %v, want 64x32", b)
	}
	c, _ := color.NRGBAModel.Convert(img.At(20, 10)).(color.NRGBA)
	if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 2 || c.G < 60 {
		t.Errorf("a balanced grey develops to %v, want a grey", c)
	}
	logged := logtest.Capture(t)
	o.Model = "NOT-A-SONY"
	img, err = Decode(imagedecodetest.ARW(o), 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an unknown camera shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), `no colour matrix for the Sony "NOT-A-SONY"`) {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	if _, err := Decode(imagedecodetest.ARW(o), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown camera without a preview is %v, want unsupported", err)
	}
}

// A raw image of a size its storage does not hold is unsupported.
func TestAnARWOfAnotherSizeThanItsStorageIsRefused(t *testing.T) {
	o := arwOptions(imagedecodetest.ARWUncompressed)
	o.W = 63
	src, err := rawTIFF{b: imagedecodetest.ARW(o), bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.(sonySource).samples(1 << 20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a raw image wider than its strip is %v, want unsupported", err)
	}
}

func cameraOfMaker(t *testing.T, maker, model string) libraw.Camera {
	t.Helper()
	c, ok := libraw.Lookup(maker, model)
	if !ok {
		t.Fatalf("no %s %s in the colour table", maker, model)
	}
	return c
}

func FuzzARW(f *testing.F) {
	for _, storage := range []int{imagedecodetest.ARWCompressed, imagedecodetest.ARWUncompressed, imagedecodetest.ARWLossless} {
		o := arwOptions(storage)
		o.Curve = []uint16{8000, 10400, 12900, 14100}
		f.Add(imagedecodetest.ARW(o))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := Decode(data, 1<<16)
		if err != nil {
			return
		}
		if b := img.Bounds(); b.Dx()*b.Dy() > 1<<16 {
			t.Fatalf("a %v picture past the %d pixels allowed", b, 1<<16)
		}
	})
}

// A camera's raw image of a size LibRaw crops shows as LibRaw shows it
// (raw-identify: a 6048-pixel ILCE-7M3 as 6024 wide), its size before it
// develops too; one of a 4600-pixel raw image has no black level.
func TestAnARWCropsAsLibRawCropsIt(t *testing.T) {
	o := arwOptions(imagedecodetest.ARWUncompressed)
	o.W, o.H, o.Black = 6048, 4, nil
	o.Samples = arwPattern(o.W, o.H, 16384)
	src, err := rawTIFF{b: imagedecodetest.ARW(o), bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	if size, err := src.size(); err != nil || size != image.Pt(6024, 4) {
		t.Errorf("the raw image is %v, %v; want 6024x4", size, err)
	}
	img, err := src.develop(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size != image.Pt(6024, 4) {
		t.Errorf("it develops to %v, want 6024x4", size)
	}
	o.W, o.Model = 4600, "DSLR-A290"
	o.Samples = arwPattern(o.W, o.H, 16384)
	s := mustSony(t, imagedecodetest.ARW(o))
	cam, _ := libraw.Lookup("Sony", "DSLR-A290")
	if l := s.levels(dngRaw{w: 4600, h: 4}, sr2Block{}, cam); l.black != [4]float64{} {
		t.Errorf("a 4600-pixel raw image's black is %v, want none", l.black)
	}
}

func mustSony(t *testing.T, data []byte) sonySource {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(sonySource)
	if !ok {
		t.Fatalf("the raw source is a %T", src)
	}
	return s
}
