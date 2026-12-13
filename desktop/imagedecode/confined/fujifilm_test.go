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

// xtransRAF is an X-T3's RAF of an X-Trans sensor, w x h, its image 11
// columns and 5 rows smaller, its raw IFD's black levels one for each
// of a 6x6 block.
func xtransRAF(w, h int) imagedecodetest.RAFOptions {
	o := rafOptions()
	o.Model, o.RAFData, o.XTrans = "X-T3", imagedecodetest.RAFDataSizes, standardXTrans.colour
	o.RawW, o.RawH, o.W, o.H = w, h, w-11, h-5
	o.Values = rafValues(w, h, 14)
	o.Levels = make([]uint32, 36)
	for i := range o.Levels {
		o.Levels[i] = uint32(1000 + 3*i)
	}
	return o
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
// crop at an odd origin), the X-H2S's past the strip length it gives;
// an X-Trans sensor's 16 bits each or compressed, of 14 and 16 bits.
func TestRAFSamplesReadAsLibRawReadsThem(t *testing.T) {
	xtransCompressed := xtransRAF(768, 30)
	xtransCompressed.Storing = imagedecodetest.RAFCompressed
	xtrans16 := xtransRAF(1560, 30)
	xtrans16.Storing, xtrans16.Bits, xtrans16.Values = imagedecodetest.RAFCompressed, 16, rafValues(1560, 30, 16)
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
		"little-endian":               {rafOptions(), 96},
		"big-endian":                  {be, 96},
		"16 bits":                     {gfx, 11808},
		"14 bits packed, 168 a row":   {packed14(rafOptions(), 96), 96},
		"14 bits packed, 175 a row":   {packed14(rafOptions(), 100), 100},
		"14 bits packed, 171 a row":   {packed14(rafOptions(), 98), 96},
		"14 bits packed, 178 a row":   {packed14(rafOptions(), 102), 100},
		"14 bits packed, big-endian":  {packed14(be, 96), 96},
		"compressed, 12 bits":         {compressedRAF(rafOptions(), 1560, 30, 12), 1560},
		"compressed, 14 bits":         {compressedRAF(rafOptions(), 1560, 30, 14), 1560},
		"compressed, 16 bits":         {compressedRAF(rafOptions(), 1560, 30, 16), 1560},
		"compressed, big-endian":      {compressedRAF(be, 1560, 30, 14), 1560},
		"compressed, one block":       {compressedRAF(rafOptions(), 768, 30, 14), 768},
		"compressed, BGGR":            {bggrCompressed(), 1560},
		"compressed, X-H2S":           {xh2s, 768},
		"X-Trans, 16 bits each":       {xtransRAF(768, 30), 768},
		"X-Trans compressed":          {xtransCompressed, 768},
		"X-Trans compressed, 16 bits": {xtrans16, 1560},
	} {
		data := imagedecodetest.RAFRaw(c.o)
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
// raw IFD one black level more for all, or one for each of a 2x2 block
// from the visible area's origin (of a Bayer sensor by colour, of an
// X-Trans one by pixel), or for each of a 6x6 block from it (as
// raw-identify gives cblack[6..41]); the white level is 0x3e00 for a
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
		r := rafOf(t, imagedecodetest.RAFRaw(c.o))
		area, err := r.area()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		l, err := r.levelsOf(cameraOfMaker(t, "Fujifilm", r.model), area)
		if err != nil || l.black != c.black || l.white != c.white {
			t.Errorf("%s: levels %+v, %v; want black %v white %v", c.name, l, err, c.black, c.white)
		}
	}
	xtrans4 := xtransRAF(96, 48)
	xtrans4.Levels = []uint32{1020, 1021, 1022, 1023}
	bayer36 := rafOptions()
	bayer36.Levels = xtransRAF(96, 48).Levels
	for _, c := range []struct {
		name   string
		o      imagedecodetest.RAFOptions
		origin image.Point
		side   int
	}{
		{"an X-Trans sensor's 6x6 block", xtransRAF(768, 30), image.Pt(6, 6), 6},
		{"an X-Trans sensor's 2x2 block", xtrans4, image.Pt(6, 6), 2},
		{"a Bayer sensor's 6x6 block", bayer36, image.Pt(4, 2), 6},
	} {
		r := rafOf(t, imagedecodetest.RAFRaw(c.o))
		area, err := r.area()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		l, err := r.levelsOf(cameraOfMaker(t, "Fujifilm", r.model), area)
		if err != nil || l.pixels.side != c.side || l.black != [4]float64{} {
			t.Fatalf("%s: levels %+v, %v; want a block of side %d", c.name, l, err, c.side)
		}
		for k, v := range c.o.Levels {
			x, y := c.origin.X+k%c.side, c.origin.Y+k/c.side
			if got, again := l.pixels.at(x, y), l.pixels.at(x+c.side, y+2*c.side); got != float64(v) || again != float64(v) {
				t.Errorf("%s: (%d, %d)'s black level is %v and a block on %v, want %d", c.name, x, y, got, again, v)
			}
		}
	}
	r := rafOf(t, imagedecodetest.RAFRaw(rafOptions()))
	if r.wb != recordedBalance([3]float64{500, 302, 400}) {
		t.Errorf("the balance is %+v", r.wb)
	}
	if r := rafOf(t, imagedecodetest.RAFRaw(fourOdd)); r.model != "S5Pro" {
		t.Errorf("the model is named %q, want S5Pro", r.model)
	}
}

// A RAF shows LibRaw's visible area and CFA pattern (raw-identify on
// these sizes): the image size centred on even margins, the size
// table's of RAFData, the raw image's in the full-frame crop mode and
// its height in the electronic shutter's, the crop table's adjustment
// for its raw width, the directory's crop of a file of no RAFData, an
// odd margin made even; the pattern RGGB from the area's first pixel
// unless the crop table sets another. An X-Trans sensor's margins are
// made multiples of six, its pattern the directory's (raw-identify's
// filter pattern of it), and the X-H2's, X-H2S's, X-S20's and X-T3's
// line's crop modes size theirs (raw-identify on RAFs of these sizes,
// their strips left out).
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
		{"X-Trans", xtransRAF(768, 30), image.Rect(6, 6, 761, 27), standardXTrans.colour},
	} {
		got, err := rafOf(t, imagedecodetest.RAFRaw(c.o)).area()
		if err != nil || got.rect != c.want {
			t.Errorf("%s: the area is %v, %v; want %v", c.name, got.rect, err, c.want)
			continue
		}
		if !slices.Equal(got.cfa.colour, c.pattern) {
			t.Errorf("%s: the pattern is %v, want %v", c.name, got.cfa.colour, c.pattern)
		}
	}
	xtrans := func(model string, w, h, iw, ih, mode int) rafRaw {
		return rafRaw{model: model, rawW: w, rawH: h, width: iw, height: ih, generation: 4, sizes: [2]int{iw, ih}, cropMode: mode, xtrans: standardXTrans}
	}
	cropped := func(r rafRaw, top, left, w, h int) rafRaw {
		r.insetTop, r.insetLeft, r.insetW, r.insetH = top, left, w, h
		return r
	}
	for _, c := range []struct {
		name string
		r    rafRaw
		want image.Rectangle
	}{
		{"6384, no crop", xtrans("X-T3", 6384, 4176, 6240, 4160, 0), image.Rect(0, 6, 6246, 4176)},
		{"6384, the full-frame crop", xtrans("X-T3", 6384, 4176, 6240, 4160, 1), image.Rect(0, 0, 6384, 4176)},
		{"6384, the sports finder", xtrans("X-T3", 6384, 4176, 6240, 4160, 2), image.Rect(624, 0, 5628, 4176)},
		{"6384, the electronic shutter's crop", xtrans("X-T3", 6384, 4176, 6240, 4160, 4), image.Rect(624, 0, 5628, 4176)},
		{"6336, no crop", xtrans("X-H2S", 6336, 4182, 6240, 4160, 0), image.Rect(0, 6, 6264, 4182)},
		{"6336, the X-S20's, no crop", xtrans("X-S20", 6336, 4182, 6240, 4160, 0), image.Rect(0, 6, 6252, 4182)},
		{"6336, the sports finder", xtrans("X-H2S", 6336, 4182, 6240, 4160, 2), image.Rect(630, 0, 5634, 3348)},
		{"6336, crop mode 3", cropped(xtrans("X-H2S", 6336, 4182, 6240, 4160, 3), 9, 13, 6000, 4000), image.Rect(18, 12, 6013, 4009)},
		{"6336, crop mode 3 of no crop", xtrans("X-H2S", 6336, 4182, 6240, 4160, 3), image.Rect(48, 12, 6288, 4170)},
		{"7872, no crop", xtrans("X-H2", 7872, 5184, 7700, 5100, 0), image.Rect(0, 6, 7752, 5184)},
		{"7872, crop mode 5", cropped(xtrans("X-H2", 7872, 5184, 7700, 5100, 5), 7, 11, 7000, 5000), image.Rect(12, 12, 7011, 5007)},
	} {
		got, err := c.r.area()
		if err != nil || got.rect != c.want || !slices.Equal(got.cfa.colour, standardXTrans.colour) {
			t.Errorf("%s: the area is %v of %v, %v; want %v", c.name, got.rect, got.cfa.colour, err, c.want)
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
		"X-Trans":        xtransGrey(xtransRAF(96, 96)),
		"X-Trans compressed": xtransGrey(func() imagedecodetest.RAFOptions {
			o := xtransRAF(768, 48)
			o.Storing = imagedecodetest.RAFCompressed
			return o
		}()),
	} {
		if o.XTrans == nil {
			wb := [4]float64{500.0 / 302, 1, 1, 400.0 / 302}
			black := [4]float64{1025, 1024, 1026, 1027}
			for y := range o.RawH {
				for x := range o.RawW {
					i := (y&1)*2 + x&1
					o.Values[y*o.RawW+x] = uint16(black[i] + 6000/wb[i])
				}
			}
		}
		img, err := Decode(imagedecodetest.RAFRaw(o), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		area, err := rafOf(t, imagedecodetest.RAFRaw(o)).area()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := area.rect.Size()
		if b := img.Bounds(); b.Size() != want {
			t.Fatalf("%s: the developed picture is %v, want %v", name, b, want)
		}
		c, _ := color.NRGBAModel.Convert(img.At(40, 20)).(color.NRGBA)
		if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 2 || c.G < 60 {
			t.Errorf("%s: a balanced grey develops to %v, want a grey", name, c)
		}
		logged := logtest.Capture(t)
		o.Model = "NOT-A-CAMERA"
		img, err = Decode(imagedecodetest.RAFRaw(o), 1<<20)
		if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
			t.Errorf("%s: an unknown camera shows %v, %v; want its 16x8 preview", name, img, err)
		}
		if !strings.Contains(logged.String(), `no colour matrix for the Fujifilm "NOT-A-CAMERA"`) {
			t.Errorf("%s: the log says %q", name, logged.String())
		}
	}
}

// xtransGrey is o's raw image a grey its white balance makes neutral,
// above the black level of each pixel's place in its 6x6 block (from
// the visible area's origin, a multiple of six).
func xtransGrey(o imagedecodetest.RAFOptions) imagedecodetest.RAFOptions {
	wb := [3]float64{500.0 / 302, 1, 400.0 / 302}
	for y := range o.RawH {
		for x := range o.RawW {
			black := float64(o.Levels[y%6*6+x%6])
			o.Values[y*o.RawW+x] = uint16(black + 6000/wb[standardXTrans.at(x, y)])
		}
	}
	return o
}

// A RAF asked for to fit a square no larger than its preview shows its
// preview, the raw image not developed; asked for at its full size, or
// to fit a larger square, it develops.
func TestARAFFittedShowsALargeEnoughPreview(t *testing.T) {
	o := rafOptions()
	o.Preview = imagedecodetest.JPEG(64, 32, color.NRGBA{200, 10, 10, 255})
	data := imagedecodetest.RAFRaw(o)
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

// A RAF of a SuperCCD, a strip of neither two bytes a sample nor seven
// for four nor a compressed header, lossy compressed samples or
// compressed samples of another size than the raw IFD's, or raw IFD
// black levels of other than one, four or 36 values, is unsupported and
// shows its preview; one whose strip or directory lies past the file,
// whose crop reaches past its raw image, whose compressed blocks or
// their sizes run past its strip, whose compressed header gives another
// layout than its directory, or whose X-Trans pattern is not of 36
// colours or not one Markesteijn's demosaic takes, is damaged; one past
// the pixels allowed is too large.
func TestBrokenRAFFails(t *testing.T) {
	data := imagedecodetest.RAFRaw(rafOptions())
	be := binary.BigEndian
	dirAt := int(be.Uint32(data[92:]))
	superCCD := slices.Clone(data)
	layout := bytes.Index(superCCD[dirAt:], []byte{0x01, 0x30, 0x00, 0x04})
	superCCD[dirAt+layout+5] = 0
	halved := rafOptions()
	halved.Values = halved.Values[:len(halved.Values)/2]
	short14Data := imagedecodetest.RAFRaw(packed14(rafOptions(), 96))
	at := stripLengthAt(t, short14Data)
	be.PutUint32(short14Data[at:], be.Uint32(short14Data[at:])-1)
	compressed := imagedecodetest.RAFRaw(compressedRAF(rafOptions(), 1560, 30, 14))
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
		"a SuperCCD":                      {superCCD, ErrUnsupported},
		"a strip of no compressed header": {imagedecodetest.RAFRaw(halved), ErrUnsupported},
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
	r := rafOf(t, imagedecodetest.RAFRaw(sixLevels))
	area, _ := r.area()
	if _, err := r.levelsOf(cameraOfMaker(t, "Fujifilm", r.model), area); !errors.Is(err, ErrUnsupported) {
		t.Errorf("six black levels: %v, want unsupported", err)
	}
	preview := data[be.Uint32(data[84:]) : be.Uint32(data[84:])+be.Uint32(data[88:])]
	pastDir := slices.Clone(data)
	be.PutUint32(pastDir[92:], uint32(len(data)))
	xtransData := imagedecodetest.RAFRaw(xtransRAF(96, 48))
	xtransDir := int(be.Uint32(xtransData[92:]))
	patternAt := xtransDir + bytes.Index(xtransData[xtransDir:], []byte{0x01, 0x31, 0x00, 0x24})
	short := slices.Clone(xtransData)
	be.PutUint16(short[patternAt+2:], 35)
	allGreen := slices.Clone(xtransData)
	for i := range 36 {
		allGreen[patternAt+4+i] = 1
	}
	for name, broken := range map[string][]byte{
		"a directory past the file":    pastDir,
		"an X-Trans pattern of 35":     short,
		"an all green X-Trans pattern": allGreen,
	} {
		if _, err := rafSource(broken, preview); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	wide := rafOptions()
	wide.RAFData = imagedecodetest.RAFDataNone
	wide.CropTop, wide.CropLeft, wide.CropW, wide.CropH = 0, 4, 96, 48
	if _, err := rafOf(t, imagedecodetest.RAFRaw(wide)).area(); !errors.Is(err, ErrDamaged) {
		t.Errorf("a crop past the raw image: %v, want damaged", err)
	}
	length := stripLengthAt(t, compressed)
	xtransCompressed := xtransRAF(768, 30)
	xtransCompressed.Storing = imagedecodetest.RAFCompressed
	bayerHeader := imagedecodetest.RAFRaw(xtransCompressed)
	bayerHeader[stripAt(t, bayerHeader)+3] = 0
	for name, broken := range map[string][]byte{
		"compressed blocks past the strip":      recompress(func(b []byte) { be.PutUint32(b[length:], be.Uint32(b[length:])/2) }),
		"compressed block sizes past the strip": recompress(func(b []byte) { be.PutUint32(b[length:], 20) }),
		"an X-Trans header in a Bayer RAF":      recompress(func(b []byte) { b[header+3] = 16 }),
		"a Bayer header in an X-Trans RAF":      bayerHeader,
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
		f.Add(imagedecodetest.RAFRaw(o))
		o.Storing = imagedecodetest.RAF14Bit
		f.Add(imagedecodetest.RAFRaw(o))
	}
	f.Add(imagedecodetest.RAFRaw(compressedRAF(rafOptions(), 768, 12, 14)))
	xtrans := xtransRAF(36, 30)
	f.Add(imagedecodetest.RAFRaw(xtrans))
	xtrans = xtransRAF(768, 12)
	xtrans.Storing = imagedecodetest.RAFCompressed
	f.Add(imagedecodetest.RAFRaw(xtrans))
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

func splitBalance(b shotBalance) ([3]float64, bool) { return b.mult, b.recorded }
