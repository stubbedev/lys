package confined_test

import (
	"encoding/binary"
	"errors"
	"image/color"
	"math"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// repeat is n copies of texel.
func repeat(texel []byte, n int) []byte {
	var out []byte
	for range n {
		out = append(out, texel...)
	}
	return out
}

// A DirectDraw Surface shows its largest level in the format its header
// names: texels under masks (colour, luminance, alpha alone), DXGI
// formats of bytes, packed bits and light (tone mapped, a middle grey
// whatever its level), and blocks, over sizes that are not whole
// blocks.
func TestADirectDrawSurfaceShowsItsFormat(t *testing.T) {
	le := binary.LittleEndian
	half := func(v float32) []byte {
		b := math.Float32bits(v)
		return le.AppendUint16(nil, uint16(b>>16&0x8000|(b>>23&0xff-112)<<10|b>>13&0x3ff))
	}
	bc7 := imagedecodetest.NewBitBlock(16).Put(7, 1<<6)
	for _, v := range []int{127, 127, 0, 0, 0, 0, 127, 127} {
		bc7.Put(7, v)
	}
	bc7.Put(1, 1).Put(1, 1)
	r11g11b10 := le.AppendUint32(nil, 15<<6|uint32(14<<6)<<11|uint32(13<<5)<<22)
	for _, c := range []struct {
		name     string
		format   imagedecodetest.DDSFormat
		texel    []byte
		perTexel bool
		want     color.NRGBA
	}{
		{"B8G8R8A8 by masks", imagedecodetest.DDSFormat{Flags: 0x41, Bits: 32, Masks: [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}}, []byte{30, 20, 10, 128}, true, color.NRGBA{10, 20, 30, 128}},
		{"R5G6B5 by masks", imagedecodetest.DDSFormat{Flags: 0x40, Bits: 16, Masks: [4]uint32{0xf800, 0x7e0, 0x1f}}, le.AppendUint16(nil, 0x07e0), true, color.NRGBA{0, 255, 0, 255}},
		{"A8L8 by masks", imagedecodetest.DDSFormat{Flags: 0x20001, Bits: 16, Masks: [4]uint32{0xff, 0, 0, 0xff00}}, []byte{90, 200}, true, color.NRGBA{90, 90, 90, 200}},
		{"A8 alone", imagedecodetest.DDSFormat{Flags: 0x2, Bits: 8, Masks: [4]uint32{0, 0, 0, 0xff}}, []byte{77}, true, color.NRGBA{77, 77, 77, 255}},
		{"R8G8B8A8", imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 28}, []byte{1, 2, 3, 4}, true, color.NRGBA{1, 2, 3, 4}},
		{"R10G10B10A2", imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 24}, le.AppendUint32(nil, 1023|3<<30), true, color.NRGBA{255, 0, 0, 255}},
		{"R16G16B16A16 float", imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 10}, append(append(append(half(3), half(3)...), half(3)...), half(1)...), true, color.NRGBA{109, 109, 109, 255}},
		{"R32 float", imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 41}, le.AppendUint32(nil, math.Float32bits(0.25)), true, color.NRGBA{220, 0, 0, 255}},
		{"legacy A16B16G16R16F", imagedecodetest.DDSFormat{FourCC: "\x71\x00\x00\x00"}, append(append(append(half(8), half(8)...), half(8)...), half(1)...), true, color.NRGBA{109, 109, 109, 255}},
		{"R11G11B10 float", imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 26}, r11g11b10, true, color.NRGBA{}},
		{"BC7", imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 98}, bc7.Bytes(), false, color.NRGBA{255, 1, 1, 255}},
		{"DXT1", imagedecodetest.DDSFormat{FourCC: "DXT1"}, []byte{0, 0xf8, 0, 0xf8, 0, 0, 0, 0}, false, color.NRGBA{255, 0, 0, 255}},
	} {
		n := 5 * 3
		if !c.perTexel {
			n = 2
		}
		got, err := confined.Decode(imagedecodetest.DDS(5, 3, c.format, repeat(c.texel, n)), 1<<20)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got.Bounds().Dx() != 5 || got.Bounds().Dy() != 3 {
			t.Errorf("%s is %v, want 5x3", c.name, got.Bounds())
			continue
		}
		px := color.NRGBAModel.Convert(got.At(4, 2)).(color.NRGBA)
		if c.want == (color.NRGBA{}) {
			if px.R <= px.G || px.G <= px.B {
				t.Errorf("%s shows %v, want red over green over blue", c.name, px)
			}
			continue
		}
		if px != c.want {
			t.Errorf("%s shows %v, want %v", c.name, px, c.want)
		}
	}
}

// A surface past the pixels allowed is too large; one of a format it
// does not show (an unknown DXGI format or four-character code, YUV) is
// unsupported; one of a damaged header, an odd texel size or too few
// bytes is damaged.
func TestABrokenDirectDrawSurfaceFails(t *testing.T) {
	rgba := imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 28}
	whole := imagedecodetest.DDS(4, 4, rgba, make([]byte, 64))
	if _, err := confined.Decode(whole, 15); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a surface past the pixels allowed = %v, want ErrTooLarge", err)
	}
	for name, file := range map[string][]byte{
		"DXGI format 200": imagedecodetest.DDS(4, 4, imagedecodetest.DDSFormat{FourCC: "DX10", DXGI: 200}, make([]byte, 64)),
		"the code ETC1":   imagedecodetest.DDS(4, 4, imagedecodetest.DDSFormat{FourCC: "ETC1"}, make([]byte, 64)),
		"a YUV surface":   imagedecodetest.DDS(4, 4, imagedecodetest.DDSFormat{Flags: 0x200, Bits: 16}, make([]byte, 64)),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("%s = %v, want ErrUnsupported", name, err)
		}
	}
	for name, file := range map[string][]byte{
		"texels cut short":     whole[:len(whole)-1],
		"blocks cut short":     imagedecodetest.DDS(8, 8, imagedecodetest.DDSFormat{FourCC: "DXT5"}, make([]byte, 63)),
		"a header of no size":  append([]byte("DDS "), make([]byte, 124)...),
		"texels of 12 bits":    imagedecodetest.DDS(4, 4, imagedecodetest.DDSFormat{Flags: 0x40, Bits: 12}, make([]byte, 64)),
		"a format of no flags": imagedecodetest.DDS(4, 4, imagedecodetest.DDSFormat{}, make([]byte, 64)),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
}

func FuzzDDS(f *testing.F) {
	for _, format := range []imagedecodetest.DDSFormat{
		{FourCC: "DXT1"},
		{FourCC: "DXT5"},
		{FourCC: "ATI2"},
		{FourCC: "DX10", DXGI: 98},
		{FourCC: "DX10", DXGI: 95},
		{FourCC: "DX10", DXGI: 10},
		{Flags: 0x41, Bits: 32, Masks: [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}},
	} {
		f.Add(imagedecodetest.DDS(8, 8, format, repeat([]byte{0x5a, 0x13, 0xc7, 0x91, 0x02, 0xee, 0x40, 0x7f}, 32)))
	}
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
