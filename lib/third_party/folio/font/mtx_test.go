package font

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// ahuffWriter writes symbols through an adaptive Huffman tree, as the
// MTX submission's encoder does (appendix C, MTX_AHUFF_WriteSymbol).
type ahuffWriter struct {
	t   *ahuff
	out *bitWriter
}

// bitWriter writes bits, most significant first.
type bitWriter struct {
	b     []byte
	cur   byte
	count int
}

func (w *bitWriter) bit(on bool) {
	w.cur <<= 1
	if on {
		w.cur |= 1
	}
	if w.count++; w.count == 8 {
		w.b, w.cur, w.count = append(w.b, w.cur), 0, 0
	}
}

func (w *bitWriter) value(v, n int) {
	for i := n - 1; i >= 0; i-- {
		w.bit(v>>i&1 != 0)
	}
}

func (w *bitWriter) bytes() []byte {
	if w.count > 0 {
		return append(w.b, w.cur<<(8-w.count))
	}
	return w.b
}

func (a ahuffWriter) write(symbol int) {
	var path []bool
	for n := a.t.index[symbol]; n != 1; n = a.t.tree[n].up {
		up := a.t.tree[n].up
		path = append(path, a.t.tree[up].right == n)
	}
	for i := len(path) - 1; i >= 0; i-- {
		a.out.bit(path[i])
	}
	a.t.update(a.t.index[symbol])
}

// lzcompEncode compresses data as an LZCOMP block without run-length
// encoding: a copy item for each run of at least four bytes found again
// within 4096 bytes back, a one-byte copy where the byte two, four or
// six back is the same, and a literal for any other byte.
func lzcompEncode(data []byte) []byte {
	w := &bitWriter{}
	w.bit(false)
	dist, length := ahuffWriter{newAhuff(nil, 8), w}, ahuffWriter{newAhuff(nil, 8), w}
	w.value(len(data), 24)
	ranges := 1
	for 1<<(3*ranges) < len(data) {
		ranges++
	}
	dup2 := 256 + 8*ranges
	sym := ahuffWriter{newAhuff(nil, dup2+3), w}
	buf := append(append([]byte(nil), mtxPreload...), data...)
	for pos := len(mtxPreload); pos < len(buf); {
		bestLen, bestStart := 0, 0
		for s := max(len(mtxPreload), pos-4096); s < pos; s++ {
			n := 0
			for pos+n < len(buf) && s+n < pos && buf[s+n] == buf[pos+n] {
				n++
			}
			if n > bestLen {
				bestLen, bestStart = n, s
			}
		}
		if bestLen >= 4 {
			d := pos - bestStart - bestLen + 1
			value := bestLen - 2
			if d >= 512 {
				value--
			}
			numRanges := 1
			for 1<<(3*numRanges) < d {
				numRanges++
			}
			bitsUsed := 1
			for value>>bitsUsed != 0 {
				bitsUsed++
			}
			i := 2
			for bitsUsed > i {
				i += 2
			}
			chunks := []int{}
			for k := i - 2; k >= 0; k -= 2 {
				chunks = append(chunks, value>>k&3)
			}
			for k, c := range chunks {
				if k < len(chunks)-1 {
					c |= 4
				}
				if k == 0 {
					sym.write(256 + c + 8*(numRanges-1))
				} else {
					length.write(c)
				}
			}
			for k := numRanges - 1; k >= 0; k-- {
				dist.write((d - 1) >> (3 * k) & 7)
			}
			pos += bestLen
			continue
		}
		switch b := buf[pos]; {
		case b == buf[pos-2]:
			sym.write(dup2)
		case b == buf[pos-4]:
			sym.write(dup2 + 1)
		case b == buf[pos-6]:
			sym.write(dup2 + 2)
		default:
			sym.write(int(b))
		}
		pos++
	}
	return w.bytes()
}

// ttfTables are an sfnt's tables by tag, and their tags in order.
func ttfTables(t *testing.T, b []byte) (map[string][]byte, []string) {
	t.Helper()
	out := map[string][]byte{}
	var order []string
	for i := range be16(b, 4) {
		e := 12 + 16*i
		tag := string(b[e : e+4])
		off, size := int(binary.BigEndian.Uint32(b[e+8:])), int(binary.BigEndian.Uint32(b[e+12:]))
		out[tag], order = b[off:off+size], append(order, tag)
	}
	return out, order
}

// ctfOf is the Compact Table Format block of a TrueType font: its glyphs
// as CTF records (each point a five-byte triplet, every other simple
// glyph its own bounding box), its glyph index emptied, its control
// values as deltas.
func ctfOf(t *testing.T, ttf []byte) []byte {
	t.Helper()
	tables, order := ttfTables(t, ttf)
	head, maxp := tables["head"], tables["maxp"]
	long := be16(head, 50) != 0
	at := func(i int) int {
		if long {
			return int(binary.BigEndian.Uint32(tables["loca"][4*i:]))
		}
		return 2 * be16(tables["loca"], 2*i)
	}
	var glyf []byte
	u255 := func(v int) {
		switch {
		case v < 253:
			glyf = append(glyf, byte(v))
		default:
			glyf = append(glyf, 253)
			glyf = binary.BigEndian.AppendUint16(glyf, uint16(v))
		}
	}
	for i := range be16(maxp, 4) {
		g := tables["glyf"][at(i):at(i+1)]
		if len(g) == 0 {
			glyf = binary.BigEndian.AppendUint16(glyf, 0)
			continue
		}
		n := be16s(g, 0)
		if n < 0 {
			r := &woff2Buf{b: g, pos: 10}
			size, instructions := woff2Composite(r)
			glyf = append(glyf, g[:10]...)
			glyf = append(glyf, g[10:10+size]...)
			if instructions {
				u255(0)
				u255(0)
			}
			continue
		}
		if i%2 == 0 {
			glyf = binary.BigEndian.AppendUint16(glyf, 0x7FFF)
			glyf = binary.BigEndian.AppendUint16(glyf, uint16(n))
			glyf = append(glyf, g[2:10]...)
		} else {
			glyf = binary.BigEndian.AppendUint16(glyf, uint16(n))
		}
		ends := make([]int, n)
		for j := range n {
			ends[j] = be16(g, 10+2*j)
		}
		p := 10 + 2*n
		p += 2 + be16(g, p)
		total := ends[n-1] + 1
		flags := make([]byte, 0, total)
		for len(flags) < total {
			f := g[p]
			p++
			flags = append(flags, f)
			if f&8 != 0 {
				for range int(g[p]) {
					flags = append(flags, f)
				}
				p++
			}
		}
		coords := func(short, same byte) []int {
			out := make([]int, total)
			v := 0
			for k, f := range flags[:total] {
				switch {
				case f&short != 0:
					d := int(g[p])
					p++
					if f&same == 0 {
						d = -d
					}
					v += d
				case f&same == 0:
					v += be16s(g, p)
					p += 2
				}
				out[k] = v
			}
			return out
		}
		xs := coords(2, 0x10)
		ys := coords(4, 0x20)
		for j, e := range ends {
			if j == 0 {
				u255(e)
			} else {
				u255(e - ends[j-1])
			}
		}
		var trip []byte
		lx, ly := 0, 0
		for k := range total {
			dx, dy := xs[k]-lx, ys[k]-ly
			lx, ly = xs[k], ys[k]
			f := byte(124)
			if dx >= 0 {
				f |= 1
			}
			if dy >= 0 {
				f |= 2
			}
			if flags[k]&1 == 0 {
				f |= 0x80
			}
			glyf = append(glyf, f)
			trip = binary.BigEndian.AppendUint16(trip, uint16(max(dx, -dx)))
			trip = binary.BigEndian.AppendUint16(trip, uint16(max(dy, -dy)))
		}
		glyf = append(glyf, trip...)
		u255(0)
		u255(0)
	}
	var cvt []byte
	if c, ok := tables["cvt "]; ok {
		cvt = binary.BigEndian.AppendUint16(nil, uint16(len(c)/2))
		prev := int16(0)
		for k := 0; k+1 < len(c); k += 2 {
			v := int16(be16(c, k))
			cvt = append(cvt, 238)
			cvt = binary.BigEndian.AppendUint16(cvt, uint16(v-prev))
			prev = v
		}
	}
	var out []sfntTable
	for _, tag := range order {
		switch tag {
		case "glyf":
			out = append(out, sfntTable{tag: tag, data: glyf})
		case "loca":
			out = append(out, sfntTable{tag: tag})
		case "cvt ":
			out = append(out, sfntTable{tag: tag, data: cvt})
		default:
			out = append(out, sfntTable{tag: tag, data: tables[tag]})
		}
	}
	ctf, err := buildSFNT(binary.BigEndian.Uint32(ttf), out, maxMTXBytes)
	if err != nil {
		t.Fatal(err)
	}
	return ctf
}

// mtxOf is a MicroType Express font of the CTF block ctf, its glyph
// push data and instructions empty.
func mtxOf(ctf []byte) []byte {
	b1, b2, b3 := lzcompEncode(ctf), lzcompEncode(nil), lzcompEncode(nil)
	out := []byte{3, 0x7f, 0xff, 0xff}
	off2, off3 := 10+len(b1), 10+len(b1)+len(b2)
	out = append(out, byte(off2>>16), byte(off2>>8), byte(off2), byte(off3>>16), byte(off3>>8), byte(off3))
	return append(append(append(out, b1...), b2...), b3...)
}

// A MicroType Express font decompresses to the TrueType font it packs:
// every glyph's outline and advance as the font's own, its control
// values as they were; its LZCOMP blocks of literals, one-byte copies
// and copy items, near and past 512 bytes back, read as written.
func TestAMicroTypeExpressFontRebuildsItsFont(t *testing.T) {
	ttf, err := os.ReadFile("fallback/NotoSansHebrew-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	ctf := ctfOf(t, ttf)
	got, err := MTXFont(mtxOf(ctf))
	if err != nil {
		t.Fatal(err)
	}
	want, err := Parse(ttf)
	if err != nil {
		t.Fatal(err)
	}
	have, err := Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if have.NumGlyphs() != want.NumGlyphs() {
		t.Fatalf("the font has %d glyphs, want %d", have.NumGlyphs(), want.NumGlyphs())
	}
	for gid := range want.NumGlyphs() {
		a, b := want.GlyphPath(gid), have.GlyphPath(gid)
		if (a == nil) != (b == nil) || a != nil && (a.Len() != b.Len() || a.Bounds(raster.Identity) != b.Bounds(raster.Identity)) || want.Advance(gid) != have.Advance(gid) {
			t.Fatalf("glyph %d draws %v, want %v", gid, b, a)
		}
	}
	tables, _ := ttfTables(t, got)
	orig, _ := ttfTables(t, ttf)
	if c, ok := orig["cvt "]; ok && !bytes.Equal(tables["cvt "], c) {
		t.Error("the control values read back otherwise")
	}
	noise := make([]byte, 1300)
	seed := uint32(1)
	for i := range noise {
		seed = seed*1103515245 + 12345
		noise[i] = byte(seed >> 16)
	}
	far := append(append([]byte(nil), noise...), noise[:700]...)
	for _, data := range [][]byte{bytes.Repeat([]byte("abcdefgh"), 300), far, append(bytes.Repeat([]byte{7}, 700), []byte("tail of the block")...), {}} {
		block, err := lzcompDecode(lzcompEncode(data), true)
		if err != nil || !bytes.Equal(block, data) {
			t.Errorf("an LZCOMP block of %d bytes reads back as %d, %v", len(data), len(block), err)
		}
	}
}

// A block's run-length encoding reads back: an escape followed by 0 is
// itself, by a count and a byte that many of the byte.
func TestLZCOMPRunLengthsReadBack(t *testing.T) {
	got, err := runLengthDecode([]byte{0xEE, 'a', 0xEE, 0, 0xEE, 5, 'z', 'b'})
	if err != nil || string(got) != "a\xeezzzzzb" {
		t.Errorf("the run-length data reads %q, %v", got, err)
	}
	for _, bad := range [][]byte{{}, {0xEE, 'a', 0xEE}, {0xEE, 0xEE, 4}} {
		if got, err := runLengthDecode(bad); err == nil {
			t.Errorf("% x reads as %q, want an error", bad, got)
		}
	}
}

// A damaged MicroType Express font fails, never panics: a header of
// another version or blocks out of order, a block that ends early, a
// copy reaching before its history, a CTF directory past its block.
func TestADamagedMicroTypeExpressFontFails(t *testing.T) {
	good := mtxOf([]byte("not a font, but some bytes to compress and compress again"))
	cases := map[string][]byte{
		"short":      good[:5],
		"version":    append([]byte{9}, good[1:]...),
		"blocks":     append(append([]byte(nil), good[:4]...), append([]byte{0, 0, 0, 0, 0, 0}, good[10:]...)...),
		"truncated":  good[:12],
		"not a font": good,
	}
	for name, data := range cases {
		if _, err := MTXFont(data); err == nil {
			t.Errorf("%s reads as a font", name)
		}
	}
}

// A MicroType Express font, however damaged, reads or fails.
func FuzzMicroTypeExpress(f *testing.F) {
	ttf, err := os.ReadFile("fallback/NotoSansHebrew-Regular.ttf")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(mtxOf(ctfOf(&testing.T{}, ttf)))
	f.Add(mtxOf([]byte("some bytes")))
	f.Fuzz(func(t *testing.T, data []byte) {
		if out, err := MTXFont(data); err == nil {
			_, _ = Parse(out)
		}
	})
}
