package confined_test

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// astcRGBBlock is a 4 x 4 ASTC block of one partition, RGB endpoints
// (0, 100, 200) and (255, 50, 10) in eight bits, and a 4 x 4 grid of
// two-bit weights 0, 1, 2, 3 along each row, reversed every other row.
func astcRGBBlock() []byte {
	b := imagedecodetest.NewBitBlock(16).Put(11, 0x42).Put(2, 0).Put(4, 8)
	for _, v := range []int{0, 255, 100, 50, 200, 10} {
		b.Put(8, v)
	}
	return imagedecodetest.ASTCWeights(b, 2, 0, 1, 2, 3, 3, 2, 1, 0, 0, 1, 2, 3, 3, 2, 1, 0).Bytes()
}

// astcVoidExtent is a void-extent block of one colour: four 16-bit
// values, halves where hdr; its reserved bits wrong where broken.
func astcVoidExtent(hdr, broken bool, c [4]uint16) []byte {
	head := uint64(0x1fc | 3<<10 | 0xfffffffffffff<<12)
	if hdr {
		head |= 1 << 9
	}
	if broken {
		head &^= 1 << 10
	}
	b := binary.LittleEndian.AppendUint64(nil, head)
	for _, v := range c {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	return b
}

// An ASTC picture decodes as astcenc decodes it: a block's endpoints
// and weights, a void extent's one colour, and a block no profile
// allows magenta; over a size that is not whole blocks.
func TestAnASTCPictureDecodesAsTheReferenceDoes(t *testing.T) {
	blocks := slicesConcat(astcRGBBlock(), astcVoidExtent(false, false, [4]uint16{0xffff, 0x8000, 0, 0xffff}),
		make([]byte, 16), astcVoidExtent(false, true, [4]uint16{}))
	img, err := confined.Decode(imagedecodetest.ASTC(4, 4, 15, 3, blocks), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 15 || b.Dy() != 3 {
		t.Fatalf("the picture is %v, want 15x3", b)
	}
	magenta := color.NRGBA{255, 0, 255, 255}
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{
		{0, 0, color.NRGBA{0, 100, 200, 255}},
		{1, 0, color.NRGBA{84, 83, 138, 255}},
		{2, 0, color.NRGBA{171, 66, 72, 255}},
		{3, 0, color.NRGBA{255, 50, 10, 255}},
		{1, 1, color.NRGBA{171, 66, 72, 255}},
		{3, 2, color.NRGBA{255, 50, 10, 255}},
		{5, 2, color.NRGBA{255, 128, 0, 255}},
		{9, 1, magenta},
		{14, 2, magenta},
	} {
		if got := color.NRGBAModel.Convert(img.At(c.x, c.y)); got != c.want {
			t.Errorf("(%d, %d) is %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// An ASTC picture of an HDR block is light, tone mapped: a void extent
// of halves 4, 1 and 0.5 shows red over green over blue.
func TestAnHDRASTCPictureIsToneMapped(t *testing.T) {
	block := astcVoidExtent(true, false, [4]uint16{0x4400, 0x3c00, 0x3800, 0x3c00})
	img, err := confined.Decode(imagedecodetest.ASTC(6, 6, 6, 6, block), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	px := color.NRGBAModel.Convert(img.At(2, 2)).(color.NRGBA)
	if px.R <= px.G || px.G <= px.B || px.A != 255 {
		t.Errorf("the light shows as %v, want red over green over blue", px)
	}
}

// A PVRTC texture decodes as Imagination's reference decoder decodes
// it, at four bits a pixel (the four words' colours bilinearly
// upscaled, punch-through alpha transparent) and at two.
func TestAPVRTCTextureDecodesAsTheReferenceDoes(t *testing.T) {
	for _, c := range []struct {
		name   string
		w, h   int
		format uint64
		words  string
		at     []int
		want   []color.NRGBA
	}{
		{
			"four bits", 8, 8, 3, "1b1b1b1b00fc1f805555555501800f7faaaaaaaaff7ff0000f0f0f0f0000ffff",
			[]int{0, 5, 18, 27, 36, 45, 54, 63},
			[]color.NRGBA{{127, 127, 191, 187}, {127, 143, 127, 0}, {159, 0, 95, 255}, {191, 47, 47, 235}, {127, 127, 191, 187}, {191, 191, 207, 204}, {0, 0, 0, 0}, {63, 47, 47, 108}},
		},
		{
			"two bits", 16, 8, 1, "79563412017ce083f0debc9ae0831f7cf10ff00f008000000ef00ff0ffffffff",
			[]int{0, 7, 19, 40, 77, 100, 127},
			[]color.NRGBA{{115, 127, 63, 250}, {112, 131, 107, 213}, {108, 106, 28, 237}, {103, 0, 0, 246}, {124, 127, 115, 225}, {206, 16, 255, 238}, {177, 148, 191, 210}},
		},
	} {
		words, err := hex.DecodeString(c.words)
		if err != nil {
			t.Fatal(err)
		}
		img, err := confined.Decode(imagedecodetest.PVR(c.w, c.h, c.format, 0, nil, words), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for i, p := range c.at {
			if got := color.NRGBAModel.Convert(img.At(p%c.w, p/c.w)); got != c.want[i] {
				t.Errorf("%s pixel %d is %v, want %v", c.name, p, got, c.want[i])
			}
		}
	}
}

// ASTC in KTX 1, KTX 2 and PowerVR containers decodes by its footprint.
func TestASTCShowsInEveryContainer(t *testing.T) {
	block := astcRGBBlock()
	for name, file := range map[string][]byte{
		"ktx1": imagedecodetest.KTX1(4, 4, 0, 0, 0x93b0, nil, block),
		"ktx2": imagedecodetest.KTX2(4, 4, 157, imagedecodetest.KTX2Zstd, block),
		"pvr":  imagedecodetest.PVR(4, 4, 27, 0, nil, block),
	} {
		img, err := confined.Decode(file, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{84, 83, 138, 255}) {
			t.Errorf("%s texel (1, 0) is %v, want 84,83,138", name, got)
		}
	}
}

// An .astc file past the pixels allowed is too large; one of volume
// blocks unsupported; one of a footprint ASTC has not, or cut short,
// damaged.
func TestABrokenASTCFileFails(t *testing.T) {
	file := imagedecodetest.ASTC(4, 4, 8, 8, slicesConcat(astcRGBBlock(), astcRGBBlock(), astcRGBBlock(), astcRGBBlock()))
	if _, err := confined.Decode(file, 63); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a picture past the pixels allowed = %v, want ErrTooLarge", err)
	}
	volume := append([]byte{}, file...)
	volume[6] = 4
	if _, err := confined.Decode(volume, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
		t.Errorf("volume blocks = %v, want ErrUnsupported", err)
	}
	for name, f := range map[string][]byte{
		"blocks of 7x7":      imagedecodetest.ASTC(7, 7, 8, 8, file[16:]),
		"a file cut short":   file[:len(file)-1],
		"a header cut short": file[:10],
	} {
		if _, err := confined.Decode(f, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
}

func FuzzASTCAndPVRTC(f *testing.F) {
	f.Add(imagedecodetest.ASTC(4, 4, 8, 4, slicesConcat(astcRGBBlock(), astcVoidExtent(true, false, [4]uint16{0x4400, 0x3c00, 0x3800, 0x3c00}))))
	f.Add(imagedecodetest.ASTC(12, 12, 12, 12, astcRGBBlock()))
	words, err := hex.DecodeString("1b1b1b1b00fc1f805555555501800f7faaaaaaaaff7ff0000f0f0f0f0000ffff")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(imagedecodetest.PVR(8, 8, 3, 0, nil, words))
	f.Add(imagedecodetest.PVR(16, 8, 1, 0, nil, words))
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
