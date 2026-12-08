package html

import (
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/cfb"
)

// The parts a Word 97–2003 document is served as.
const (
	docBody  = "document.xhtml"
	docSheet = "document.css"
)

// docMaxStream bounds a stream of a Word 97–2003 document read whole.
const docMaxStream = 1 << 28

// docMaxChars bounds the characters of a document's main text read.
const docMaxChars = 1 << 24

// The indexes of the FibRgFcLcb97 pairs (MS-DOC 2.5.6) the reader uses.
const (
	fibStshf       = 1
	fibPlcfSed     = 6
	fibPlcfBteChpx = 12
	fibPlcfBtePapx = 13
	fibSttbfFfn    = 15
	fibClx         = 33
)

// fib is what a document's File Information Block says: which table
// stream it uses, where the structures it lists lie there, and how many
// characters its main text, footnotes, headers, comments and endnotes
// have, and its text boxes, the main text's then the headers', the
// stories its text runs through in that order.
type fib struct {
	table                           string
	ccpText, ccpFtn, ccpHdd, ccpAtn int
	ccpEdn, ccpTxbx, ccpHdrTxbx     int
	fcLcb                           []uint32
}

// readFIB reads the File Information Block at the start of the
// WordDocument stream; a document of Word 95 or older, or an encrypted
// one, is not read.
func readFIB(wd []byte) (fib, error) {
	le := binary.LittleEndian
	if len(wd) < 154 || le.Uint16(wd) != 0xA5EC {
		return fib{}, fmt.Errorf("%w: the WordDocument stream has no Word 97 FIB", ErrInvalid)
	}
	if nFib := le.Uint16(wd[2:]); nFib < 0xC1 {
		return fib{}, fmt.Errorf("%w: a Word document of version %#x, older than Word 97", ErrUnsupported, nFib)
	}
	flags := le.Uint16(wd[10:])
	if flags&0x0100 != 0 {
		return fib{}, fmt.Errorf("%w: the Word document is encrypted", ErrUnsupported)
	}
	f := fib{table: "0Table"}
	if flags&0x0200 != 0 {
		f.table = "1Table"
	}
	at := 32
	csw := int(le.Uint16(wd[at:]))
	at += 2 + 2*csw
	if at+2 > len(wd) {
		return fib{}, fmt.Errorf("%w: the FIB is cut short", ErrInvalid)
	}
	cslw := int(le.Uint16(wd[at:]))
	at += 2
	if cslw < 4 || at+4*cslw+2 > len(wd) {
		return fib{}, fmt.Errorf("%w: the FIB is cut short", ErrInvalid)
	}
	lw := func(i int) int {
		if i >= cslw {
			return 0
		}
		return int(min(le.Uint32(wd[at+4*i:]), docMaxChars))
	}
	f.ccpText, f.ccpFtn, f.ccpHdd, f.ccpAtn, f.ccpEdn, f.ccpTxbx, f.ccpHdrTxbx = lw(3), lw(4), lw(5), lw(7), lw(8), lw(9), lw(10)
	at += 4 * cslw
	n := int(le.Uint16(wd[at:]))
	at += 2
	if at+8*n > len(wd) {
		return fib{}, fmt.Errorf("%w: the FIB is cut short", ErrInvalid)
	}
	f.fcLcb = make([]uint32, 2*n)
	for i := range f.fcLcb {
		f.fcLcb[i] = le.Uint32(wd[at+4*i:])
	}
	return f, nil
}

// span is where the structure of index i lies in the table stream, nil
// for one the FIB does not list or that lies outside it.
func (f fib) span(table []byte, i int) []byte {
	if 2*i+1 >= len(f.fcLcb) {
		return nil
	}
	fc, lcb := int64(f.fcLcb[2*i]), int64(f.fcLcb[2*i+1])
	if lcb == 0 || fc+lcb > int64(len(table)) {
		return nil
	}
	return table[fc : fc+lcb]
}

// docPiece is a piece of a document's text: the characters from cp to
// end lie from fc in the WordDocument stream, a byte each in Windows-1252
// when compressed, else two in UTF-16.
type docPiece struct {
	cp, end    int
	fc         int
	compressed bool
}

// readPieces reads the piece table of a document's Clx (MS-DOC 2.9.38):
// its property modifiers (Prc) skipped, its PlcPcd read, a piece that
// would go back over the one before left out.
func readPieces(clx []byte) ([]docPiece, error) {
	le := binary.LittleEndian
	at := 0
	for at < len(clx) && clx[at] == 1 {
		if at+3 > len(clx) {
			return nil, fmt.Errorf("%w: the Clx is cut short", ErrInvalid)
		}
		at += 3 + int(int16(le.Uint16(clx[at+1:])))
	}
	if at+5 > len(clx) || clx[at] != 2 {
		return nil, fmt.Errorf("%w: the Clx has no piece table", ErrInvalid)
	}
	lcb := int(le.Uint32(clx[at+1:]))
	plc := clx[at+5:]
	if lcb > len(plc) || lcb < 4 {
		return nil, fmt.Errorf("%w: the piece table is cut short", ErrInvalid)
	}
	n := (lcb - 4) / 12
	out := make([]docPiece, 0, n)
	for i := range n {
		cp, end := int(le.Uint32(plc[4*i:])), int(le.Uint32(plc[4*i+4:]))
		pcd := plc[4*(n+1)+8*i:]
		fc := le.Uint32(pcd[2:])
		p := docPiece{cp: cp, end: end, fc: int(fc & 0x3FFFFFFF), compressed: fc&0x40000000 != 0}
		if p.compressed {
			p.fc /= 2
		}
		if end > cp && (len(out) == 0 || cp >= out[len(out)-1].end) {
			out = append(out, p)
		}
	}
	return out, nil
}

// docText is a stretch of a document's text: each character, the offset
// in the WordDocument stream its properties are found by, and its
// character position.
type docText struct {
	chars []rune
	fcs   []int
	cps   []int
}

// text reads the characters from cp to end of the pieces, a surrogate
// pair as one character at its first unit's offset.
func text(wd []byte, pieces []docPiece, cp, end int) docText {
	var t docText
	pending := rune(-1)
	pendingAt := 0
	pendingCP := 0
	put := func(r rune, at, cp int) {
		if pending >= 0 {
			if utf16.IsSurrogate(r) && r >= 0xDC00 {
				t.chars, t.fcs, t.cps = append(t.chars, utf16.DecodeRune(pending, r)), append(t.fcs, pendingAt), append(t.cps, pendingCP)
				pending = -1
				return
			}
			t.chars, t.fcs, t.cps = append(t.chars, utf8.RuneError), append(t.fcs, pendingAt), append(t.cps, pendingCP)
			pending = -1
		}
		if utf16.IsSurrogate(r) && r < 0xDC00 {
			pending, pendingAt, pendingCP = r, at, cp
			return
		}
		t.chars, t.fcs, t.cps = append(t.chars, r), append(t.fcs, at), append(t.cps, cp)
	}
	for _, p := range pieces {
		from, to := max(cp, p.cp), min(end, p.end)
		for c := from; c < to && len(t.chars) < docMaxChars; c++ {
			i := c - p.cp
			if p.compressed {
				at := p.fc + i
				if at >= len(wd) {
					break
				}
				b := wd[at]
				r := rune(b)
				if b >= 0x80 && b < 0xa0 {
					r = cp1252High[b-0x80]
				}
				put(r, at, c)
				continue
			}
			at := p.fc + 2*i
			if at+2 > len(wd) {
				break
			}
			put(rune(binary.LittleEndian.Uint16(wd[at:])), at, c)
		}
	}
	return t
}

// docRun is a run of the WordDocument stream that one property set
// covers: from fc to end, its grpprl, and for a paragraph its style.
type docRun struct {
	fc, end int
	istd    int
	grpprl  []byte
}

// readRuns reads a bin table (PlcBteChpx or PlcBtePapx) and the
// formatted disk pages it points to: the runs of character or paragraph
// properties; a page whose runs and their offsets (a byte each for
// characters, a 13-byte BxPap for paragraphs) overrun it holds none.
func readRuns(wd, plc []byte, para bool) []docRun {
	le := binary.LittleEndian
	if len(plc) < 4 {
		return nil
	}
	n := (len(plc) - 4) / 8
	var out []docRun
	for i := range n {
		pn := int(le.Uint32(plc[4*(n+1)+4*i:]) & 0x3FFFFF)
		at := pn * 512
		if at+512 > len(wd) {
			continue
		}
		page := wd[at : at+512]
		count, entry := int(page[511]), 1
		if para {
			entry = 13
		}
		if 4*(count+1)+entry*count > 511 {
			continue
		}
		for j := range count {
			r := docRun{fc: int(le.Uint32(page[4*j:])), end: int(le.Uint32(page[4*j+4:]))}
			if para {
				off := 2 * int(page[4*(count+1)+13*j])
				if off == 0 || off >= 511 {
					out = append(out, r)
					continue
				}
				cb := int(page[off])
				start, size := off+1, 2*cb-1
				if cb == 0 && off+1 < 511 {
					start, size = off+2, 2*int(page[off+1])
				}
				if start+size > 511 || size < 2 {
					out = append(out, r)
					continue
				}
				r.istd = int(le.Uint16(page[start:]))
				r.grpprl = page[start+2 : start+size]
			} else {
				off := 2 * int(page[4*(count+1)+j])
				if off != 0 && off < 511 {
					cb := int(page[off])
					if off+1+cb <= 511 {
						r.grpprl = page[off+1 : off+1+cb]
					}
				}
			}
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].fc < out[j].fc })
	return out
}

// runAt is the run that covers stream offset fc, nil for none.
func runAt(runs []docRun, fc int) *docRun {
	i := sort.Search(len(runs), func(i int) bool { return runs[i].end > fc })
	if i < len(runs) && runs[i].fc <= fc {
		return &runs[i]
	}
	return nil
}

// sprm is one single property modifier: its code and its operand.
type sprm struct {
	code    uint16
	operand []byte
}

// sprms reads the property modifiers of a grpprl.
func sprms(grpprl []byte) []sprm {
	le := binary.LittleEndian
	var out []sprm
	for at := 0; at+2 <= len(grpprl); {
		code := le.Uint16(grpprl[at:])
		at += 2
		size := 0
		switch code >> 13 {
		case 0, 1:
			size = 1
		case 2, 4, 5:
			size = 2
		case 3:
			size = 4
		case 7:
			size = 3
		case 6:
			switch {
			case code == 0xD608 && at+2 <= len(grpprl):
				size = 2 + int(le.Uint16(grpprl[at:])) - 1
			case code == 0xC615 && at < len(grpprl) && grpprl[at] == 255:
				return out
			case at < len(grpprl):
				size = 1 + int(grpprl[at])
			}
		}
		if size <= 0 || at+size > len(grpprl) {
			return out
		}
		out = append(out, sprm{code: code, operand: grpprl[at : at+size]})
		at += size
	}
	return out
}

// u8, i16 and u32 read an operand.
func (s sprm) u8() int  { return int(s.operand[0]) }
func (s sprm) i16() int { return int(int16(binary.LittleEndian.Uint16(s.operand))) }
func (s sprm) u32() uint32 {
	if len(s.operand) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(s.operand)
}

// docColors are the colours of Word's colour indexes (Ico), auto first.
var docColors = []string{"", "#000000", "#0000ff", "#00ffff", "#00ff00", "#ff00ff", "#ff0000", "#ffff00", "#ffffff",
	"#000080", "#008080", "#008000", "#800080", "#800000", "#808000", "#808080", "#c0c0c0"}

// docChar is the character properties that show: toggles kept as 0 off,
// 1 on; underline; size in half points; colour, background and font;
// super- or subscript; hidden.
type docChar struct {
	bold, italic, strike, caps, smallCaps, hidden int
	underline                                     bool
	size                                          int
	color, background, font                       string
	vertical                                      int
}

// applyChar applies a grpprl's character modifiers over c, the toggles
// set, cleared, or as or against base's, MS-DOC 2.6.1.
func (w *wordBin) applyChar(c *docChar, base docChar, grpprl []byte) {
	toggle := func(v int, was int) int {
		switch v {
		case 0, 1:
			return v
		case 0x80:
			return was
		case 0x81:
			return 1 - was
		}
		return was
	}
	for _, s := range sprms(grpprl) {
		switch s.code {
		case 0x0835:
			c.bold = toggle(s.u8(), base.bold)
		case 0x0836:
			c.italic = toggle(s.u8(), base.italic)
		case 0x0837, 0x2A53:
			c.strike = toggle(s.u8(), base.strike)
		case 0x083A:
			c.smallCaps = toggle(s.u8(), base.smallCaps)
		case 0x083B:
			c.caps = toggle(s.u8(), base.caps)
		case 0x083C:
			c.hidden = toggle(s.u8(), base.hidden)
		case 0x2A3E:
			c.underline = s.u8() != 0
		case 0x4A43:
			c.size = s.i16()
		case 0x2A42:
			if i := s.u8(); i < len(docColors) {
				c.color = docColors[i]
			}
		case 0x6870:
			if v := s.u32(); v>>24 == 0 {
				c.color = fmt.Sprintf("#%02x%02x%02x", v&0xff, v>>8&0xff, v>>16&0xff)
			}
		case 0x2A0C:
			if i := s.u8(); i < len(docColors) {
				c.background = docColors[i]
			}
		case 0x4A4F:
			if i := s.i16(); i >= 0 && i < len(w.fonts) {
				c.font = w.fonts[i]
			}
		case 0x2A48:
			c.vertical = s.u8()
		}
	}
}

// css is the CSS of the character properties that differ from base's,
// which the element they are in already has.
func (c docChar) css(base docChar) string {
	var out []string
	if c.bold != base.bold {
		out = append(out, "font-weight:"+map[bool]string{true: "bold", false: "normal"}[c.bold == 1])
	}
	if c.italic != base.italic {
		out = append(out, "font-style:"+map[bool]string{true: "italic", false: "normal"}[c.italic == 1])
	}
	if c.underline != base.underline || c.strike != base.strike {
		switch {
		case c.underline && c.strike == 1:
			out = append(out, "text-decoration:underline line-through")
		case c.underline:
			out = append(out, "text-decoration:underline")
		case c.strike == 1:
			out = append(out, "text-decoration:line-through")
		default:
			out = append(out, "text-decoration:none")
		}
	}
	if c.caps != base.caps {
		out = append(out, "text-transform:"+map[bool]string{true: "uppercase", false: "none"}[c.caps == 1])
	}
	if c.smallCaps != base.smallCaps {
		out = append(out, "font-variant:"+map[bool]string{true: "small-caps", false: "normal"}[c.smallCaps == 1])
	}
	if c.size > 0 && c.size != base.size {
		out = append(out, "font-size:"+px(round2(float64(float64(c.size*2)/3)))+"px")
	}
	if c.color != "" && c.color != base.color {
		out = append(out, "color:"+c.color)
	}
	if c.background != "" && c.background != base.background {
		out = append(out, "background-color:"+c.background)
	}
	if c.font != "" && c.font != base.font {
		out = append(out, "font-family:"+cssFamily(c.font))
	}
	if c.vertical != base.vertical {
		switch c.vertical {
		case 1:
			out = append(out, "vertical-align:super", "font-size:smaller")
		case 2:
			out = append(out, "vertical-align:sub", "font-size:smaller")
		default:
			out = append(out, "vertical-align:baseline")
		}
	}
	return strings.Join(out, ";")
}

// docPara is the paragraph properties that show, and those that place a
// paragraph in a table.
type docPara struct {
	align              string
	left, right, first int
	before, after      int
	line               string
	breakBefore        bool
	inTable, rowEnd    bool
	outline            int
	ilfo, ilvl         int
	cells              []docCell
	borders            [6]string
}

// docCell is a cell a table row defines: its width in twips, and its own
// borders (top, left, bottom, right), "" where it has none of its own.
type docCell struct {
	width   int
	borders [4]string
}

// applyPara applies a grpprl's paragraph and table modifiers over p.
func applyPara(p *docPara, grpprl []byte) {
	for _, s := range sprms(grpprl) {
		switch s.code {
		case 0x2403, 0x2461:
			p.align = []string{"left", "center", "right", "justify", "justify"}[min(s.u8(), 4)]
		case 0x840F, 0x845E:
			p.left = s.i16()
		case 0x840E, 0x845D:
			p.right = s.i16()
		case 0x8411, 0x8460:
			p.first = s.i16()
		case 0xA413:
			p.before = s.i16()
		case 0xA414:
			p.after = s.i16()
		case 0x6412:
			if len(s.operand) >= 4 {
				line := s.i16()
				mult := binary.LittleEndian.Uint16(s.operand[2:]) != 0
				switch {
				case mult && line > 0:
					p.line = px(round2(float64(float64(line) / 240)))
				case line != 0:
					p.line = px(round2(float64(float64(abs(line))/twipsPerPixel))) + "px"
				}
			}
		case 0x2407:
			p.breakBefore = s.u8() != 0
		case 0x2416:
			p.inTable = s.u8() != 0
		case 0x2417:
			p.rowEnd = s.u8() != 0
		case 0x2640:
			p.outline = s.u8() + 1
		case 0x460B:
			p.ilfo = s.i16()
		case 0x260A:
			p.ilvl = s.u8()
		case 0xD608:
			p.cells = tableCells(s.operand)
		case 0xD605:
			for i := range 6 {
				if len(s.operand) >= 1+4*(i+1) {
					p.borders[i] = brc80(s.operand[1+4*i:])
				}
			}
		case 0xD613:
			for i := range 6 {
				if len(s.operand) >= 1+8*(i+1) {
					p.borders[i] = brc(s.operand[1+8*i:])
				}
			}
		}
	}
}

// tableCells is the cells a sprmTDefTable operand defines: their widths
// from its column edges, and their borders from its TC80s, a nil or
// empty one leaving the table's.
func tableCells(op []byte) []docCell {
	if len(op) < 3 {
		return nil
	}
	n := int(op[2])
	if 3+2*(n+1) > len(op) {
		return nil
	}
	tcs := 3 + 2*(n+1)
	var out []docCell
	for i := range n {
		a := int(int16(binary.LittleEndian.Uint16(op[3+2*i:])))
		b := int(int16(binary.LittleEndian.Uint16(op[5+2*i:])))
		c := docCell{width: b - a}
		if at := tcs + 20*i; at+20 <= len(op) {
			for k := range 4 {
				if b := op[at+4+4*k:]; binary.LittleEndian.Uint32(b) != 0xFFFFFFFF && b[1] != 0 {
					c.borders[k] = brc80(b)
				}
			}
		}
		out = append(out, c)
	}
	return out
}

// docBorderStyles are the CSS styles of Word's border types (brcType);
// a type not here draws solid.
var docBorderStyles = map[byte]string{3: "double", 6: "dotted", 7: "dashed", 8: "dashed", 9: "dashed", 22: "dashed"}

// border is the CSS of a border of type kind, width eighths of a point
// wide, in col: "none" for no border.
func border(kind, width byte, col string) string {
	if kind == 0 || kind == 0xFF {
		return "none"
	}
	style, ok := docBorderStyles[kind]
	if !ok {
		style = "solid"
	}
	w := max(round2(float64(float64(width)/6)), 1)
	if style == "double" {
		w = max(w, 3)
	}
	if col == "" {
		col = "#000000"
	}
	return px(w) + "px " + style + " " + col
}

// brc80 is the CSS of a Brc80: width, type, colour index, flags.
func brc80(b []byte) string {
	col := ""
	if int(b[2]) < len(docColors) {
		col = docColors[b[2]]
	}
	return border(b[1], b[0], col)
}

// brc is the CSS of a Brc: colour, width, type, flags.
func brc(b []byte) string {
	col := ""
	if b[3] == 0 {
		col = fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2])
	}
	return border(b[5], b[4], col)
}

// css is the CSS of paragraph properties.
func (p docPara) css() string {
	var out []string
	if p.align != "" {
		out = append(out, "text-align:"+p.align)
	}
	tw := func(v int) string { return px(round2(float64(float64(v)/twipsPerPixel))) + "px" }
	if p.left != 0 {
		out = append(out, "margin-left:"+tw(p.left))
	}
	if p.right != 0 {
		out = append(out, "margin-right:"+tw(p.right))
	}
	if p.first != 0 {
		out = append(out, "text-indent:"+tw(p.first))
	}
	if p.before > 0 {
		out = append(out, "margin-top:"+tw(p.before))
	}
	if p.after > 0 {
		out = append(out, "margin-bottom:"+tw(p.after))
	}
	if p.line != "" {
		out = append(out, "line-height:"+p.line)
	}
	if p.breakBefore {
		out = append(out, "page-break-before:always")
	}
	return strings.Join(out, ";")
}

// docStyle is a style of the stylesheet (STSH): its name, the style it
// is based on, whether it styles paragraphs, its built-in identifier and
// its properties' modifiers.
type docStyle struct {
	name       string
	base       int
	para       bool
	sti        int
	papx, chpx []byte
	resolvedC  *docChar
	resolvedP  *docPara
}

// readStyles reads the stylesheet (MS-DOC 2.9.271).
func readStyles(stsh []byte) []docStyle {
	le := binary.LittleEndian
	if len(stsh) < 2 {
		return nil
	}
	cbStshi := int(le.Uint16(stsh))
	if 2+cbStshi > len(stsh) || cbStshi < 4 {
		return nil
	}
	cstd := int(le.Uint16(stsh[2:]))
	cbBase := int(le.Uint16(stsh[4:]))
	at := 2 + cbStshi
	out := make([]docStyle, 0, cstd)
	for range cstd {
		if at+2 > len(stsh) {
			break
		}
		cb := int(le.Uint16(stsh[at:]))
		at += 2
		if cb == 0 || at+cb > len(stsh) {
			out = append(out, docStyle{base: 0xFFF})
			at += cb
			continue
		}
		std := stsh[at : at+cb]
		at += cb
		if len(std) < 10 || cbBase > len(std) {
			out = append(out, docStyle{base: 0xFFF})
			continue
		}
		s := docStyle{sti: int(le.Uint16(std) & 0x0FFF)}
		kind := int(le.Uint16(std[2:]) & 0x000F)
		s.base = int(le.Uint16(std[2:]) >> 4)
		cupx := int(le.Uint16(std[4:]) & 0x000F)
		s.para = kind == 1
		p := cbBase
		if p+2 > len(std) {
			out = append(out, s)
			continue
		}
		n := int(le.Uint16(std[p:]))
		p += 2
		if p+2*n > len(std) {
			out = append(out, s)
			continue
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = le.Uint16(std[p+2*i:])
		}
		s.name = string(utf16.Decode(units))
		p += 2*n + 2
		for u := range cupx {
			if p%2 != 0 {
				p++
			}
			if p+2 > len(std) {
				break
			}
			size := int(le.Uint16(std[p:]))
			p += 2
			if p+size > len(std) {
				break
			}
			upx := std[p : p+size]
			p += size
			switch {
			case s.para && u == 0 && len(upx) >= 2:
				s.papx = upx[2:]
			case s.para && u == 1, !s.para && u == 0:
				s.chpx = upx
			}
		}
		out = append(out, s)
	}
	return out
}

// readFonts reads the font table (SttbfFfn): each font's name.
func readFonts(sttb []byte) []string {
	le := binary.LittleEndian
	if len(sttb) < 4 {
		return nil
	}
	n := int(le.Uint16(sttb))
	at := 4
	var out []string
	for range n {
		if at >= len(sttb) {
			break
		}
		size := int(sttb[at]) + 1
		if at+size > len(sttb) {
			break
		}
		ffn := sttb[at : at+size]
		at += size
		var units []uint16
		for i := 40; i+1 < len(ffn); i += 2 {
			u := le.Uint16(ffn[i:])
			if u == 0 {
				break
			}
			units = append(units, u)
		}
		out = append(out, string(utf16.Decode(units)))
	}
	return out
}

// wordBin is a Word 97–2003 document being written as HTML.
type wordBin struct {
	wd     []byte
	styles []docStyle
	fonts  []string
	chpx   []docRun
	papx   []docRun
	// info, table and pieces are the document's FIB, table stream and
	// piece table; running whether a header or footer is being written,
	// whose page fields count its page; notes its footnotes and endnotes
	// by the character position of their references, and note the one
	// being written.
	info      fib
	table     []byte
	pieces    []docPiece
	running   bool
	notes     map[int]docNote
	note      *docNote
	footnotes []footnote
	// data is the Data stream pictures lie in, media the pictures kept to
	// be served by name, and lists the document's lists.
	data  []byte
	media map[string]docPicture
	lists docLists
	// review is the document's revision authors and comments, art its
	// floating drawings, pins the drawings and comments' balloons it pins
	// to its pages, pinned how many paragraphs drawings are pinned to,
	// and page the page they are placed on.
	review docReview
	art    docArt
	pins   []pin
	pinned int
	page   LayoutOptions
	body   *strings.Builder
	sheet  strings.Builder
}

// styleChar is the character properties a style gives, with those of the
// styles it is based on.
func (w *wordBin) styleChar(istd, depth int) docChar {
	if istd < 0 || istd >= len(w.styles) || depth > ooxmlMaxDepth {
		return docChar{}
	}
	s := &w.styles[istd]
	if s.resolvedC != nil {
		return *s.resolvedC
	}
	c := w.styleChar(s.base, depth+1)
	w.applyChar(&c, c, s.chpx)
	s.resolvedC = &c
	return c
}

// stylePara is the paragraph properties a style gives, with those of the
// styles it is based on.
func (w *wordBin) stylePara(istd, depth int) docPara {
	if istd < 0 || istd >= len(w.styles) || depth > ooxmlMaxDepth {
		return docPara{}
	}
	s := &w.styles[istd]
	if s.resolvedP != nil {
		return *s.resolvedP
	}
	p := w.stylePara(s.base, depth+1)
	applyPara(&p, s.papx)
	s.resolvedP = &p
	return p
}

// openDOC reads a Word 97–2003 document: its main text in paragraphs and
// tables, each in its style and its own paragraph and character
// properties, its fields' results with their hyperlinks.
func openDOC(f *cfb.Reader) (*Document, error) {
	wd, err := f.ReadFile("WordDocument", docMaxStream)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the WordDocument stream: %w", ErrInvalid, err)
	}
	info, err := readFIB(wd)
	if err != nil {
		return nil, err
	}
	table, err := f.ReadFile(info.table, docMaxStream)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the %s stream: %w", ErrInvalid, info.table, err)
	}
	pieces, err := readPieces(info.span(table, fibClx))
	if err != nil {
		return nil, err
	}
	w := &wordBin{wd: wd, info: info, table: table, pieces: pieces, body: &strings.Builder{},
		fonts: readFonts(info.span(table, fibSttbfFfn)), styles: readStyles(info.span(table, fibStshf))}
	w.chpx = readRuns(wd, info.span(table, fibPlcfBteChpx), false)
	w.papx = readRuns(wd, info.span(table, fibPlcfBtePapx), true)
	w.lists = readDocLists(table, info)
	w.media = map[string]docPicture{}
	if _, err := f.Stat("Data"); err == nil {
		if w.data, err = f.ReadFile("Data", docMaxStream); err != nil {
			return nil, fmt.Errorf("%w: reading the Data stream: %w", ErrInvalid, err)
		}
	}
	w.readNotes()
	w.readReview()
	w.readArt()
	sect := readSection(wd, info.span(table, fibPlcfSed))
	if len(w.review.comments) > 0 {
		sect.page.Width += commentPane
		sect.page.Margins[1] += commentPane
	}
	w.page = sect.page
	w.writeSheet()
	w.body.WriteString(w.head())
	w.write(w.story(0, info.ccpText))
	w.writeNotes()
	w.body.WriteString("</body></html>")
	d := &Document{kind: KindDOC, natural: sect.page, meta: readSummary(f)}
	if m := w.runningMatter(sect); m != nil {
		d.running = map[string]*runningMatter{docBody: m}
	}
	body, sheet := []byte(w.body.String()), []byte(w.sheet.String())
	d.read = func(p string) ([]byte, error) {
		switch p {
		case docBody:
			return body, nil
		case docSheet:
			return sheet, nil
		}
		if m, ok := w.media[p]; ok {
			return m.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	d.spine = []Item{{Path: docBody, Type: "application/xhtml+xml", Linear: true}}
	d.manifest = []Item{d.spine[0], {Path: docSheet, Type: "text/css"}}
	for _, name := range slices.Sorted(maps.Keys(w.media)) {
		d.manifest = append(d.manifest, Item{Path: name, Type: w.media[name].kind})
	}
	return d, nil
}

// writeSheet writes the stylesheet: Word's paragraph defaults, and each
// style as a class with the styles it is based on.
func (w *wordBin) writeSheet() {
	w.sheet.WriteString(reviewSheet + "body{margin:0;-lys-tab-interval:48px 0px}\n" + docxParagraphs + "{margin:0;font-size:1em;font-weight:normal}\n" +
		"table{border-collapse:collapse}\ntd{border:none;padding:0 7.2px;vertical-align:top}\n" +
		textBoxSheet + noteSheet)
	for i := range w.styles {
		if w.styles[i].name == "" {
			continue
		}
		rules := strings.Trim(w.stylePara(i, 0).css()+";"+w.styleChar(i, 0).css(docChar{}), ";")
		if rules != "" {
			fmt.Fprintf(&w.sheet, ".ds-%d{%s}\n", i, rules)
		}
	}
}

// paragraph is one paragraph of the main text: its characters, ending
// with its mark, its style, its properties with its style's and those
// it sets itself, which its style's class does not give it.
type paragraph struct {
	text docText
	istd int
	pap  docPara
	own  docPara
}

// paragraphs cuts text at its paragraph and cell marks, each paragraph
// taking the properties of the run its mark lies in.
func (w *wordBin) paragraphs(t docText) []paragraph {
	var out []paragraph
	start := 0
	for i, r := range t.chars {
		if r != '\r' && r != 0x07 {
			continue
		}
		p := paragraph{text: docText{chars: t.chars[start : i+1], fcs: t.fcs[start : i+1], cps: t.cps[start : i+1]}}
		if run := runAt(w.papx, t.fcs[i]); run != nil {
			p.istd = run.istd
			p.pap = w.stylePara(run.istd, 0)
			applyPara(&p.pap, run.grpprl)
			applyPara(&p.own, run.grpprl)
		}
		out = append(out, p)
		start = i + 1
	}
	if start < len(t.chars) {
		out = append(out, paragraph{text: docText{chars: t.chars[start:], fcs: t.fcs[start:], cps: t.cps[start:]}})
	}
	return out
}

// write writes the main text: its paragraphs, those in tables gathered
// into rows of cells, a row ending at the paragraph that ends it.
func (w *wordBin) write(t docText) {
	paras := w.paragraphs(t)
	for i := 0; i < len(paras); {
		if !paras[i].pap.inTable {
			w.paragraph(paras[i])
			i++
			continue
		}
		w.body.WriteString("<table>")
		for i < len(paras) && paras[i].pap.inTable {
			var cell []paragraph
			var cells [][]paragraph
			for i < len(paras) && paras[i].pap.inTable && !paras[i].pap.rowEnd {
				cell = append(cell, paras[i])
				if last := paras[i].text.chars; len(last) > 0 && last[len(last)-1] == 0x07 {
					cells, cell = append(cells, cell), nil
				}
				i++
			}
			var defs []docCell
			var borders [6]string
			if i < len(paras) && paras[i].pap.rowEnd {
				defs, borders = paras[i].pap.cells, paras[i].pap.borders
				i++
			}
			if len(cell) > 0 {
				cells = append(cells, cell)
			}
			w.body.WriteString("<tr>")
			for k, c := range cells {
				w.body.WriteString("<td" + styleAttr(cellCSS(defs, borders, k, len(cells))) + ">")
				for _, p := range c {
					w.paragraph(p)
				}
				w.body.WriteString("</td>")
			}
			w.body.WriteString("</tr>")
		}
		w.body.WriteString("</table>")
	}
}

// paragraph writes one paragraph: a heading for a heading style or an
// outline level, else a paragraph; its runs in their properties; its
// fields' results, a hyperlink's a link.
func (w *wordBin) paragraph(p paragraph) {
	tag := "p"
	level := p.pap.outline
	if p.istd < len(w.styles) {
		if sti := w.styles[p.istd].sti; sti >= 1 && sti <= 9 {
			level = sti
		}
	}
	if level >= 1 && level <= 6 {
		tag = "h" + strconv.Itoa(level)
	}
	open := "<" + tag
	if p.istd < len(w.styles) && w.styles[p.istd].name != "" {
		open += ` class="ds-` + strconv.Itoa(p.istd) + `"`
	}
	bar := !w.running && w.note == nil && w.changed(p)
	if bar {
		w.body.WriteString(changeBar[0])
	}
	defer func() {
		if bar {
			w.body.WriteString(changeBar[1])
		}
	}()
	main := !w.running && w.note == nil && len(w.review.comments) > 0
	marker, listCSS := "", ""
	if p.pap.ilfo > 0 {
		marker, listCSS = w.listMarker(p.pap.ilfo, p.pap.ilvl, p.own)
	}
	floats, id := w.floats(p)
	rules := strings.Trim(listCSS+";"+p.own.css(), ";")
	if floats != "" || id != "" {
		rules = strings.TrimPrefix(rules+";position:relative", ";")
	}
	w.body.WriteString(floats)
	first := open + styleAttr(rules)
	if id != "" {
		first += ` id="` + id + `"`
	}
	w.body.WriteString(first + ">" + marker)
	base := w.styleChar(p.istd, 0)
	type field struct {
		instr        strings.Builder
		result, skip bool
		link         bool
	}
	var fields []*field
	var run strings.Builder
	runCSS := ""
	flush := func() {
		if run.Len() > 0 {
			if runCSS != "" {
				w.body.WriteString(`<span style="` + runCSS + `">` + run.String() + "</span>")
			} else {
				w.body.WriteString(run.String())
			}
		}
		run.Reset()
	}
	wrote := false
	for i, r := range p.text.chars {
		c := base
		rev := ""
		if cr := runAt(w.chpx, p.text.fcs[i]); cr != nil {
			w.applyChar(&c, base, cr.grpprl)
			rev = w.revisionCSS(w.revision(cr.grpprl))
		}
		if main {
			if mark := w.commentMark(p.text.cps[i]); mark != "" {
				flush()
				w.body.WriteString(mark)
			}
			if at := w.commentAt(p.text.cps[i]); at != nil {
				rev = strings.Trim(rev+";background-color:"+tint(reviewerColor(w.review.authors, at.author)), ";")
			}
		}
		switch r {
		case 0x13:
			flush()
			fields = append(fields, &field{})
			continue
		case 0x14:
			if n := len(fields); n > 0 {
				f := fields[n-1]
				f.result = true
				code, args := fieldCode(f.instr.String())
				if token, ok := countTokens[code]; ok && w.running {
					flush()
					w.body.WriteString(token)
					f.skip = true
				}
				if code == "HYPERLINK" && len(args) > 0 {
					flush()
					href := args[0]
					if anchor := fieldSwitch(args, `\l`); anchor != "" {
						href = "#" + anchor
					}
					if href != `\l` {
						w.body.WriteString(`<a href="` + esc(href) + `">`)
						f.link = true
					}
				}
			}
			continue
		case 0x15:
			if n := len(fields); n > 0 {
				flush()
				if fields[n-1].link {
					w.body.WriteString("</a>")
				}
				fields = fields[:n-1]
			}
			continue
		}
		if n := len(fields); n > 0 && !fields[n-1].result {
			fields[n-1].instr.WriteRune(r)
			continue
		}
		if n := len(fields); n > 0 && fields[n-1].skip {
			continue
		}
		if c.hidden == 1 {
			continue
		}
		if css := strings.Trim(c.css(base)+";"+rev, ";"); css != runCSS {
			flush()
			runCSS = css
		}
		switch r {
		case 0x02:
			flush()
			w.body.WriteString(w.noteMark(p.text.cps[i]))
		case 0x01:
			if cr := runAt(w.chpx, p.text.fcs[i]); cr != nil {
				if at, ok := picLocation(cr.grpprl); ok {
					flush()
					w.body.WriteString(w.picture(at))
					wrote = true
				}
			}
		case '\r', 0x07, 0x00, 0x08, 0x05:
		case 0x0B:
			run.WriteString("<br/>")
			wrote = true
		case 0x0C, 0x0E:
			flush()
			w.body.WriteString("</" + tag + `><div style="page-break-after:always"></div>` + open + styleAttr(p.own.css()) + ">")
		case 0x09:
			run.WriteString("&#9;")
			wrote = true
		case 0x1E:
			run.WriteString("-")
			wrote = true
		case 0x1F:
			run.WriteString("&#173;")
		default:
			run.WriteString(esc(string(r)))
			wrote = true
		}
	}
	flush()
	for _, f := range slices.Backward(fields) {
		if f.link {
			w.body.WriteString("</a>")
		}
	}
	if !wrote {
		w.body.WriteString("<br/>")
	}
	w.body.WriteString("</" + tag + ">")
}

// openCompound reads a Compound File Binary document by the streams it
// holds: a Word 97–2003 document, an Excel 97–2003 workbook or a
// PowerPoint 97–2003 presentation; an
// Excel 5 workbook (its Book stream) or anything else is not one folio
// reads.
func openCompound(r io.ReaderAt, size int64) (*Document, error) {
	f, err := cfb.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if _, err := f.Stat("WordDocument"); err == nil {
		return openDOC(f)
	}
	if _, err := f.Stat("Workbook"); err == nil {
		return openXLS(f)
	}
	if _, err := f.Stat("PowerPoint Document"); err == nil {
		return openPPT(f)
	}
	if _, err := f.Stat("Book"); err == nil {
		return nil, fmt.Errorf("%w: an Excel 5 workbook, older than Excel 97", ErrUnsupported)
	}
	return nil, fmt.Errorf("%w: a compound file holding no Word document, Excel workbook or PowerPoint presentation", ErrUnsupported)
}

// cellCSS is the CSS of cell k of a row of n defined by defs: its width,
// and its borders: its own, else the table's, outside ones at the row's
// ends and inside ones between its cells; borders are table borders top,
// left, bottom, right, inside horizontal and inside vertical.
func cellCSS(defs []docCell, borders [6]string, k, n int) string {
	var out []string
	var own [4]string
	if k < len(defs) {
		if defs[k].width > 0 {
			out = append(out, "width:"+px(round2(float64(float64(defs[k].width)/twipsPerPixel)))+"px")
		}
		own = defs[k].borders
	}
	table := [4]string{borders[0], borders[5], borders[2], borders[5]}
	if k == 0 {
		table[1] = borders[1]
	}
	if k == n-1 {
		table[3] = borders[3]
	}
	for i, side := range []string{"top", "left", "bottom", "right"} {
		v := own[i]
		if v == "" {
			v = table[i]
		}
		if v != "" {
			out = append(out, "border-"+side+":"+v)
		}
	}
	return strings.Join(out, ";")
}
