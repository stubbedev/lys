package confined

import (
	"encoding/hex"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// A BC1 block of four colours picks its endpoints and the thirds between
// them; one of three, the half between and transparent black.
func TestABC1BlockPicksItsColours(t *testing.T) {
	block := func(c0, c1 int) []byte {
		b := imagedecodetest.NewBitBlock(8).Put(16, c0).Put(16, c1)
		for t := range 16 {
			b.Put(2, t%4)
		}
		return b.Bytes()
	}
	var out [16][4]uint8
	decodeBC1(block(0xf800, 0x001f), punchThroughBlock, &out)
	for i, want := range [4][4]uint8{{255, 0, 0, 255}, {0, 0, 255, 255}, {170, 0, 85, 255}, {85, 0, 170, 255}} {
		if out[i] != want {
			t.Errorf("four colours: texel %d is %v, want %v", i, out[i], want)
		}
	}
	decodeBC1(block(0x001f, 0xf800), punchThroughBlock, &out)
	for i, want := range [4][4]uint8{{0, 0, 255, 255}, {255, 0, 0, 255}, {127, 0, 127, 255}, {0, 0, 0, 0}} {
		if out[i] != want {
			t.Errorf("three colours: texel %d is %v, want %v", i, out[i], want)
		}
	}
}

// A BC2 block's alpha is four bits a texel; a BC3 block's, a BC4 block
// of alpha.
func TestABC2AndBC3BlockCarryTheirAlpha(t *testing.T) {
	colour := imagedecodetest.NewBitBlock(8).Put(16, 0xffff).Put(16, 0xffff).Bytes()
	alpha := imagedecodetest.NewBitBlock(8)
	for t := range 16 {
		alpha.Put(4, t)
	}
	var out [16][4]uint8
	decodeBC2(append(alpha.Bytes(), colour...), &out)
	for i := range 16 {
		if want := uint8(i * 17); out[i] != [4]uint8{255, 255, 255, want} {
			t.Errorf("BC2 texel %d is %v, want alpha %d", i, out[i], want)
		}
	}
	bc4 := imagedecodetest.NewBitBlock(8).Put(8, 200).Put(8, 60)
	for t := range 16 {
		bc4.Put(3, t%8)
	}
	decodeBC3(append(bc4.Bytes(), colour...), &out)
	for i, want := range []uint8{200, 60, 180, 160, 140, 120, 100, 80} {
		if out[i][3] != want {
			t.Errorf("BC3 texel %d has alpha %d, want %d", i, out[i][3], want)
		}
	}
}

// A BC4 block whose first endpoint is not the greater steps in fifths
// and holds 0 and 1; a signed one -1 and 1.
func TestABC4BlockStepsBetweenItsEndpoints(t *testing.T) {
	b := imagedecodetest.NewBitBlock(8).Put(8, 50).Put(8, 100)
	for t := range 16 {
		b.Put(3, t%8)
	}
	var out [16]float32
	decodeBC4(b.Bytes(), unsignedChannel, &out)
	for i, want := range []int{50, 100, 60, 70, 80, 90, 0, 255} {
		if got := out[i] * 255; got < float32(want)-0.01 || got > float32(want)+0.01 {
			t.Errorf("texel %d is %v, want %d", i, got, want)
		}
	}
	decodeBC4(b.Bytes(), signedChannel, &out)
	if out[6] != -1 || out[7] != 1 {
		t.Errorf("a signed block's extremes are %v and %v, want -1 and 1", out[6], out[7])
	}
}

// BC7 blocks decode by their mode: mode 6's endpoints with their p-bits
// and the weights between; mode 4's alpha swapped into red by its
// rotation; mode 1's texels by their partition's subsets.
func TestABC7BlockDecodesByItsMode(t *testing.T) {
	mode6 := imagedecodetest.NewBitBlock(16).Put(7, 1<<6)
	for _, v := range []int{127, 0, 0, 127, 0, 0, 127, 127} {
		mode6.Put(7, v)
	}
	mode6.Put(1, 1).Put(1, 0).Put(3, 0).Put(4, 15).Put(4, 8)
	var out [16][4]uint8
	decodeBC7(mode6.Bytes(), &out)
	for i, want := range [3][4]uint8{{255, 1, 1, 255}, {0, 254, 0, 254}, {120, 135, 0, 254}} {
		if out[i] != want {
			t.Errorf("mode 6 texel %d is %v, want %v", i, out[i], want)
		}
	}
	mode4 := imagedecodetest.NewBitBlock(16).Put(5, 1<<4).Put(2, 1).Put(1, 0)
	mode4.Put(5, 31).Put(5, 0).Put(5, 0).Put(5, 0).Put(5, 0).Put(5, 0).Put(6, 0).Put(6, 0)
	decodeBC7(mode4.Bytes(), &out)
	if out[5] != [4]uint8{0, 0, 0, 255} {
		t.Errorf("mode 4 rotated texel is %v, want red and alpha swapped to 0,0,0,255", out[5])
	}
	mode1 := imagedecodetest.NewBitBlock(16).Put(2, 2).Put(6, 0)
	for _, v := range []int{63, 63, 0, 0, 0, 0, 0, 0, 0, 0, 63, 63} {
		mode1.Put(6, v)
	}
	mode1.Put(1, 1).Put(1, 1)
	decodeBC7(mode1.Bytes(), &out)
	for i := range 16 {
		want := [4]uint8{255, 2, 2, 255}
		if i%4 >= 2 {
			want = [4]uint8{2, 2, 255, 255}
		}
		if out[i] != want {
			t.Errorf("mode 1 texel %d is %v, want %v", i, out[i], want)
		}
	}
	decodeBC7(make([]byte, 16), &out)
	if out[3] != ([4]uint8{}) {
		t.Errorf("the reserved mode decodes to %v, want transparent black", out[3])
	}
}

// A BC6H block of mode 3 (two 10-bit endpoints, four-bit indices) holds
// black, the greatest half and the weights between.
func TestABC6HBlockHoldsItsLight(t *testing.T) {
	b := imagedecodetest.NewBitBlock(16).Put(5, 3)
	for _, v := range []int{0, 0, 0, 1023, 1023, 1023} {
		b.Put(10, v)
	}
	b.Put(3, 0).Put(4, 15).Put(4, 8)
	var out [16][3]float32
	decodeBC6(b.Bytes(), unsignedChannel, &out)
	for i, want := range []float32{0, 65504, 2.935546875} {
		if out[i][0] != want || out[i][1] != want || out[i][2] != want {
			t.Errorf("texel %d is %v, want %v", i, out[i], want)
		}
	}
}

// An ETC2 block decodes by its mode, as Mesa decodes it: ETC1's
// individual and differential modes, the T, H and planar modes an
// overflowing differential red, green or blue selects, punch-through
// alpha's transparent texels, and EAC alpha with its colour.
func TestAnETC2BlockDecodesByItsMode(t *testing.T) {
	for _, c := range []struct {
		name  string
		f     blockFormat
		block string
		want  [4][4]uint8
	}{
		{"individual", formatETC2, "8f402c2812345678", [4][4]uint8{{141, 73, 39, 255}, {119, 51, 17, 255}, {255, 29, 233, 255}, {255, 9, 213, 255}}},
		{"differential", formatETC2, "8241234f9abcdef0", [4][4]uint8{{141, 75, 42, 255}, {103, 37, 4, 255}, {190, 116, 99, 255}, {106, 32, 15, 255}}},
		{"T", formatETC2, "048c3ca2f00f33cc", [4][4]uint8{{51, 204, 170, 255}, {0, 136, 204, 255}, {0, 136, 204, 255}, {51, 204, 170, 255}}},
		{"H", formatETC2, "40045db60ff05aa5", [4][4]uint8{{113, 0, 0, 255}, {164, 164, 79, 255}, {210, 210, 125, 255}, {159, 23, 23, 255}}},
		{"planar", formatETC2, "4040045fa34ce196", [4][4]uint8{{130, 64, 0, 255}, {152, 76, 64, 255}, {174, 88, 128, 255}, {196, 99, 191, 255}}},
		{"punch-through", formatETC2A1, "8241234d00ff0ff0", [4][4]uint8{{0, 0, 0, 0}, {103, 37, 4, 255}, {190, 116, 99, 255}, {148, 74, 57, 255}}},
		{"EAC alpha", formatETC2EAC, "80374924924924928241234f00000000", [4][4]uint8{{141, 75, 42, 104}, {141, 75, 42, 104}, {161, 87, 70, 104}, {161, 87, 70, 104}}},
	} {
		block, err := hex.DecodeString(c.block)
		if err != nil {
			t.Fatal(err)
		}
		var out [16][4]float32
		c.f.decode(block, &out)
		for i, texel := range []int{0, 5, 10, 15} {
			var got [4]uint8
			for k, v := range out[texel] {
				got[k] = unitByte(v)
			}
			if got != c.want[i] {
				t.Errorf("%s texel %d is %v, want %v", c.name, texel, got, c.want[i])
			}
		}
	}
}

// An EAC block of 11 bits decodes as Mesa decodes it, unsigned or
// signed.
func TestAnEACBlockDecodesItsChannel(t *testing.T) {
	for _, c := range []struct {
		name  string
		block string
		sign  channelSign
		want  [4]float32
	}{
		{"unsigned", "8037053977bb1fee", unsignedChannel, [4]float32{0.467018, 0.549096, 0.584268, 0.584268}},
		{"signed", "902a053977bb1fee", signedChannel, [4]float32{-0.907163, -0.828944, -0.766381, -0.766381}},
	} {
		block, err := hex.DecodeString(c.block)
		if err != nil {
			t.Fatal(err)
		}
		var out [16]float32
		decodeEAC(block, eac11Of(c.sign), &out)
		for i, texel := range []int{0, 5, 10, 15} {
			if d := out[texel] - c.want[i]; d > 1e-4 || d < -1e-4 {
				t.Errorf("%s texel %d is %v, want %v", c.name, texel, out[texel], c.want[i])
			}
		}
	}
}
