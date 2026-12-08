// Package xlstest writes Excel 97–2003 (.xls, BIFF8) workbooks for
// tests: a globals substream of fonts, number formats, cell formats, a
// palette, the sheets and the shared strings, and a substream of records
// for each sheet, in a compound file.
package xlstest

import (
	"encoding/binary"
	"math"
	"slices"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/intconv"
)

// Font is a font: its typeface, size in points, weight and styles, its
// underline (1 single, 2 double), script (1 super, 2 sub) and colour
// (a palette index, 0x7FFF automatic).
type Font struct {
	Name                 string
	Size                 int
	Bold, Italic, Strike bool
	Underline            byte
	Script               uint16
	Color                uint16
}

// XF is a cell format: its font (its index as BIFF counts, skipping 4),
// number format, horizontal (0 general, 1 left, 2 center, 3 right) and
// vertical (0 top, 1 center, 2 bottom) alignment, wrapping, indent and
// rotation; its fill pattern (1 solid) in its fore- and background
// colours; and its borders' styles (left, right, top, bottom; 1 thin,
// 2 medium, 6 double) in one colour.
type XF struct {
	Font, Format  uint16
	HAlign        byte
	VAlign        byte
	Wrap          bool
	Indent        byte
	Rotation      byte
	Pattern       byte
	Fore, Back    byte
	Borders       [4]byte
	BorderColor   byte
	DiagonalStyle byte
}

// Format is a number format of an identifier.
type Format struct {
	ID   uint16
	Code string
}

// String is a shared string, and its formatting runs: the character
// each starts at and its font.
type String struct {
	Text string
	Runs [][2]uint16
}

// Sheet is a worksheet: its name, whether it is hidden, and the records
// of its substream between its BOF and EOF.
type Sheet struct {
	Name    string
	Hidden  bool
	Records [][]byte
}

// Book is a workbook: its fonts, number formats, cell formats and
// palette (56 colours as 0xBBGGRR, none for the default); its shared
// strings, the SST record holding at most MaxRecord bytes before a
// CONTINUE goes on with it (Excel's 8224 for none); its sheets; the
// pictures its blip store keeps, each a PNG, a JPEG or a metafile file;
// whether it counts dates from 1904; its title; and whether it says it
// is encrypted (a FILEPASS record).
type Book struct {
	Fonts     []Font
	Formats   []Format
	XFs       []XF
	Palette   []uint32
	Strings   []String
	Pictures  [][]byte
	MaxRecord int
	Sheets    []Sheet
	Date1904  bool
	Title     string
	Encrypted bool
}

// The record types the builder writes.
const (
	recFormula         = 0x0006
	recEOF             = 0x000A
	recDateMode        = 0x0022
	recFilePass        = 0x002F
	recFont            = 0x0031
	recContinue        = 0x003C
	recColInfo         = 0x007D
	recSheet           = 0x0085
	recPalette         = 0x0092
	recMulRK           = 0x00BD
	recMulBlank        = 0x00BE
	recXF              = 0x00E0
	recMerged          = 0x00E5
	recSST             = 0x00FC
	recLabelSST        = 0x00FD
	recHLink           = 0x01B8
	recBlank           = 0x0201
	recNumber          = 0x0203
	recLabel           = 0x0204
	recBoolErr         = 0x0205
	recString          = 0x0207
	recRow             = 0x0208
	recWindow2         = 0x023E
	recRK              = 0x027E
	recFormat          = 0x041E
	recMSODrawing      = 0x00EC
	recMSODrawingGroup = 0x00EB
	recBOF             = 0x0809
	recDefRowHt        = 0x0225
	recDefColWdt       = 0x0055
)

// The Office Art records (MS-ODRAW 2.2) a workbook keeps its pictures in
// and a sheet places them by.
const (
	artDggContainer  = 0xF000
	artBStore        = 0xF001
	artDgContainer   = 0xF002
	artSpgrContainer = 0xF003
	artSpContainer   = 0xF004
	artFDGG          = 0xF006
	artBSE           = 0xF007
	artFDG           = 0xF008
	artFSPGR         = 0xF009
	artFSP           = 0xF00A
	artFOPT          = 0xF00B
	artClientAnchor  = 0xF010
	artBlipEMF       = 0xF01A
	artBlipWMF       = 0xF01B
	artBlipPNG       = 0xF01E
	artPictureFrame  = 75
)

// Record is a record of a type and data.
func Record(kind int, data []byte) []byte {
	return append(u16(u16(nil, kind), len(data)), data...)
}

// artRecord is an Office Art record: its version and instance, its type
// and its data.
func artRecord(verInst, kind int, data []byte) []byte {
	return append(u32(u16(u16(nil, verInst), kind), len(data)), data...)
}

// drawingGroup is the Office Art drawing group of a workbook holding the
// pictures pics in its blip store, each by the index from one a sheet's
// drawing places it by; nil for a workbook of none.
func drawingGroup(pics [][]byte) []byte {
	if len(pics) == 0 {
		return nil
	}
	var store []byte
	for _, pic := range pics {
		blip := blip(pic)
		fbse := make([]byte, 36)
		fbse[0], fbse[1], fbse[32] = 0xE0, 0xE0, 1
		binary.LittleEndian.PutUint32(fbse[20:], intconv.Must[uint32](len(blip)))
		store = append(store, artRecord(0x2, artBSE, append(fbse, blip...))...)
	}
	return artRecord(0x0F, artDggContainer, slices.Concat(
		artRecord(0, artFDGG, make([]byte, 16)),
		artRecord(0x0F|len(pics)<<4, artBStore, store),
	))
}

// blip is the Office Art blip of a picture: a PNG, or an EMF or WMF
// metafile kept whole, told by its own bytes.
func blip(pic []byte) []byte {
	switch {
	case len(pic) > 44 && string(pic[40:44]) == " EMF":
		return metafileBlip(artBlipEMF, 0x3D4, pic)
	case len(pic) >= 4 && string(pic[:4]) == "\xD7\xCD\xC6\x9A":
		return metafileBlip(artBlipWMF, 0x216, pic)
	}
	return artRecord(0x6E00, artBlipPNG, slices.Concat(make([]byte, 16), []byte{0xFF}, pic))
}

// metafileBlip is the blip of a metafile of the type kind: its
// identifier, its OfficeArtMetafileHeader, then its data, uncompressed.
func metafileBlip(kind, inst int, data []byte) []byte {
	head := make([]byte, 34)
	binary.LittleEndian.PutUint32(head, intconv.Must[uint32](len(data)))
	binary.LittleEndian.PutUint32(head[28:], intconv.Must[uint32](len(data)))
	head[32] = 0xFE
	return artRecord(inst<<4, kind, slices.Concat(make([]byte, 16), head, data))
}

func u16(b []byte, v int) []byte { return binary.LittleEndian.AppendUint16(b, intconv.Must[uint16](v)) }
func u32(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, intconv.Must[uint32](v)) }

// cell is a cell record's row, column and cell format.
func cell(row, col, xf int) []byte { return u16(u16(u16(nil, row), col), xf) }

// Number is a NUMBER record.
func Number(row, col, xf int, v float64) []byte {
	return Record(recNumber, binary.LittleEndian.AppendUint64(cell(row, col, xf), math.Float64bits(v)))
}

// RK is an RK record of the encoded value rk.
func RK(row, col, xf int, rk uint32) []byte {
	return Record(recRK, binary.LittleEndian.AppendUint32(cell(row, col, xf), rk))
}

// MulRK is a MULRK record of cells from col, each of a cell format and
// an RK value.
func MulRK(row, col int, cells ...[2]uint32) []byte {
	d := u16(u16(nil, row), col)
	for _, c := range cells {
		d = binary.LittleEndian.AppendUint32(u16(d, int(c[0])), c[1])
	}
	return Record(recMulRK, u16(d, col+len(cells)-1))
}

// LabelSST is a LABELSST record of shared string i.
func LabelSST(row, col, xf, i int) []byte { return Record(recLabelSST, u32(cell(row, col, xf), i)) }

// Label is a LABEL record of text.
func Label(row, col, xf int, text string) []byte {
	return Record(recLabel, append(cell(row, col, xf), unicode(text, true)...))
}

// Bool is a BOOLERR record of a logical value.
func Bool(row, col, xf int, v bool) []byte {
	b := byte(0)
	if v {
		b = 1
	}
	return Record(recBoolErr, append(cell(row, col, xf), b, 0))
}

// Error is a BOOLERR record of an error code.
func Error(row, col, xf int, code byte) []byte {
	return Record(recBoolErr, append(cell(row, col, xf), code, 1))
}

// Blank is a BLANK record.
func Blank(row, col, xf int) []byte { return Record(recBlank, cell(row, col, xf)) }

// MulBlank is a MULBLANK record of cells from col in cell formats xfs.
func MulBlank(row, col int, xfs ...int) []byte {
	d := u16(u16(nil, row), col)
	for _, x := range xfs {
		d = u16(d, x)
	}
	return Record(recMulBlank, u16(d, col+len(xfs)-1))
}

// FormulaNumber is a FORMULA record whose cached result is a number.
func FormulaNumber(row, col, xf int, v float64) []byte {
	d := binary.LittleEndian.AppendUint64(cell(row, col, xf), math.Float64bits(v))
	return Record(recFormula, append(d, make([]byte, 8)...))
}

// FormulaString is a FORMULA record whose cached result is a string,
// and the STRING record after it holding it.
func FormulaString(row, col, xf int, v string) []byte {
	d := append(cell(row, col, xf), 0, 0, 0, 0, 0, 0, 0xFF, 0xFF)
	return append(Record(recFormula, append(d, make([]byte, 8)...)), Record(recString, unicode(v, true))...)
}

// Row is a ROW record of a height in twips, set by hand, and hidden.
func Row(row, height int, hidden bool) []byte {
	flags := byte(0x40)
	if hidden {
		flags |= 0x20
	}
	d := u16(u16(u16(u16(nil, row), 0), 0), height)
	return Record(recRow, append(append(d, 0, 0, 0, 0), flags, 0x01, 0x0F, 0x00))
}

// ColInfo is a COLINFO record of columns first to last, a width in
// 256ths of a character, hidden.
func ColInfo(first, last, width int, hidden bool) []byte {
	flags := 0
	if hidden {
		flags = 1
	}
	return Record(recColInfo, u16(u16(u16(u16(u16(nil, first), last), width), 15), flags))
}

// DefaultRowHeight is a DEFAULTROWHEIGHT record of a height in twips.
func DefaultRowHeight(height int) []byte { return Record(recDefRowHt, u16(u16(nil, 0), height)) }

// DefaultColWidth is a DEFCOLWIDTH record of a width in characters.
func DefaultColWidth(width int) []byte { return Record(recDefColWdt, u16(nil, width)) }

// Window2 is a WINDOW2 record showing gridlines or not.
func Window2(grid bool) []byte {
	flags := 0x06B6
	if !grid {
		flags &^= 0x02
	}
	return Record(recWindow2, append(u16(nil, flags), make([]byte, 16)...))
}

// Merged is a MERGEDCELLS record of ranges: first row, last row, first
// column, last column.
func Merged(ranges ...[4]int) []byte {
	d := u16(nil, len(ranges))
	for _, r := range ranges {
		d = u16(u16(u16(u16(d, r[0]), r[1]), r[2]), r[3])
	}
	return Record(recMerged, d)
}

// Placed is a picture a sheet's drawing shows: the index, from one, of
// its blip among the workbook's Pictures, and the frame its anchor
// gives: the column and row each corner lies in, from zero, and how far
// into it, in 1024ths of the column's width and 256ths of the row's
// height.
type Placed struct {
	Blip   int
	Anchor [8]int
}

// Drawing is the record of a sheet's Office Art: a picture frame for
// each picture, where its anchor places it.
func Drawing(placed ...Placed) []byte {
	var shapes []byte
	for i, p := range placed {
		anchor := make([]byte, 16)
		for j, v := range p.Anchor {
			binary.LittleEndian.PutUint16(anchor[2*j:], intconv.Must[uint16](v))
		}
		props := binary.LittleEndian.AppendUint32(u16(nil, 0x0104), intconv.Must[uint32](p.Blip))
		shapes = append(shapes, artRecord(0x0F, artSpContainer, slices.Concat(
			artRecord(0x2|artPictureFrame<<4, artFSP, u32(u32(nil, 1025+i), 0)),
			artRecord(0, artClientAnchor, anchor),
			artRecord(0x3|1<<4, artFOPT, props),
		))...)
	}
	group := artRecord(0x0F, artSpContainer, slices.Concat(
		artRecord(0x1, artFSPGR, make([]byte, 16)),
		artRecord(0xA, artFSP, u32(u32(nil, 1024), 0x0001)),
	))
	dg := artRecord(0, artDgContainer, slices.Concat(
		artRecord(0, artFDG, make([]byte, 12)),
		artRecord(0x0F, artSpgrContainer, append(group, shapes...)),
	))
	return Record(recMSODrawing, dg)
}

// URLLink is an HLINK record leading from the cell at row, col to url
// through a URL moniker.
func URLLink(row, col int, url string) []byte {
	moniker := []byte{0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}
	units := utf16.Encode([]rune(url + "\x00"))
	data := u32(append(link(row, col, 0x03), moniker...), 2*len(units))
	for _, u := range units {
		data = u16(data, int(u))
	}
	return Record(recHLink, data)
}

// PlaceLink is an HLINK record leading from the cell at row, col to a
// place in the workbook.
func PlaceLink(row, col int, location string) []byte {
	units := utf16.Encode([]rune(location + "\x00"))
	data := u32(link(row, col, 0x08), len(units))
	for _, u := range units {
		data = u16(data, int(u))
	}
	return Record(recHLink, data)
}

// link is the head of an HLINK record: its range, its class, and its
// hyperlink object's version and flags.
func link(row, col, flags int) []byte {
	d := u16(u16(u16(u16(nil, row), row), col), col)
	d = append(d, 0xD0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B)
	return u32(u32(d, 2), flags)
}

// unicode is a string of a 16-bit count, or of an 8-bit one where long
// is unset, compressed where every character fits a byte.
func unicode(s string, long bool) []byte {
	units := utf16.Encode([]rune(s))
	var d []byte
	if long {
		d = u16(nil, len(units))
	} else {
		d = []byte{intconv.Must[byte](len(units))}
	}
	if wide(units) {
		d = append(d, 1)
		for _, u := range units {
			d = u16(d, int(u))
		}
		return d
	}
	d = append(d, 0)
	for _, u := range units {
		d = append(d, byte(u))
	}
	return d
}

// wide reports characters that do not all fit a byte.
func wide(units []uint16) bool {
	for _, u := range units {
		if u > 0xFF {
			return true
		}
	}
	return false
}

// Build writes b as a BIFF8 workbook in a compound file, with its title
// in its summary information.
func Build(b Book) []byte {
	globals := Record(recBOF, append(u16(u16(nil, 0x0600), 0x0005), make([]byte, 12)...))
	if b.Encrypted {
		globals = append(globals, Record(recFilePass, append(u16(nil, 1), make([]byte, 52)...))...)
	}
	if b.Date1904 {
		globals = append(globals, Record(recDateMode, u16(nil, 1))...)
	}
	for _, f := range b.Fonts {
		weight, grbit := 400, 0
		if f.Bold {
			weight = 700
		}
		if f.Italic {
			grbit |= 0x02
		}
		if f.Strike {
			grbit |= 0x08
		}
		d := u16(u16(u16(u16(u16(nil, f.Size*20), grbit), int(f.Color)), weight), int(f.Script))
		d = append(d, f.Underline, 0, 0, 0)
		globals = append(globals, Record(recFont, append(d, unicode(f.Name, false)...))...)
	}
	for _, f := range b.Formats {
		globals = append(globals, Record(recFormat, append(u16(nil, int(f.ID)), unicode(f.Code, true)...))...)
	}
	for _, x := range b.XFs {
		d := u16(u16(u16(nil, int(x.Font)), int(x.Format)), 0x0001)
		align := x.HAlign&7 | x.VAlign&7<<4
		if x.Wrap {
			align |= 0x08
		}
		d = append(d, align, x.Rotation, x.Indent&0xF, 0xFC)
		sides := uint32(x.Borders[0]) | uint32(x.Borders[1])<<4 | uint32(x.Borders[2])<<8 | uint32(x.Borders[3])<<12 |
			uint32(x.BorderColor)<<16 | uint32(x.BorderColor)<<23
		more := uint32(x.BorderColor) | uint32(x.BorderColor)<<7 | uint32(x.Pattern)<<26
		if x.DiagonalStyle != 0 {
			sides |= 2 << 30
			more |= uint32(x.BorderColor)<<14 | uint32(x.DiagonalStyle)<<21
		}
		d = binary.LittleEndian.AppendUint32(d, sides)
		d = binary.LittleEndian.AppendUint32(d, more)
		d = u16(d, int(x.Fore)|int(x.Back)<<7)
		globals = append(globals, Record(recXF, d)...)
	}
	if len(b.Palette) > 0 {
		d := u16(nil, len(b.Palette))
		for _, c := range b.Palette {
			d = binary.LittleEndian.AppendUint32(d, c)
		}
		globals = append(globals, Record(recPalette, d)...)
	}
	var sheetAt []int
	for _, s := range b.Sheets {
		sheetAt = append(sheetAt, len(globals))
		state := byte(0)
		if s.Hidden {
			state = 1
		}
		globals = append(globals, Record(recSheet, append(append(u32(nil, 0), state, 0), unicode(s.Name, false)...))...)
	}
	globals = append(globals, sst(b.Strings, b.MaxRecord)...)
	if group := drawingGroup(b.Pictures); group != nil {
		globals = append(globals, Record(recMSODrawingGroup, group)...)
	}
	globals = append(globals, Record(recEOF, nil)...)
	stream := globals
	for i, s := range b.Sheets {
		binary.LittleEndian.PutUint32(stream[sheetAt[i]+4:], intconv.Must[uint32](len(stream)))
		stream = append(stream, Record(recBOF, append(u16(u16(nil, 0x0600), 0x0010), make([]byte, 12)...))...)
		for _, r := range s.Records {
			stream = append(stream, r...)
		}
		stream = append(stream, Record(recEOF, nil)...)
	}
	files := []cfbtest.File{{Path: "Workbook", Data: stream}}
	if b.Title != "" {
		files = append(files, cfbtest.File{Path: "\x05SummaryInformation", Data: cfbtest.Summary(b.Title)})
	}
	return cfbtest.Build(files, 9)
}

// sst is the SST record of strings and the CONTINUE records it goes on
// in past max bytes: a string's head kept whole, its characters going
// on after a flags byte of their own, its runs as plain data.
func sst(strings []String, max int) []byte {
	if max <= 0 {
		max = 8224
	}
	var out, rec []byte
	kind := recSST
	rec = u32(u32(nil, len(strings)), len(strings))
	flush := func() {
		out = append(out, Record(kind, rec)...)
		kind, rec = recContinue, nil
	}
	for _, s := range strings {
		units := utf16.Encode([]rune(s.Text))
		isWide := wide(units)
		flags := byte(0)
		if isWide {
			flags = 1
		}
		if len(s.Runs) > 0 {
			flags |= 0x08
		}
		head := append(u16(nil, len(units)), flags)
		if len(s.Runs) > 0 {
			head = u16(head, len(s.Runs))
		}
		if len(rec)+len(head) > max {
			flush()
		}
		rec = append(rec, head...)
		size := 1
		if isWide {
			size = 2
		}
		for _, u := range units {
			if len(rec)+size > max {
				flush()
				rec = append(rec, flags&0x01)
			}
			if isWide {
				rec = u16(rec, int(u))
			} else {
				rec = append(rec, byte(u))
			}
		}
		for _, r := range s.Runs {
			for _, v := range []byte{byte(r[0]), byte(r[0] >> 8), byte(r[1]), byte(r[1] >> 8)} {
				if len(rec)+1 > max {
					flush()
				}
				rec = append(rec, v)
			}
		}
	}
	flush()
	return out
}

// RKInt is the RK value of an integer, read as hundredths where cents.
func RKInt(n int32, cents bool) uint32 {
	v := uint32(n)<<2 | 2
	if cents {
		v |= 1
	}
	return v
}

// palette is a palette from index 8, black but for red at 10, blue at
// 12 and orange at 13.
func palette() []uint32 {
	out := make([]uint32, 56)
	out[10-8], out[12-8], out[13-8] = 0x0000FF, 0xFF0000, 0x0080FF
	return out
}

// Sample is an Excel 97 workbook titled "Ledger" of two sheets.
// Data: a bold centred heading, a wide string the SST continues across
// records, a number to two places, RK and MULRK numbers (one in a
// hidden column), a logical, an error, a formula's cached date and
// cached text, a rich string of bold and red italic runs, a cell and
// two blanks filled in the palette's orange with borders, a tall row
// with a link out of the workbook and one to the other sheet, a hidden
// row, and a merged range of two by two; its palette black but for red
// at 10, blue at 12 and orange at 13. Other: one cell, without
// gridlines. Secret: one cell, hidden.
func Sample() []byte {
	return Build(Book{
		Title: "Ledger",
		Fonts: []Font{
			{Name: "Arial", Size: 10, Color: 0x7FFF},
			{Name: "Arial", Size: 10, Bold: true, Color: 0x7FFF},
			{Name: "Arial", Size: 10, Italic: true, Color: 10},
			{Name: "Arial", Size: 14, Color: 0x7FFF},
			{Name: "Arial", Size: 10, Underline: 1, Color: 12},
		},
		Formats: []Format{{ID: 164, Code: "yyyy\\-mm\\-dd"}},
		XFs: []XF{
			{VAlign: 2},
			{Font: 1, HAlign: 2, VAlign: 2},
			{Format: 2, VAlign: 2},
			{Format: 164, VAlign: 2},
			{VAlign: 2, Pattern: 1, Fore: 13, Back: 64, Borders: [4]byte{1, 1, 2, 6}, BorderColor: 8},
			{VAlign: 2},
			{Font: 5, VAlign: 2},
		},
		Palette:   palette(),
		MaxRecord: 40,
		Strings: []String{
			{Text: "Name"},
			{Text: "Æble € and a longer string that crosses the record"},
			{Text: "Bold then italic", Runs: [][2]uint16{{0, 1}, {10, 2}}},
			{Text: "Linked"},
		},
		Sheets: []Sheet{
			{Name: "Data", Records: [][]byte{
				Window2(true),
				DefaultRowHeight(300),
				ColInfo(0, 0, 20*256, false),
				ColInfo(1, 1, 50*256, false),
				ColInfo(3, 3, 10*256, true),
				LabelSST(0, 0, 1, 0),
				LabelSST(0, 1, 0, 1),
				Number(1, 0, 2, 3.14159),
				RK(1, 1, 0, RKInt(42, false)),
				MulRK(1, 2, [2]uint32{0, RKInt(1234, true)}, [2]uint32{0, RKInt(999, false)}),
				Bool(2, 0, 0, true),
				Error(2, 1, 0, 0x07),
				FormulaNumber(2, 2, 3, 45000),
				FormulaString(2, 4, 0, "cached text"),
				LabelSST(3, 0, 0, 2),
				Label(3, 1, 4, "Filled"),
				MulBlank(3, 2, 4, 4),
				Row(4, 600, false),
				LabelSST(4, 0, 6, 3),
				URLLink(4, 0, "https://example.com/x"),
				Label(4, 1, 0, "To Other"),
				PlaceLink(4, 1, "Other!A1"),
				Row(5, 300, true),
				Label(5, 0, 0, "Hidden row"),
				Label(6, 0, 0, "Merged"),
				Merged([4]int{6, 7, 0, 1}),
			}},
			{Name: "Other", Records: [][]byte{Window2(false), Label(0, 0, 0, "Second sheet")}},
			{Name: "Secret", Hidden: true, Records: [][]byte{Label(0, 0, 0, "Hidden sheet")}},
		},
	})
}
