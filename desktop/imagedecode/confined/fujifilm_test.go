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

// rafValues is a w x h raw image of values within bits, varied fast.
func rafValues(w, h, bits int) []uint16 {
	top := 1 << bits
	v := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			v[y*w+x] = uint16((300 + x*131 + y*97 + (x*y)%71 + (x*x*y)%977) % (top - 300))
		}
	}
	return v
}

func rafOptions() imagedecodetest.RAFOptions {
	o := imagedecodetest.RAFOptions{Model: "X-A5", RawW: 96, RawH: 48, Bits: 14, W: 88, H: 44, RAFData: imagedecodetest.RAFData4096, Black: []uint16{1024, 1025, 1026, 1027}, WB: []uint16{302, 500, 302, 400}, Preview: imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})}
	o.Values = rafValues(o.RawW, o.RawH, 14)
	return o
}

func rafOf(t *testing.T, data []byte) rafRaw {
	t.Helper()
	be := binary.BigEndian
	preview := data[be.Uint32(data[84:]) : be.Uint32(data[84:])+be.Uint32(data[88:])]
	src, err := rafSource(data, preview)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := src.(rafRaw)
	if !ok {
		t.Fatalf("the raw source is a %T, want a RAF's", src)
	}
	return r
}

// packed14 is o of a raw image w wide stored 14 bits a sample.
func packed14(o imagedecodetest.RAFOptions, w int) imagedecodetest.RAFOptions {
	o.RawW, o.Storing = w, imagedecodetest.RAF14Bit
	o.Values = rafValues(w, o.RawH, 14)
	return o
}

// compressedRAF is o of a w x h raw image of bits stored compressed,
// its image 8 columns and 4 rows smaller.
func compressedRAF(o imagedecodetest.RAFOptions, w, h, bits int) imagedecodetest.RAFOptions {
	o.RawW, o.RawH, o.W, o.H, o.Bits, o.Storing = w, h, w-8, h-4, bits, imagedecodetest.RAFCompressed
	o.Values = rafValues(w, h, bits)
	return o
}

// stripLengthAt is where the raw IFD of a RAF gives its strip's length.
func stripLengthAt(t *testing.T, data []byte) int {
	t.Helper()
	at := bytes.Index(data, []byte{0xF0, 0x08, 0x00, 0x04, 0x00, 0x00, 0x00, 0x01})
	if at < 0 {
		t.Fatal("no strip length in the raw IFD")
	}
	return at + 8
}

// stripAt is where a RAF's strip begins.
func stripAt(t *testing.T, data []byte) int {
	t.Helper()
	at := bytes.Index(data, []byte{0xF0, 0x07, 0x00, 0x04, 0x00, 0x00, 0x00, 0x01})
	if at < 0 {
		t.Fatal("no strip offset in the raw IFD")
	}
	return int(binary.BigEndian.Uint32(data[100:])) + int(binary.BigEndian.Uint32(data[at+8:]))
}

// A Bayer RAF's raw samples read as LibRaw 0.22.3 reads them
// (unprocessed_raw gave each of these files' samples back exactly): 16
// bits each, in the byte order of the preview's EXIF block, of 14 bits
// and of the GFX 100's 16; 14 bits each packed, in rows of a whole
// number of 28 bytes or not, a row's samples past its last whole four
// (which LibRaw leaves unwritten) 0; and compressed losslessly, of 12,
// 14 and 16 bits, of one block or of three (the last 24 columns wide),
// its header big-endian whatever the EXIF block's order, its pixels laid
// out by the CFA pattern LibRaw anchors at the visible area (BGGR from a
// crop at an odd origin), the X-H2S's past the strip length it gives.
func TestRAFSamplesReadAsLibRawReadsThem(t *testing.T) {
	be := rafOptions()
	be.BigEndianEXIF = true
	gfx := rafOptions()
	gfx.Model, gfx.RAFData = "GFX 100", imagedecodetest.RAFDataSizes
	gfx.RawW, gfx.RawH, gfx.W, gfx.H, gfx.Bits = 11808, 40, 11768, 32, 16
	gfx.Values = rafValues(gfx.RawW, gfx.RawH, 16)
	xh2s := compressedRAF(rafOptions(), 768, 30, 14)
	xh2s.Model = "X-H2S"
	for name, c := range map[string]struct {
		o      imagedecodetest.RAFOptions
		filled int
	}{
		"little-endian":              {rafOptions(), 96},
		"big-endian":                 {be, 96},
		"16 bits":                    {gfx, 11808},
		"14 bits packed, 168 a row":  {packed14(rafOptions(), 96), 96},
		"14 bits packed, 175 a row":  {packed14(rafOptions(), 100), 100},
		"14 bits packed, 171 a row":  {packed14(rafOptions(), 98), 96},
		"14 bits packed, 178 a row":  {packed14(rafOptions(), 102), 100},
		"14 bits packed, big-endian": {packed14(be, 96), 96},
		"compressed, 12 bits":        {compressedRAF(rafOptions(), 1560, 30, 12), 1560},
		"compressed, 14 bits":        {compressedRAF(rafOptions(), 1560, 30, 14), 1560},
		"compressed, 16 bits":        {compressedRAF(rafOptions(), 1560, 30, 16), 1560},
		"compressed, big-endian":     {compressedRAF(be, 1560, 30, 14), 1560},
		"compressed, one block":      {compressedRAF(rafOptions(), 768, 30, 14), 768},
		"compressed, BGGR":           {bggrCompressed(), 1560},
		"compressed, X-H2S":          {xh2s, 768},
	} {
		data := imagedecodetest.RAFBayer(c.o)
		if c.o.Model == "X-H2S" {
			binary.BigEndian.PutUint32(data[stripLengthAt(t, data):], uint32(2*c.o.RawW*c.o.RawH))
		}
		raw, err := rafOf(t, data).samples(1 << 20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := slices.Clone(c.o.Values)
		for y := range c.o.RawH {
			clear(want[y*c.o.RawW+c.filled : (y+1)*c.o.RawW])
		}
		if !slices.Equal(raw.samples, want) {
			t.Errorf("%s: the samples differ from those stored", name)
		}
	}
}

// bggrCompressed is a compressed RAF whose crop begins at an odd
// origin, its pattern BGGR from the raw image's.
func bggrCompressed() imagedecodetest.RAFOptions {
	o := compressedRAF(rafOptions(), 1560, 30, 14)
	o.Model, o.RAFData, o.Pattern = "FinePix S5Pro", imagedecodetest.RAFDataNone, []int{2, 1, 1, 0}
	o.CropTop, o.CropLeft, o.CropW, o.CropH = 3, 5, 1540, 24
	return o
}

// The directory gives the black levels and white balance (GRGB), the
// raw IFD one black level more for all or one for each of a 2x2 block
// from the visible area's origin; the white level is 0x3e00 for a
// camera not of the X series, full scale for one of it, 0xffff for the
// GFX 100's 16 bits; and the model is named without FinePix, as
// raw-identify says.
func TestTheRAFGivesLevelsAndBalance(t *testing.T) {
	gfx := rafOptions()
	gfx.Model = "GFX 50S"
	gfx100 := rafOptions()
	gfx100.Model, gfx100.RAFData = "GFX 100", imagedecodetest.RAFDataSizes
	gfx100.RawW, gfx100.RawH, gfx100.W, gfx100.H, gfx100.Bits = 11808, 40, 11768, 32, 16
	gfx100.Values = make([]uint16, gfx100.RawW*gfx100.RawH)
	one := rafOptions()
	one.Levels = []uint32{64}
	four := rafOptions()
	four.Levels = []uint32{1020, 1021, 1022, 1023}
	fourOdd := four
	fourOdd.Model, fourOdd.RAFData = "FinePix S5Pro", imagedecodetest.RAFDataNone
	fourOdd.CropTop, fourOdd.CropLeft, fourOdd.CropW, fourOdd.CropH = 3, 5, 80, 40
	for _, c := range []struct {
		name  string
		o     imagedecodetest.RAFOptions
		black [4]float64
		white float64
	}{
		{"X-A5", rafOptions(), [4]float64{1025, 1024, 1026, 1027}, 16383},
		{"GFX 50S", gfx, [4]float64{1025, 1024, 1026, 1027}, 0x3e00},
		{"GFX 100 of 16 bits", gfx100, [4]float64{1025, 1024, 1026, 1027}, 0xffff},
		{"one more black level", one, [4]float64{1089, 1088, 1090, 1091}, 16383},
		{"a 2x2 block of black levels", four, [4]float64{1020, 1021, 1022, 1023}, 16383},
		{"a 2x2 block from a BGGR origin", fourOdd, [4]float64{1023, 1022, 1021, 1020}, 0x3e00},
	} {
		r := rafOf(t, imagedecodetest.RAFBayer(c.o))
		area, anchor, crop, err := r.area()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		l, err := r.levelsOf(cameraOfMaker(t, "Fujifilm", r.model), crop, rafCFA(crop, anchor), area.Min)
		if err != nil || l.black != c.black || l.white != c.white {
			t.Errorf("%s: levels %+v, %v; want black %v white %v", c.name, l, err, c.black, c.white)
		}
	}
	r := rafOf(t, imagedecodetest.RAFBayer(rafOptions()))
	if !r.hasWB || r.wb != [3]float64{500, 302, 400} {
		t.Errorf("the balance is %v, %v", r.wb, r.hasWB)
	}
	if r := rafOf(t, imagedecodetest.RAFBayer(fourOdd)); r.model != "S5Pro" {
		t.Errorf("the model is named %q, want S5Pro", r.model)
	}
}

// A RAF shows LibRaw's visible area and CFA pattern (raw-identify on
// these sizes): the image size centred on even margins, the size
// table's of RAFData, the raw image's in the full-frame crop mode and
// its height in the electronic shutter's, the crop table's adjustment
// for its raw width, the directory's crop of a file of no RAFData, an
// odd margin made even; the pattern RGGB from the area's first pixel
// unless the crop table sets another.
func TestARAFShowsLibRawsAreaAndPattern(t *testing.T) {
	rggb, bggr := []int{0, 1, 1, 2}, []int{2, 1, 1, 0}
	sized := func(model string, gen, w, h, iw, ih int) imagedecodetest.RAFOptions {
		o := rafOptions()
		o.Model, o.RAFData, o.RawW, o.RawH, o.W, o.H = model, gen, w, h, iw, ih
		o.Values = make([]uint16, w*h)
		return o
	}
	inset := func(o imagedecodetest.RAFOptions, top, left, w, h int) imagedecodetest.RAFOptions {
		o.CropTop, o.CropLeft, o.CropW, o.CropH = top, left, w, h
		return o
	}
	moded := func(o imagedecodetest.RAFOptions, mode int) imagedecodetest.RAFOptions {
		o.CropMode = mode
		return o
	}
	none, sizes := imagedecodetest.RAFDataNone, imagedecodetest.RAFDataSizes
	gfx := sized("GFX 50S", sizes, 96, 48, 88, 44)
	for _, c := range []struct {
		name    string
		o       imagedecodetest.RAFOptions
		want    image.Rectangle
		pattern []int
	}{
		{"X-A5", sized("X-A5", imagedecodetest.RAFData4096, 96, 48, 88, 44), image.Rect(4, 2, 92, 46), rggb},
		{"no RAFData", sized("FinePix S5Pro", none, 96, 48, 88, 44), image.Rect(4, 2, 92, 46), rggb},
		{"a crop", inset(sized("FinePix S5Pro", none, 96, 48, 88, 44), 2, 6, 80, 40), image.Rect(6, 2, 86, 42), rggb},
		{"an odd crop", inset(sized("FinePix S5Pro", none, 96, 48, 88, 44), 3, 5, 80, 40), image.Rect(6, 4, 85, 43), bggr},
		{"the size table", gfx, image.Rect(4, 2, 92, 46), rggb},
		{"the full-frame crop", moded(gfx, 1), image.Rect(0, 0, 96, 48), rggb},
		{"the electronic shutter's crop", moded(gfx, 4), image.Rect(4, 0, 92, 48), rggb},
		{"2944", sized("GFX 100", sizes, 2944, 40, 2904, 32), image.Rect(20, 4, 2924, 36), bggr},
		{"5120", sized("GFX 100", sizes, 5120, 40, 5080, 32), image.Rect(0, 4, 5080, 36), rggb},
		{"4992", sized("GFX 100", sizes, 4992, 40, 4952, 32), image.Rect(4, 4, 4956, 36), rggb},
		{"9216", sized("GFX 100", sizes, 9216, 40, 9176, 32), image.Rect(0, 0, 9176, 32), rggb},
		{"8472", sized("GFX 100", sizes, 8472, 40, 8432, 32), image.Rect(0, 0, 8280, 32), rggb},
		{"11808", sized("GFX 100", sizes, 11808, 40, 11768, 32), image.Rect(0, 2, 11662, 34), rggb},
		{"2304", sized("GFX 100", none, 2304, 40, 2264, 32), image.Rect(20, 6, 2284, 32), rggb},
		{"3328", sized("GFX 100", none, 3328, 40, 3288, 32), image.Rect(34, 4, 3296, 36), rggb},
		{"3328 of a crop from column 8", inset(sized("GFX 100", none, 3328, 40, 3288, 32), 2, 8, 3308, 36), image.Rect(0, 4, 3264, 36), bggr},
		{"3664", sized("GFX 100", none, 3664, 40, 3624, 32), image.Rect(20, 4, 3644, 36), bggr},
	} {
		got, anchor, crop, err := rafOf(t, imagedecodetest.RAFBayer(c.o)).area()
		if err != nil || got != c.want {
			t.Errorf("%s: the area is %v, %v; want %v", c.name, got, err, c.want)
			continue
		}
		if p := rafCFA(crop, anchor); !slices.Equal(p.colour, c.pattern) {
			t.Errorf("%s: the pattern is %v, want %v", c.name, p.colour, c.pattern)
		}
	}
}

// A grey the white balance makes neutral develops grey at the visible
// area's size, the preview being smaller, its samples 16 bits each, 14
// bits packed or compressed; a camera the colour table lacks shows its
// preview, the log saying why.
func TestARAFDevelops(t *testing.T) {
	for name, o := range map[string]imagedecodetest.RAFOptions{
		"16 bits":        rafOptions(),
		"14 bits packed": packed14(rafOptions(), 96),
		"compressed":     compressedRAF(rafOptions(), 768, 48, 14),
	} {
		wb := [4]float64{500.0 / 302, 1, 1, 400.0 / 302}
		black := [4]float64{1025, 1024, 1026, 1027}
		for y := range o.RawH {
			for x := range o.RawW {
				i := (y&1)*2 + x&1
				o.Values[y*o.RawW+x] = uint16(black[i] + 6000/wb[i])
			}
		}
		img, err := Decode(imagedecodetest.RAFBayer(o), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := img.Bounds(); b.Dx() != o.W || b.Dy() != o.H {
			t.Fatalf("%s: the developed picture is %v, want %dx%d", name, b, o.W, o.H)
		}
		c, _ := color.NRGBAModel.Convert(img.At(40, 20)).(color.NRGBA)
		if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 2 || c.G < 60 {
			t.Errorf("%s: a balanced grey develops to %v, want a grey", name, c)
		}
		logged := logtest.Capture(t)
		o.Model = "NOT-A-CAMERA"
		img, err = Decode(imagedecodetest.RAFBayer(o), 1<<20)
		if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
			t.Errorf("%s: an unknown camera shows %v, %v; want its 16x8 preview", name, img, err)
		}
		if !strings.Contains(logged.String(), `no colour matrix for the Fujifilm "NOT-A-CAMERA"`) {
			t.Errorf("%s: the log says %q", name, logged.String())
		}
	}
}

// A RAF asked for to fit a square no larger than its preview shows its
// preview, the raw image not developed; asked for at its full size, or
// to fit a larger square, it develops.
func TestARAFFittedShowsALargeEnoughPreview(t *testing.T) {
	o := rafOptions()
	o.Preview = imagedecodetest.JPEG(64, 32, color.NRGBA{200, 10, 10, 255})
	data := imagedecodetest.RAFBayer(o)
	for _, c := range []struct {
		side int
		want image.Point
	}{{48, image.Pt(64, 32)}, {64, image.Pt(64, 32)}, {80, image.Pt(88, 44)}, {0, image.Pt(88, 44)}} {
		img, err := DecodeToFit(data, 1<<20, c.side)
		if err != nil || img.Bounds().Size() != c.want {
			t.Errorf("to fit %d: %v, %v; want %v", c.side, img, err, c.want)
		}
	}
}

// A RAF of an X-Trans sensor, a SuperCCD, a strip of neither two bytes
// a sample nor seven for four nor a compressed header, lossy compressed
// samples or compressed samples of another size than the raw IFD's, or
// raw IFD black levels of other than one or four values, is
// unsupported and shows its preview; one whose strip or directory lies
// past the file, whose crop reaches past its raw image, whose compressed
// blocks or their sizes run past its strip, or whose compressed header
// gives another layout than its directory, is damaged;
// one past the pixels allowed is too large.
func TestBrokenRAFFails(t *testing.T) {
	data := imagedecodetest.RAFBayer(rafOptions())
	be := binary.BigEndian
	dirAt := int(be.Uint32(data[92:]))
	retag := func(from, to uint16) []byte {
		out := slices.Clone(data)
		at := bytes.Index(out[dirAt:], be.AppendUint16(nil, from))
		be.PutUint16(out[dirAt+at:], to)
		return out
	}
	superCCD := slices.Clone(data)
	layout := bytes.Index(superCCD[dirAt:], []byte{0x01, 0x30, 0x00, 0x04})
	superCCD[dirAt+layout+5] = 0
	halved := rafOptions()
	halved.Values = halved.Values[:len(halved.Values)/2]
	short14Data := imagedecodetest.RAFBayer(packed14(rafOptions(), 96))
	at := stripLengthAt(t, short14Data)
	be.PutUint32(short14Data[at:], be.Uint32(short14Data[at:])-1)
	compressed := imagedecodetest.RAFBayer(compressedRAF(rafOptions(), 1560, 30, 14))
	header := stripAt(t, compressed)
	recompress := func(edit func(b []byte)) []byte {
		out := slices.Clone(compressed)
		edit(out)
		return out
	}
	lossy := recompress(func(b []byte) { b[header+2] = 0 })
	shorter := recompress(func(b []byte) { be.PutUint16(b[header+5:], 24); be.PutUint16(b[header+14:], 4) })
	sixLevels := rafOptions()
	sixLevels.Levels = []uint32{1, 2, 3, 4, 5, 6}
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"an X-Trans sensor":               {retag(0x0121, 0x0131), ErrUnsupported},
		"a SuperCCD":                      {superCCD, ErrUnsupported},
		"a strip of no compressed header": {imagedecodetest.RAFBayer(halved), ErrUnsupported},
		"a 14-bit strip a byte short":     {short14Data, ErrUnsupported},
		"lossy compressed samples":        {lossy, ErrUnsupported},
		"compressed samples of 24 rows":   {shorter, ErrUnsupported},
	} {
		if _, err := rafOf(t, c.data).samples(1 << 20); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if img, err := Decode(c.data, 1<<20); err != nil || img.Bounds().Size() != image.Pt(16, 8) {
			t.Errorf("%s shows %v, %v; want its preview", name, img, err)
		}
	}
	r := rafOf(t, imagedecodetest.RAFBayer(sixLevels))
	_, _, crop, _ := r.area()
	if _, err := r.levelsOf(cameraOfMaker(t, "Fujifilm", r.model), crop, bayer(0), image.Point{}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("six black levels: %v, want unsupported", err)
	}
	pastDir := slices.Clone(data)
	be.PutUint32(pastDir[92:], uint32(len(data)))
	if _, err := rafSource(pastDir, data[be.Uint32(data[84:]):be.Uint32(data[84:])+be.Uint32(data[88:])]); !errors.Is(err, ErrDamaged) {
		t.Errorf("a directory past the file: %v, want damaged", err)
	}
	wide := rafOptions()
	wide.RAFData = imagedecodetest.RAFDataNone
	wide.CropTop, wide.CropLeft, wide.CropW, wide.CropH = 0, 4, 96, 48
	if _, _, _, err := rafOf(t, imagedecodetest.RAFBayer(wide)).area(); !errors.Is(err, ErrDamaged) {
		t.Errorf("a crop past the raw image: %v, want damaged", err)
	}
	length := stripLengthAt(t, compressed)
	for name, broken := range map[string][]byte{
		"compressed blocks past the strip":      recompress(func(b []byte) { be.PutUint32(b[length:], be.Uint32(b[length:])/2) }),
		"compressed block sizes past the strip": recompress(func(b []byte) { be.PutUint32(b[length:], 20) }),
		"an X-Trans header in a Bayer RAF":      recompress(func(b []byte) { b[header+3] = 16 }),
	} {
		if _, err := rafOf(t, broken).samples(1 << 20); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
		if _, err := Decode(broken, 1<<20); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s decodes: %v, want damaged", name, err)
		}
	}
	if _, err := rafOf(t, data).samples(1000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 96x48 raw image within 1000 pixels: %v, want too large", err)
	}
}

func FuzzRAF(f *testing.F) {
	for _, gen := range []int{imagedecodetest.RAFData4096, imagedecodetest.RAFDataNone, imagedecodetest.RAFDataSizes} {
		o := rafOptions()
		o.RAFData, o.RawW, o.RawH, o.W, o.H = gen, 32, 24, 28, 22
		o.Values = rafValues(o.RawW, o.RawH, 14)
		o.Levels = []uint32{1, 2, 3, 4}
		f.Add(imagedecodetest.RAFBayer(o))
		o.Storing = imagedecodetest.RAF14Bit
		f.Add(imagedecodetest.RAFBayer(o))
	}
	f.Add(imagedecodetest.RAFBayer(compressedRAF(rafOptions(), 768, 12, 14)))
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
