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

// cr2Pattern is a w x h raw image of bits-bit values, varied fast.
func cr2Pattern(w, h, bits int) []uint16 {
	s := make([]uint16, w*h)
	for y := range h {
		for x := range w {
			s[y*w+x] = uint16((2048 + (x*53+y*17)%6000) % (1 << bits))
		}
	}
	return s
}

func cr2Options() imagedecodetest.CR2Options {
	o := imagedecodetest.CR2Options{Model: "Canon EOS 5D Mark II", W: 160, H: 96, Comps: 2, Bits: 14, Slices: [3]int{2, 64, 32}}
	o.Samples = cr2Pattern(o.W, o.H, o.Bits)
	return o
}

func canonOf(t *testing.T, data []byte) canonSource {
	t.Helper()
	src, err := rawTIFF{b: data, bo: binary.LittleEndian}.rawSource()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(canonSource)
	if !ok {
		t.Fatalf("the raw source is a %T, want Canon's", src)
	}
	return s
}

// A CR2's raw image reads as LibRaw 0.22.3 reads it (unprocessed_raw
// gave each of these files' samples back exactly): lossless JPEG of two
// or four components, in slices or one, rows of the JPEG twice a raw
// row's width laid out as two raw rows, 12 or 14 bits.
func TestCR2SamplesReadAsLibRawReadsThem(t *testing.T) {
	for _, c := range []struct {
		name              string
		w, h, comps, rows int
		bits              int
		slices            [3]int
	}{
		{"two components in slices", 160, 96, 2, 0, 14, [3]int{2, 64, 32}},
		{"four components in slices", 160, 96, 4, 0, 14, [3]int{3, 40, 40}},
		{"no slices tag, 12 bits", 160, 96, 2, 0, 12, [3]int{}},
		{"rows of two raw rows", 160, 40, 2, 20, 14, [3]int{}},
		{"one slice", 160, 96, 2, 0, 14, [3]int{0, 0, 160}},
	} {
		o := imagedecodetest.CR2Options{Model: "Canon EOS 5D Mark II", W: c.w, H: c.h, Comps: c.comps, Bits: c.bits, JPEGRows: c.rows, Slices: c.slices}
		o.Samples = cr2Pattern(c.w, c.h, c.bits)
		raw, bits, err := canonOf(t, imagedecodetest.CR2(o)).samples(1 << 20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if raw.w != c.w || raw.h != c.h || bits != c.bits || !slices.Equal(raw.samples, o.Samples) {
			t.Errorf("%s: a %dx%d raw image of %d bits, its samples as stored %v", c.name, raw.w, raw.h, bits, slices.Equal(raw.samples, o.Samples))
		}
	}
}

// The maker note's sensor info gives the visible area, its size before
// it develops, and the masked columns left of it the black level by
// colour; the colour data the white balance as shot, at its version's
// place (the five versions LibRaw read these files' balance from).
func TestTheCR2MakerNoteGivesAreaLevelsAndBalance(t *testing.T) {
	o := cr2Options()
	o.Left, o.Top, o.Right, o.Bottom = 16, 2, 159, 95
	for y := range o.H {
		for x := range o.Left {
			o.Samples[y*o.W+x] = uint16(2040 + (y%2)*2 + x%2)
		}
	}
	s := canonOf(t, imagedecodetest.CR2(o))
	if size, err := s.size(); err != nil || size != image.Pt(144, 94) {
		t.Errorf("the visible size is %v, %v; want 144x94", size, err)
	}
	raw, _, err := s.samples(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	c := cfa{rows: 2, cols: 2, colour: []int{0, 1, 1, 2}}
	if l := maskedBlack(raw, c, s.visible(raw.w, raw.h)); l.black != [4]float64{2040, 2041, 2042, 2043} {
		t.Errorf("the black levels are %v, want 2040 2041 2042 2043", l.black)
	}
	for _, count := range []int{582, 653, 1250, 5120, 2024, 3973} {
		o.WB, o.ColorDataCount = []uint16{2000, 1024, 1024, 1500}, count
		if wb, ok := splitBalance(canonOf(t, imagedecodetest.CR2(o)).balance()); !ok || wb != [3]float64{2000, 1024, 1500} {
			t.Errorf("colour data of %d values: a balance of %v, %v", count, wb, ok)
		}
	}
	o.ColorDataCount = 999
	if _, ok := splitBalance(canonOf(t, imagedecodetest.CR2(o)).balance()); ok {
		t.Error("colour data of an unknown version gave a balance")
	}
	o.Right = 0
	if size, err := canonOf(t, imagedecodetest.CR2(o)).size(); err != nil || size != image.Pt(160, 96) {
		t.Errorf("without sensor info the size is %v, %v; want the whole 160x96", size, err)
	}
}

// A grey the white balance makes neutral develops grey at the visible
// size where the preview is smaller; a camera the colour table lacks
// shows its preview, the log saying why, and with no preview is
// ErrUnsupported.
func TestACR2Develops(t *testing.T) {
	o := cr2Options()
	o.Left, o.Top, o.Right, o.Bottom = 16, 2, 159, 95
	o.WB, o.ColorDataCount = []uint16{2000, 1024, 1024, 1500}, 1250
	wb := [4]float64{2000, 1024, 1024, 1500}
	for y := range o.H {
		for x := range o.W {
			v := 1024.0
			if x >= o.Left {
				v += 4000 * 1024 / wb[(y&1)*2+x&1]
			}
			o.Samples[y*o.W+x] = uint16(v)
		}
	}
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{200, 10, 10, 255})
	img, err := Decode(imagedecodetest.CR2(o), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 144 || b.Dy() != 94 {
		t.Fatalf("the developed picture is %v, want 144x94", b)
	}
	c, _ := color.NRGBAModel.Convert(img.At(70, 40)).(color.NRGBA)
	if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 2 || c.G < 60 {
		t.Errorf("a balanced grey develops to %v, want a grey", c)
	}
	logged := logtest.Capture(t)
	o.Model = "Canon EOS NOT-A-CAMERA"
	img, err = Decode(imagedecodetest.CR2(o), 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an unknown camera shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), `no colour matrix for the Canon "EOS NOT-A-CAMERA"`) {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	if _, err := Decode(imagedecodetest.CR2(o), 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown camera without a preview is %v, want unsupported", err)
	}
}

// A CR2 whose slices do not lay out its samples, or name a width of
// none, whose strip ends halfway, or past the pixels allowed, fails as
// damaged or too large.
func TestBrokenCR2Fails(t *testing.T) {
	cut := cr2Options()
	data := imagedecodetest.CR2(cut)
	strip := imagedecodetest.CR2Strip(cut)
	at := strings.Index(string(data), string(strip[:64]))
	short := slices.Clone(data)
	copy(short[at+len(strip)/2:], []byte{0xff, 0xd9})
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"slices of another width": {imagedecodetest.CR2(withSlices(cr2Options(), [3]int{2, 64, 30})), ErrDamaged},
		"slices of no width":      {imagedecodetest.CR2(withSlices(cr2Options(), [3]int{2, 0, 32})), ErrDamaged},
		"a strip ended halfway":   {short, ErrDamaged},
	} {
		if _, _, err := canonOf(t, c.data).samples(1 << 20); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, _, err := canonOf(t, data).samples(1000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a 160x96 raw image within 1000 pixels: %v, want too large", err)
	}
}

func withSlices(o imagedecodetest.CR2Options, s [3]int) imagedecodetest.CR2Options {
	o.Slices = s
	return o
}

func FuzzCR2(f *testing.F) {
	o := cr2Options()
	o.Left, o.Top, o.Right, o.Bottom = 16, 2, 159, 95
	o.WB, o.ColorDataCount = []uint16{2000, 1024, 1024, 1500}, 1250
	f.Add(imagedecodetest.CR2(o))
	o.Comps, o.Slices = 4, [3]int{3, 40, 40}
	f.Add(imagedecodetest.CR2(o))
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

// A CR2 of sRAW or mRAW, its lossless JPEG's luma sampled twice its
// chroma, is not developed: its preview shows, the log saying why, and
// without one it is unsupported.
func TestACR2SRAWShowsItsPreview(t *testing.T) {
	o := cr2Options()
	o.Preview = imagedecodetest.JPEG(16, 8, color.NRGBA{10, 200, 10, 255})
	sraw := imagedecodetest.CR2(o)
	sof := strings.Index(string(sraw), "\xff\xc3")
	sraw[sof+11] = 0x21
	logged := logtest.Capture(t)
	img, err := Decode(sraw, 1<<20)
	if err != nil || img.Bounds().Size() != image.Pt(16, 8) {
		t.Errorf("an sRAW CR2 shows %v, %v; want its 16x8 preview", img, err)
	}
	if !strings.Contains(logged.String(), "sRAW") {
		t.Errorf("the log says %q", logged.String())
	}
	o.Preview = nil
	bare := imagedecodetest.CR2(o)
	sof = strings.Index(string(bare), "\xff\xc3")
	bare[sof+11] = 0x21
	if _, err := Decode(bare, 1<<20); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an sRAW CR2 without a preview is %v, want unsupported", err)
	}
}
