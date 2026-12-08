package html

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The BIFF12 records (MS-XLSB 2.3) an Excel binary workbook is read
// from.
const (
	brtRowHdr         = 0
	brtCellBlank      = 1
	brtCellRk         = 2
	brtCellError      = 3
	brtCellBool       = 4
	brtCellReal       = 5
	brtCellSt         = 6
	brtCellIsst       = 7
	brtFmlaString     = 8
	brtFmlaNum        = 9
	brtFmlaBool       = 10
	brtFmlaError      = 11
	brtSSTItem        = 19
	brtFont           = 43
	brtFmt            = 44
	brtFill           = 45
	brtBorder         = 46
	brtXF             = 47
	brtColInfo        = 60
	brtCellRString    = 62
	brtWsView         = 137
	brtWbProp         = 153
	brtBundleSh       = 156
	brtMergeCell      = 176
	brtWsFmtInfo      = 485
	brtHLink          = 494
	brtBeginCellXFs   = 617
	brtEndCellXFs     = 618
	brtBeginStyleXFs  = 626
	xlsbMaxRows       = 1 << 20
	xlsbMaxCols       = 1 << 14
	xlsbMaxRecordSize = 1 << 28
)

// brtRecord is a BIFF12 record: its type and its data.
type brtRecord struct {
	kind int
	data []byte
}

// brtRecords are the records of a part, to the first cut short: each a
// type of one or two bytes and a size of one to four, seven bits a byte.
func brtRecords(b []byte) []brtRecord {
	var out []brtRecord
	varint := func(max int) (int, bool) {
		v := 0
		for i := 0; i < max; i++ {
			if len(b) == 0 {
				return 0, false
			}
			c := b[0]
			b = b[1:]
			v |= int(c&0x7F) << (7 * i)
			if c&0x80 == 0 {
				return v, true
			}
		}
		return v, true
	}
	for len(b) > 0 {
		kind, ok := varint(2)
		if !ok {
			break
		}
		size, ok := varint(4)
		if !ok || size > len(b) || size > xlsbMaxRecordSize {
			break
		}
		out = append(out, brtRecord{kind: kind, data: b[:size]})
		b = b[size:]
	}
	return out
}

// xlsbReader reads a record's fields in turn, ok false once one runs
// past its end.
type xlsbReader struct {
	b  []byte
	ok bool
}

func (r *xlsbReader) take(n int) []byte {
	if !r.ok || n < 0 || n > len(r.b) {
		r.ok = false
		return nil
	}
	b := r.b[:n]
	r.b = r.b[n:]
	return b
}

func (r *xlsbReader) u8() int {
	if b := r.take(1); b != nil {
		return int(b[0])
	}
	return 0
}

func (r *xlsbReader) u16() int {
	if b := r.take(2); b != nil {
		return int(binary.LittleEndian.Uint16(b))
	}
	return 0
}

func (r *xlsbReader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

// str reads an XLWideString (a 32-bit count of UTF-16 units), "" for a
// nullable one that is null.
func (r *xlsbReader) str() string {
	n := r.u32()
	if n == 0xFFFFFFFF || !r.ok {
		return ""
	}
	if uint64(n)*2 > uint64(len(r.b)) {
		r.ok = false
		return ""
	}
	b := r.take(int(n) * 2)
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(units))
}

// color reads a BrtColor as a SpreadsheetML colour element of name:
// by palette index, red, green and blue, or theme colour, with its tint;
// none for an automatic colour.
func (r *xlsbReader) color(name string) string {
	b := r.take(8)
	if b == nil {
		return ""
	}
	attr := ""
	switch b[0] >> 1 {
	case 1:
		attr = ` indexed="` + strconv.Itoa(int(b[1])) + `"`
	case 2:
		attr = fmt.Sprintf(` rgb="FF%02X%02X%02X"`, b[4], b[5], b[6])
	case 3:
		attr = ` theme="` + strconv.Itoa(int(b[1])) + `"`
	default:
		return ""
	}
	if tint := int16(binary.LittleEndian.Uint16(b[2:])); tint != 0 {
		attr += ` tint="` + strconv.FormatFloat(float64(float64(tint)/32767), 'f', -1, 64) + `"`
	}
	return "<" + name + attr + "/>"
}

// cell reads a Cell: its column and its cell format.
func (r *xlsbReader) cell() (int, int) {
	col := int(r.u32())
	return col, int(r.u32() & 0xFFFFFF)
}

// richString reads a RichStr: its text, and its formatting runs as
// pairs of a character index and a font.
func (r *xlsbReader) richString() (string, [][2]int) {
	flags := r.u8()
	text := r.str()
	var runs [][2]int
	if flags&1 != 0 {
		n := int(r.u32())
		for i := 0; i < n && r.ok; i++ {
			runs = append(runs, [2]int{r.u16(), r.u16()})
		}
	}
	return text, runs
}

// xlsbStyles reads a binary styles part into a styles part: its number
// formats, fonts, fills, borders and cell formats.
func xlsbStyles(b []byte) (string, []string) {
	var formats, fills, borders, xfs strings.Builder
	var fonts []string
	cellXFs := false
	for _, rec := range brtRecords(b) {
		r := &xlsbReader{b: rec.data, ok: true}
		switch rec.kind {
		case brtFmt:
			id := r.u16()
			if code := r.str(); r.ok && len(code) <= xlsxMaxFormat {
				formats.WriteString(`<numFmt numFmtId="` + strconv.Itoa(id) + `" formatCode="` + xmlAttr(code) + `"/>`)
			}
		case brtFont:
			fonts = append(fonts, xlsbFont(r))
		case brtFill:
			fls := int(r.u32())
			fore, back := r.color("fgColor"), r.color("bgColor")
			pattern := "none"
			if fls < len(biffPatterns) {
				pattern = biffPatterns[fls]
			}
			fills.WriteString(`<fill><patternFill patternType="` + pattern + `">` + fore + back + "</patternFill></fill>")
		case brtBorder:
			flags := r.u8()
			var sides [5]string
			for i := range sides {
				dg := r.u8()
				r.u8()
				col := r.color("color")
				name := []string{"top", "bottom", "left", "right", "diagonal"}[i]
				if dg > 0 && dg < len(biffBorders) {
					sides[i] = "<" + name + ` style="` + biffBorders[dg] + `">` + col + "</" + name + ">"
				}
			}
			borders.WriteString("<border")
			if flags&2 != 0 {
				borders.WriteString(` diagonalUp="1"`)
			}
			if flags&1 != 0 {
				borders.WriteString(` diagonalDown="1"`)
			}
			borders.WriteString(">" + sides[2] + sides[3] + sides[0] + sides[1] + sides[4] + "</border>")
		case brtBeginCellXFs:
			cellXFs = true
		case brtEndCellXFs, brtBeginStyleXFs:
			cellXFs = false
		case brtXF:
			if !cellXFs {
				continue
			}
			r.u16()
			fmtID, font, fill, border := r.u16(), r.u16(), r.u16(), r.u16()
			rot, indent, flags := r.u8(), r.u8(), r.u16()
			if !r.ok {
				continue
			}
			fmt.Fprintf(&xfs, `<xf numFmtId="%d" fontId="%d" fillId="%d" borderId="%d"><alignment horizontal="%s" vertical="%s"`,
				fmtID, font, fill, border, biffHorizontal[flags&7], biffVertical[min(flags>>3&7, len(biffVertical)-1)])
			if flags&0x40 != 0 {
				xfs.WriteString(` wrapText="1"`)
			}
			if indent > 0 {
				xfs.WriteString(` indent="` + strconv.Itoa(indent) + `"`)
			}
			if rot > 0 {
				xfs.WriteString(` textRotation="` + strconv.Itoa(rot) + `"`)
			}
			xfs.WriteString("/></xf>")
		}
	}
	var out strings.Builder
	out.WriteString("<styleSheet><numFmts>" + formats.String() + "</numFmts><fonts>")
	for _, f := range fonts {
		out.WriteString("<font>" + f + "</font>")
	}
	out.WriteString("</fonts><fills>" + fills.String() + "</fills><borders>" + borders.String() + "</borders><cellXfs>" + xfs.String() + "</cellXfs></styleSheet>")
	return out.String(), fonts
}

// xlsbFont reads a BrtFont as SpreadsheetML font properties.
func xlsbFont(r *xlsbReader) string {
	size, grbit, weight, script := r.u16(), r.u16(), r.u16(), r.u16()
	underline := r.u8()
	r.take(3)
	col := r.color("color")
	scheme := r.u8()
	name := r.str()
	if !r.ok {
		return ""
	}
	var b strings.Builder
	if weight >= 700 {
		b.WriteString("<b/>")
	}
	if grbit&0x02 != 0 {
		b.WriteString("<i/>")
	}
	if grbit&0x08 != 0 {
		b.WriteString("<strike/>")
	}
	if u, ok := map[int]string{1: "single", 2: "double", 0x21: "singleAccounting", 0x22: "doubleAccounting"}[underline]; ok {
		b.WriteString(`<u val="` + u + `"/>`)
	}
	if v, ok := map[int]string{1: "superscript", 2: "subscript"}[script]; ok {
		b.WriteString(`<vertAlign val="` + v + `"/>`)
	}
	b.WriteString(`<sz val="` + strconv.FormatFloat(float64(float64(size)/20), 'f', -1, 64) + `"/>` + col)
	if name != "" {
		b.WriteString(`<name val="` + xmlAttr(name) + `"/>`)
	}
	if s, ok := map[int]string{1: "major", 2: "minor"}[scheme]; ok {
		b.WriteString(`<scheme val="` + s + `"/>`)
	}
	return b.String()
}

// xlsbShared reads a binary shared strings part into string items.
func xlsbShared(b []byte, fonts []string) string {
	var out strings.Builder
	out.WriteString("<sst>")
	for _, rec := range brtRecords(b) {
		if rec.kind != brtSSTItem {
			continue
		}
		r := &xlsbReader{b: rec.data, ok: true}
		text, runs := r.richString()
		out.WriteString(stringItem(text, runs, fonts))
	}
	out.WriteString("</sst>")
	return out.String()
}

// xlsbSheet reads a binary worksheet into a worksheet part.
func xlsbSheet(b []byte, fonts []string) string {
	g := newGridSheet(xlsbMaxRows, xlsbMaxCols)
	row := 0
	for _, rec := range brtRecords(b) {
		r := &xlsbReader{b: rec.data, ok: true}
		put := func(c biffCell) {
			if r.ok {
				g.put(row, c)
			}
		}
		switch rec.kind {
		case brtRowHdr:
			row = int(r.u32())
			r.u32()
			height := r.u16()
			r.u8()
			flags := r.u8()
			if r.ok {
				g.row(row, gridRow{twips: height, hidden: flags&0x10 != 0, sized: flags&0x20 != 0})
			}
		case brtCellBlank:
			col, xf := r.cell()
			put(biffCell{col: col, xf: xf})
		case brtCellRk:
			col, xf := r.cell()
			put(biffCell{col: col, xf: xf, value: number(rkNumber(r.u32()))})
		case brtCellReal, brtFmlaNum:
			col, xf := r.cell()
			if v := r.take(8); v != nil {
				put(biffCell{col: col, xf: xf, value: number(math.Float64frombits(binary.LittleEndian.Uint64(v)))})
			}
		case brtCellError, brtFmlaError, brtCellBool, brtFmlaBool:
			col, xf := r.cell()
			v := byte(r.u8())
			put(boolErr(col, xf, v, rec.kind == brtCellError || rec.kind == brtFmlaError))
		case brtCellIsst:
			col, xf := r.cell()
			put(biffCell{col: col, xf: xf, kind: "s", value: "<v>" + strconv.Itoa(int(r.u32())) + "</v>"})
		case brtCellSt, brtFmlaString:
			col, xf := r.cell()
			text := r.str()
			kind := "str"
			if rec.kind == brtCellSt {
				kind = "inlineStr"
				put(biffCell{col: col, xf: xf, kind: kind, value: `<is><t xml:space="preserve">` + xmlText(text) + "</t></is>"})
				continue
			}
			put(biffCell{col: col, xf: xf, kind: kind, value: `<v xml:space="preserve">` + xmlText(text) + "</v>"})
		case brtCellRString:
			col, xf := r.cell()
			text, runs := r.richString()
			item := strings.TrimSuffix(strings.TrimPrefix(stringItem(text, runs, fonts), "<si>"), "</si>")
			put(biffCell{col: col, xf: xf, kind: "inlineStr", value: "<is>" + item + "</is>"})
		case brtColInfo:
			first, last, width := int(r.u32()), int(r.u32()), int(r.u32())
			r.u32()
			flags := r.u16()
			if r.ok {
				g.col(first, last, width, flags&1 != 0)
			}
		case brtWsFmtInfo:
			std := r.u32()
			base := r.u16()
			height := r.u16()
			if r.ok {
				g.format += ` baseColWidth="` + strconv.Itoa(base) + `"`
				if std != 0xFFFFFFFF {
					g.format += ` defaultColWidth="` + strconv.FormatFloat(float64(float64(std)/256), 'f', -1, 64) + `"`
				}
				g.defaultRow(height)
			}
		case brtWsView:
			if flags := r.u16(); r.ok {
				g.grid = flags&0x04 != 0
			}
		case brtMergeCell:
			r0, r1, c0, c1 := int(r.u32()), int(r.u32()), int(r.u32()), int(r.u32())
			if r.ok {
				g.merge(r0, r1, c0, c1)
			}
		case brtHLink:
			r0, _, c0, _ := int(r.u32()), r.u32(), int(r.u32()), r.u32()
			id, location := r.str(), r.str()
			if r.ok && (id != "" || location != "") {
				g.link(r0, c0, id, location)
			}
		}
	}
	return g.part()
}

// openXLSB reads an Excel binary workbook (.xlsb): its workbook, styles,
// shared strings and worksheets, binary parts of BIFF12 records, made
// the SpreadsheetML parts the workbook reader lays out, in memory over
// the archive under the binary parts' own names, its themes, drawings,
// pictures and relationships read as they are.
func openXLSB(o *ooxml) (*Document, error) {
	wb, err := o.read("xl/workbook.bin")
	if err != nil {
		return nil, err
	}
	o.mem = map[string][]byte{}
	var sheets strings.Builder
	date1904 := false
	for _, rec := range brtRecords(wb) {
		r := &xlsbReader{b: rec.data, ok: true}
		switch rec.kind {
		case brtWbProp:
			date1904 = r.u32()&1 != 0
		case brtBundleSh:
			state := r.u32()
			r.u32()
			id, name := r.str(), r.str()
			if r.ok {
				sheets.WriteString(`<sheet name="` + xmlAttr(name) + `" state="` + [...]string{"visible", "hidden", "veryHidden", "visible"}[state&3] +
					`" r:id="` + xmlAttr(id) + `"/>`)
			}
		}
	}
	var fonts []string
	for _, p := range o.targetsOfType("xl/workbook.bin", "/styles") {
		if styles, err := o.read(p); err == nil {
			var part string
			part, fonts = xlsbStyles(styles)
			o.mem["xl/styles.xml"] = []byte(part)
		}
	}
	for _, p := range o.targetsOfType("xl/workbook.bin", "/sharedStrings") {
		if shared, err := o.read(p); err == nil {
			o.mem["xl/sharedStrings.xml"] = []byte(xlsbShared(shared, fonts))
		}
	}
	rels, err := o.read("xl/_rels/workbook.bin.rels")
	if err != nil {
		return nil, fmt.Errorf("%w: the workbook has no relationships: %w", ErrInvalid, err)
	}
	o.mem["xl/_rels/workbook.xml.rels"] = rels
	for _, sheet := range o.targetsOfType("xl/workbook.bin", "/worksheet") {
		b, err := o.read(sheet)
		if err != nil {
			continue
		}
		o.mem[sheet] = []byte(xlsbSheet(b, fonts))
	}
	pr := ""
	if date1904 {
		pr = `<workbookPr date1904="1"/>`
	}
	o.mem["xl/workbook.xml"] = []byte(`<workbook xmlns:r="` + relNS + `">` + pr + "<sheets>" + sheets.String() + "</sheets></workbook>")
	d, err := openXLSX(o)
	if err != nil {
		return nil, err
	}
	d.kind = KindXLSB
	return d, nil
}
