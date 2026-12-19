// Package iwatest writes iWork archives for tests: objects encoded as
// protocol buffers, in chunks of Snappy blocks.
package iwatest

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/intconv"
)

// Message is a message of an object: its type and its encoded fields.
type Message struct {
	Type uint32
	Data []byte
}

// Object is an object: its identifier and its messages.
type Object struct {
	ID       uint64
	Messages []Message
}

// Varint is a field of a varint value.
func Varint(number int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, intconv.Must[uint64](number)<<3), v)
}

// Bytes is a length-delimited field.
func Bytes(number int, b []byte) []byte {
	out := binary.AppendUvarint(binary.AppendUvarint(nil, intconv.Must[uint64](number)<<3|2), intconv.Must[uint64](len(b)))
	return append(out, b...)
}

// Float is a field of a 32-bit float.
func Float(number int, v float32) []byte { return Fixed32(number, math.Float32bits(v)) }

// Fixed32 is a field of 32 bits.
func Fixed32(number int, v uint32) []byte {
	return binary.LittleEndian.AppendUint32(binary.AppendUvarint(nil, intconv.Must[uint64](number)<<3|5), v)
}

// Ref is a field of a reference to the object id.
func Ref(number int, id uint64) []byte { return Bytes(number, Varint(1, id)) }

// Msg is fields, concatenated, as a message.
func Msg(fields ...[]byte) []byte { return slices.Concat(fields...) }

// Stream is objects as an archive's data: each one's ArchiveInfo, its
// length before it, then its messages.
func Stream(objects ...Object) []byte {
	var out []byte
	for _, o := range objects {
		info := Varint(1, o.ID)
		for _, m := range o.Messages {
			info = append(info, Bytes(2, slices.Concat(Varint(1, uint64(m.Type)), Varint(3, uint64(len(m.Data)))))...)
		}
		out = append(binary.AppendUvarint(out, uint64(len(info))), info...)
		for _, m := range o.Messages {
			out = append(out, m.Data...)
		}
	}
	return out
}

// Archive is data in chunks of at most chunk bytes, each a Snappy block
// of literals, and of copies where a byte repeats the one before it at
// least four times.
func Archive(data []byte, chunk int) []byte {
	var out []byte
	for len(data) > 0 {
		n := min(chunk, len(data))
		block := Snappy(data[:n])
		out = append(out, binary.LittleEndian.AppendUint32([]byte{0}, intconv.Must[uint32](len(block)))[:4]...)
		out = append(out, block...)
		data = data[n:]
	}
	return out
}

// Snappy is data as a raw Snappy block: literals of up to 60 bytes, and
// a 2-byte copy of the byte before for each run of a repeated byte.
func Snappy(data []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(len(data)))
	var lit []byte
	flush := func() {
		for len(lit) > 0 {
			n := min(len(lit), 60)
			out = append(out, intconv.Must[byte](n-1)<<2)
			out = append(out, lit[:n]...)
			lit = lit[n:]
		}
	}
	for i := 0; i < len(data); {
		run := 1
		for i+run < len(data) && data[i+run] == data[i] && run < 65 {
			run++
		}
		if run >= 5 {
			lit = append(lit, data[i])
			flush()
			out = append(out, byte(run-2)<<2|2, 1, 0)
			i += run
			continue
		}
		lit = append(lit, data[i])
		i++
	}
	flush()
	return out
}

// Pages is the files of a Pages document as Pages writes one: its
// document's archive of one object, its metadata, and its first page's
// preview, a JPEG w by h of one colour.
func Pages(w, h int, c color.NRGBA) map[string][]byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, img, &jpeg.Options{Quality: 100}); err != nil {
		panic(err)
	}
	doc := Archive(Stream(Object{ID: 1, Messages: []Message{{Type: 10000, Data: Bytes(1, []byte("body"))}}}), 1<<16)
	return map[string][]byte{
		"Index/Document.iwa":        doc,
		"Metadata/Properties.plist": []byte("bplist00"),
		"preview.jpg":               jpg.Bytes(),
	}
}

// OldPages is the files of a Pages '09 document: its index and the full
// preview it carries, a PDF of one 400 by 300 point page saying text.
func OldPages(text string) map[string][]byte {
	content := "BT /F1 24 Tf 40 150 Td (" + text + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 300] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		"<< /Length " + strconv.Itoa(len(content)) + " >>\nstream\n" + content + "\nendstream",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, at := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", at)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return map[string][]byte{"index.xml": []byte("<sl:document/>"), "QuickLook/Preview.pdf": pdf.Bytes()}
}

// Zip is files as a zip, in the order of their names.
func Zip(files map[string][]byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := z.Create(name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(files[name]); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Obj is an object of one message.
func Obj(id uint64, typ uint32, data []byte) Object {
	return Object{ID: id, Messages: []Message{{Type: typ, Data: data}}}
}

// Document is the files of a document whose Index/Document.iwa holds
// objects, with extra beside it.
func Document(objects []Object, extra map[string][]byte) map[string][]byte {
	files := map[string][]byte{"Index/Document.iwa": Archive(Stream(objects...), 1<<10)}
	maps.Copy(files, extra)
	return files
}

// AttrTable is a text's attribute table of entries, each a character
// and a style (0 for none).
func AttrTable(n int, entries ...[2]uint64) []byte {
	var e []byte
	for _, en := range entries {
		f := Varint(1, en[0])
		if en[1] != 0 {
			f = Msg(f, Ref(2, en[1]))
		}
		e = append(e, Bytes(1, f)...)
	}
	return Bytes(n, e)
}

// PagesObjects are a Pages document: an A4 page, and a body of a title
// centred and bold in its style, which a parent style sizes and sets
// in Times, and a paragraph whose second word is italic and red through
// a character style and its parent, with a line break.
func PagesObjects() []Object {
	text := "Title\nPlain italic\rnext\n"
	return []Object{
		Obj(1, 10000, Msg(Ref(4, 10), Float(30, 595), Float(31, 842), Float(32, 50), Float(33, 40), Float(34, 30), Float(35, 20))),
		Obj(10, 2001, Msg(Bytes(3, []byte(text)), AttrTable(5, [2]uint64{0, 20}, [2]uint64{6, 21}), AttrTable(8, [2]uint64{6, 0}, [2]uint64{12, 30}))),
		Obj(21, 2022, Msg(Bytes(11, Msg(Float(3, 14), Bytes(5, []byte("Times")))), Bytes(12, Msg(Float(21, 3))))),
		Obj(20, 2022, Msg(Bytes(1, Ref(3, 21)), Bytes(11, Varint(1, 1)), Bytes(12, Msg(Varint(1, 2), Float(20, 6))))),
		Obj(31, 2021, Msg(Bytes(11, Bytes(7, Msg(Float(3, 1), Float(4, 0), Float(5, 0)))))),
		Obj(30, 2021, Msg(Bytes(1, Ref(3, 31)), Bytes(11, Varint(2, 1)))),
	}
}

// decimal is a number as a current Numbers cell keeps it.
func decimal(mantissa uint64, exp10 int, negative bool) []byte {
	out := make([]byte, 16)
	for i := range 4 {
		binary.LittleEndian.PutUint16(out[2*i:], uint16(mantissa>>(16*i)&0xffff))
	}
	e := intconv.Must[uint16]((exp10 + 6176) * 2)
	if negative {
		e |= 0x8000
	}
	binary.LittleEndian.PutUint16(out[14:], e)
	return out
}

// cellRecord is a cell of the current layout: its kind, flags and the
// values after them.
func cellRecord(kind byte, flags uint32, values ...[]byte) []byte {
	rec := make([]byte, 12)
	rec[0], rec[1] = 5, kind
	binary.LittleEndian.PutUint32(rec[8:], flags)
	return slices.Concat(append([][]byte{rec}, values...)...)
}

// oldCellRecord is a cell of the older layout.
func oldCellRecord(kind byte, flags uint16, values ...[]byte) []byte {
	rec := make([]byte, 12)
	rec[0], rec[1] = 4, kind
	binary.LittleEndian.PutUint16(rec[4:], flags)
	return slices.Concat(append([][]byte{rec}, values...)...)
}

func u32(v uint32) []byte  { return binary.LittleEndian.AppendUint32(nil, v) }
func f64(v float64) []byte { return binary.LittleEndian.AppendUint64(nil, math.Float64bits(v)) }

// tileRow is a tile's row of cells, by column (nil for none), in the
// current layout or the older one.
func tileRow(row uint64, current bool, cells ...[]byte) []byte {
	var data, offsets []byte
	for _, c := range cells {
		if c == nil {
			offsets = binary.LittleEndian.AppendUint16(offsets, 0xffff)
			continue
		}
		offsets = binary.LittleEndian.AppendUint16(offsets, intconv.Must[uint16](len(data)))
		data = append(data, c...)
	}
	if current {
		return Bytes(5, Msg(Varint(1, row), Bytes(6, data), Bytes(7, offsets)))
	}
	return Bytes(5, Msg(Varint(1, row), Bytes(3, data), Bytes(4, offsets)))
}

// NumbersObjects are a Numbers document of one sheet of one table of
// three rows and two columns: a header row of texts, a number with its
// thousands separated and a percentage, and a date and a truth value
// in the older layout.
func NumbersObjects() []Object {
	date := float64((18*365 + 4) * 24 * 3600)
	return []Object{
		Obj(1, 1, Ref(1, 10)),
		Obj(10, 2, Msg(Bytes(1, []byte("Budget")), Ref(2, 11))),
		Obj(11, 6000, Ref(2, 12)),
		Obj(12, 6001, Msg(Varint(6, 3), Varint(7, 2), Bytes(8, []byte("Table 1")), Bytes(4, Msg(
			Ref(4, 13), Ref(11, 14), Ref(2, 16),
			Bytes(3, Bytes(1, Msg(Varint(1, 7), Ref(2, 15)))),
			Bytes(9, Bytes(1, Msg(Varint(1, 0), Varint(2, 7)))),
		)))),
		Obj(13, 6005, Msg(Varint(1, 1), Bytes(3, Msg(Varint(1, 0), Bytes(3, []byte("Item")))), Bytes(3, Msg(Varint(1, 1), Bytes(3, []byte("Share")))))),
		Obj(14, 6005, Msg(Varint(1, 2),
			Bytes(3, Msg(Varint(1, 1), Bytes(6, Msg(Varint(1, 256), Varint(2, 1), Varint(4, 1))))),
			Bytes(3, Msg(Varint(1, 2), Bytes(6, Msg(Varint(1, 258), Varint(2, 0))))),
		)),
		Obj(15, 6002, Msg(
			tileRow(0, true, cellRecord(3, 8, u32(0)), cellRecord(3, 8, u32(1))),
			tileRow(1, true, cellRecord(2, 1|0x2000, decimal(12345678, -2, false), u32(1)), cellRecord(2, 1|0x2000, decimal(25, -2, false), u32(2))),
			tileRow(2, false, oldCellRecord(5, 0x40, f64(date)), oldCellRecord(6, 0x20, f64(1))),
		)),
		Obj(16, 6006, Bytes(2, Msg(Varint(1, 1), Float(2, 90)))),
	}
}

// KeynoteObjects are a Keynote document of an 800 by 600 slide: its
// title placeholder's text, a text box, a text box in a group, and a
// picture its package keeps in Data.
func KeynoteObjects() ([]Object, map[string][]byte) {
	shape := func(x, y, w, h float32, text uint64) []byte {
		geometry := Msg(Bytes(1, Msg(Float(1, x), Float(2, y))), Bytes(2, Msg(Float(1, w), Float(2, h))))
		return Msg(Bytes(1, Bytes(1, Bytes(1, geometry))), Ref(2, text))
	}
	text := func(id uint64, s string) Object { return Obj(id, 2001, Bytes(3, []byte(s))) }
	objects := []Object{
		Obj(1, 1, Ref(2, 20)),
		Obj(20, 2, Msg(Bytes(3, Ref(1, 21)), Bytes(4, Msg(Float(1, 800), Float(2, 600))))),
		Obj(21, 4, Ref(2, 22)),
		Obj(22, 5, Msg(Ref(5, 23), Ref(7, 24), Ref(7, 25), Ref(7, 26))),
		Obj(23, 7, Msg(Varint(2, 2), Bytes(1, shape(50, 40, 700, 80, 30)))),
		Obj(24, 2011, shape(50, 200, 300, 100, 31)),
		Obj(25, 3005, Msg(Bytes(1, Bytes(1, Msg(Bytes(1, Msg(Float(1, 400), Float(2, 200))), Bytes(2, Msg(Float(1, 300), Float(2, 200)))))), Ref(11, 70))),
		Obj(26, 3008, Ref(2, 27)),
		Obj(27, 2011, shape(50, 400, 300, 50, 32)),
		text(30, "A Title"), text(31, "A box"), text(32, "Grouped"),
	}
	meta := Archive(Stream(Obj(2, 11006, Bytes(4, Msg(Varint(1, 70), Bytes(3, []byte("pic.png")))))), 1<<10)
	return objects, map[string][]byte{"Index/Metadata.iwa": meta, "Data/pic.png": []byte("png bytes")}
}

// ListObjects are a Pages document of a numbered list: "One" and "Two"
// at the first level, numbered, "Sub" at the second, a dash its bullet,
// and "Three" at the first again, its list style's label kinds packed.
func ListObjects() []Object {
	text := "One\nTwo\nSub\nThree\n"
	levels := Bytes(6, Msg(Bytes(1, Msg(Varint(1, 0), Varint(2, 0))), Bytes(1, Msg(Varint(1, 8), Varint(2, 1))), Bytes(1, Msg(Varint(1, 12), Varint(2, 0)))))
	return []Object{
		Obj(1, 10000, Ref(4, 10)),
		Obj(10, 2001, Msg(Bytes(3, []byte(text)), levels, AttrTable(7, [2]uint64{0, 40}))),
		Obj(40, 2023, Msg(Bytes(11, []byte{3, 2}), Varint(15, 0), Varint(15, 0), Bytes(16, []byte("1")), Bytes(16, []byte("–")))),
	}
}

// MergeSource is where a Numbers table keeps its merged ranges.
type MergeSource uint8

// The places a table keeps its merged ranges, in the order a reader
// takes them: its merge owner's formulas, each a range, the range
// dependencies of the document's merge owners on the table, and its data
// store's merge region map.
const (
	MergeFormulas MergeSource = iota
	MergeDependencies
	MergeRegionMap
)

// MergeSources are the places a table keeps its merged ranges, in the
// order a reader takes them.
var MergeSources = []MergeSource{MergeFormulas, MergeDependencies, MergeRegionMap}

var mergeSourceNames = [...]string{MergeFormulas: "formulas", MergeDependencies: "dependencies", MergeRegionMap: "region map"}

func (s MergeSource) String() string { return mergeSourceNames[s] }

// Range is a range of cells: its first and last rows and columns.
type Range struct{ Row0, Col0, Row1, Col1 uint32 }

// MergedTable is a Numbers table of rows by cols cells, each cell's
// text its row and column ("r1c2"), and its merged ranges by the place
// each is kept in.
type MergedTable struct {
	Rows, Cols uint32
	Merges     map[MergeSource][]Range
}

// The owners of a MergedTable's document's calculation engine: the
// table's haunted owner and its base owner, under its internal owner ID,
// and another table's base owner, under its own.
var (
	hauntedOwner        = [2]uint64{0x0011223344556677, 0x8899aabbccddeeff}
	baseOwner           = [2]uint64{0x0123456789abcdef, 0xfedcba9876543210}
	otherOwner          = [2]uint64{0x0f0e0d0c0b0a0908, 0x0706050403020100}
	baseOwnerID         = uint64(7)
	otherOwnerID        = uint64(8)
	ownerKindTableModel = uint64(1)
	ownerKindMerge      = uint64(5)
	ownerKindHaunted    = uint64(35)
)

// uuid is a UUID field of its upper and lower halves.
func uuid(number int, u [2]uint64) []byte {
	return Bytes(number, Msg(Varint(1, u[1]), Varint(2, u[0])))
}

// cfUUID is a UUID field of four 32-bit words, the lowest first.
func cfUUID(number int, u [2]uint64) []byte {
	return Bytes(number, Msg(Varint(2, u[1]&0xffffffff), Varint(3, u[1]>>32), Varint(4, u[0]&0xffffffff), Varint(5, u[0]>>32)))
}

// rangeDependency is a back dependency on the range r of owner.
func rangeDependency(owner uint64, r Range) []byte {
	coordinates := Msg(Varint(1, uint64(r.Col0)), Varint(2, uint64(r.Row0)), Varint(3, uint64(r.Col1)), Varint(4, uint64(r.Row1)))
	return Bytes(2, Msg(Varint(1, 0), Varint(2, 0), Bytes(4, Msg(Varint(1, owner), Bytes(2, coordinates)))))
}

// Objects are a Numbers document of one sheet of the table. Its
// calculation engine also records, as range dependencies, a range of
// another table's and one of a table model owner's, which are not the
// table's merges.
func (t MergedTable) Objects() []Object {
	var texts, rows []byte
	for r := range t.Rows {
		cells := make([][]byte, t.Cols)
		for c := range t.Cols {
			i := r*t.Cols + c
			texts = append(texts, Bytes(3, Msg(Varint(1, uint64(i)), Bytes(3, []byte(MergedCellText(r, c)))))...)
			cells[c] = cellRecord(3, 8, u32(i))
		}
		rows = append(rows, tileRow(uint64(r), true, cells...)...)
	}
	grid := Msg(Ref(4, 13), Bytes(3, Bytes(1, Msg(Varint(1, 0), Ref(2, 14)))))
	model := Msg(Varint(6, uint64(t.Rows)), Varint(7, uint64(t.Cols)), Bytes(84, uuid(1, hauntedOwner)))
	whole := Range{Row0: 0, Col0: 0, Row1: 1, Col1: 1}
	ownerMap := Bytes(3, Msg(
		Bytes(1, Msg(Varint(1, baseOwnerID), cfUUID(2, baseOwner))),
		Bytes(1, Msg(Varint(1, otherOwnerID), cfUUID(2, otherOwner))),
	))
	objects := []Object{
		Obj(1, 1, Msg(Ref(1, 10), Bytes(8, Ref(4, 20)))),
		Obj(10, 2, Msg(Bytes(1, []byte("Merged")), Ref(2, 11))),
		Obj(11, 6000, Ref(2, 12)),
		Obj(13, 6005, Msg(Varint(1, 1), texts)),
		Obj(14, 6002, rows),
		Obj(20, 4000, Bytes(2, Msg(ownerMap, Ref(6, 21), Ref(6, 22), Ref(6, 23)))),
		Obj(21, 4008, Msg(uuid(1, hauntedOwner), Varint(3, ownerKindHaunted), uuid(12, baseOwner))),
		Obj(22, 4008, Msg(uuid(1, otherOwner), Varint(3, ownerKindTableModel), Bytes(5, rangeDependency(baseOwnerID, whole)))),
	}
	merges := rangeDependency(otherOwnerID, whole)
	for _, source := range MergeSources {
		ranges, ok := t.Merges[source]
		if !ok {
			continue
		}
		switch source {
		case MergeFormulas:
			var formulas []byte
			for i, m := range ranges {
				tract := Msg(Bytes(3, Msg(Varint(1, uint64(m.Col0)), Varint(2, uint64(m.Col1)))), Bytes(4, Msg(Varint(1, uint64(m.Row0)), Varint(2, uint64(m.Row1)))))
				node := Msg(Varint(1, 67), Bytes(40, tract))
				formulas = append(formulas, Bytes(3, Msg(Varint(1, uint64(i)), Bytes(2, Bytes(1, Bytes(1, node)))))...)
			}
			model = Msg(model, Bytes(47, Bytes(2, Msg(Varint(2, uint64(len(ranges))), formulas))))
		case MergeDependencies:
			for _, m := range ranges {
				merges = append(merges, rangeDependency(baseOwnerID, m)...)
			}
		case MergeRegionMap:
			var regions []byte
			for _, m := range ranges {
				size := (m.Col1-m.Col0+1)<<16 | (m.Row1 - m.Row0 + 1)
				regions = append(regions, Bytes(1, Msg(Bytes(1, Fixed32(1, m.Col0<<16|m.Row0)), Bytes(2, Fixed32(1, size))))...)
			}
			grid = Msg(grid, Ref(13, 15))
			objects = append(objects, Obj(15, 6144, regions))
		}
	}
	objects = append(objects, Obj(23, 4008, Msg(uuid(1, otherOwner), Varint(3, ownerKindMerge), Bytes(5, merges))))
	return append(objects, Obj(12, 6001, Msg(model, Bytes(4, grid))))
}

// MergedCellText is the text of a MergedTable's cell.
func MergedCellText(row, col uint32) string {
	return "r" + strconv.FormatUint(uint64(row), 10) + "c" + strconv.FormatUint(uint64(col), 10)
}

// StyledTableObjects are a Numbers document of a table of two rows and
// two columns: its first cell's text in a cell style filled red,
// centred down, ruled above, under a text style bold and centred, and a
// grid line ruling the left of its second column, which leaves a cell
// of no text styled.
func StyledTableObjects() []Object {
	red := Msg(Float(3, 1), Float(4, 0), Float(5, 0))
	blue := Msg(Float(3, 0), Float(4, 0), Float(5, 1))
	return []Object{
		Obj(1, 1, Ref(1, 10)),
		Obj(10, 2, Msg(Bytes(1, []byte("Styled")), Ref(2, 11))),
		Obj(11, 6000, Ref(2, 12)),
		Obj(12, 6001, Msg(Varint(6, 2), Varint(7, 2), Bytes(4, Msg(
			Ref(4, 13), Ref(5, 14),
			Bytes(3, Bytes(1, Msg(Varint(1, 1), Ref(2, 15)))),
		)), Ref(49, 20))),
		Obj(13, 6005, Msg(Varint(1, 1), Bytes(3, Msg(Varint(1, 0), Bytes(3, []byte("Head")))))),
		Obj(14, 6005, Msg(Varint(1, 4), Bytes(3, Msg(Varint(1, 1), Ref(4, 16))), Bytes(3, Msg(Varint(1, 2), Ref(4, 17))))),
		Obj(15, 6002, tileRow(0, true, cellRecord(3, 0x8|0x20|0x40, u32(0), u32(1), u32(2)))),
		Obj(16, 6004, Bytes(11, Msg(Bytes(1, Bytes(1, red)), Varint(8, 1), Bytes(10, Msg(Bytes(1, blue), Float(2, 2)))))),
		Obj(17, 2022, Msg(Bytes(11, Varint(1, 1)), Bytes(12, Varint(1, 2)))),
		Obj(20, 6305, Ref(4, 21)),
		Obj(21, 6306, Msg(Varint(1, 1), Bytes(2, Msg(Varint(1, 0), Varint(2, 2), Bytes(3, Msg(Bytes(1, blue), Float(2, 1))))))),
	}
}

// ShapeSlideObjects are a Keynote document of one slide of shapes, each
// filled red through a graphic style whose parent strokes it blue: a
// rounded rectangle, a hexagon, a Bézier triangle, and a group at
// (110, 60) framing a shape at (10, 10) of its own.
func ShapeSlideObjects() []Object {
	red := Msg(Float(3, 1), Float(4, 0), Float(5, 0))
	blue := Msg(Float(3, 0), Float(4, 0), Float(5, 1))
	placement := func(x, y, w, h float32) []byte {
		return Bytes(1, Msg(Bytes(1, Msg(Float(1, x), Float(2, y))), Bytes(2, Msg(Float(1, w), Float(2, h)))))
	}
	shape := func(x, y float32, path []byte) []byte {
		return Bytes(1, Msg(Bytes(1, placement(x, y, 100, 80)), Ref(2, 40), Bytes(3, path)))
	}
	point := func(kind uint64, x, y float32) []byte {
		return Bytes(1, Msg(Varint(1, kind), Bytes(2, Msg(Float(1, x), Float(2, y)))))
	}
	triangle := Bytes(5, Msg(Bytes(2, Msg(Float(1, 100), Float(2, 80))), Bytes(3, Msg(point(1, 0, 10), point(2, 5, 0), point(2, 10, 10), Bytes(1, Varint(1, 5))))))
	return []Object{
		Obj(1, 1, Ref(2, 20)),
		Obj(20, 2, Msg(Bytes(3, Ref(1, 21)), Bytes(4, Msg(Float(1, 800), Float(2, 600))))),
		Obj(21, 4, Ref(2, 22)),
		Obj(22, 5, Msg(Ref(7, 30), Ref(7, 31), Ref(7, 32), Ref(7, 33))),
		Obj(30, 2011, shape(10, 10, Bytes(4, Msg(Varint(1, 0), Float(2, 12))))),
		Obj(31, 2011, shape(200, 10, Bytes(4, Msg(Varint(1, 1), Float(2, 6))))),
		Obj(32, 2011, shape(400, 10, triangle)),
		Obj(33, 3008, Msg(Bytes(1, placement(110, 60, 100, 80)), Ref(2, 34))),
		Obj(34, 2011, shape(10, 10, Bytes(4, Msg(Varint(1, 0), Float(2, 0))))),
		Obj(40, 2025, Bytes(1, Msg(Bytes(1, Ref(3, 41)), Bytes(11, Bytes(1, Bytes(1, red)))))),
		Obj(41, 2025, Bytes(1, Bytes(11, Bytes(2, Msg(Bytes(1, blue), Float(2, 3)))))),
	}
}

// TurnedGroupSlideObjects is a Keynote document of one slide of two
// groups, each of two shapes side by side: one of two 50 by 40 framed
// 200 by 80 at (100, 100), twice their size, turned a quarter
// anticlockwise, the other of two 40 by 40 framed 80 by 40 at
// (500, 100), flipped across, its right square turned a quarter
// anticlockwise of its own; each filled red.
func TurnedGroupSlideObjects() []Object {
	placement := func(x, y, w, h float32, flags uint64, angle float32) []byte {
		return Bytes(1, Msg(Bytes(1, Msg(Float(1, x), Float(2, y))), Bytes(2, Msg(Float(1, w), Float(2, h))), Varint(3, flags), Float(4, angle)))
	}
	shape := func(x, w float32, angle float32) []byte {
		return Bytes(1, Msg(Bytes(1, placement(x, 0, w, 40, 0, angle)), Ref(2, 40), Bytes(3, Bytes(4, Msg(Varint(1, 0), Float(2, 0))))))
	}
	red := Msg(Float(3, 1), Float(4, 0), Float(5, 0))
	return []Object{
		Obj(1, 1, Ref(2, 20)),
		Obj(20, 2, Msg(Bytes(3, Ref(1, 21)), Bytes(4, Msg(Float(1, 800), Float(2, 600))))),
		Obj(21, 4, Ref(2, 22)),
		Obj(22, 5, Msg(Ref(7, 30), Ref(7, 31))),
		Obj(30, 3008, Msg(Bytes(1, placement(100, 100, 200, 80, 0, 90)), Ref(2, 32), Ref(2, 33))),
		Obj(31, 3008, Msg(Bytes(1, placement(500, 100, 80, 40, 4, 0)), Ref(2, 34), Ref(2, 35))),
		Obj(32, 2011, shape(0, 50, 0)),
		Obj(33, 2011, shape(50, 50, 0)),
		Obj(34, 2011, shape(0, 40, 0)),
		Obj(35, 2011, shape(40, 40, 90)),
		Obj(40, 2025, Bytes(1, Bytes(11, Bytes(1, Bytes(1, red))))),
	}
}
