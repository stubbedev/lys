package vc1

import (
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// The pictures of these tests are of one colour each, written code by code
// so that their samples follow from the standard alone.

const (
	flatWidth  = 48
	flatHeight = 32
	flatMBs    = flatWidth / mbSize * flatHeight / mbSize
	// flatQuant is PQINDEX 4 and HALFQP 0: a DC step of 8.
	flatQuant = "00100 0"
	// flatSets picks the first coding sets and DC tables.
	flatSets = "0 0 0"
)

// flatIntra writes macroblocks whose DC coefficients are 8*luma and
// 8*chroma more than the first is predicted to have: 1024 in the Main
// profile, and in the Advanced one none, 128 being added to its samples. A
// coefficient of 64k makes samples of 9k.
func flatIntra(w *bitWriter, luma, chroma int) {
	for mb := range flatMBs {
		w.code(cbpcyI[0])
		w.flags("0")
		for b, diff := range [blocksPerMB]int{luma, 0, 0, 0, chroma, chroma} {
			table := dcDiff[b/lumaBlocks]
			if mb != 0 || diff == 0 {
				w.code(table[0])
				continue
			}
			w.code(table[abs(diff)])
			if diff < 0 {
				w.flags("1")
			} else {
				w.flags("0")
			}
		}
	}
}

// skipAll is a SKIPMB plane of ones: inverted, and no row coded.
const skipAll = "1 010 00"

// rawPlane is a plane whose bits are in the macroblocks.
const rawPlane = "0 0000"

func requireColour(t *testing.T, what string, p *yuv.Picture, luma, chroma uint8) {
	t.Helper()
	if p.Width != flatWidth || p.Height != flatHeight {
		t.Fatalf("%s: a %dx%d picture", what, p.Width, p.Height)
	}
	for _, c := range []struct {
		name           string
		pix            []uint8
		stride, across int
		down           int
		want           uint8
	}{
		{"Y", p.Y, p.StrideY, flatWidth, flatHeight, luma},
		{"Cb", p.Cb, p.StrideC, flatWidth / 2, flatHeight / 2, chroma},
		{"Cr", p.Cr, p.StrideC, flatWidth / 2, flatHeight / 2, chroma},
	} {
		for y := range c.down {
			for x, v := range c.pix[y*c.stride:][:c.across] {
				if v != c.want {
					t.Fatalf("%s: %s at (%d, %d) is %d, want %d", what, c.name, x, y, v, c.want)
				}
			}
		}
	}
}

func TestRangeReduction(t *testing.T) {
	const config = "0100 00000000 0 0 0 1 0 0 00 0 0 0 0 1 000 11 0 1"
	intra := func(reduced string, luma int) []byte {
		var w bitWriter
		w.flags("00" + reduced + "0 0000000" + flatQuant + flatSets)
		flatIntra(&w, luma, 0)
		return w.b
	}
	skipped := func(reduced string) []byte {
		var w bitWriter
		w.flags("00" + reduced + "1" + flatQuant + "1" + skipAll + "00 00 0 0")
		return w.b
	}
	d, err := NewDecoder(fourcc.WMV3, headerBits(config), flatWidth, flatHeight)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		what         string
		packet       []byte
		luma, chroma uint8
	}{
		{"I", intra("0", 8), 153, 144},
		{"I, darker", intra("0", -16), 126, 144},
		{"I, reduced", intra("1", 8), 178, 160},
		{"P, reduced as its reference", skipped("1"), 178, 160},
		{"P of a reduced reference", skipped("0"), 178, 160},
		{"I", intra("0", 8), 153, 144},
		{"P, reduced, of a reference that is not", skipped("1"), 152, 144},
		{"P, reduced again", skipped("1"), 152, 144},
		{"P of the reduced one", skipped("0"), 152, 144},
	} {
		pics, err := d.Decode(step.packet, 0)
		if err != nil || len(pics) != 1 {
			t.Fatalf("%s: %d pictures, %v", step.what, len(pics), err)
		}
		requireColour(t, step.what, pics[0], step.luma, step.chroma)
	}
}

func TestRangeMapping(t *testing.T) {
	for _, c := range []struct {
		what, maps   string
		luma, chroma uint8
	}{
		{"none", "0 0", 146, 110},
		{"luma by 16/8", "1 111 0", 164, 110},
		{"chroma by 9/8", "0 1 000", 146, 108},
		{"both", "1 000 1 111", 148, 92},
	} {
		var sequence, entry, picture bitWriter
		sequence.flags("11 001 01 000 00000 0 000000010111 000000001111 0 0 0 0 1 0 0 0")
		entry.flags("1 1 0 0 0 0 0 00 0 0 11 0" + c.maps)
		picture.flags("110 0" + flatQuant + rawPlane + flatSets)
		flatIntra(&picture, 16, -16)
		config := append(startCode(unitSequence, sequence.b, sequence.n), startCode(unitEntry, entry.b, entry.n)...)
		d, err := NewDecoder(fourcc.WVC1, config, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Decode(startCode(unitFrame, picture.b, picture.n), 0); err != nil {
			t.Fatal(err)
		}
		pics := d.Flush()
		if len(pics) != 1 {
			t.Fatalf("%s: %d pictures", c.what, len(pics))
		}
		requireColour(t, c.what, pics[0], c.luma, c.chroma)
	}
}
