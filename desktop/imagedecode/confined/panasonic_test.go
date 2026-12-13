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

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// rw2Values is a w x h raw image of values within bits, varied fast,
// none below 200.
func rw2Values(w, h, bits int) []uint16 {
	top := 1 << bits
	v := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			v[y*w+x] = uint16(200 + (300+x*131+y*97+(x*y)%71+(x*x*y)%977)%(top-600))
		}
	}
	return v
}

func rw2Options(storage, bits, w int) imagedecodetest.RW2Options {
	o := imagedecodetest.RW2Options{Model: "DC-G9", Storage: storage, Bits: bits, W: w, H: 48, CFA: 1, Black: [3]uint16{128, 129, 130}, WB: []uint16{500, 256, 400}, Linear: [3]uint16{4095, 4095, 4095}}
	o.Values = rw2Values(o.W, o.H, bits)
	return o
}

func panasonicOf(t *testing.T, data []byte) panasonicSource {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(panasonicSource)
	if !ok {
		t.Fatalf("the raw source is a %T, want Panasonic's", src)
	}
	return s
}

func rw2(o imagedecodetest.RW2Options) []byte {
	data, _ := imagedecodetest.RW2(o)
	return data
}

// An RW2's raw samples read as LibRaw 0.22.3 reads them (unprocessed_raw
// gave each of these files' samples back exactly): the bitstream (over
// one page and over several), packed samples of 12 and 14 bits, the
// differences of 12 and 14 bits and plain samples of 12 and 14 bits,
// each as its coding decodes it.
func TestRW2SamplesReadAsLibRawReadsThem(t *testing.T) {
	big := rw2Options(imagedecodetest.RW2Bitstream, 12, 1400)
	big.H = 32
	big.Values = rw2Values(big.W, big.H, 12)
	for name, o := range map[string]imagedecodetest.RW2Options{
		"bitstream":            rw2Options(imagedecodetest.RW2Bitstream, 12, 140),
		"bitstream of 3 pages": big,
		"packed 12":            rw2Options(imagedecodetest.RW2Packed, 12, 140),
		"packed 14":            rw2Options(imagedecodetest.RW2Packed, 14, 144),
		"differences 12":       rw2Options(imagedecodetest.RW2Blocks, 12, 140),
		"differences 14":       rw2Options(imagedecodetest.RW2Blocks, 14, 143),
		"plain 12":             rw2Options(imagedecodetest.RW2Plain, 12, 140),
		"plain 14":             rw2Options(imagedecodetest.RW2Plain, 14, 144),
	} {
		data, want := imagedecodetest.RW2(o)
		raw, err := panasonicOf(t, data).samples(1 << 20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(raw.samples, want) {
			t.Errorf("%s: the samples differ from those coded", name)
		}
	}
}

// The file gives the black levels (15 more for the bitstream; the
// colour table's 15 where it gives none), the white level (full scale
// for the bits, or the highest linearity limit for the differences and
// plain samples) and the white balance (levels, or red and blue in
// 256ths), as raw-identify says.
func TestTheRW2GivesLevelsAndBalance(t *testing.T) {
	noBlack := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
	noBlack.Black = [3]uint16{}
	for _, c := range []struct {
		name  string
		o     imagedecodetest.RW2Options
		black [4]float64
		white float64
	}{
		{"bitstream", rw2Options(imagedecodetest.RW2Bitstream, 12, 140), [4]float64{143, 144, 144, 145}, 4095},
		{"no black levels", noBlack, [4]float64{15, 15, 15, 15}, 4095},
		{"packed 12", rw2Options(imagedecodetest.RW2Packed, 12, 140), [4]float64{128, 129, 129, 130}, 4095},
		{"packed 14", rw2Options(imagedecodetest.RW2Packed, 14, 144), [4]float64{128, 129, 129, 130}, 16383},
		{"differences", rw2Options(imagedecodetest.RW2Blocks, 12, 140), [4]float64{128, 129, 129, 130}, 4079},
		{"plain", rw2Options(imagedecodetest.RW2Plain, 14, 144), [4]float64{128, 129, 129, 130}, 4079},
	} {
		s := panasonicOf(t, rw2(c.o))
		l, err := s.levels(cameraOfMaker(t, "Panasonic", s.model))
		if err != nil || l.black != c.black || l.white != c.white {
			t.Errorf("%s: levels %+v, %v; want black %v white %v", c.name, l, err, c.black, c.white)
		}
	}
	o := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
	if wb, ok := splitBalance(panasonicOf(t, rw2(o)).balance()); !ok || wb != [3]float64{500, 256, 400} {
		t.Errorf("the balance levels are %v, %v", wb, ok)
	}
	o.WB, o.RedBlue = nil, []uint16{600, 300}
	if wb, ok := splitBalance(panasonicOf(t, rw2(o)).balance()); !ok || wb != [3]float64{600.0 / 256, 1, 300.0 / 256} {
		t.Errorf("the red and blue balance is %v, %v", wb, ok)
	}
	o.RedBlue = nil
	if wb, ok := splitBalance(panasonicOf(t, rw2(o)).balance()); ok {
		t.Errorf("no balance is %v", wb)
	}
}

// sized is o's file with its raw size's tags saying w x h.
func sized(t *testing.T, o imagedecodetest.RW2Options, w, h int) []byte {
	t.Helper()
	return withValue(t, withValue(t, rw2(o), tagPanaWidth, w), tagPanaHeight, h)
}

// An RW2 shows LibRaw's visible area and CFA pattern (raw-identify on
// these files): its sensor borders' left and right added up and its
// bottom 12 rows more, its raw size's margins (an odd top made even),
// the pattern its CFA tag names (GBRG for none; the DC-LX100M2's 3
// read as 4).
func TestAnRW2ShowsLibRawsAreaAndPattern(t *testing.T) {
	bordered := func(top, left, bottom, right int) imagedecodetest.RW2Options {
		o := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
		o.Top, o.Left, o.Bottom, o.Right = top, left, bottom, right
		return o
	}
	plain := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
	fz8 := bordered(0, 10, 2000, 3000)
	for _, c := range []struct {
		name string
		data []byte
		want image.Rectangle
	}{
		{"no borders", rw2(plain), image.Rect(0, 0, 140, 48)},
		{"borders 4 8 30 120", rw2(bordered(4, 8, 30, 120)), image.Rect(0, 0, 128, 42)},
		{"borders 0 0 40 130", rw2(bordered(0, 0, 40, 130)), image.Rect(0, 0, 130, 48)},
		{"borders 2 3 36 100", rw2(bordered(2, 3, 36, 100)), image.Rect(0, 0, 103, 48)},
		{"borders 0 20 20 60", rw2(bordered(0, 20, 20, 60)), image.Rect(0, 0, 80, 32)},
		{"3170x2367", sized(t, plain, 3170, 2367), image.Rect(18, 14, 18+3128, 14+2345)},
		{"3170x2367 bordered", sized(t, fz8, 3170, 2367), image.Rect(18, 14, 18+2968, 14+1990)},
		{"3130x1743", sized(t, plain, 3130, 1743), image.Rect(4, 0, 4+3124, 1743)},
		{"3130x1743 bordered", sized(t, fz8, 3130, 1743), image.Rect(4, 0, 4+3004, 1743)},
	} {
		if got, err := panasonicOf(t, c.data).area(); err != nil || got != c.want {
			t.Errorf("%s: the area is %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	for v, want := range map[int][]int{0: {1, 2, 0, 1}, 1: {0, 1, 1, 2}, 2: {1, 0, 2, 1}, 3: {1, 2, 0, 1}, 4: {2, 1, 1, 0}} {
		o := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
		o.CFA = v
		if got := panasonicOf(t, rw2(o)).cfa(140, 48); !slices.Equal(got.colour, want) {
			t.Errorf("CFA %d is %v, want %v", v, got.colour, want)
		}
	}
	lx := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
	lx.Model, lx.CFA = "DC-LX100M2", 3
	if got := panasonicOf(t, rw2(lx)).cfa(4816, 3568); !slices.Equal(got.colour, []int{2, 1, 1, 0}) {
		t.Errorf("the DC-LX100M2's CFA 3 is %v, want BGGR", got.colour)
	}
}

// A grey the white balance makes neutral develops grey at the raw
// image's size where the preview is smaller; a camera the colour table
// lacks shows its preview, the log saying why, and without one is
// ErrUnsupported.
func TestAnRW2Develops(t *testing.T) {
	o := rw2Options(imagedecodetest.RW2Plain, 14, 144)
	wb := [4]float64{500.0 / 256, 1, 1, 400.0 / 256}
	black := [4]float64{128, 129, 129, 130}
	for y := range o.H {
		for x := range o.W {
			i := (y&1)*2 + x&1
			o.Values[y*o.W+x] = uint16(black[i] + 1800/wb[i])
		}
	}
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})
	img, err := Decode(rw2(o), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 144 || b.Dy() != 48 {
		t.Fatalf("the developed picture is %v, want 144x48", b)
	}
	c, _ := color.NRGBAModel.Convert(img.At(40, 20)).(color.NRGBA)
	if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 2 || c.G < 60 {
		t.Errorf("a balanced grey develops to %v, want a grey", c)
	}
	logged := logtest.Capture(t)
	o.Model = "NOT-A-CAMERA"
	img, err = Decode(rw2(o), 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an unknown camera shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), `no colour matrix for the Panasonic "NOT-A-CAMERA"`) {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	if _, err := Decode(rw2(o), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown camera without a preview is %v, want unsupported", err)
	}
}

// An RW2 whose pages or rows are cut short, whose sensor borders reach
// past its raw image, or whose differences or plain samples have no
// linearity limits, is damaged; one of the DC-GH6's coding, of packed
// samples of 10 bits, of no RW2 data offset or of no RW2 IFD is
// unsupported; one past the pixels allowed is too large.
func TestBrokenRW2Fails(t *testing.T) {
	bitstream := rw2(rw2Options(imagedecodetest.RW2Bitstream, 12, 140))
	packed := rw2(rw2Options(imagedecodetest.RW2Packed, 12, 140))
	blocks := rw2(rw2Options(imagedecodetest.RW2Blocks, 12, 140))
	plain := rw2(rw2Options(imagedecodetest.RW2Plain, 12, 140))
	cut := func(data []byte) []byte { return withValue(t, data, tagPanaRawOffset, len(data)-100) }
	wide := rw2Options(imagedecodetest.RW2Bitstream, 12, 140)
	wide.Left, wide.Right, wide.Bottom = 20, 130, 30
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"a bitstream page cut short":    {cut(bitstream), ErrDamaged},
		"a packed page cut short":       {cut(packed), ErrDamaged},
		"differences of another size":   {withValue(t, blocks, tagStripCounts, 100), ErrDamaged},
		"plain samples of another size": {withValue(t, plain, tagStripCounts, 100), ErrDamaged},
		"the DC-GH6's coding":           {withValue(t, bitstream, tagPanaFormat, 8), ErrUnsupported},
		"packed samples of 10 bits":     {withValue(t, packed, tagPanaBits, 10), ErrUnsupported},
		"no RW2 data offset":            {withTag(t, bitstream, tagPanaRawOffset, 0x0119), ErrUnsupported},
	} {
		if _, err := panasonicOf(t, c.data).samples(1 << 20); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := panasonicOf(t, rw2(wide)).area(); !errors.Is(err, ErrDamaged) {
		t.Errorf("borders past the raw image: %v, want damaged", err)
	}
	noLimits := rw2Options(imagedecodetest.RW2Plain, 12, 140)
	noLimits.Linear = [3]uint16{}
	s := panasonicOf(t, rw2(noLimits))
	if _, err := s.levels(cameraOfMaker(t, "Panasonic", s.model)); !errors.Is(err, ErrDamaged) {
		t.Errorf("plain samples of no linearity limits: %v, want damaged", err)
	}
	if _, err := (rawTIFF{b: withTag(t, bitstream, tagPanaVersion, 0x00FF), bo: binary.LittleEndian}).rawSource(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("no RW2 IFD: %v, want unsupported", err)
	}
	if _, err := panasonicOf(t, bitstream).samples(1000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 140x48 raw image within 1000 pixels: %v, want too large", err)
	}
}

// ifd0Entry is where the entry of tag in a little-endian file's IFD0
// begins.
func ifd0Entry(t *testing.T, data []byte, tag uint16) int {
	t.Helper()
	le := binary.LittleEndian
	at := int(le.Uint32(data[4:]))
	for i := range int(le.Uint16(data[at:])) {
		if e := at + 2 + 12*i; le.Uint16(data[e:]) == tag {
			return e
		}
	}
	t.Fatalf("no tag %#x in IFD0", tag)
	return 0
}

// withValue is data with the value of IFD0's tag set to v.
func withValue(t *testing.T, data []byte, tag uint16, v int) []byte {
	t.Helper()
	out := slices.Clone(data)
	binary.LittleEndian.PutUint32(out[ifd0Entry(t, out, tag)+8:], uint32(v))
	return out
}

// withTag is data with IFD0's tag given tag to instead.
func withTag(t *testing.T, data []byte, tag, to uint16) []byte {
	t.Helper()
	out := slices.Clone(data)
	binary.LittleEndian.PutUint16(out[ifd0Entry(t, out, tag):], to)
	return out
}

func FuzzRW2(f *testing.F) {
	for _, c := range []struct{ storage, bits, w int }{
		{imagedecodetest.RW2Bitstream, 12, 28},
		{imagedecodetest.RW2Packed, 14, 27},
		{imagedecodetest.RW2Blocks, 12, 28},
		{imagedecodetest.RW2Plain, 12, 30},
	} {
		o := rw2Options(c.storage, c.bits, c.w)
		o.H = 16
		o.Values = rw2Values(o.W, o.H, c.bits)
		f.Add(rw2(o))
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
