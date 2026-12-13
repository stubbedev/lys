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
	"github.com/stubbedev/lys/lib/third_party/libraw"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// pefValues is a w x h raw image of values within bits, varied fast.
func pefValues(w, h, bits int) []uint16 {
	top := 1 << bits
	v := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			v[y*w+x] = uint16((300 + x*131 + y*97 + (x*y)%71 + (x*x*y)%977) % (top - 300))
		}
	}
	return v
}

func pefOptions(storage, bits int) imagedecodetest.PEFOptions {
	o := imagedecodetest.PEFOptions{Make: "PENTAX Corporation", Model: "PENTAX K-5", Note: imagedecodetest.PEFNotePentax, Storage: storage, W: 96, H: 48, Bits: bits, Black: []uint16{510, 511, 512, 513}, WB: []uint16{17000, 8192, 8192, 12000}, CFA: []byte{0, 1, 1, 2}}
	o.Values = pefValues(o.W, o.H, min(bits, 14))
	return o
}

func pentaxOf(t *testing.T, data []byte) pentaxSource {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.BigEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(pentaxSource)
	if !ok {
		t.Fatalf("the raw source is a %T, want Pentax's", src)
	}
	return s
}

// pefWith is data with the value of IFD0's tag set to v.
func pefWith(t *testing.T, data []byte, tag uint16, v int) []byte {
	t.Helper()
	be := binary.BigEndian
	out := slices.Clone(data)
	at := int(be.Uint32(out[4:]))
	for i := range int(be.Uint16(out[at:])) {
		if e := at + 2 + 12*i; be.Uint16(out[e:]) == tag {
			be.PutUint32(out[e+8:], uint32(v))
			return out
		}
	}
	t.Fatalf("no tag %#x in IFD0", tag)
	return nil
}

// A PEF's raw samples read as LibRaw 0.22.3 reads them (unprocessed_raw
// gave each of these files' samples back exactly): Pentax's Huffman
// coding at 12 and 14 bits, its table in a maker note of either head,
// 12-bit packed samples and 14- and 16-bit samples as stored.
func TestPEFSamplesReadAsLibRawReadsThem(t *testing.T) {
	aoc := pefOptions(imagedecodetest.PEFHuffman, 12)
	aoc.Note = imagedecodetest.PEFNoteAOC
	for name, o := range map[string]imagedecodetest.PEFOptions{
		"Huffman 12":             pefOptions(imagedecodetest.PEFHuffman, 12),
		"Huffman 14":             pefOptions(imagedecodetest.PEFHuffman, 14),
		"Huffman in an AOC note": aoc,
		"packed 12":              pefOptions(imagedecodetest.PEFPacked, 12),
		"unpacked 14":            pefOptions(imagedecodetest.PEFUnpacked, 14),
		"unpacked 16":            pefOptions(imagedecodetest.PEFUnpacked, 16),
	} {
		raw, _, err := pentaxOf(t, imagedecodetest.PEF(o)).samples(1 << 20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(raw.samples, o.Values) {
			t.Errorf("%s: the samples differ from those coded", name)
		}
	}
}

// The maker note gives the black levels and white balance (RGGB), the
// bits the white level, the IFD the CFA pattern (RGGB where it gives
// none), and the model is named without its PENTAX, as raw-identify
// says, whether the maker is PENTAX or RICOH.
func TestThePEFGivesLevelsBalanceAndPattern(t *testing.T) {
	for _, c := range []struct {
		storage, bits int
		white         float64
	}{{imagedecodetest.PEFHuffman, 12, 4095}, {imagedecodetest.PEFHuffman, 14, 16383}, {imagedecodetest.PEFUnpacked, 16, 65535}} {
		s := pentaxOf(t, imagedecodetest.PEF(pefOptions(c.storage, c.bits)))
		l, err := s.levels(cameraOfMaker(t, "Pentax", s.model), c.bits)
		if err != nil || l.black != [4]float64{510, 511, 512, 513} || l.white != c.white {
			t.Errorf("%d bits: levels %+v, %v", c.bits, l, err)
		}
		if wb, ok := splitBalance(s.balance()); !ok || wb != [3]float64{17000, 8192, 12000} {
			t.Errorf("the balance is %v, %v", wb, ok)
		}
		if s.model != "K-5" {
			t.Errorf("the model is named %q, want K-5", s.model)
		}
	}
	o := pefOptions(imagedecodetest.PEFHuffman, 12)
	o.Make, o.Model = "RICOH IMAGING COMPANY, LTD.", "PENTAX K-1 Mark II"
	if s := pentaxOf(t, imagedecodetest.PEF(o)); s.model != "K-1 Mark II" {
		t.Errorf("a RICOH's model is named %q, want K-1 Mark II", s.model)
	}
	o.CFA = []byte{1, 0, 2, 1}
	if c, err := pentaxOf(t, imagedecodetest.PEF(o)).cfa(libraw.Crop{}); err != nil || !slices.Equal(c.colour, []int{1, 0, 2, 1}) {
		t.Errorf("a GRBG pattern is %v, %v", c.colour, err)
	}
	o.CFA = nil
	if c, err := pentaxOf(t, imagedecodetest.PEF(o)).cfa(libraw.Crop{}); err != nil || !slices.Equal(c.colour, []int{0, 1, 1, 2}) {
		t.Errorf("no pattern is %v, %v; want RGGB", c.colour, err)
	}
}

// A PEF shows LibRaw's visible area and CFA pattern (raw-identify on
// these sizes and camera ids): the crop of its camera id and raw size,
// an odd top made even, the pattern a crop sets taken to the sensor's
// origin; another id or size shows whole.
func TestAPEFShowsLibRawsAreaAndPattern(t *testing.T) {
	bggr, rggb := []int{2, 1, 1, 0}, []int{0, 1, 1, 2}
	for _, c := range []struct {
		name    string
		id      uint32
		w, h    int
		want    image.Rectangle
		pattern []int
	}{
		{"K10D", 0, 3936, 2624, image.Rect(0, 0, 3896, 2616), rggb},
		{"K20D", 0, 4864, 3136, image.Rect(0, 0, 4688, 3124), bggr},
		{"K-r", 0x12e6c, 4352, 2900, image.Rect(0, 0, 4309, 2900), bggr},
		{"K-5", 0x12e76, 4992, 3284, image.Rect(10, 0, 4960, 3284), bggr},
		{"K-5 II s", 0x12f71, 4960, 3284, image.Rect(10, 0, 4960, 3284), bggr},
		{"K-70", 0x13222, 6080, 4064, image.Rect(60, 32, 6080, 4048), rggb},
		{"K-7", 0x12db8, 4736, 3136, image.Rect(0, 2, 4684, 3124), bggr},
		{"KF", 0x132b8, 6080, 4064, image.Rect(56, 28, 6080, 4052), rggb},
		{"K-3 II", 0x1309c, 6080, 4064, image.Rect(4, 0, 6044, 4064), rggb},
		{"K-3 Mark III", 0x13254, 6304, 4220, image.Rect(26, 34, 6250, 4194), rggb},
		{"KP", 0x1322c, 6112, 4060, image.Rect(54, 28, 6082, 4060), rggb},
		{"K-3", 0x12fc0, 6080, 4064, image.Rect(4, 0, 6044, 4064), rggb},
		{"K-3 of another size", 0x12fc0, 6000, 4000, image.Rect(0, 0, 6000, 4000), rggb},
		{"645D", 0x12e08, 7424, 5552, image.Rect(48, 30, 7376, 5531), bggr},
		{"K-1", 0x13092, 7392, 4950, image.Rect(6, 18, 7382, 4950), rggb},
		{"K-1 Mark II", 0x13240, 7400, 4950, image.Rect(0, 18, 7400, 4950), rggb},
		{"another camera", 0x99999, 6080, 4064, image.Rect(0, 0, 6080, 4064), rggb},
	} {
		o := pefOptions(imagedecodetest.PEFHuffman, 14)
		o.W, o.H, o.ID = 32, 32, c.id
		o.Values = make([]uint16, 32*32)
		s := pentaxOf(t, pefWith(t, pefWith(t, imagedecodetest.PEF(o), tagImageWidth, c.w), tagImageLength, c.h))
		if got, err := s.area(); err != nil || got != c.want {
			t.Errorf("%s: the area is %v, %v; want %v", c.name, got, err, c.want)
		}
		crop, _ := s.crop()
		if got, err := s.cfa(crop); err != nil || !slices.Equal(got.colour, c.pattern) {
			t.Errorf("%s: the pattern is %v, %v; want %v", c.name, got.colour, err, c.pattern)
		}
	}
}

// A grey the white balance makes neutral develops grey at the raw
// image's size where the preview is smaller; a camera the colour table
// lacks shows its preview, the log saying why, and without one is
// ErrUnsupported, as is the K-3 Mark III Monochrome's.
func TestAPEFDevelops(t *testing.T) {
	o := pefOptions(imagedecodetest.PEFUnpacked, 14)
	wb := [4]float64{17000.0 / 8192, 1, 1, 12000.0 / 8192}
	for y := range o.H {
		for x := range o.W {
			i := (y&1)*2 + x&1
			o.Values[y*o.W+x] = uint16(float64(o.Black[i]) + 6000/wb[i])
		}
	}
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})
	img, err := Decode(imagedecodetest.PEF(o), 1<<20)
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
	o.Model = "PENTAX NOT-A-CAMERA"
	img, err = Decode(imagedecodetest.PEF(o), 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an unknown camera shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), `no colour matrix for the Pentax "NOT-A-CAMERA"`) {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	if _, err := Decode(imagedecodetest.PEF(o), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown camera without a preview is %v, want unsupported", err)
	}
	o.Model, o.ID = "PENTAX K-3 Mark III Monochrome", 0x132d6
	if _, err := Decode(imagedecodetest.PEF(o), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a monochrome camera without a preview is %v, want unsupported", err)
	}
}

// A PEF whose Huffman coding or samples are cut short, whose Huffman
// table is missing or holds a code past 12 bits, or whose black levels
// are three, is damaged; one of another compression or of 10-bit
// uncompressed samples is unsupported; one past the pixels allowed is
// too large.
func TestBrokenPEFFails(t *testing.T) {
	huffman := imagedecodetest.PEF(pefOptions(imagedecodetest.PEFHuffman, 12))
	strip := imagedecodetest.PentaxEncode(pefOptions(imagedecodetest.PEFHuffman, 12))
	table := bytes.Index(huffman, append([]byte{0x00, 0x03}, make([]byte, 12)...))
	tableTag := bytes.Index(huffman, []byte{0x02, 0x20, 0x00, 0x07, 0x00, 0x00, 0x00, 0x3b})
	if table < 0 || tableTag < 0 {
		t.Fatal("no Huffman table")
	}
	noTable := slices.Clone(huffman)
	noTable[tableTag+1] = 0x21
	longCode := slices.Clone(huffman)
	longCode[table+2+12+30] = 13
	packed := imagedecodetest.PEF(pefOptions(imagedecodetest.PEFPacked, 12))
	unpacked := imagedecodetest.PEF(pefOptions(imagedecodetest.PEFUnpacked, 14))
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"its coding cut short":     {pefWith(t, huffman, tagStripCounts, len(strip)/2), ErrDamaged},
		"no Huffman table":         {noTable, ErrDamaged},
		"a code of 13 bits":        {longCode, ErrDamaged},
		"packed samples cut short": {pefWith(t, packed, tagStripCounts, 100), ErrDamaged},
		"stored samples cut short": {pefWith(t, unpacked, tagStripCounts, 100), ErrDamaged},
		"compression 7":            {pefWith(t, huffman, tagCompression, 7), ErrUnsupported},
		"10-bit stored samples":    {pefWith(t, unpacked, tagBitsPerSample, 10), ErrUnsupported},
	} {
		if _, _, err := pentaxOf(t, c.data).samples(1 << 20); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	threeBlacks := slices.Clone(huffman)
	at := bytes.Index(threeBlacks, []byte{0x02, 0x00, 0x00, 0x03, 0x00, 0x00, 0x00, 0x04})
	binary.BigEndian.PutUint32(threeBlacks[at+4:], 3)
	s := pentaxOf(t, threeBlacks)
	if _, err := s.levels(cameraOfMaker(t, "Pentax", s.model), 12); !errors.Is(err, ErrDamaged) {
		t.Errorf("three black levels: %v, want damaged", err)
	}
	if _, _, err := pentaxOf(t, huffman).samples(1000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 96x48 raw image within 1000 pixels: %v, want too large", err)
	}
}

func FuzzPEF(f *testing.F) {
	for _, c := range []struct{ storage, bits, note int }{
		{imagedecodetest.PEFHuffman, 14, imagedecodetest.PEFNotePentax},
		{imagedecodetest.PEFHuffman, 12, imagedecodetest.PEFNoteAOC},
		{imagedecodetest.PEFPacked, 12, imagedecodetest.PEFNotePentax},
		{imagedecodetest.PEFUnpacked, 14, imagedecodetest.PEFNotePentax},
	} {
		o := pefOptions(c.storage, c.bits)
		o.W, o.H, o.Note = 32, 16, c.note
		o.Values = pefValues(o.W, o.H, c.bits)
		f.Add(imagedecodetest.PEF(o))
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
