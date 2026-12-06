package render

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

const monoStrikeFixture = "testdata/bitmap/mono-strike.otb"

type monoStrikeGlyph struct {
	char rune
	rows []string
}

var monoStrikeGlyphs = []monoStrikeGlyph{
	{'W', []string{
		"#.....#",
		"#.....#",
		"#.....#",
		"#..#..#",
		"#..#..#",
		"#.#.#.#",
		"#.#.#.#",
		"##...##",
		"#.....#",
	}},
	{'o', []string{
		".####.",
		"#....#",
		"#....#",
		"#....#",
		"#....#",
		".####.",
	}},
}

const (
	monoStrikeUpem    = 1200
	monoStrikePpem    = 12
	monoStrikeAdvance = 8
)

type sfntTable struct {
	tag  string
	data []byte
}

func be(parts ...any) []byte {
	var b bytes.Buffer
	for _, p := range parts {
		if err := binary.Write(&b, binary.BigEndian, p); err != nil {
			panic(err)
		}
	}
	return b.Bytes()
}

// monoStrikeFont is a bitmap-only font of one black-and-white strike
// (EBLC/EBDT, index format 1, image format 1), every glyph of
// monoStrikeGlyphs drawn in it: no outline, no color.
func monoStrikeFont() []byte {
	n := uint16(len(monoStrikeGlyphs) + 1)
	head := be(uint32(0x00010000), uint32(0x00010000), uint32(0), uint32(0x5F0F3CF5), uint16(0), uint16(monoStrikeUpem),
		uint64(0), uint64(0), int16(0), int16(-200), int16(1000), int16(1000), uint16(0), uint16(monoStrikePpem), int16(2), int16(0), int16(0))
	maxp := be(uint32(0x00005000), n)
	advance := uint16(monoStrikeAdvance * monoStrikeUpem / monoStrikePpem)
	hhea := be(uint32(0x00010000), int16(1000), int16(-200), int16(0), advance, int16(0), int16(0), int16(advance), int16(1), int16(0), int16(0),
		[4]int16{}, int16(0), n)
	var hmtx []byte
	for range n {
		hmtx = append(hmtx, be(advance, int16(0))...)
	}

	var segs []byte
	codes := make([]uint16, 0, len(monoStrikeGlyphs)+1)
	for _, g := range monoStrikeGlyphs {
		codes = append(codes, uint16(g.char))
	}
	codes = append(codes, 0xFFFF)
	segCount := uint16(len(codes))
	ends, starts, deltas, ranges := []byte{}, []byte{}, []byte{}, []byte{}
	for i, c := range codes {
		ends, starts = append(ends, be(c)...), append(starts, be(c)...)
		delta := uint16(1)
		if c != 0xFFFF {
			delta = uint16(i+1) - c
		}
		deltas, ranges = append(deltas, be(delta)...), append(ranges, be(uint16(0))...)
	}
	segs = slices.Concat(ends, be(uint16(0)), starts, deltas, ranges)
	format4 := slices.Concat(be(uint16(4), uint16(14+len(segs)), uint16(0), 2*segCount, uint16(2), uint16(0), 2*segCount-2), segs)
	cmap := slices.Concat(be(uint16(0), uint16(1), uint16(3), uint16(1), uint32(12)), format4)

	ebdt := be(uint32(0x00020000))
	offsets := []byte{}
	for _, g := range monoStrikeGlyphs {
		offsets = append(offsets, be(uint32(len(ebdt)-4))...)
		h, w := len(g.rows), len(g.rows[0])
		ebdt = append(ebdt, be(uint8(h), uint8(w), int8(1), int8(h), uint8(monoStrikeAdvance))...)
		for _, row := range g.rows {
			bits := make([]byte, (w+7)/8)
			for x, c := range row {
				if c == '#' {
					bits[x/8] |= 0x80 >> (x % 8)
				}
			}
			ebdt = append(ebdt, bits...)
		}
	}
	offsets = append(offsets, be(uint32(len(ebdt)-4))...)
	sub := slices.Concat(be(uint16(1), uint16(1), uint32(4)), offsets)
	array := be(uint16(1), n-1, uint32(8))
	line := be(int8(10), int8(-2), uint8(8), int8(1), int8(0), int8(0), int8(0), int8(0), int8(10), int8(-2), int8(0), int8(0))
	size := slices.Concat(be(uint32(8+48), uint32(len(array)+len(sub)), uint32(1), uint32(0)), line, line,
		be(uint16(1), n-1, uint8(monoStrikePpem), uint8(monoStrikePpem), uint8(1), int8(1)))
	eblc := slices.Concat(be(uint32(0x00020000), uint32(1)), size, array, sub)

	return sfnt([]sfntTable{{"EBDT", ebdt}, {"EBLC", eblc}, {"cmap", cmap}, {"head", head}, {"hhea", hhea}, {"hmtx", hmtx}, {"maxp", maxp}})
}

// sfnt is the font file of tables, sorted by tag.
func sfnt(tables []sfntTable) []byte {
	n := uint16(len(tables))
	out := be(uint32(0x00010000), n, uint16(16), uint16(0), uint16(0))
	at := len(out) + 16*len(tables)
	var body []byte
	for _, t := range tables {
		var sum uint32
		padded := append(slices.Clone(t.data), make([]byte, (4-len(t.data)%4)%4)...)
		for i := 0; i < len(padded); i += 4 {
			sum += binary.BigEndian.Uint32(padded[i:])
		}
		out = append(out, t.tag...)
		out = append(out, be(sum, uint32(at+len(body)), uint32(len(t.data)))...)
		body = append(body, padded...)
	}
	return append(out, body...)
}

// The mono-strike fixture is the file monoStrikeFont builds;
// UPDATE_GOLDEN=1 rewrites it.
func TestTheMonoStrikeFixtureIsCurrent(t *testing.T) {
	want := monoStrikeFont()
	if golden.Update() {
		if err := os.WriteFile(monoStrikeFixture, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(monoStrikeFixture)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from what monoStrikeFont builds; regenerate it with UPDATE_GOLDEN=1", monoStrikeFixture)
	}
}
