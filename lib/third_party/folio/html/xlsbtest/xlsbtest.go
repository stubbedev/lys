// Package xlsbtest writes Excel binary workbooks (.xlsb) for tests: a
// zip of BIFF12 workbook, styles, shared strings and worksheet parts
// with their relationships.
package xlsbtest

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"math"
	"strconv"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
)

// Record is a BIFF12 record of a type and data: its type and size each
// written seven bits a byte.
func Record(kind int, data []byte) []byte {
	var out []byte
	varint := func(v int) {
		for {
			c := byte(v & 0x7F)
			v >>= 7
			if v == 0 {
				out = append(out, c)
				return
			}
			out = append(out, c|0x80)
		}
	}
	varint(kind)
	varint(len(data))
	return append(out, data...)
}

func u8(b []byte, v int) []byte  { return append(b, intconv.Must[byte](v)) }
func u16(b []byte, v int) []byte { return binary.LittleEndian.AppendUint16(b, intconv.Must[uint16](v)) }
func u32(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, intconv.Must[uint32](v)) }

// wide appends an XLWideString.
func wide(b []byte, s string) []byte {
	units := utf16.Encode([]rune(s))
	b = u32(b, len(units))
	for _, u := range units {
		b = u16(b, int(u))
	}
	return b
}

// cell is a Cell of a column and a cell format.
func cell(col, xf int) []byte { return u32(u32(nil, col), xf) }

// RGB is a BrtColor of red, green and blue; Auto an automatic one.
func RGB(r, g, b byte) []byte { return []byte{0x05, 0, 0, 0, r, g, b, 0xFF} }

// Auto is an automatic BrtColor.
func Auto() []byte { return make([]byte, 8) }

// Font is a BrtFont of a size in points, bold, italic, a colour and a
// typeface.
func Font(size int, bold, italic bool, color []byte, name string) []byte {
	weight, grbit := 400, 0
	if bold {
		weight = 700
	}
	if italic {
		grbit = 0x02
	}
	d := u16(u16(u16(u16(nil, size*20), grbit), weight), 0)
	d = append(d, 0, 0, 0, 0)
	d = append(d, color...)
	return Record(43, wide(append(d, 0), name))
}

// Fill is a BrtFill of a pattern (BIFF's order: 0 none, 1 solid) in a
// foreground and a background colour.
func Fill(pattern int, fore, back []byte) []byte {
	d := append(append(u32(nil, pattern), fore...), back...)
	return Record(45, append(d, make([]byte, 4+8+32+4)...))
}

// Border is a BrtBorder of four sides' styles (top, bottom, left,
// right; 1 thin, 2 medium, 6 double) in one colour.
func Border(styles [4]int, color []byte) []byte {
	d := []byte{0}
	for _, s := range append(styles[:], 0) {
		d = append(append(d, intconv.Must[byte](s), 0), color...)
	}
	return Record(46, d)
}

// XF is a BrtXF of a number format, font, fill and border, horizontal
// alignment (0 general, 1 left, 2 centre, 3 right) and wrapping.
func XF(format, font, fill, border, align int, wrap bool) []byte {
	flags := align | 2<<3
	if wrap {
		flags |= 0x40
	}
	d := u16(u16(u16(u16(u16(nil, 0), format), font), fill), border)
	d = append(d, 0, 0)
	return Record(47, append(u16(d, flags), 0, 0))
}

// Format is a BrtFmt of an identifier and a code.
func Format(id int, code string) []byte { return Record(44, wide(u16(nil, id), code)) }

// String is a BrtSSTItem of text and its runs: pairs of a character
// index and a font.
func String(text string, runs ...[2]int) []byte {
	if len(runs) == 0 {
		return Record(19, wide([]byte{0}, text))
	}
	d := u32(wide([]byte{1}, text), len(runs))
	for _, r := range runs {
		d = u16(u16(d, r[0]), r[1])
	}
	return Record(19, d)
}

// Row is a BrtRowHdr of a row, its height in twips, hidden, and of a
// height set by hand.
func Row(row, twips int, hidden, custom bool) []byte {
	flags := 0
	if hidden {
		flags |= 0x10
	}
	if custom {
		flags |= 0x20
	}
	return Record(0, u32(u8(u8(u8(u16(u32(u32(nil, row), 0), twips), 0), flags), 0), 0))
}

// Blank is a BrtCellBlank.
func Blank(col, xf int) []byte { return Record(1, cell(col, xf)) }

// RK is a BrtCellRk of an integer.
func RK(col, xf, n int) []byte { return Record(2, u32(cell(col, xf), n<<2|2)) }

// Error is a BrtCellError of an error code.
func Error(col, xf int, code byte) []byte { return Record(3, append(cell(col, xf), code)) }

// Bool is a BrtCellBool.
func Bool(col, xf int, v bool) []byte {
	b := byte(0)
	if v {
		b = 1
	}
	return Record(4, append(cell(col, xf), b))
}

// Real is a BrtCellReal.
func Real(col, xf int, v float64) []byte {
	return Record(5, binary.LittleEndian.AppendUint64(cell(col, xf), math.Float64bits(v)))
}

// Text is a BrtCellSt of text.
func Text(col, xf int, text string) []byte { return Record(6, wide(cell(col, xf), text)) }

// Shared is a BrtCellIsst of shared string i.
func Shared(col, xf, i int) []byte { return Record(7, u32(cell(col, xf), i)) }

// FormulaString is a BrtFmlaString whose cached result is text.
func FormulaString(col, xf int, text string) []byte {
	return Record(8, append(wide(cell(col, xf), text), 0, 0, 0, 0, 0, 0))
}

// FormulaNumber is a BrtFmlaNum whose cached result is a number.
func FormulaNumber(col, xf int, v float64) []byte {
	return Record(9, append(binary.LittleEndian.AppendUint64(cell(col, xf), math.Float64bits(v)), 0, 0, 0, 0, 0, 0))
}

// ColInfo is a BrtColInfo of columns first to last a width in 256ths
// of a character, hidden.
func ColInfo(first, last, width int, hidden bool) []byte {
	flags := 0
	if hidden {
		flags = 1
	}
	return Record(60, u16(u32(u32(u32(u32(nil, first), last), width), 0), flags))
}

// View is a BrtWsView showing gridlines or not.
func View(grid bool) []byte {
	flags := 0x3B8
	if grid {
		flags |= 0x04
	}
	return Record(137, append(u16(nil, flags), make([]byte, 28)...))
}

// Merge is a BrtMergeCell of rows r0 to r1 and columns c0 to c1.
func Merge(r0, r1, c0, c1 int) []byte { return Record(176, u32(u32(u32(u32(nil, r0), r1), c0), c1)) }

// Link is a BrtHLink from the cell at row, col through relationship id
// and to location, each "" for none.
func Link(row, col int, id, location string) []byte {
	d := u32(u32(u32(u32(nil, row), row), col), col)
	if id == "" {
		d = u32(d, 0xFFFFFFFF)
	} else {
		d = wide(d, id)
	}
	return Record(494, wide(wide(wide(d, location), ""), ""))
}

// Sheet is a worksheet: its name, whether it is hidden, its records,
// and the external links its relationships hold, by identifier.
type Sheet struct {
	Name    string
	Hidden  bool
	Records [][]byte
	Links   map[string]string
}

// Book is a workbook: its styles records, its shared strings, its
// sheets, and its title.
type Book struct {
	Styles  [][]byte
	Strings [][]byte
	Sheets  []Sheet
	Title   string
}

// Build writes b as a zip of BIFF12 parts.
func Build(b Book) []byte {
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	files := map[string][]byte{
		"[Content_Types].xml": []byte(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`),
		"docProps/core.xml": []byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
			`xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + b.Title + `</dc:title></cp:coreProperties>`),
	}
	join := func(rs [][]byte) []byte { return bytes.Join(rs, nil) }
	var wb, rels []byte
	wb = append(wb, Record(153, u32(nil, 0))...)
	rels = append(rels, `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`...)
	for i, s := range b.Sheets {
		n := strconv.Itoa(i + 1)
		state := 0
		if s.Hidden {
			state = 1
		}
		wb = append(wb, Record(156, wide(wide(u32(u32(nil, state), i+1), "rId"+n), s.Name))...)
		rels = append(rels, `<Relationship Id="rId`+n+`" Type="`+rel+`/worksheet" Target="worksheets/sheet`+n+`.bin"/>`...)
		files["xl/worksheets/sheet"+n+".bin"] = join(s.Records)
		if len(s.Links) > 0 {
			sheetRels := []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
			for id, url := range s.Links {
				sheetRels = append(sheetRels, `<Relationship Id="`+id+`" Type="`+rel+`/hyperlink" Target="`+url+`" TargetMode="External"/>`...)
			}
			files["xl/worksheets/_rels/sheet"+n+".bin.rels"] = append(sheetRels, "</Relationships>"...)
		}
	}
	rels = append(rels, `<Relationship Id="rS" Type="`+rel+`/styles" Target="styles.bin"/>`+
		`<Relationship Id="rT" Type="`+rel+`/sharedStrings" Target="sharedStrings.bin"/></Relationships>`...)
	files["xl/workbook.bin"] = wb
	files["xl/_rels/workbook.bin.rels"] = rels
	files["xl/styles.bin"] = join(b.Styles)
	files["xl/sharedStrings.bin"] = join(b.Strings)
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, name := range []string{"[Content_Types].xml", "docProps/core.xml", "xl/workbook.bin", "xl/_rels/workbook.bin.rels", "xl/styles.bin", "xl/sharedStrings.bin"} {
		write(z, name, files[name])
		delete(files, name)
	}
	for i := range b.Sheets {
		n := strconv.Itoa(i + 1)
		for _, name := range []string{"xl/worksheets/sheet" + n + ".bin", "xl/worksheets/_rels/sheet" + n + ".bin.rels"} {
			if data, ok := files[name]; ok {
				write(z, name, data)
			}
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// write writes a file to a zip.
func write(z *zip.Writer, name string, data []byte) {
	w, err := z.Create(name)
	if err != nil {
		panic(err)
	}
	if _, err := w.Write(data); err != nil {
		panic(err)
	}
}

// Sample is an Excel binary workbook titled "Ledger" of three sheets.
// Data: a bold centred heading, an inline string, a number as a percent
// to one place, an RK integer, a logical, an error, a formula's cached
// number and text, a hidden row, a rich string of a red italic run, a
// cell filled yellow with thin borders and a blank one beside it merged
// with the row below, a column 20 characters wide, a link out of the
// workbook and one to the second sheet. Other: one cell, without
// gridlines. Secret: one cell, hidden.
func Sample() []byte {
	return Build(Book{
		Title: "Ledger",
		Styles: [][]byte{
			Format(164, "0.0%"),
			Font(11, false, false, Auto(), "Calibri"),
			Font(11, true, false, Auto(), "Calibri"),
			Font(11, false, true, RGB(255, 0, 0), "Calibri"),
			Fill(0, Auto(), Auto()), Fill(1, RGB(255, 255, 0), Auto()),
			Border([4]int{}, Auto()), Border([4]int{1, 1, 1, 1}, RGB(0, 0, 0)),
			Record(626, u32(nil, 1)), XF(0, 0, 0, 0, 0, false), Record(627, nil),
			Record(617, u32(nil, 4)),
			XF(0, 0, 0, 0, 0, false), XF(0, 1, 0, 0, 2, false), XF(0, 0, 1, 1, 0, false), XF(164, 0, 0, 0, 0, false),
			Record(618, nil),
		},
		Strings: [][]byte{String("Header"), String("Rich text", [2]int{0, 0}, [2]int{5, 2})},
		Sheets: []Sheet{
			{Name: "Data", Links: map[string]string{"rL": "https://example.com/b"}, Records: [][]byte{
				View(true), ColInfo(0, 0, 20*256, false),
				Row(0, 300, false, false), Shared(0, 1, 0), Text(1, 0, "inline"),
				Row(1, 300, false, false), Real(0, 3, 0.125), RK(1, 0, 42), Bool(2, 0, true), Error(3, 0, 0x07),
				FormulaNumber(4, 0, 3), FormulaString(5, 0, "cached"),
				Row(2, 300, true, false), Text(0, 0, "Hidden row"),
				Row(3, 600, false, true), Shared(0, 0, 1), Text(1, 2, "Filled"), Blank(2, 2),
				Row(4, 300, false, false), Text(0, 0, "Link"), Text(1, 0, "To Other"),
				Merge(3, 4, 2, 3),
				Link(4, 0, "rL", ""), Link(4, 1, "", "Other!A1"),
			}},
			{Name: "Other", Records: [][]byte{View(false), Row(0, 300, false, false), Text(0, 0, "Second sheet")}},
			{Name: "Secret", Hidden: true, Records: [][]byte{Row(0, 300, false, false), Text(0, 0, "Hidden sheet")}},
		},
	})
}
