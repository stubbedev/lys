package confined

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// orfValues is a w x h raw image of values within bits, varied fast.
func orfValues(w, h, bits int) []uint16 {
	top := 1 << bits
	v := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			v[y*w+x] = uint16((300 + x*131 + y*97 + (x*y)%71 + (x*x*y)%977) % (top - 300))
		}
	}
	return v
}

func orfOptions(bits int) imagedecodetest.ORFOptions {
	o := imagedecodetest.ORFOptions{Make: "OLYMPUS CORPORATION", Model: "E-M1MarkII", W: 96, H: 48, Bits: bits, Params: imagedecodetest.ORFClassic, Black: []uint16{250, 251, 252, 253}, WB: []uint16{500, 400}}
	o.Values = orfValues(o.W, o.H, bits)
	return o
}

func olympusOf(t *testing.T, data []byte) olympusSource {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(olympusSource)
	if !ok {
		t.Fatalf("the raw source is a %T, want Olympus's", src)
	}
	return s
}

// An ORF's raw samples read as LibRaw 0.22.3 reads them (unprocessed_raw
// gave each of these files' samples back exactly): Olympus's coding
// with the parameters of its 12-bit files at 12 and 14 bits, with low
// bits written apart and a fraction of one bit, with no fraction, and of
// an odd height, decoded a row more, as LibRaw makes it even.
func TestORFSamplesReadAsLibRawReadsThem(t *testing.T) {
	odd := orfOptions(12)
	odd.H = 47
	odd.Values = orfValues(odd.W, odd.H, 12)
	others := orfOptions(14)
	others.Params = imagedecodetest.ORFParams{2, 6, 100, 1, 4, 5, 2, 3, 4, 3, 6, 11, 9, 3}
	noFraction := orfOptions(14)
	noFraction.Params = imagedecodetest.ORFParams{0, 5, 0, 0, 15, 4, 3, 2, 3, 4, 7, 14, 1, 1}
	for name, o := range map[string]imagedecodetest.ORFOptions{
		"12 bits":                     orfOptions(12),
		"14 bits":                     orfOptions(14),
		"low bits and a fraction bit": others,
		"no fraction":                 noFraction,
		"an odd height":               odd,
	} {
		raw, err := olympusOf(t, imagedecodetest.ORF(o)).samples(1 << 20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := append(slices.Clone(o.Values), make([]uint16, (o.H&1)*o.W)...)
		if raw.h != o.H+o.H&1 || !slices.Equal(raw.samples, want) {
			t.Errorf("%s: %d rows of samples differ from those coded", name, raw.h)
		}
	}
}

// The maker note gives the black levels by colour (at 12 bits, four
// times them at 14), the white balance in 256ths of green and, with the
// valid bits, the white level; the Exif IFD the CFA pattern (RGGB where
// it gives none); and LibRaw's name for the model, as raw-identify says.
func TestTheORFMakerNoteGivesLevelsBalanceAndPattern(t *testing.T) {
	for _, c := range []struct {
		bits  int
		black [4]float64
		white float64
	}{{12, [4]float64{250, 251, 252, 253}, 4095}, {14, [4]float64{1000, 1004, 1008, 1012}, 16383}} {
		s := olympusOf(t, imagedecodetest.ORF(orfOptions(c.bits)))
		l, err := s.levels(cameraOfMaker(t, "Olympus", s.model))
		if err != nil || l.black != c.black || l.white != c.white {
			t.Errorf("%d bits: levels %+v, %v; want black %v white %v", c.bits, l, err, c.black, c.white)
		}
		if wb, ok := splitBalance(s.balance()); !ok || wb != [3]float64{500.0 / 256, 1, 400.0 / 256} {
			t.Errorf("%d bits: the balance is %v, %v", c.bits, wb, ok)
		}
		if s.model != "E-M1 Mark II" {
			t.Errorf("the model is named %q, want E-M1 Mark II", s.model)
		}
	}
	o := orfOptions(12)
	if c, err := olympusOf(t, imagedecodetest.ORF(o)).cfa(); err != nil || !slices.Equal(c.colour, []int{0, 1, 1, 2}) {
		t.Errorf("no CFA pattern is %v, %v; want RGGB", c.colour, err)
	}
	o.CFA = []byte{1, 0, 2, 1}
	if c, err := olympusOf(t, imagedecodetest.ORF(o)).cfa(); err != nil || !slices.Equal(c.colour, []int{1, 0, 2, 1}) {
		t.Errorf("a GRBG pattern is %v, %v", c.colour, err)
	}
	o.CFA = []byte{1, 3, 2, 1}
	if _, err := olympusOf(t, imagedecodetest.ORF(o)).cfa(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a pattern of a fourth colour is %v, want unsupported", err)
	}
}

// An ORF shows LibRaw's visible area (raw-identify on these files): its
// raw width's trim and its camera type's adding up.
func TestAnORFCropsAsLibRawCropsIt(t *testing.T) {
	o := orfOptions(12)
	o.W, o.H, o.Model = 4100, 24, "TG-5"
	o.Values = orfValues(o.W, o.H, 12)
	for _, c := range []struct {
		cameraType string
		want       image.Point
	}{{"", image.Pt(4096, 24)}, {"D4593", image.Pt(4070, 24)}} {
		o.CameraType = c.cameraType
		if got, err := olympusOf(t, imagedecodetest.ORF(o)).size(); err != nil || got != c.want {
			t.Errorf("camera type %q: the size is %v, %v; want %v", c.cameraType, got, err, c.want)
		}
	}
}

// A grey the white balance makes neutral develops grey at the raw
// image's size where the preview is smaller; a camera the colour table
// lacks shows its preview, the log saying why, and without one is
// ErrUnsupported.
func TestAnORFDevelops(t *testing.T) {
	o := orfOptions(12)
	wb := [4]float64{500.0 / 256, 1, 1, 400.0 / 256}
	for y := range o.H {
		for x := range o.W {
			i := (y&1)*2 + x&1
			o.Values[y*o.W+x] = uint16(float64(o.Black[i]) + 2000/wb[i])
		}
	}
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})
	img, err := Decode(imagedecodetest.ORF(o), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 96 || b.Dy() != 48 {
		t.Fatalf("the developed picture is %v, want 96x48", b)
	}
	c, _ := color.NRGBAModel.Convert(img.At(40, 20)).(color.NRGBA)
	if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 2 || c.G < 60 {
		t.Errorf("a balanced grey develops to %v, want a grey", c)
	}
	logged := logtest.Capture(t)
	o.Model = "NOT-A-CAMERA"
	img, err = Decode(imagedecodetest.ORF(o), 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an unknown camera shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), `no colour matrix for the Olympus "NOT-A-CAMERA"`) {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	if _, err := Decode(imagedecodetest.ORF(o), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown camera without a preview is %v, want unsupported", err)
	}
}

// retagged is data with the first entry of tag (of type typ) given
// tag to instead.
func retagged(t *testing.T, data []byte, tag, typ, to uint16) []byte {
	t.Helper()
	le := binary.LittleEndian
	entry := le.AppendUint16(le.AppendUint16(nil, tag), typ)
	at := bytes.Index(data, entry)
	if at < 0 {
		t.Fatalf("no tag %#x of type %d", tag, typ)
	}
	out := slices.Clone(data)
	le.PutUint16(out[at:], to)
	return out
}

// valued is data with the value of the first entry of tag (of type
// typ) set to v.
func valued(t *testing.T, data []byte, tag, typ uint16, v uint32) []byte {
	t.Helper()
	le := binary.LittleEndian
	at := bytes.Index(data, le.AppendUint16(le.AppendUint16(nil, tag), typ))
	if at < 0 {
		t.Fatalf("no tag %#x of type %d", tag, typ)
	}
	out := slices.Clone(data)
	le.PutUint32(out[at+8:], v)
	return out
}

// An ORF whose coding is cut short, whose header holds another value,
// whose parameters make a part of 16 bits or shift past 15, or whose
// black levels are three, is damaged; one of no coding parameters, of
// 12-bit packed samples or of 17 valid bits is unsupported; one past
// the pixels allowed is too large.
func TestBrokenORFFails(t *testing.T) {
	o := orfOptions(12)
	data := imagedecodetest.ORF(o)
	strip := imagedecodetest.OlympusEncode(o)
	wide := o
	wide.Params[9], wide.Params[11] = 16, 16
	shifted := o
	shifted.Params[0] = 16
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"its coding cut short":            {valued(t, data, 0x0117, 4, uint32(len(strip)/2)), ErrDamaged},
		"a header of 4 bytes":             {valued(t, data, 0x0653, 3, 4), ErrDamaged},
		"a part of 16 bits":               {imagedecodetest.ORF(wide), ErrDamaged},
		"low bits of 16":                  {imagedecodetest.ORF(shifted), ErrDamaged},
		"no coding parameters":            {retagged(t, data, 0x0653, 3, 0x0654), ErrUnsupported},
		"12-bit samples":                  {valued(t, data, 0x0102, 3, 12), ErrUnsupported},
		"a strip of an uncompressed size": {valued(t, data, 0x0117, 4, uint32(o.W*o.H/7)), ErrUnsupported},
	} {
		if _, err := olympusOf(t, c.data).samples(1 << 20); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	threeBlacks := slices.Clone(data)
	binary.LittleEndian.PutUint32(threeBlacks[bytes.Index(threeBlacks, []byte{0x00, 0x06, 0x03, 0x00})+4:], 3)
	s := olympusOf(t, threeBlacks)
	if _, err := s.levels(cameraOfMaker(t, "Olympus", s.model)); !errors.Is(err, ErrDamaged) {
		t.Errorf("three black levels: %v, want damaged", err)
	}
	s = olympusOf(t, valued(t, data, 0x0611, 3, 17))
	if _, err := s.levels(cameraOfMaker(t, "Olympus", s.model)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("17 valid bits: %v, want unsupported", err)
	}
	if _, err := olympusOf(t, data).samples(1000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 96x48 raw image within 1000 pixels: %v, want too large", err)
	}
}

func FuzzORF(f *testing.F) {
	for _, bits := range []int{12, 14} {
		o := orfOptions(bits)
		o.W, o.H = 32, 16
		o.Values = orfValues(o.W, o.H, bits)
		f.Add(imagedecodetest.ORF(o))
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
