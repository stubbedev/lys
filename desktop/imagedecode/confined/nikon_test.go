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

// nefValues is a w x h raw image of values within bits, varied fast.
func nefValues(w, h, bits int) []uint16 {
	top := 1 << bits
	v := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			v[y*w+x] = uint16((600 + x*131 + y*97 + (x*y)%71) % (top - 600))
		}
	}
	return v
}

func nefOptions(storage, bits int) imagedecodetest.NEFOptions {
	o := imagedecodetest.NEFOptions{Model: "NIKON D850", Storage: storage, W: 96, H: 48, Bits: bits, Start: [4]uint16{2048, 2048, 2048, 2048}, Black: []uint16{1008, 1012, 1016, 1020}, WB: []float64{2.25, 1.5}, CFA: [4]byte{0, 1, 1, 2}}
	o.Values = nefValues(o.W, o.H, bits)
	if storage == imagedecodetest.NEFLossy {
		o.Split = 20
		o.Curve = []uint16{0, 300, 700, 1200, 1800, 2500, 3300, 4095}
		if bits == 14 {
			o.Split, o.Curve = 16, []uint16{0, 1000, 2400, 4000, 6000, 8500, 11500, 16383}
		}
	}
	return o
}

// lossyCurve is the curve of a lossy NEF's points over bits, as dcraw
// interpolates it: the points spaced evenly over the range, joined
// linearly, the identity past them.
func lossyCurve(points []uint16, bits int) []uint16 {
	curve := make([]uint16, 1<<16)
	for i := range curve {
		curve[i] = uint16(i)
	}
	top := 1 << bits & 0x7fff
	step := top / (len(points) - 1)
	for i, p := range points {
		curve[i*step] = p
	}
	for i := range top {
		b := i - i%step
		curve[i] = uint16((int(curve[b])*(step-i%step) + int(curve[b+step])*(i%step)) / step)
	}
	return curve
}

func nikonOf(t *testing.T, data []byte) nikonSource {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.BigEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(nikonSource)
	if !ok {
		t.Fatalf("the raw source is a %T, want Nikon's", src)
	}
	return s
}

// A NEF's raw samples read as LibRaw 0.22.3 reads them (unprocessed_raw
// gave each of these files' samples back exactly): Nikon's lossless
// Huffman coding at 12 and 14 bits as coded, the lossy coding through
// its curve with its trees split, and 16-bit samples as stored.
func TestNEFSamplesReadAsLibRawReadsThem(t *testing.T) {
	for _, c := range []struct {
		name          string
		storage, bits int
	}{
		{"lossless 14", imagedecodetest.NEFLossless, 14},
		{"lossless 12", imagedecodetest.NEFLossless, 12},
		{"lossy 12", imagedecodetest.NEFLossy, 12},
		{"lossy 14", imagedecodetest.NEFLossy, 14},
		{"uncompressed 14", imagedecodetest.NEFUncompressed, 14},
	} {
		o := nefOptions(c.storage, c.bits)
		data, coded := imagedecodetest.NEF(o)
		want := coded
		if c.storage == imagedecodetest.NEFLossy {
			curve := lossyCurve(o.Curve, c.bits)
			want = make([]uint16, len(coded))
			for i, v := range coded {
				want[i] = curve[min(max(int(int16(v)), 0), 0x3fff)]
			}
		}
		raw, _, err := nikonOf(t, data).samples(1 << 20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Equal(raw.samples, want) {
			t.Errorf("%s: the samples differ from those coded", c.name)
		}
	}
}

// The maker note gives the black levels by colour (at 14 bits, scaled
// to the raw image's: 1008 at 14 bits is 252 at 12, as raw-identify
// says) and the white balance; the curve's top the white level.
func TestTheNEFMakerNoteGivesLevelsAndBalance(t *testing.T) {
	for _, bits := range []int{12, 14} {
		s := nikonOf(t, first(imagedecodetest.NEF(nefOptions(imagedecodetest.NEFLossless, bits))))
		cam := cameraOfMaker(t, "Nikon", "D850")
		l, err := s.levels(cam, 4095)
		shift := 14 - bits
		want := [4]float64{float64(int(1008) >> shift), float64(int(1012) >> shift), float64(int(1016) >> shift), float64(int(1020) >> shift)}
		if err != nil || l.black != want || l.white != 4095 {
			t.Errorf("%d bits: levels %+v, %v; want black %v", bits, l, err, want)
		}
		if wb, ok := splitBalance(s.balance()); !ok || wb != [3]float64{2.25, 1, 1.5} {
			t.Errorf("%d bits: the balance is %v, %v", bits, wb, ok)
		}
	}
}

// A grey the white balance makes neutral develops grey at the raw
// image's size where the preview is smaller; a camera the colour table
// lacks shows its preview, the log saying why, and without one is
// ErrUnsupported.
func TestANEFDevelops(t *testing.T) {
	o := nefOptions(imagedecodetest.NEFUncompressed, 14)
	wb := [4]float64{2.25, 1, 1, 1.5}
	for y := range o.H {
		for x := range o.W {
			i := (y&1)*2 + x&1
			o.Values[y*o.W+x] = uint16(float64(o.Black[i]) + 4000/wb[i])
		}
	}
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})
	img, err := Decode(first(imagedecodetest.NEF(o)), 1<<20)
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
	o.Model = "NIKON NOT-A-CAMERA"
	img, err = Decode(first(imagedecodetest.NEF(o)), 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an unknown camera shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), `no colour matrix for the Nikon "NOT-A-CAMERA"`) {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	if _, err := Decode(first(imagedecodetest.NEF(o)), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown camera without a preview is %v, want unsupported", err)
	}
}

// A NEF whose coding is cut short, whose linearisation data is missing
// or cut short, or past the pixels allowed, fails as damaged or too
// large; one of 10 bits is unsupported.
func TestBrokenNEFFails(t *testing.T) {
	o := nefOptions(imagedecodetest.NEFLossless, 14)
	data, _ := imagedecodetest.NEF(o)
	strip, _ := imagedecodetest.NikonEncode(o)
	cut := slices.Clone(data)
	count := bytes.Index(cut, []byte{0x01, 0x17, 0x00, 0x04, 0x00, 0x00, 0x00, 0x01})
	binary.BigEndian.PutUint32(cut[count+8:], uint32(len(strip)/2))
	noMeta := slices.Clone(data)
	meta := bytes.Index(noMeta, []byte{0x00, 0x96, 0x00, 0x07})
	copy(noMeta[meta:], []byte{0x00, 0x97})
	shortMeta := slices.Clone(data)
	binary.BigEndian.PutUint32(shortMeta[meta+4:], 4)
	tenBits := o
	tenBits.Bits = 10
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"its coding cut short":          {cut, ErrDamaged},
		"no linearisation data":         {noMeta, ErrDamaged},
		"linearisation data of 4 bytes": {shortMeta, ErrDamaged},
		"10 bits":                       {first(imagedecodetest.NEF(tenBits)), ErrUnsupported},
	} {
		if _, _, err := nikonOf(t, c.data).samples(1 << 20); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, _, err := nikonOf(t, data).samples(1000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 96x48 raw image within 1000 pixels: %v, want too large", err)
	}
}

func first(data []byte, _ []uint16) []byte { return data }

func FuzzNEF(f *testing.F) {
	for _, c := range []struct{ storage, bits int }{{imagedecodetest.NEFLossless, 14}, {imagedecodetest.NEFLossy, 12}, {imagedecodetest.NEFUncompressed, 12}} {
		o := nefOptions(c.storage, c.bits)
		o.W, o.H = 32, 16
		o.Values = nefValues(o.W, o.H, c.bits)
		o.Split = 8
		f.Add(first(imagedecodetest.NEF(o)))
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
