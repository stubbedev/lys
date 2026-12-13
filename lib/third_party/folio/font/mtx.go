package font

import (
	"encoding/binary"
	"fmt"
)

// The limits a MicroType Express font is read within: the bytes a
// block decompresses to, and the length bits of a copy item.
const (
	maxMTXBytes      = 1 << 26
	maxMTXLengthBits = 24
)

// mtxPreload is the history a block's copy items may reach back into
// before its first byte: each pair of a byte under 32 and one under 96,
// then each byte four times (W3C MTX submission, appendix C,
// InitializeModel).
var mtxPreload = func() []byte {
	out := make([]byte, 0, 2*32*96+4*256)
	for k := range 32 {
		for j := range 96 {
			out = append(out, byte(k), byte(j))
		}
	}
	for j := range 256 {
		out = append(out, byte(j), byte(j), byte(j), byte(j))
	}
	return out
}()

// MTXFont is the TrueType font a MicroType Express font (W3C member
// submission SUBM-MTX-20080305) packs, as an Embedded OpenType font's
// compressed font data holds it: its first block decompressed (LZCOMP)
// and its Compact Table Format tables rebuilt, the glyphs from their
// triplets, the glyph index anew and the control values from their
// deltas. Its glyphs' hinting instructions, kept in its second and third
// blocks, and its hdmx and VDMX tables, which only hinting rasterizers
// read, are left out.
func MTXFont(data []byte) ([]byte, error) {
	if len(data) < 10 {
		return nil, fmt.Errorf("%w: %d bytes of MicroType Express", ErrInvalid, len(data))
	}
	version := int(data[0])
	off2 := int(data[4])<<16 | int(data[5])<<8 | int(data[6])
	off3 := int(data[7])<<16 | int(data[8])<<8 | int(data[9])
	if version < 1 || version > 3 || off2 < 10 || off3 < off2 || off3 > len(data) {
		return nil, fmt.Errorf("%w: a MicroType Express header of version %d, blocks at %d and %d of %d bytes", ErrInvalid, version, off2, off3, len(data))
	}
	ctf, err := lzcompDecode(data[10:off2], version != 1)
	if err != nil {
		return nil, err
	}
	return ctfFont(ctf)
}

// mtxBits reads the bits of an LZCOMP stream, most significant first.
type mtxBits struct {
	b     []byte
	pos   int
	buf   uint
	count int
	bad   bool
}

func (r *mtxBits) bit() bool {
	if r.count == 0 {
		if r.pos >= len(r.b) {
			r.bad = true
			return false
		}
		r.buf, r.count = uint(r.b[r.pos]), 8
		r.pos++
	}
	r.count--
	return r.buf>>r.count&1 != 0
}

func (r *mtxBits) value(n int) int {
	v := 0
	for range n {
		v <<= 1
		if r.bit() {
			v |= 1
		}
	}
	return v
}

// ahuffNode is a node of an adaptive Huffman tree: its parent and
// children, its symbol (below 0 for an inner node) and its weight.
type ahuffNode struct {
	up, left, right, code int
	weight                int
}

// ahuff is an adaptive Huffman tree of symbols from 0 to its range
// less one (W3C MTX submission, appendix C, AHUFF), reading from bits.
type ahuff struct {
	tree  []ahuffNode
	index []int
	bits  *mtxBits
}

// newAhuff is the tree of n symbols, weighted to start as LZCOMP's
// trees start: a symbol tree's (of 256 to 512 symbols) favouring its
// first two copy items and its one-byte copies, any other's each
// symbol seen twice.
func newAhuff(bits *mtxBits, n int) *ahuff {
	t := &ahuff{tree: make([]ahuffNode, 2*n), index: make([]int, n), bits: bits}
	for i := 2; i < 2*n; i++ {
		t.tree[i].up, t.tree[i].weight = i/2, 1
	}
	for i := 1; i < n; i++ {
		t.tree[i].left, t.tree[i].right = 2*i, 2*i+1
	}
	for i := range n {
		t.tree[i].code = -1
		t.tree[n+i] = ahuffNode{up: t.tree[n+i].up, code: i, left: -1, right: -1, weight: 1}
		t.index[i] = n + i
	}
	t.weigh(1)
	if n > 256 && n < 512 {
		t.update(t.index[256])
		t.update(t.index[257])
		for range 12 {
			t.update(t.index[n-3])
		}
		for range 6 {
			t.update(t.index[n-2])
		}
		return t
	}
	for range 2 {
		for i := range n {
			t.update(t.index[i])
		}
	}
	return t
}

// weigh sets each inner node's weight to its children's, from node a.
func (t *ahuff) weigh(a int) int {
	if t.tree[a].code < 0 {
		t.tree[a].weight = t.weigh(t.tree[a].left) + t.weigh(t.tree[a].right)
	}
	return t.tree[a].weight
}

// swap swaps nodes a and b, keeping their places under their parents.
func (t *ahuff) swap(a, b int) {
	upa, upb := t.tree[a].up, t.tree[b].up
	t.tree[a], t.tree[b] = t.tree[b], t.tree[a]
	t.tree[a].up, t.tree[b].up = upa, upb
	for _, n := range [2]int{a, b} {
		if code := t.tree[n].code; code < 0 {
			t.tree[t.tree[n].left].up = n
			t.tree[t.tree[n].right].up = n
		} else {
			t.index[code] = n
		}
	}
}

// update adds one to the weight of node a and its parents, swapping a
// node past those of its weight to keep the tree's sibling property.
func (t *ahuff) update(a int) {
	for a != 1 {
		w := t.tree[a].weight
		if b := a - 1; t.tree[b].weight == w {
			for t.tree[b].weight == w {
				b--
			}
			if b++; b > 1 {
				t.swap(a, b)
				a = b
			}
		}
		t.tree[a].weight = w + 1
		a = t.tree[a].up
	}
	t.tree[1].weight++
}

// read is the next symbol.
func (t *ahuff) read() int {
	a := 1
	for t.tree[a].code < 0 {
		if t.bits.bit() {
			a = t.tree[a].right
		} else {
			a = t.tree[a].left
		}
		if t.bits.bad {
			return -1
		}
	}
	code := t.tree[a].code
	t.update(a)
	return code
}

// lzcompDecode decompresses an LZCOMP block (W3C MTX submission, 3.3):
// its symbols literal bytes, one-byte copies from two, four or six
// back, and copy items of a length and a distance; then, where its
// first bit says, undoes its run-length encoding.
func lzcompDecode(in []byte, runLengthBit bool) ([]byte, error) {
	fail := func(f string, a ...any) ([]byte, error) {
		return nil, fmt.Errorf("%w: LZCOMP "+f, append([]any{ErrInvalid}, a...)...)
	}
	r := &mtxBits{b: in}
	runLength := runLengthBit && r.bit()
	dist, length := newAhuff(r, 8), newAhuff(r, 8)
	outLen := r.value(24)
	ranges := 1
	for 1+(1<<(3*ranges))-1 < outLen {
		ranges++
	}
	dup2 := 256 + 8*ranges
	sym := newAhuff(r, dup2+3)
	if r.bad {
		return fail("header ends early")
	}
	buf := make([]byte, len(mtxPreload), len(mtxPreload)+outLen)
	copy(buf, mtxPreload)
	for len(buf)-len(mtxPreload) < outLen {
		s := sym.read()
		switch {
		case s < 0:
			return fail("stream ends after %d of %d bytes", len(buf)-len(mtxPreload), outLen)
		case s < 256:
			buf = append(buf, byte(s))
		case s >= dup2:
			buf = append(buf, buf[len(buf)-2*(s-dup2+1)])
		default:
			bits := s - 256
			numRanges := bits/8 + 1
			if numRanges > ranges {
				return fail("a copy of %d distance ranges in %d", numRanges, ranges)
			}
			n, done := 0, false
			for k := 0; !done; k++ {
				if k > 0 {
					if bits = length.read(); bits < 0 {
						return fail("copy length ends early")
					}
				} else {
					bits %= 8
				}
				if 2*k > maxMTXLengthBits {
					return fail("a copy length of more than %d bits", maxMTXLengthBits)
				}
				done = bits&4 == 0
				n = n<<2 | bits&3
			}
			n += 2
			d := 0
			for range numRanges {
				v := dist.read()
				if v < 0 {
					return fail("copy distance ends early")
				}
				d = d<<3 | v
			}
			d++
			if d >= 512 {
				n++
			}
			start := len(buf) - d - n + 1
			if start < 0 || len(buf)-len(mtxPreload)+n > outLen {
				return fail("a copy of %d bytes from %d back at %d", n, d, len(buf))
			}
			for j := range n {
				buf = append(buf, buf[start+j])
			}
		}
	}
	out := buf[len(mtxPreload):]
	if !runLength {
		return out, nil
	}
	return runLengthDecode(out)
}

// runLengthDecode undoes LZCOMP's run-length encoding: its first byte
// the escape, which followed by 0 stands for itself and by a count and
// a byte for that byte that many times.
func runLengthDecode(in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("%w: run-length data without its escape", ErrInvalid)
	}
	escape := in[0]
	out := make([]byte, 0, len(in))
	for i := 1; i < len(in); i++ {
		if in[i] != escape {
			out = append(out, in[i])
			continue
		}
		if i+1 >= len(in) {
			return nil, fmt.Errorf("%w: run-length data ends after its escape", ErrInvalid)
		}
		count := int(in[i+1])
		if count == 0 {
			out = append(out, escape)
			i++
			continue
		}
		if i+2 >= len(in) {
			return nil, fmt.Errorf("%w: run-length data ends in a run", ErrInvalid)
		}
		if len(out)+count > maxMTXBytes {
			return nil, fmt.Errorf("%w: run-length data past %d bytes", ErrInvalid, maxMTXBytes)
		}
		for range count {
			out = append(out, in[i+2])
		}
		i += 2
	}
	return out, nil
}

// ctfFont rebuilds a TrueType font from its Compact Table Format tables
// (W3C MTX submission, 4 and 5): its glyphs from their CTF records, its
// glyph index (long offsets, as its head is set to say) from them, its
// control values from their deltas, its hdmx and VDMX left out, and the
// rest as they are.
func ctfFont(ctf []byte) ([]byte, error) {
	if len(ctf) < 12 {
		return nil, fmt.Errorf("%w: %d bytes of CTF", ErrInvalid, len(ctf))
	}
	n := be16(ctf, 4)
	if n == 0 || n > maxWOFF2Tables || 12+16*n > len(ctf) {
		return nil, fmt.Errorf("%w: a CTF directory of %d tables", ErrInvalid, n)
	}
	src := map[string][]byte{}
	var order []string
	for i := range n {
		e := 12 + 16*i
		tag := string(ctf[e : e+4])
		off, size := int(binary.BigEndian.Uint32(ctf[e+8:])), int(binary.BigEndian.Uint32(ctf[e+12:]))
		if off < 0 || size < 0 || off > len(ctf) || size > len(ctf)-off {
			return nil, fmt.Errorf("%w: the CTF table %q runs past its block", ErrInvalid, tag)
		}
		if _, dup := src[tag]; dup {
			return nil, fmt.Errorf("%w: the CTF table %q twice", ErrInvalid, tag)
		}
		src[tag] = ctf[off : off+size]
		order = append(order, tag)
	}
	head, maxp := src["head"], src["maxp"]
	if len(head) < 54 || len(maxp) < 6 {
		return nil, fmt.Errorf("%w: CTF head of %d bytes and maxp of %d", ErrInvalid, len(head), len(maxp))
	}
	var tables []sfntTable
	for _, tag := range order {
		data := src[tag]
		switch tag {
		case "hdmx", "VDMX", "loca":
			continue
		case "head":
			data = append([]byte(nil), data...)
			binary.BigEndian.PutUint16(data[50:], 1)
		case "cvt ":
			var err error
			if data, err = ctfCVT(data); err != nil {
				return nil, err
			}
		case "glyf":
			glyf, loca, err := ctfGlyf(data, be16(maxp, 4))
			if err != nil {
				return nil, err
			}
			tables = append(tables, sfntTable{tag: "loca", data: loca})
			data = glyf
		}
		tables = append(tables, sfntTable{tag: tag, data: data})
	}
	flavor := binary.BigEndian.Uint32(ctf)
	return buildSFNT(flavor, tables, maxMTXBytes)
}

// ctfCVT rebuilds a control value table from its CTF form: a count, and
// each value the one before it plus a delta of one to three bytes
// (W3C MTX submission, 5.2).
func ctfCVT(b []byte) ([]byte, error) {
	r := &woff2Buf{b: b}
	n := r.u16()
	out := make([]byte, 0, 2*min(n, len(b)))
	value := int16(0)
	for range n {
		var d int
		switch code := r.u8(); {
		case code >= 248:
			d = 238*(code-247) + r.u8()
		case code >= 239:
			d = -(238*(code-239) + r.u8())
		case code == 238:
			d = int(int16(r.u16()))
		default:
			d = code
		}
		if r.bad {
			return nil, fmt.Errorf("%w: the CTF cvt ends early", ErrInvalid)
		}
		value += int16(d)
		out = binary.BigEndian.AppendUint16(out, uint16(value))
	}
	return out, nil
}

// ctfGlyf rebuilds the glyph table, and its index, of numGlyphs glyphs
// from their CTF records (W3C MTX submission, 5.6 to 5.11): a simple
// glyph's contours, flags and triplets (with its bounding box, where it
// keeps one), a composite's components, each without its instructions.
func ctfGlyf(src []byte, numGlyphs int) (glyf, loca []byte, err error) {
	fail := func(f string, a ...any) ([]byte, []byte, error) {
		return nil, nil, fmt.Errorf("%w: CTF "+f, append([]any{ErrInvalid}, a...)...)
	}
	r := &woff2Buf{b: src}
	glyf = make([]byte, 0, min(4*len(src), maxMTXBytes))
	loca = make([]byte, 0, 4*(numGlyphs+1))
	var pts []woff2Point
	for i := range numGlyphs {
		loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
		switch n := int(int16(r.u16())); {
		case r.bad:
			return fail("glyph %d ends early", i)
		case n == 0:
		case n == -1:
			box := r.bytes(8)
			size, instructions := woff2Composite(r)
			if size < 0 {
				return fail("composite glyph %d", i)
			}
			glyf = append(glyf, 0xFF, 0xFF)
			glyf = append(glyf, box...)
			glyf = append(glyf, r.bytes(size)...)
			if instructions {
				r.base255()
				r.base255()
				glyf = append(glyf, 0, 0)
			}
		case n > 0:
			var box []byte
			if n == 0x7FFF {
				n = r.u16()
				box = r.bytes(8)
			}
			ends := make([]int, n)
			end := -1
			for j := range n {
				count := r.base255()
				if j == 0 {
					count++
				}
				end += count
				ends[j] = end
				if r.bad || end > 0xFFFF {
					return fail("glyph %d's contours", i)
				}
			}
			flags := r.bytes(end + 1)
			if r.bad {
				return fail("glyph %d's flags", i)
			}
			if pts, err = woff2Triplets(r, flags, pts[:0]); err != nil {
				return nil, nil, err
			}
			r.base255()
			r.base255()
			if box == nil {
				box = make([]byte, 8)
				woff2Bbox(pts, box)
			}
			glyf = binary.BigEndian.AppendUint16(glyf, uint16(n))
			glyf = append(glyf, box...)
			for _, e := range ends {
				glyf = binary.BigEndian.AppendUint16(glyf, uint16(e))
			}
			glyf = append(glyf, 0, 0)
			glyf = woff2Points(glyf, pts, false)
		default:
			return fail("glyph %d of %d contours", i, n)
		}
		if r.bad {
			return fail("glyph %d ends early", i)
		}
		for len(glyf)%4 != 0 {
			glyf = append(glyf, 0)
		}
		if len(glyf) > maxMTXBytes {
			return fail("%d bytes of glyf", len(glyf))
		}
	}
	loca = binary.BigEndian.AppendUint32(loca, uint32(len(glyf)))
	return glyf, loca, nil
}
