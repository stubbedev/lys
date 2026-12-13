package docrender

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
	folio "github.com/stubbedev/lys/lib/third_party/folio/font"
	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
)

// type1Em is the em of the OpenType font a Type 1 program becomes: its
// glyphs are mapped there through the program's FontMatrix.
const type1Em = 1000

// What a Type 1 program may hold to become an OpenType font: glyphs
// enough for a CFF String INDEX to name each after its 391 standard
// strings, outlines written in at most type1MaxCharstrings bytes of
// charstrings in all, coordinates close enough that a 16.16 Type 2
// operand holds the distance between any two, and names of at most
// type1NameBytes.
const (
	type1MaxGlyphs      = math.MaxUint16 - cffStandardStrings
	type1MaxCharstrings = 4 << 20
	type1MaxCoord       = math.MaxInt16 / 2
	type1NameBytes      = 256
	cffStandardStrings  = 391
)

// notdef is the glyph a font draws for a character it lacks, glyph 0 of
// an OpenType font.
const notdef = ".notdef"

// errType1 is a Type 1 program that cannot become an OpenType font.
var errType1 = errors.New("docrender: not a Type 1 font this reads")

// openType1 is the PostScript Type 1 font program data, a PFB or a PFA,
// as the OpenType font with CFF outlines, which render.LoadFonts reads,
// of the glyphs drawing text: .notdef, then the glyph each character of
// text reaches, in the order of the characters. A character reaches the
// glyph its name says it is, a plainly named glyph before a suffixed
// one (A before A.sc), or else the glyph the program's built-in
// encoding puts at its code. folio's Type 1 interpreter draws each
// glyph (subroutines, flex and hint replacement through OtherSubrs,
// accented characters through seac); its outline and advance are mapped
// to an em of type1Em through the program's FontMatrix and written as a
// Type 2 charstring. The font is named as the program's FontInfo names
// it. Only text's glyphs are drawn, so a program of many glyphs, each
// as costly as the interpreter lets a glyph be, costs no more than the
// characters of text, and glyphs whose charstrings come to more than
// type1MaxCharstrings fail the font.
func openType1(data []byte, text string) ([]byte, error) {
	f, err := folio.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errType1, err)
	}
	if f.Kind != folio.KindType1 {
		return nil, fmt.Errorf("%w: it reads as font kind %d", errType1, f.Kind)
	}
	info := readType1Info(clearText(data))
	m, err := emMatrix(info.matrix)
	if err != nil {
		return nil, err
	}
	order, byRune := subset(f, text)
	if len(order) > type1MaxGlyphs {
		return nil, fmt.Errorf("%w: %d glyphs, over %d", errType1, len(order), type1MaxGlyphs)
	}
	glyphs := make([]type1Glyph, len(order))
	size := 0
	for i, gid := range order {
		if glyphs[i], err = drawType1Glyph(f, gid, m); err != nil {
			return nil, err
		}
		if size += len(glyphs[i].charstring); size > type1MaxCharstrings {
			return nil, fmt.Errorf("%w: its glyphs' outlines come to over %d bytes", errType1, type1MaxCharstrings)
		}
	}
	return openTypeOf(info, glyphs, byRune, m, f), nil
}

// subset is the glyphs of f the OpenType font of text holds, as glyphs
// of f, -1 for a .notdef f lacks, and each character of text f has a
// glyph for, with the glyph of the font it reaches.
func subset(f *folio.Font, text string) ([]int, map[rune]int) {
	reach := reaches(f)
	order := []int{f.GIDForName(notdef)}
	at := map[int]int{}
	byRune := map[rune]int{}
	for _, r := range text {
		gid, ok := reach[r]
		if _, done := byRune[r]; !ok || done {
			continue
		}
		i, held := at[gid]
		if !held {
			i = len(order)
			at[gid] = i
			order = append(order, gid)
		}
		byRune[r] = i
	}
	return order, byRune
}

// reaches is the glyph of f each character reaches: the glyph its name
// says it is, a plainly named glyph before a suffixed one, then, for a
// character no name gave, the glyph f's built-in encoding puts at its
// code.
func reaches(f *folio.Font) map[rune]int {
	byRune := map[rune]int{}
	for _, suffixed := range []bool{false, true} {
		for gid := range f.NumGlyphs() {
			name := f.GlyphName(gid)
			if name == notdef || strings.Contains(name, ".") != suffixed {
				continue
			}
			if r := folio.RuneForName(name); r > 0 {
				if _, taken := byRune[r]; !taken {
					byRune[r] = gid
				}
			}
		}
	}
	if enc := f.BuiltinEncoding(); enc != nil {
		for code, name := range enc {
			gid := f.GIDForName(name)
			if _, taken := byRune[rune(code)]; gid >= 0 && name != notdef && code > 0 && !taken {
				byRune[rune(code)] = gid
			}
		}
	}
	return byRune
}

// type1Glyph is one glyph of a Type 1 program in the OpenType font: its
// name, its Type 2 charstring, its advance, and its extent, empty for a
// glyph that draws nothing.
type type1Glyph struct {
	name       string
	charstring []byte
	advance    int
	box        extentBox
}

// extentBox is an extent in font units.
type extentBox struct {
	xMin, yMin, xMax, yMax float64
	empty                  bool
}

func emptyExtent() extentBox { return extentBox{empty: true} }

func (b *extentBox) add(x, y float64) {
	if b.empty {
		*b = extentBox{xMin: x, yMin: y, xMax: x, yMax: y}
		return
	}
	b.xMin, b.yMin = min(b.xMin, x), min(b.yMin, y)
	b.xMax, b.yMax = max(b.xMax, x), max(b.yMax, y)
}

func (b *extentBox) union(o extentBox) {
	if o.empty {
		return
	}
	b.add(o.xMin, o.yMin)
	b.add(o.xMax, o.yMax)
}

// affine maps a Type 1 program's glyph space onto the OpenType font's
// em.
type affine struct{ a, b, c, d, e, f float64 }

func (m affine) apply(x, y float32) (float64, float64) {
	fx, fy := float64(x), float64(y)
	return float64(m.a*fx) + float64(m.c*fy) + m.e, float64(m.b*fx) + float64(m.d*fy) + m.f
}

// emMatrix is the FontMatrix fm, as read, scaled to an em of type1Em;
// one that is not six numbers mapping onto an area is damaged.
func emMatrix(fm []float64) (affine, error) {
	if len(fm) != 6 {
		return affine{}, fmt.Errorf("%w: FontMatrix %v is not six numbers", errType1, fm)
	}
	m := affine{fm[0] * type1Em, fm[1] * type1Em, fm[2] * type1Em, fm[3] * type1Em, fm[4] * type1Em, fm[5] * type1Em}
	if det := float64(m.a*m.d) - float64(m.b*m.c); det == 0 || math.IsNaN(det) || math.IsInf(det, 0) || math.IsInf(m.e, 0) || math.IsInf(m.f, 0) {
		return affine{}, fmt.Errorf("%w: FontMatrix %v does not map onto an area", errType1, fm)
	}
	return m, nil
}

// drawType1Glyph is glyph gid of f, -1 for an empty .notdef, in the em
// m maps onto.
func drawType1Glyph(f *folio.Font, gid int, m affine) (type1Glyph, error) {
	if gid < 0 {
		return type1Glyph{name: notdef, charstring: type2Endchar(0), box: emptyExtent()}, nil
	}
	name := f.GlyphName(gid)
	path := f.GlyphPath(gid)
	advance, err := emUnits(float64(f.Advance(gid))*m.a, name)
	if err != nil {
		return type1Glyph{}, err
	}
	w := type2Writer{m: m, box: emptyExtent(), width: advance}
	if path != nil {
		path.Walk(&w)
	}
	if w.err != nil {
		return type1Glyph{}, fmt.Errorf("%w: glyph %s: %w", errType1, name, w.err)
	}
	return type1Glyph{name: name, charstring: w.finish(), advance: advance, box: w.box}, nil
}

// emUnits is v rounded to a whole font unit, in a 16.16 operand's range,
// for glyph name.
func emUnits(v float64, name string) (int, error) {
	if math.IsNaN(v) || math.Abs(v) > type1MaxCoord {
		return 0, fmt.Errorf("%w: glyph %s reaches %v", errType1, name, v)
	}
	return int(math.Round(v)), nil
}

// type2Writer writes a path, walked in a Type 1 program's glyph space,
// as a Type 2 charstring in the em m maps onto: its points as 16.16
// operands relative to the last, the glyph's width before the first
// operator. A subpath closes implicitly at the next moveto, as Type 2
// closes it; a segment after a closed subpath with no moveto starts a
// subpath at that subpath's start, where the walked path's close left
// its current point.
type type2Writer struct {
	m              affine
	width          int
	cs             []byte
	x, y           int64
	startX, startY int64
	closed         bool
	widthDone      bool
	box            extentBox
	err            error
}

func (w *type2Writer) point(x, y float32) (int64, int64, bool) {
	fx, fy := w.m.apply(x, y)
	if math.IsNaN(fx) || math.IsNaN(fy) || math.Abs(fx) > type1MaxCoord || math.Abs(fy) > type1MaxCoord {
		w.err = fmt.Errorf("a point at %v,%v", fx, fy)
		return 0, 0, false
	}
	w.box.add(fx, fy)
	return int64(math.Round(fx * 65536)), int64(math.Round(fy * 65536)), true
}

func (w *type2Writer) op(op byte, args ...int64) {
	if !w.widthDone {
		w.cs = appendType2Number(w.cs, int64(w.width)<<16)
		w.widthDone = true
	}
	for _, a := range args {
		w.cs = appendType2Number(w.cs, a)
	}
	w.cs = append(w.cs, op)
}

func (w *type2Writer) moveTo(x, y int64) {
	w.op(type2Rmoveto, x-w.x, y-w.y)
	w.x, w.y, w.startX, w.startY, w.closed = x, y, x, y, false
}

func (w *type2Writer) reopen() {
	if w.closed {
		w.moveTo(w.startX, w.startY)
	}
}

func (w *type2Writer) MoveTo(x, y float32) {
	if px, py, ok := w.point(x, y); ok && w.err == nil {
		w.moveTo(px, py)
	}
}

func (w *type2Writer) LineTo(x, y float32) {
	px, py, ok := w.point(x, y)
	if !ok || w.err != nil {
		return
	}
	w.reopen()
	w.op(type2Rlineto, px-w.x, py-w.y)
	w.x, w.y = px, py
}

func (w *type2Writer) CurveTo(x1, y1, x2, y2, x3, y3 float32) {
	ax, ay, ok1 := w.point(x1, y1)
	bx, by, ok2 := w.point(x2, y2)
	cx, cy, ok3 := w.point(x3, y3)
	if !ok1 || !ok2 || !ok3 || w.err != nil {
		return
	}
	w.reopen()
	w.op(type2Rrcurveto, ax-w.x, ay-w.y, bx-ax, by-ay, cx-bx, cy-by)
	w.x, w.y = cx, cy
}

func (w *type2Writer) Close() { w.closed = true }

// finish is the charstring, ended.
func (w *type2Writer) finish() []byte {
	if !w.widthDone {
		return type2Endchar(w.width)
	}
	return append(w.cs, type2Endchar0)
}

// The Type 2 operators a glyph is written with.
const (
	type2Rlineto   = 5
	type2Rrcurveto = 8
	type2Endchar0  = 14
	type2Rmoveto   = 21
)

// type2Endchar is the charstring of a glyph of width that draws
// nothing.
func type2Endchar(width int) []byte {
	return append(appendType2Number(nil, int64(width)<<16), type2Endchar0)
}

// appendType2Number appends the Type 2 operand v, a 16.16 fixed-point
// number: a whole number in the shortest integer encoding, any other as
// a Fixed.
func appendType2Number(b []byte, v int64) []byte {
	if v&0xffff != 0 || v>>16 < math.MinInt16 || v>>16 > math.MaxInt16 {
		return binary.BigEndian.AppendUint32(append(b, 255), intconv.Uint32Bits(intconv.Must[int32](v)))
	}
	i := v >> 16
	switch {
	case i >= -107 && i <= 107:
		return append(b, intconv.Must[byte](i+139))
	case i >= 108 && i <= 1131:
		i -= 108
		return append(b, intconv.Must[byte](247+i>>8), intconv.Must[byte](i&0xff))
	case i >= -1131 && i <= -108:
		i = -i - 108
		return append(b, intconv.Must[byte](251+i>>8), intconv.Must[byte](i&0xff))
	}
	return binary.BigEndian.AppendUint16(append(b, 28), intconv.Must[uint16](i&0xffff))
}

// type1Info is what a Type 1 program's clear text says of the font:
// its names, its FontMatrix, its slant, whether it is fixed pitch, and
// its underline in glyph space.
type type1Info struct {
	fontName, familyName, fullName, weight string
	matrix                                 []float64
	italicAngle                            float64
	fixedPitch                             bool
	underlinePosition, underlineThickness  float64
}

// clearText is the clear text a Type 1 program begins with: a PFB's
// first segment, or a PFA up to its eexec.
func clearText(data []byte) []byte {
	if len(data) >= 6 && data[0] == 0x80 && data[1] == 1 {
		n := int(binary.LittleEndian.Uint32(data[2:]))
		return data[6 : 6+min(max(n, 0), len(data)-6)]
	}
	clear, _, _ := bytes.Cut(data, []byte("eexec"))
	return clear
}

// readType1Info reads the clear text of a Type 1 program.
func readType1Info(clear []byte) type1Info {
	return type1Info{
		fontName:           psName(psValue(clear, "FontName")),
		familyName:         psString(psValue(clear, "FamilyName")),
		fullName:           psString(psValue(clear, "FullName")),
		weight:             psString(psValue(clear, "Weight")),
		matrix:             psMatrix(psValue(clear, "FontMatrix")),
		italicAngle:        psNumber(psValue(clear, "ItalicAngle")),
		fixedPitch:         bytes.HasPrefix(psValue(clear, "isFixedPitch"), []byte("true")),
		underlinePosition:  psNumber(psValue(clear, "UnderlinePosition")),
		underlineThickness: psNumber(psValue(clear, "UnderlineThickness")),
	}
}

// psValue is what follows the first definition of key in clear, its
// leading white space skipped; nil when clear defines no key.
func psValue(clear []byte, key string) []byte {
	lit := "/" + key
	for at := 0; ; {
		i := bytes.Index(clear[at:], []byte(lit))
		if i < 0 {
			return nil
		}
		at += i + len(lit)
		if at == len(clear) || psDelimiter(clear[at]) {
			return bytes.TrimLeft(clear[at:], " \t\r\n\f")
		}
	}
}

func psDelimiter(c byte) bool {
	return strings.IndexByte(" \t\r\n\f\x00/()<>[]{}%", c) >= 0
}

// psName is the literal name v begins with, "" for none.
func psName(v []byte) string {
	if len(v) == 0 || v[0] != '/' {
		return ""
	}
	end := 1
	for end < len(v) && end <= type1NameBytes && !psDelimiter(v[end]) {
		end++
	}
	return string(v[1:end])
}

// defaultFontMatrix is the FontMatrix of a program that sets none,
// drawing on a 1000-unit em.
var defaultFontMatrix = []float64{0.001, 0, 0, 0.001, 0, 0}

// psMatrix is the array of numbers v begins with, defaultFontMatrix
// for no value, nil for an array that does not end or holds other than
// finite numbers.
func psMatrix(v []byte) []float64 {
	if v == nil {
		return defaultFontMatrix
	}
	if len(v) == 0 || (v[0] != '[' && v[0] != '{') {
		return nil
	}
	end := bytes.IndexAny(v, "]}")
	if end < 0 || end > 256 {
		return nil
	}
	fields := bytes.Fields(v[1:end])
	out := make([]float64, len(fields))
	for i, f := range fields {
		n, err := strconv.ParseFloat(string(f), 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil
		}
		out[i] = n
	}
	return out
}

// psNumber is the number v begins with, 0 for none.
func psNumber(v []byte) float64 {
	end := 0
	for end < len(v) && end < 32 && !psDelimiter(v[end]) {
		end++
	}
	n, err := strconv.ParseFloat(string(v[:end]), 64)
	if err != nil || math.IsInf(n, 0) {
		return 0
	}
	return n
}

// psString is the PostScript string v begins with, its escapes read and
// each byte a Latin-1 character, at most type1NameBytes of them; "" for
// none.
func psString(v []byte) string {
	if len(v) == 0 || v[0] != '(' {
		return ""
	}
	var s strings.Builder
	depth := 1
	for i := 1; i < len(v) && s.Len() < type1NameBytes; i++ {
		c := v[i]
		switch c {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return s.String()
			}
		case '\\':
			if i+1 == len(v) {
				return s.String()
			}
			i++
			c = v[i]
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r', '\n':
				continue
			default:
				if c >= '0' && c <= '7' {
					o := int(c - '0')
					for k := 0; k < 2 && i+1 < len(v) && v[i+1] >= '0' && v[i+1] <= '7'; k++ {
						i++
						o = o*8 + int(v[i]-'0')
					}
					c = intconv.Must[byte](o & 0xff)
				}
			}
		}
		s.WriteRune(rune(c))
	}
	return s.String()
}

// family is the font's family: its FamilyName, else its FullName, else
// its FontName.
func (i type1Info) family() string {
	return cmp.Or(i.familyName, i.fullName, i.fontName)
}

// style is the font's style: what its FullName says past its family,
// else its Weight, else Regular.
func (i type1Info) style() string {
	if rest, ok := strings.CutPrefix(i.fullName, i.familyName); ok && i.familyName != "" {
		if rest = strings.TrimSpace(rest); rest != "" {
			return rest
		}
	}
	return cmp.Or(strings.TrimSpace(i.weight), "Regular")
}

// The OpenType name IDs a Type 1 font is named under.
const (
	nameFamily     = 1
	nameSubfamily  = 2
	nameFull       = 4
	namePostScript = 6
)

// openTypeOf is the OpenType font of glyphs, drawn from f through m,
// each character of byRune reaching its glyph, and named by info.
func openTypeOf(info type1Info, glyphs []type1Glyph, byRune map[rune]int, m affine, f *folio.Font) []byte {
	return ot.WriteFont(ot.OpenType, []ot.Table{
		{Tag: ot.MustNewTag("CFF "), Content: cffOf(cmp.Or(info.fontName, "Type1"), glyphs)},
		{Tag: ot.MustNewTag("cmap"), Content: cmapOf(byRune)},
		{Tag: ot.MustNewTag("head"), Content: headOf(info, glyphs)},
		{Tag: ot.MustNewTag("hhea"), Content: hheaOf(glyphs, f)},
		{Tag: ot.MustNewTag("hmtx"), Content: hmtxOf(glyphs)},
		{Tag: ot.MustNewTag("maxp"), Content: be16([]byte{0, 0, 0x50, 0}, len(glyphs))},
		{Tag: ot.MustNewTag("name"), Content: nameOf(info)},
		{Tag: ot.MustNewTag("post"), Content: postOf(info, m)},
	})
}

// cffOf is the CFF table of the font called fontName holding glyphs:
// one font, its glyph names in the String INDEX after the standard
// strings, a custom charset, the charstrings, and a Private DICT whose
// widths are all written out.
func cffOf(fontName string, glyphs []type1Glyph) []byte {
	names := make([][]byte, len(glyphs)-1)
	charset := make([]byte, 1, 1+2*len(names))
	for i, g := range glyphs[1:] {
		names[i] = []byte(g.name)
		charset = be16(charset, cffStandardStrings+i)
	}
	charstrings := make([][]byte, len(glyphs))
	for i, g := range glyphs {
		charstrings[i] = g.charstring
	}
	private := []byte{139, 20, 139, 21}
	header := []byte{1, 0, 4, 4}
	nameIndex := cffIndex([][]byte{[]byte(fontName)})
	stringIndex := cffIndex(names)
	globalSubrs := cffIndex(nil)
	topSize := len(cffIndex([][]byte{topDict(0, 0, 0, 0)}))
	charsetAt := len(header) + len(nameIndex) + topSize + len(stringIndex) + len(globalSubrs)
	charstringsAt := charsetAt + len(charset)
	charstringIndex := cffIndex(charstrings)
	privateAt := charstringsAt + len(charstringIndex)
	top := cffIndex([][]byte{topDict(charsetAt, charstringsAt, len(private), privateAt)})
	return slices.Concat(header, nameIndex, top, stringIndex, globalSubrs, charset, charstringIndex, private)
}

// topDict is a Top DICT whose charset, CharStrings and Private DICT lie
// at the offsets given, each written in five bytes so its size does not
// depend on them.
func topDict(charset, charstrings, privateSize, private int) []byte {
	num := func(b []byte, v int) []byte { return be32(append(b, 29), v) }
	d := append(num(nil, charset), 15)
	d = append(num(d, charstrings), 17)
	return append(num(num(d, privateSize), private), 18)
}

// be16 appends v, which a uint16 holds, big-endian.
func be16(b []byte, v int) []byte { return binary.BigEndian.AppendUint16(b, intconv.Must[uint16](v)) }

// be32 appends v, which a uint32 holds, big-endian.
func be32(b []byte, v int) []byte { return binary.BigEndian.AppendUint32(b, intconv.Must[uint32](v)) }

// cffIndex is a CFF INDEX of items, its offsets four bytes each.
func cffIndex(items [][]byte) []byte {
	out := be16(nil, len(items))
	if len(items) == 0 {
		return out
	}
	out = append(out, 4)
	off := 1
	out = be32(out, off)
	for _, it := range items {
		off += len(it)
		out = be32(out, off)
	}
	for _, it := range items {
		out = append(out, it...)
	}
	return out
}

// cmapOf is a cmap table with one format 12 subtable mapping each
// character of byRune to its glyph.
func cmapOf(byRune map[rune]int) []byte {
	runes := make([]rune, 0, len(byRune))
	for r := range byRune {
		runes = append(runes, r)
	}
	slices.Sort(runes)
	var groups []byte
	n := 0
	for i := 0; i < len(runes); {
		j := i + 1
		for j < len(runes) && runes[j] == runes[j-1]+1 && byRune[runes[j]] == byRune[runes[j-1]]+1 {
			j++
		}
		groups = be32(groups, int(runes[i]))
		groups = be32(groups, int(runes[j-1]))
		groups = be32(groups, byRune[runes[i]])
		n++
		i = j
	}
	out := []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12, 0, 12, 0, 0}
	out = be32(out, 16+len(groups))
	out = be32(out, 0)
	out = be32(out, n)
	return append(out, groups...)
}

// extent is the union of glyphs' extents, empty for glyphs drawing
// nothing.
func extent(glyphs []type1Glyph) extentBox {
	all := emptyExtent()
	for _, g := range glyphs {
		all.union(g.box)
	}
	return all
}

// int16Of is v rounded down or up, held to an int16.
func int16Of(v float64) uint16 {
	return intconv.Must[uint16](int(math.Max(math.MinInt16, math.Min(math.MaxInt16, math.Round(v)))) & 0xffff)
}

// headOf is the head table of glyphs, bold where info's style says so
// and italic where it slants or says so.
func headOf(info type1Info, glyphs []type1Glyph) []byte {
	all := extent(glyphs)
	style := info.style()
	var macStyle uint16
	if strings.Contains(style, "Bold") {
		macStyle |= 1
	}
	if info.italicAngle != 0 || strings.Contains(style, "Italic") || strings.Contains(style, "Oblique") {
		macStyle |= 2
	}
	out := []byte{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0x5f, 0x0f, 0x3c, 0xf5, 0, 1}
	out = binary.BigEndian.AppendUint16(out, type1Em)
	out = append(out, make([]byte, 16)...)
	for _, v := range []float64{all.xMin, all.yMin, all.xMax, all.yMax} {
		out = binary.BigEndian.AppendUint16(out, int16Of(v))
	}
	out = binary.BigEndian.AppendUint16(out, macStyle)
	return append(out, 0, 8, 0, 2, 0, 0, 0, 0)
}

// hheaOf is the hhea table of glyphs, its ascender and descender f's em
// box.
func hheaOf(glyphs []type1Glyph, f *folio.Font) []byte {
	advMax, minLSB, minRSB, maxExtent := 0, math.Inf(1), math.Inf(1), math.Inf(-1)
	for _, g := range glyphs {
		advMax = max(advMax, g.advance)
		if g.box.empty {
			continue
		}
		minLSB = min(minLSB, g.box.xMin)
		minRSB = min(minRSB, float64(g.advance)-g.box.xMax)
		maxExtent = max(maxExtent, g.box.xMax)
	}
	if math.IsInf(minLSB, 0) {
		minLSB, minRSB, maxExtent = 0, 0, 0
	}
	out := []byte{0, 1, 0, 0}
	for _, v := range []float64{float64(f.Ascent) * type1Em, float64(f.Descent) * type1Em, 0} {
		out = binary.BigEndian.AppendUint16(out, int16Of(v))
	}
	out = binary.BigEndian.AppendUint16(out, intconv.Clamp[uint16](advMax))
	for _, v := range []float64{minLSB, minRSB, maxExtent, 1, 0, 0, 0, 0, 0, 0, 0} {
		out = binary.BigEndian.AppendUint16(out, int16Of(v))
	}
	return be16(out, len(glyphs))
}

// hmtxOf is the hmtx table of glyphs, a long metric each.
func hmtxOf(glyphs []type1Glyph) []byte {
	out := make([]byte, 0, 4*len(glyphs))
	for _, g := range glyphs {
		lsb := 0.
		if !g.box.empty {
			lsb = g.box.xMin
		}
		out = binary.BigEndian.AppendUint16(out, intconv.Clamp[uint16](g.advance))
		out = binary.BigEndian.AppendUint16(out, int16Of(lsb))
	}
	return out
}

// nameOf is the name table naming the font as info does, in Windows
// Unicode English.
func nameOf(info type1Info) []byte {
	type record struct {
		id    uint16
		value string
	}
	var records []record
	for _, r := range []record{{nameFamily, info.family()}, {nameSubfamily, info.style()}, {nameFull, info.fullName}, {namePostScript, info.fontName}} {
		if r.value != "" {
			records = append(records, r)
		}
	}
	out := be16([]byte{0, 0}, len(records))
	out = be16(out, 6+12*len(records))
	var data []byte
	for _, r := range records {
		s := utf16.Encode([]rune(r.value))
		out = append(out, 0, 3, 0, 1, 0x04, 0x09)
		out = binary.BigEndian.AppendUint16(out, r.id)
		out = be16(out, 2*len(s))
		out = be16(out, len(data))
		for _, u := range s {
			data = binary.BigEndian.AppendUint16(data, u)
		}
	}
	return append(out, data...)
}

// postOf is a post table of format 3, naming no glyphs: the CFF table
// names them.
func postOf(info type1Info, m affine) []byte {
	out := []byte{0, 3, 0, 0}
	out = binary.BigEndian.AppendUint32(out, intconv.Uint32Bits(int32(math.Round(math.Max(-180, math.Min(180, info.italicAngle))*65536))))
	out = binary.BigEndian.AppendUint16(out, int16Of(info.underlinePosition*m.d))
	out = binary.BigEndian.AppendUint16(out, int16Of(info.underlineThickness*m.d))
	var fixed uint32
	if info.fixedPitch {
		fixed = 1
	}
	out = binary.BigEndian.AppendUint32(out, fixed)
	return append(out, make([]byte, 16)...)
}
