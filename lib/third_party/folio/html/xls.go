package html

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb"
)

// The BIFF8 records (MS-XLS 2.3) an Excel 97–2003 workbook is read from.
const (
	biffFormula     = 0x0006
	biffEOF         = 0x000A
	biffDateMode    = 0x0022
	biffFilePass    = 0x002F
	biffFont        = 0x0031
	biffContinue    = 0x003C
	biffDefColWidth = 0x0055
	biffColInfo     = 0x007D
	biffBoundSheet  = 0x0085
	biffPalette     = 0x0092
	biffStdWidth    = 0x0099
	biffMulRK       = 0x00BD
	biffMulBlank    = 0x00BE
	biffXF          = 0x00E0
	biffMerged      = 0x00E5
	biffSST         = 0x00FC
	biffLabelSST    = 0x00FD
	biffHLink       = 0x01B8
	biffBlank       = 0x0201
	biffNumber      = 0x0203
	biffLabel       = 0x0204
	biffBoolErr     = 0x0205
	biffString      = 0x0207
	biffRow         = 0x0208
	biffWindow2     = 0x023E
	biffRK          = 0x027E
	biffDefRow      = 0x0225
	biffFormat      = 0x041E
	biffBOF         = 0x0809
	// biffMSODrawingGroup and biffMSODrawing carry a workbook's Office
	// Art: the pictures its globals keep, and the drawings its sheets
	// place them by.
	biffMSODrawingGroup = 0x00EB
	biffMSODrawing      = 0x00EC
)

// biffMaxRows and biffMaxCols are the grid a BIFF8 sheet can hold.
const (
	biffMaxRows = 1 << 16
	biffMaxCols = 1 << 8
)

// biffRecord is a record of a workbook stream: its type, its data, and
// the data of the CONTINUE records after it.
type biffRecord struct {
	kind uint16
	data []byte
	more [][]byte
}

// biffRecords are the records of the substream at offset at of stream
// b, to its EOF, those of the substreams it holds (an embedded chart's)
// left out.
func biffRecords(b []byte, at int) []biffRecord {
	le := binary.LittleEndian
	var out []biffRecord
	depth := 0
	for at >= 0 && at+4 <= len(b) {
		kind, size := le.Uint16(b[at:]), int(le.Uint16(b[at+2:]))
		if at+4+size > len(b) {
			break
		}
		data := b[at+4 : at+4+size]
		at += 4 + size
		switch {
		case kind == biffBOF && len(out) > 0:
			depth++
			continue
		case kind == biffEOF && depth > 0:
			depth--
			continue
		case depth > 0:
			continue
		case kind == biffContinue && len(out) > 0:
			last := &out[len(out)-1]
			last.more = append(last.more, data)
			continue
		}
		out = append(out, biffRecord{kind: kind, data: data})
		if kind == biffEOF {
			break
		}
	}
	return out
}

// biffReader is a reader of the characters of a record and its
// continuations, which a string may cross: past each boundary the
// characters go on with a flags byte of their own.
type biffReader struct {
	parts [][]byte
	at    int
}

// bytes reads n bytes, across continuations as plain data; false past
// the last.
func (s *biffReader) bytes(n int) ([]byte, bool) {
	for len(s.parts) > 0 && s.at >= len(s.parts[0]) {
		s.parts, s.at = s.parts[1:], 0
	}
	if len(s.parts) > 0 && s.at+n <= len(s.parts[0]) {
		b := s.parts[0][s.at : s.at+n]
		s.at += n
		return b, true
	}
	b := make([]byte, 0, n)
	for len(b) < n && len(s.parts) > 0 {
		take := min(n-len(b), len(s.parts[0])-s.at)
		b = append(b, s.parts[0][s.at:s.at+take]...)
		s.at += take
		if s.at >= len(s.parts[0]) {
			s.parts, s.at = s.parts[1:], 0
		}
	}
	return b, len(b) == n
}

// skip skips n bytes, across continuations as plain data.
func (s *biffReader) skip(n int) bool {
	_, ok := s.bytes(n)
	return ok
}

// unicode reads an XLUnicodeRichExtendedString's characters after its
// count n (MS-XLS 2.5.293): its flags, its formatting runs and phonetic
// data skipped or read, false for one cut short. runs are the
// formatting runs as pairs of a character index and a font.
func (s *biffReader) unicode(n int) (string, [][2]int, bool) {
	flags, ok := s.bytes(1)
	if !ok {
		return "", nil, false
	}
	le := binary.LittleEndian
	runs, ext := 0, 0
	if flags[0]&0x08 != 0 {
		b, ok := s.bytes(2)
		if !ok {
			return "", nil, false
		}
		runs = int(le.Uint16(b))
	}
	if flags[0]&0x04 != 0 {
		b, ok := s.bytes(4)
		if !ok {
			return "", nil, false
		}
		ext = int(le.Uint32(b))
	}
	units := make([]uint16, 0, n)
	wide := flags[0]&0x01 != 0
	for len(units) < n {
		if len(s.parts) > 1 && s.at >= len(s.parts[0]) {
			s.parts, s.at = s.parts[1:], 0
			f, ok := s.bytes(1)
			if !ok {
				return "", nil, false
			}
			wide = f[0]&0x01 != 0
		}
		if wide {
			b, ok := s.bytes(2)
			if !ok {
				return "", nil, false
			}
			units = append(units, le.Uint16(b))
		} else {
			b, ok := s.bytes(1)
			if !ok {
				return "", nil, false
			}
			units = append(units, uint16(b[0]))
		}
	}
	var rich [][2]int
	for range runs {
		b, ok := s.bytes(4)
		if !ok {
			return "", nil, false
		}
		rich = append(rich, [2]int{int(le.Uint16(b)), int(le.Uint16(b[2:]))})
	}
	if !s.skip(ext) {
		return "", nil, false
	}
	return string(utf16.Decode(units)), rich, true
}

// shortString reads a string of an 8-bit count; a 16-bit count when
// wide is set.
func shortString(b []byte, wide bool) (string, bool) {
	if len(b) < 1 {
		return "", false
	}
	n, at := int(b[0]), 1
	if wide {
		if len(b) < 2 {
			return "", false
		}
		n, at = int(binary.LittleEndian.Uint16(b)), 2
	}
	s := &biffReader{parts: [][]byte{b[at:]}}
	text, _, ok := s.unicode(n)
	return text, ok
}

// readFont is the SpreadsheetML font properties a FONT record (MS-XLS
// 2.4.122) gives: its weight, italic, strikeout, underline, script,
// size, colour and typeface.
func readFont(d []byte) string {
	le := binary.LittleEndian
	if len(d) < 15 {
		return ""
	}
	var b strings.Builder
	if le.Uint16(d[6:]) >= 700 {
		b.WriteString("<b/>")
	}
	grbit := le.Uint16(d[2:])
	if grbit&0x02 != 0 {
		b.WriteString("<i/>")
	}
	if grbit&0x08 != 0 {
		b.WriteString("<strike/>")
	}
	if u, ok := map[byte]string{1: "single", 2: "double", 0x21: "singleAccounting", 0x22: "doubleAccounting"}[d[10]]; ok {
		b.WriteString(`<u val="` + u + `"/>`)
	}
	if v, ok := map[uint16]string{1: "superscript", 2: "subscript"}[le.Uint16(d[8:])]; ok {
		b.WriteString(`<vertAlign val="` + v + `"/>`)
	}
	b.WriteString(`<sz val="` + strconv.FormatFloat(float64(float64(le.Uint16(d))/20), 'f', -1, 64) + `"/>`)
	b.WriteString(biffColor("color", int(le.Uint16(d[4:]))))
	if name, ok := shortString(d[14:], false); ok && name != "" {
		b.WriteString(`<name val="` + xmlAttr(name) + `"/>`)
	}
	return b.String()
}

// biffColor is a colour element of name for palette index icv; none for
// an automatic colour (past the palette and the system's two).
func biffColor(name string, icv int) string {
	if icv < 0 || icv > 65 {
		return ""
	}
	return "<" + name + ` indexed="` + strconv.Itoa(icv) + `"/>`
}

// The SpreadsheetML names of BIFF's horizontal and vertical alignments,
// border styles and fill patterns, in BIFF's order.
var (
	biffHorizontal = []string{"general", "left", "center", "right", "fill", "justify", "centerContinuous", "distributed"}
	biffVertical   = []string{"top", "center", "bottom", "justify", "distributed"}
	biffBorders    = []string{"", "thin", "medium", "dashed", "dotted", "thick", "double", "hair", "mediumDashed", "dashDot",
		"mediumDashDot", "dashDotDot", "mediumDashDotDot", "slantDashDot"}
	biffPatterns = []string{"none", "solid", "mediumGray", "darkGray", "lightGray", "darkHorizontal", "darkVertical", "darkDown",
		"darkUp", "darkGrid", "darkTrellis", "lightHorizontal", "lightVertical", "lightDown", "lightUp", "lightGrid", "lightTrellis",
		"gray125", "gray0625"}
)

// biffCellXF is a cell format (XF, MS-XLS 2.4.353) as SpreadsheetML's: its
// font and number format, and its fill, border and alignment written
// out.
type biffCellXF struct {
	font, format        int
	fill, border, xfXML string
}

// readXF reads an XF record.
func readXF(d []byte) (biffCellXF, bool) {
	le := binary.LittleEndian
	if len(d) < 20 {
		return biffCellXF{}, false
	}
	x := biffCellXF{font: int(le.Uint16(d)), format: int(le.Uint16(d[2:]))}
	if x.font >= 4 {
		x.font--
	}
	at := func(list []string, i int) string {
		if i < len(list) {
			return list[i]
		}
		return ""
	}
	sides, more, colors := le.Uint32(d[10:]), le.Uint32(d[14:]), le.Uint16(d[18:])
	var border strings.Builder
	for _, side := range []struct {
		name       string
		style, icv uint32
	}{
		{"left", sides & 0xF, sides >> 16 & 0x7F}, {"right", sides >> 4 & 0xF, sides >> 23 & 0x7F},
		{"top", sides >> 8 & 0xF, more & 0x7F}, {"bottom", sides >> 12 & 0xF, more >> 7 & 0x7F},
	} {
		if style := at(biffBorders, int(side.style)); style != "" {
			border.WriteString("<" + side.name + ` style="` + style + `">` + biffColor("color", int(side.icv)) + "</" + side.name + ">")
		} else {
			border.WriteString("<" + side.name + "/>")
		}
	}
	diag := sides >> 30
	if style := at(biffBorders, int(more>>21&0xF)); style != "" && diag != 0 {
		border.WriteString(`<diagonal style="` + style + `">` + biffColor("color", int(more>>14&0x7F)) + "</diagonal>")
	}
	x.border = "<border"
	if diag&2 != 0 {
		x.border += ` diagonalUp="1"`
	}
	if diag&1 != 0 {
		x.border += ` diagonalDown="1"`
	}
	x.border += ">" + border.String() + "</border>"
	pattern := at(biffPatterns, int(more>>26))
	if pattern == "" {
		pattern = "none"
	}
	x.fill = `<fill><patternFill patternType="` + pattern + `">` + biffColor("fgColor", int(colors&0x7F)) + biffColor("bgColor", int(colors>>7&0x7F)) + "</patternFill></fill>"
	align := `<alignment horizontal="` + at(biffHorizontal, int(d[6]&7)) + `" vertical="` + at(biffVertical, int(d[6]>>4&7)) + `"`
	if d[6]&0x08 != 0 {
		align += ` wrapText="1"`
	}
	if d[8]&0xF != 0 {
		align += ` indent="` + strconv.Itoa(int(d[8]&0xF)) + `"`
	}
	if d[7] != 0 {
		align += ` textRotation="` + strconv.Itoa(int(d[7])) + `"`
	}
	x.xfXML = align + "/>"
	return x, true
}

// biffSheet is a sheet the workbook's globals list: its name, where its
// substream starts, and whether it is a worksheet, and shown.
type biffSheet struct {
	name      string
	at        int
	worksheet bool
	state     string
}

// biffBook is what a workbook's globals substream says: its sheets, its
// shared strings as SpreadsheetML string items, its styles part, and the
// blips its drawing group keeps.
type biffBook struct {
	sheets   []biffSheet
	shared   []string
	date1904 bool
	styles   string
	store    [][]byte
}

// readBook reads a workbook's globals.
func readBook(wb []byte) (biffBook, error) {
	le := binary.LittleEndian
	records := biffRecords(wb, 0)
	if len(records) == 0 || records[0].kind != biffBOF || len(records[0].data) < 4 || le.Uint16(records[0].data) != 0x0600 {
		return biffBook{}, fmt.Errorf("%w: the workbook is not BIFF8", ErrUnsupported)
	}
	var book biffBook
	var fonts []string
	var xfs []biffCellXF
	var formats strings.Builder
	var palette []int
	for _, r := range records {
		d := r.data
		switch r.kind {
		case biffFilePass:
			return biffBook{}, fmt.Errorf("%w: the workbook is encrypted", ErrUnsupported)
		case biffDateMode:
			book.date1904 = len(d) >= 2 && le.Uint16(d) == 1
		case biffFont:
			fonts = append(fonts, readFont(d))
		case biffFormat:
			if len(d) < 5 {
				continue
			}
			if code, ok := shortString(d[2:], true); ok && len(code) <= xlsxMaxFormat {
				formats.WriteString(`<numFmt numFmtId="` + strconv.Itoa(int(le.Uint16(d))) + `" formatCode="` + xmlAttr(code) + `"/>`)
			}
		case biffXF:
			if x, ok := readXF(d); ok {
				xfs = append(xfs, x)
			}
		case biffPalette:
			if len(d) < 2 {
				continue
			}
			for i := range min(int(le.Uint16(d)), (len(d)-2)/4) {
				palette = append(palette, int(le.Uint32(d[2+4*i:])))
			}
		case biffBoundSheet:
			if len(d) < 8 || len(book.sheets) >= xlsxMaxSheet {
				continue
			}
			name, _ := shortString(d[6:], false)
			state := [...]string{"visible", "hidden", "veryHidden", "visible"}[d[4]&3]
			book.sheets = append(book.sheets, biffSheet{name: name, at: int(le.Uint32(d)), worksheet: d[5] == 0, state: state})
		case biffSST:
			book.shared = readSST(r, fonts)
		}
	}
	book.styles = stylesPart(fonts, xfs, formats.String(), palette)
	book.store = readXLSStore(records)
	return book, nil
}

// readSST reads the shared string table (SST, MS-XLS 2.4.265) and its
// continuations: each string as a SpreadsheetML string item, its
// formatting runs in the fonts they name (BIFF counting past a font 4
// it never has).
func readSST(r biffRecord, fonts []string) []string {
	if len(r.data) < 8 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(r.data[4:]))
	s := &biffReader{parts: append([][]byte{r.data[8:]}, r.more...)}
	out := make([]string, 0, min(n, 1<<16))
	for range n {
		b, ok := s.bytes(2)
		if !ok {
			break
		}
		text, runs, ok := s.unicode(int(binary.LittleEndian.Uint16(b)))
		if !ok {
			break
		}
		for i := range runs {
			if runs[i][1] >= 4 {
				runs[i][1]--
			}
		}
		out = append(out, stringItem(text, runs, fonts))
	}
	return out
}

// stringItem is a string as a SpreadsheetML string item: its text, or
// its runs, each in the font of fonts its formatting run names (a
// character index and an index into fonts).
func stringItem(text string, runs [][2]int, fonts []string) string {
	if len(runs) == 0 {
		return `<si><t xml:space="preserve">` + xmlText(text) + "</t></si>"
	}
	units := utf16.Encode([]rune(text))
	var b strings.Builder
	b.WriteString("<si>")
	cut := func(from, to int, font string) {
		from, to = max(0, min(from, len(units))), max(0, min(to, len(units)))
		if from >= to {
			return
		}
		b.WriteString("<r>")
		if font != "" {
			b.WriteString("<rPr>" + font + "</rPr>")
		}
		b.WriteString(`<t xml:space="preserve">` + xmlText(string(utf16.Decode(units[from:to]))) + "</t></r>")
	}
	cut(0, runs[0][0], "")
	for i, r := range runs {
		end := len(units)
		if i+1 < len(runs) {
			end = runs[i+1][0]
		}
		f := ""
		if r[1] >= 0 && r[1] < len(fonts) {
			f = fonts[r[1]]
		}
		cut(r[0], end, f)
	}
	b.WriteString("</si>")
	return b.String()
}

// stylesPart is the styles part of a workbook's fonts, cell formats,
// number formats and palette: a fill and a border for each cell format.
func stylesPart(fonts []string, xfs []biffCellXF, formats string, palette []int) string {
	var b strings.Builder
	b.WriteString(`<styleSheet><numFmts>` + formats + "</numFmts><fonts>")
	for _, f := range fonts {
		b.WriteString("<font>" + f + "</font>")
	}
	b.WriteString("</fonts><fills>")
	for _, x := range xfs {
		b.WriteString(x.fill)
	}
	b.WriteString("</fills><borders>")
	for _, x := range xfs {
		b.WriteString(x.border)
	}
	b.WriteString("</borders><cellXfs>")
	for i, x := range xfs {
		b.WriteString(`<xf numFmtId="` + strconv.Itoa(x.format) + `" fontId="` + strconv.Itoa(x.font) + `" fillId="` + strconv.Itoa(i) +
			`" borderId="` + strconv.Itoa(i) + `">` + x.xfXML + "</xf>")
	}
	b.WriteString("</cellXfs>")
	if len(palette) > 0 {
		b.WriteString("<colors><indexedColors>")
		for _, c := range xlsxIndexed[:8] {
			b.WriteString(`<rgbColor rgb="FF` + strings.ToUpper(c[1:]) + `"/>`)
		}
		for _, c := range palette {
			b.WriteString(`<rgbColor rgb="FF` + fmt.Sprintf("%02X%02X%02X", c&0xFF, c>>8&0xFF, c>>16&0xFF) + `"/>`)
		}
		b.WriteString("</indexedColors></colors>")
	}
	b.WriteString("</styleSheet>")
	return b.String()
}

// biffCell is a cell of a sheet: its column, its cell format, and its
// value as SpreadsheetML gives it (its type and its v or is element).
type biffCell struct {
	col, xf int
	kind    string
	value   string
}

// biffErrors are the error values a cell may hold, by their codes.
var biffErrors = map[byte]string{0x00: "#NULL!", 0x07: "#DIV/0!", 0x0F: "#VALUE!", 0x17: "#REF!", 0x1D: "#NAME?", 0x24: "#NUM!", 0x2A: "#N/A"}

// rkNumber is the number an RK value (MS-XLS 2.5.217) stands for.
func rkNumber(v uint32) float64 {
	var n float64
	if v&2 != 0 {
		n = float64(int32(v) >> 2)
	} else {
		n = math.Float64frombits(uint64(v&^3) << 32)
	}
	if v&1 != 0 {
		n = float64(n / (100))
	}
	return n
}

// number is a number as a cell's value.
func number(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return ""
	}
	return "<v>" + strconv.FormatFloat(n, 'g', -1, 64) + "</v>"
}

// cellName is the A1 name of the cell at col, row (from zero).
func cellName(col, row int) string {
	name := ""
	for col++; col > 0; col = (col - 1) / 26 {
		name = string(rune('A'+(col-1)%26)) + name
	}
	return name + strconv.Itoa(row+1)
}

// worksheetPart reads a worksheet's substream into a worksheet part, and the
// relationships its hyperlinks leave the workbook by and the drawing it
// places its pictures in, which art writes.
func worksheetPart(records []biffRecord, art *xlsArt) (string, string) {
	le := binary.LittleEndian
	g := newGridSheet(biffMaxRows, biffMaxCols)
	var rels strings.Builder
	defWidth, stdWidth := -1, -1
	formula := -1
	formulaRow := 0
	put := g.put
	for _, r := range records {
		d := r.data
		cell := func() (int, int, int, bool) {
			if len(d) < 6 {
				return 0, 0, 0, false
			}
			return int(le.Uint16(d)), int(le.Uint16(d[2:])), int(le.Uint16(d[4:])), true
		}
		switch r.kind {
		case biffLabelSST:
			if row, col, xf, ok := cell(); ok && len(d) >= 10 {
				put(row, biffCell{col: col, xf: xf, kind: "s", value: "<v>" + strconv.Itoa(int(le.Uint32(d[6:]))) + "</v>"})
			}
		case biffLabel:
			if row, col, xf, ok := cell(); ok {
				text, _ := shortString(d[6:], true)
				put(row, biffCell{col: col, xf: xf, kind: "inlineStr", value: `<is><t xml:space="preserve">` + xmlText(text) + "</t></is>"})
			}
		case biffNumber:
			if row, col, xf, ok := cell(); ok && len(d) >= 14 {
				put(row, biffCell{col: col, xf: xf, value: number(math.Float64frombits(le.Uint64(d[6:])))})
			}
		case biffRK:
			if row, col, xf, ok := cell(); ok && len(d) >= 10 {
				put(row, biffCell{col: col, xf: xf, value: number(rkNumber(le.Uint32(d[6:])))})
			}
		case biffMulRK:
			if row, col, _, ok := cell(); ok {
				for i := 0; 4+6*i+6 <= len(d)-2; i++ {
					e := d[4+6*i:]
					put(row, biffCell{col: col + i, xf: int(le.Uint16(e)), value: number(rkNumber(le.Uint32(e[2:])))})
				}
			}
		case biffBlank:
			if row, col, xf, ok := cell(); ok {
				put(row, biffCell{col: col, xf: xf})
			}
		case biffMulBlank:
			if row, col, _, ok := cell(); ok {
				for i := 0; 4+2*i+2 <= len(d)-2; i++ {
					put(row, biffCell{col: col + i, xf: int(le.Uint16(d[4+2*i:]))})
				}
			}
		case biffBoolErr:
			if row, col, xf, ok := cell(); ok && len(d) >= 8 {
				put(row, boolErr(col, xf, d[6], d[7] != 0))
			}
		case biffFormula:
			row, col, xf, ok := cell()
			if !ok || len(d) < 14 {
				continue
			}
			v := d[6:14]
			c := biffCell{col: col, xf: xf}
			switch {
			case le.Uint16(v[6:]) != 0xFFFF:
				c.value = number(math.Float64frombits(le.Uint64(v)))
			case v[0] == 0:
				formula, formulaRow = col, row
				c.kind = "str"
			case v[0] == 1, v[0] == 2:
				c = boolErr(col, xf, v[2], v[0] == 2)
			case v[0] == 3:
				c.kind, c.value = "str", "<v></v>"
			}
			put(row, c)
		case biffString:
			if formula < 0 {
				continue
			}
			text, _ := shortString(d, true)
			g.lastValue(formulaRow, formula, `<v xml:space="preserve">`+xmlText(text)+"</v>")
			formula = -1
		case biffRow:
			if len(d) >= 16 {
				flags := d[12]
				g.row(int(le.Uint16(d)), gridRow{twips: int(le.Uint16(d[6:]) & 0x7FFF), hidden: flags&0x20 != 0, sized: flags&0x40 != 0})
			}
		case biffColInfo:
			if len(d) >= 10 {
				g.col(int(le.Uint16(d)), int(le.Uint16(d[2:])), int(le.Uint16(d[4:])), le.Uint16(d[8:])&1 != 0)
			}
		case biffDefColWidth:
			if len(d) >= 2 {
				defWidth = int(le.Uint16(d))
			}
		case biffStdWidth:
			if len(d) >= 2 {
				stdWidth = int(le.Uint16(d))
			}
		case biffDefRow:
			if len(d) >= 4 {
				g.defaultRow(int(le.Uint16(d[2:])))
			}
		case biffWindow2:
			if len(d) >= 2 {
				g.grid = le.Uint16(d)&0x02 != 0
			}
		case biffMerged:
			if len(d) < 2 {
				continue
			}
			for i := range min(int(le.Uint16(d)), (len(d)-2)/8) {
				e := d[2+8*i:]
				g.merge(int(le.Uint16(e)), int(le.Uint16(e[2:])), int(le.Uint16(e[4:])), int(le.Uint16(e[6:])))
			}
		case biffHLink:
			if link, ok := readLink(slices.Concat(append([][]byte{d}, r.more...)...)); ok {
				id := ""
				if link.url != "" {
					id = "rId" + strconv.Itoa(strings.Count(rels.String(), "<Relationship ")+1)
					rels.WriteString(`<Relationship Id="` + id + `" Type="` + relNS + `/hyperlink" Target="` + xmlAttr(link.url) + `" TargetMode="External"/>`)
				}
				g.link(link.row, link.col, id, link.location)
			}
		}
	}
	if defWidth >= 0 {
		g.format += ` baseColWidth="` + strconv.Itoa(defWidth) + `"`
	}
	if stdWidth >= 0 {
		g.format += ` defaultColWidth="` + strconv.FormatFloat(float64(float64(stdWidth)/256), 'f', -1, 64) + `"`
	}
	part := g.part()
	if pixs := readXLSDrawing(records); len(pixs) > 0 {
		if target := art.sheet(pixs, part); target != "" {
			g.drawing = xlsDrawingID
			part = g.part()
			rels.WriteString(`<Relationship Id="` + xlsDrawingID + `" Type="` + relNS + `/drawing" Target="` + xmlAttr(target) + `"/>`)
		}
	}
	if rels.Len() == 0 {
		return part, ""
	}
	return part, relsOpen + rels.String() + "</Relationships>"
}

// gridSheet is a worksheet read from a binary workbook, written as the
// SpreadsheetML part the workbook reader lays out: its cells by row, its
// rows' heights and visibility, its columns, merged ranges, hyperlinks
// (by relationship and location), whether it shows gridlines, its
// drawing by relationship, and its default sizes (sheetFormatPr attributes);
// rows and columns past its bounds are left out.
type gridSheet struct {
	rows                map[int][]biffCell
	props               map[int]gridRow
	cols, merges, links strings.Builder
	drawing             string
	grid                bool
	format              string
	maxRows, maxCols    int
}

// gridRow is a row's height in twips, and whether it is hidden or of a
// height set by hand.
type gridRow struct {
	twips         int
	hidden, sized bool
}

// newGridSheet is an empty worksheet of at most rows by cols cells.
func newGridSheet(rows, cols int) *gridSheet {
	return &gridSheet{rows: map[int][]biffCell{}, props: map[int]gridRow{}, grid: true, maxRows: rows, maxCols: cols}
}

// put sets a cell of a row.
func (g *gridSheet) put(row int, c biffCell) {
	if row < 0 || row >= g.maxRows || c.col < 0 || c.col >= g.maxCols {
		return
	}
	g.rows[row] = append(g.rows[row], c)
}

// lastValue sets the value of the cell last put in row, if it is in col.
func (g *gridSheet) lastValue(row, col int, value string) {
	if cells := g.rows[row]; len(cells) > 0 && cells[len(cells)-1].col == col {
		cells[len(cells)-1].value = value
	}
}

// row sets a row's properties.
func (g *gridSheet) row(row int, p gridRow) {
	if row >= 0 && row < g.maxRows {
		g.props[row] = p
	}
}

// col sets columns first to last a width in 256ths of a character, and
// hidden.
func (g *gridSheet) col(first, last, width int, hidden bool) {
	last = min(last, g.maxCols-1)
	if first < 0 || first > last {
		return
	}
	g.cols.WriteString(`<col min="` + strconv.Itoa(first+1) + `" max="` + strconv.Itoa(last+1) + `" width="` +
		strconv.FormatFloat(float64(float64(width)/256), 'f', -1, 64) + `"`)
	if hidden {
		g.cols.WriteString(` hidden="1"`)
	}
	g.cols.WriteString("/>")
}

// defaultRow sets the height in twips a row takes by default.
func (g *gridSheet) defaultRow(twips int) {
	g.format += ` defaultRowHeight="` + strconv.FormatFloat(float64(float64(twips)/20), 'f', -1, 64) + `"`
}

// merge merges the range of rows r0 to r1 and columns c0 to c1.
func (g *gridSheet) merge(r0, r1, c0, c1 int) {
	g.merges.WriteString(`<mergeCell ref="` + cellName(c0, r0) + ":" + cellName(c1, r1) + `"/>`)
}

// link links the cell at row, col out through relationship id and to
// location, each where it is not "".
func (g *gridSheet) link(row, col int, id, location string) {
	g.links.WriteString(`<hyperlink ref="` + cellName(col, row) + `"`)
	if id != "" {
		g.links.WriteString(` r:id="` + xmlAttr(id) + `"`)
	}
	if location != "" {
		g.links.WriteString(` location="` + xmlAttr(location) + `"`)
	}
	g.links.WriteString("/>")
}

// part is the worksheet part.
func (g *gridSheet) part() string {
	var b strings.Builder
	b.WriteString(`<worksheet xmlns:r="` + relNS + `"><sheetViews><sheetView showGridLines="` + map[bool]string{true: "1", false: "0"}[g.grid] + `"/></sheetViews>`)
	b.WriteString("<sheetFormatPr" + g.format + "/>")
	if g.cols.Len() > 0 {
		b.WriteString("<cols>" + g.cols.String() + "</cols>")
	}
	b.WriteString("<sheetData>")
	at := make([]int, 0, len(g.rows)+len(g.props))
	for row := range g.rows {
		at = append(at, row)
	}
	for row, p := range g.props {
		if _, ok := g.rows[row]; !ok && (p.hidden || p.sized) {
			at = append(at, row)
		}
	}
	slices.Sort(at)
	for _, row := range at {
		b.WriteString(`<row r="` + strconv.Itoa(row+1) + `"`)
		if p, ok := g.props[row]; ok {
			if p.sized || p.hidden {
				b.WriteString(` ht="` + strconv.FormatFloat(float64(float64(p.twips)/20), 'f', -1, 64) + `" customHeight="1"`)
			}
			if p.hidden {
				b.WriteString(` hidden="1"`)
			}
		}
		b.WriteString(">")
		cells := g.rows[row]
		slices.SortStableFunc(cells, func(x, y biffCell) int { return x.col - y.col })
		for _, c := range cells {
			b.WriteString(`<c r="` + cellName(c.col, row) + `" s="` + strconv.Itoa(c.xf) + `"`)
			if c.kind != "" {
				b.WriteString(` t="` + c.kind + `"`)
			}
			b.WriteString(">" + c.value + "</c>")
		}
		b.WriteString("</row>")
	}
	b.WriteString("</sheetData>")
	if g.merges.Len() > 0 {
		b.WriteString("<mergeCells>" + g.merges.String() + "</mergeCells>")
	}
	if g.links.Len() > 0 {
		b.WriteString("<hyperlinks>" + g.links.String() + "</hyperlinks>")
	}
	if g.drawing != "" {
		b.WriteString(`<drawing r:id="` + g.drawing + `"/>`)
	}
	b.WriteString("</worksheet>")
	return b.String()
}

// boolErr is a cell of a logical value or an error code.
func boolErr(col, xf int, v byte, isErr bool) biffCell {
	if !isErr {
		return biffCell{col: col, xf: xf, kind: "b", value: "<v>" + strconv.Itoa(int(min(v, 1))) + "</v>"}
	}
	name, ok := biffErrors[v]
	if !ok {
		name = "#N/A"
	}
	return biffCell{col: col, xf: xf, kind: "e", value: "<v>" + xmlText(name) + "</v>"}
}

// biffLink is a hyperlink (HLink, MS-XLS 2.4.140): the cell it starts
// at, where it leads out of the workbook, and the place in it.
type biffLink struct {
	row, col      int
	url, location string
}

// The monikers a hyperlink names its target by: a URL and a file.
var (
	urlMoniker  = []byte{0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}
	fileMoniker = []byte{0x03, 0x03, 0, 0, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}
)

// readLink reads an HLINK record's range and its Hyperlink Object
// (MS-OSHARED 2.3.7.1): its URL or file moniker, or its moniker saved as
// a string, and its location.
func readLink(d []byte) (biffLink, bool) {
	le := binary.LittleEndian
	if len(d) < 32 {
		return biffLink{}, false
	}
	l := biffLink{row: int(le.Uint16(d)), col: int(le.Uint16(d[4:]))}
	flags := le.Uint32(d[28:])
	at := 32
	str := func() (string, bool) {
		if at+4 > len(d) {
			return "", false
		}
		n := int(le.Uint32(d[at:]))
		if n < 0 || n > (len(d)-at-4)/2 {
			return "", false
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = le.Uint16(d[at+4+2*i:])
		}
		at += 4 + 2*n
		return strings.TrimRight(string(utf16.Decode(units)), "\x00"), true
	}
	for _, f := range []uint32{0x10, 0x80} {
		if flags&f != 0 {
			if _, ok := str(); !ok {
				return biffLink{}, false
			}
		}
	}
	if flags&0x01 != 0 {
		switch {
		case flags&0x100 != 0:
			s, ok := str()
			if !ok {
				return biffLink{}, false
			}
			l.url = s
		case at+16 <= len(d) && string(d[at:at+16]) == string(urlMoniker):
			at += 16
			if at+4 > len(d) {
				return biffLink{}, false
			}
			n := int(le.Uint32(d[at:]))
			at += 4
			if n < 0 || at+n > len(d) {
				return biffLink{}, false
			}
			units := make([]uint16, n/2)
			for i := range units {
				units[i] = le.Uint16(d[at+2*i:])
			}
			l.url, _, _ = strings.Cut(string(utf16.Decode(units)), "\x00")
			at += n
		case at+16 <= len(d) && string(d[at:at+16]) == string(fileMoniker):
			at += 16
			if at+6 > len(d) {
				return biffLink{}, false
			}
			up := int(le.Uint16(d[at:]))
			n := int(le.Uint32(d[at+2:]))
			at += 6
			if n < 0 || at+n > len(d) {
				return biffLink{}, false
			}
			path, _, _ := strings.Cut(string(d[at:at+n]), "\x00")
			at += n + 24
			if at+4 <= len(d) {
				if size := int(le.Uint32(d[at:])); size >= 6 && at+4+size <= len(d) {
					units := make([]uint16, int(le.Uint32(d[at+4:]))/2)
					if at+10+2*len(units) <= len(d) {
						for i := range units {
							units[i] = le.Uint16(d[at+10+2*i:])
						}
						path = string(utf16.Decode(units))
					}
					at += 4 + size
				} else {
					at += 4
				}
			}
			l.url = strings.Repeat("../", min(up, 64)) + strings.ReplaceAll(path, `\`, "/")
		default:
			return biffLink{}, false
		}
	}
	if flags&0x08 != 0 {
		s, ok := str()
		if !ok {
			return biffLink{}, false
		}
		l.location = s
	}
	return l, l.url != "" || l.location != ""
}

// xmlText is text as XML character data, the characters XML cannot hold
// left out.
func xmlText(s string) string {
	return esc(strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s))
}

// xmlAttr is text as an XML attribute's value.
func xmlAttr(s string) string {
	return strings.NewReplacer("\t", "&#9;", "\n", "&#10;", "\r", "&#13;").Replace(xmlText(s))
}

// openXLS reads an Excel 97–2003 workbook (BIFF8): its globals and its
// worksheets made the SpreadsheetML parts the workbook reader lays out,
// its title and author from its summary information.
func openXLS(f *cfb.Reader) (*Document, error) {
	wb, err := f.ReadFile("Workbook", docMaxStream)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the Workbook stream: %w", ErrInvalid, err)
	}
	book, err := readBook(wb)
	if err != nil {
		return nil, err
	}
	parts := map[string][]byte{"xl/styles.xml": []byte(book.styles)}
	art := &xlsArt{store: book.store, media: map[uint32]string{}, parts: map[string][]byte{}}
	var sheets, rels strings.Builder
	for i, s := range book.sheets {
		if !s.worksheet {
			continue
		}
		n := strconv.Itoa(i + 1)
		part, links := worksheetPart(biffRecords(wb, s.at), art)
		parts["xl/worksheets/sheet"+n+".xml"] = []byte(part)
		if links != "" {
			parts["xl/worksheets/_rels/sheet"+n+".xml.rels"] = []byte(links)
		}
		sheets.WriteString(`<sheet name="` + xmlAttr(s.name) + `" state="` + s.state + `" r:id="s` + n + `"/>`)
		rels.WriteString(`<Relationship Id="s` + n + `" Target="worksheets/sheet` + n + `.xml"/>`)
	}
	parts["xl/styles.xml"] = []byte(book.styles)
	maps.Copy(parts, art.parts)
	pr := ""
	if book.date1904 {
		pr = `<workbookPr date1904="1"/>`
	}
	parts["xl/workbook.xml"] = []byte(`<workbook xmlns:r="` + relNS + `">` + pr + "<sheets>" + sheets.String() + "</sheets></workbook>")
	parts["xl/_rels/workbook.xml.rels"] = []byte(`<Relationships>` + rels.String() + "</Relationships>")
	var shared strings.Builder
	shared.WriteString("<sst>")
	for _, s := range book.shared {
		shared.WriteString(s)
	}
	shared.WriteString("</sst>")
	parts["xl/sharedStrings.xml"] = []byte(shared.String())
	d, err := openXLSX(&ooxml{mem: parts})
	if err != nil {
		return nil, err
	}
	d.kind, d.meta = KindXLS, readSummary(f)
	return d, nil
}
