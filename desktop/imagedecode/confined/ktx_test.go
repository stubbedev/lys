package confined_test

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image/color"
	"math"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// etcBlock is an ETC2 differential block whose texel (1, 1) is (103, 37,
// 4), as TestAnETC2BlockDecodesByItsMode has it.
func etcBlock(t *testing.T) []byte {
	t.Helper()
	b, err := hex.DecodeString("8241234f9abcdef0")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// pixelAt is img's pixel at (x, y).
func pixelAt(t *testing.T, name string, data []byte, x, y int) color.NRGBA {
	t.Helper()
	img, err := confined.Decode(data, 1<<20)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if b := img.Bounds(); b.Dx() != 5 || b.Dy() != 3 {
		t.Fatalf("%s is %v, want 5x3", name, b)
	}
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// A KTX 1 file shows its largest level past its key-value data: of
// compressed blocks (ETC2, BC1), or texels whose rows are padded to four
// bytes (RGB bytes, packed 5:6:5, halves of light).
func TestAKTX1FileShowsItsLevel(t *testing.T) {
	le := binary.LittleEndian
	rows := func(texel []byte) []byte {
		row := repeat(texel, 5)
		for len(row)%4 != 0 {
			row = append(row, 0xee)
		}
		return repeat(row, 3)
	}
	half := le.AppendUint16(nil, 0x4200)
	for _, c := range []struct {
		name                  string
		typ, format, internal uint32
		level                 []byte
		x, y                  int
		want                  color.NRGBA
	}{
		{"ETC2", 0, 0, 0x9274, repeat(etcBlock(t), 2), 1, 1, color.NRGBA{103, 37, 4, 255}},
		{"BC1", 0, 0, 0x83f1, repeat([]byte{0, 0xf8, 0, 0xf8, 0, 0, 0, 0}, 2), 4, 2, color.NRGBA{255, 0, 0, 255}},
		{"RGB bytes", 0x1401, 0x1907, 0x8051, rows([]byte{10, 20, 30}), 4, 2, color.NRGBA{10, 20, 30, 255}},
		{"5:6:5", 0x8363, 0x1907, 0x8d62, rows(le.AppendUint16(nil, 0x001f)), 4, 2, color.NRGBA{0, 0, 255, 255}},
		{"RGBA halves", 0x140b, 0x1908, 0x881a, rows(slicesConcat(half, half, half, le.AppendUint16(nil, 0x3c00))), 4, 2, color.NRGBA{109, 109, 109, 255}},
	} {
		file := imagedecodetest.KTX1(5, 3, c.typ, c.format, c.internal, []byte("\x0c\x00\x00\x00KTXorient\x00S=r"), c.level)
		if got := pixelAt(t, c.name, file, c.x, c.y); got != c.want {
			t.Errorf("%s shows %v, want %v", c.name, got, c.want)
		}
	}
}

// slicesConcat is its arguments joined.
func slicesConcat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// A KTX 2 file shows its largest level, stored as it is or
// supercompressed with zstd or zlib, of Vulkan formats of blocks and
// texels (rows packed).
func TestAKTX2FileShowsItsLevel(t *testing.T) {
	for _, scheme := range []int{imagedecodetest.KTX2None, imagedecodetest.KTX2Zstd, imagedecodetest.KTX2Zlib} {
		for _, c := range []struct {
			name  string
			vk    uint32
			level []byte
			x, y  int
			want  color.NRGBA
		}{
			{"ETC2", 147, repeat(etcBlock(t), 2), 1, 1, color.NRGBA{103, 37, 4, 255}},
			{"RGBA bytes", 37, repeat([]byte{1, 2, 3, 4}, 15), 4, 2, color.NRGBA{1, 2, 3, 4}},
			{"R32 float", 100, repeat(binary.LittleEndian.AppendUint32(nil, math.Float32bits(0.25)), 15), 4, 2, color.NRGBA{220, 0, 0, 255}},
		} {
			name := c.name + " " + string(rune('0'+scheme))
			if got := pixelAt(t, name, imagedecodetest.KTX2(5, 3, c.vk, scheme, c.level), c.x, c.y); got != c.want {
				t.Errorf("%s shows %v, want %v", name, got, c.want)
			}
		}
	}
}

// A PowerVR texture shows its first surface past its metadata: of a
// compressed format by number, or of named channels in bytes (their
// order the names'), packed (the first highest) or halves of light.
func TestAPowerVRTextureShowsItsSurface(t *testing.T) {
	le := binary.LittleEndian
	for _, c := range []struct {
		name        string
		format      uint64
		channelType uint32
		surface     []byte
		x, y        int
		want        color.NRGBA
	}{
		{"ETC1", 6, 0, repeat(etcBlock(t), 2), 1, 1, color.NRGBA{103, 37, 4, 255}},
		{"bgra bytes", imagedecodetest.PVRChannels("bgra", 8, 8, 8, 8), 0, repeat([]byte{30, 20, 10, 40}, 15), 4, 2, color.NRGBA{10, 20, 30, 40}},
		{"r5g6b5", imagedecodetest.PVRChannels("rgb", 5, 6, 5), 0, repeat(le.AppendUint16(nil, 0xf800), 15), 4, 2, color.NRGBA{255, 0, 0, 255}},
		{"l8", imagedecodetest.PVRChannels("l", 8), 0, repeat([]byte{77}, 15), 4, 2, color.NRGBA{77, 77, 77, 255}},
		{"rgba halves", imagedecodetest.PVRChannels("rgba", 16, 16, 16, 16), 12, repeat(slicesConcat(le.AppendUint16(nil, 0x4200), le.AppendUint16(nil, 0x4200), le.AppendUint16(nil, 0x4200), le.AppendUint16(nil, 0x3c00)), 15), 4, 2, color.NRGBA{109, 109, 109, 255}},
	} {
		file := imagedecodetest.PVR(5, 3, c.format, c.channelType, []byte("PVR\x03\x00\x00\x00\x00\x04\x00\x00\x00abcd"), c.surface)
		if got := pixelAt(t, c.name, file, c.x, c.y); got != c.want {
			t.Errorf("%s shows %v, want %v", c.name, got, c.want)
		}
	}
}

// A Khronos or PowerVR texture past the pixels allowed is too large; one
// of a format it does not show (a big-endian KTX 1, a Basis
// supercompressed KTX 2, an unknown format) unsupported; one cut short
// damaged.
func TestABrokenKhronosOrPowerVRTextureFails(t *testing.T) {
	ktx1 := imagedecodetest.KTX1(5, 3, 0, 0, 0x9274, nil, repeat(etcBlock(t), 2))
	ktx2 := imagedecodetest.KTX2(5, 3, 147, imagedecodetest.KTX2Zstd, repeat(etcBlock(t), 2))
	pvr := imagedecodetest.PVR(5, 3, 6, 0, nil, repeat(etcBlock(t), 2))
	for name, file := range map[string][]byte{"ktx1": ktx1, "ktx2": ktx2, "pvr": pvr} {
		if _, err := confined.Decode(file, 14); !errors.Is(err, confined.ErrTooLarge) {
			t.Errorf("%s past the pixels allowed = %v, want ErrTooLarge", name, err)
		}
	}
	bigEndian := append([]byte{}, ktx1...)
	copy(bigEndian[12:], []byte{4, 3, 2, 1})
	for name, file := range map[string][]byte{
		"a big-endian KTX 1":           bigEndian,
		"a KTX 1 of format 0x1234":     imagedecodetest.KTX1(5, 3, 0, 0, 0x1234, nil, nil),
		"a Basis KTX 2":                imagedecodetest.KTX2(5, 3, 0, 1, nil),
		"a KTX 2 of Vulkan format 999": imagedecodetest.KTX2(5, 3, 999, 0, nil),
		"a PVRTC-II texture":           imagedecodetest.PVR(5, 3, 5, 0, nil, nil),
		"a PVR of signed bytes":        imagedecodetest.PVR(5, 3, imagedecodetest.PVRChannels("rgba", 8, 8, 8, 8), 1, nil, nil),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("%s = %v, want ErrUnsupported", name, err)
		}
	}
	for name, file := range map[string][]byte{
		"a KTX 1 cut short":          ktx1[:len(ktx1)-1],
		"a KTX 2 cut short":          ktx2[:len(ktx2)-3],
		"a KTX 2 of a level past it": imagedecodetest.KTX2(5, 3, 147, 0, nil),
		"a PVR cut short":            pvr[:len(pvr)-1],
		"a PVR header cut short":     pvr[:40],
		"a PVRTC texture of 24x8":    imagedecodetest.PVR(24, 8, 3, 0, nil, make([]byte, 96)),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
}

func FuzzKTXAndPVR(f *testing.F) {
	block := []byte{0x82, 0x41, 0x23, 0x4f, 0x9a, 0xbc, 0xde, 0xf0}
	f.Add(imagedecodetest.KTX1(8, 8, 0, 0, 0x9274, nil, repeat(block, 4)))
	f.Add(imagedecodetest.KTX1(8, 8, 0x1401, 0x1908, 0x8058, nil, repeat(block, 32)))
	f.Add(imagedecodetest.KTX2(8, 8, 147, imagedecodetest.KTX2Zstd, repeat(block, 4)))
	f.Add(imagedecodetest.KTX2(8, 8, 151, imagedecodetest.KTX2Zlib, repeat(block, 8)))
	f.Add(imagedecodetest.PVR(8, 8, 22, 0, nil, repeat(block, 4)))
	f.Add(imagedecodetest.PVR(8, 8, imagedecodetest.PVRChannels("rgba", 8, 8, 8, 8), 0, nil, repeat(block, 32)))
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
