package iwa_test

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/iwa"
	"github.com/stubbedev/lys/lib/iwa/iwatest"
)

var (
	msg   = iwatest.Msg
	ref   = iwatest.Ref
	vint  = iwatest.Varint
	field = iwatest.Bytes
	obj   = iwatest.Obj
)

// parts are the files of a document whose Index/Document.iwa holds
// objects, the files extra given beside it.
func parts(objects []iwatest.Object, extra map[string][]byte) iwa.Parts {
	files := iwatest.Document(objects, extra)
	return iwa.Parts{Names: slices.Sorted(maps.Keys(files)), Read: func(name string) ([]byte, error) {
		if b, ok := files[name]; ok {
			return b, nil
		}
		return nil, fmt.Errorf("test: no %s", name)
	}}
}

func read(t *testing.T, p iwa.Parts) *iwa.Document {
	t.Helper()
	s, err := iwa.Open(p)
	if err != nil {
		t.Fatalf("opening the document: %v", err)
	}
	d, err := iwa.Read(s)
	if err != nil {
		t.Fatalf("reading the document: %v", err)
	}
	return d
}

// A Pages document reads as its page and its body's paragraphs, each in
// its paragraph style with its parents', its runs in its character
// properties under their character style's, a carriage return a line
// break.
func TestAPagesDocumentReadsItsStyledText(t *testing.T) {
	d := read(t, parts(iwatest.PagesObjects(), nil))
	if d.Kind != iwa.Pages || d.Page != (iwa.Page{Size: iwa.Size{W: 595, H: 842}, Left: 50, Right: 40, Top: 30, Bottom: 20}) {
		t.Fatalf("a %v document of page %+v", d.Kind, d.Page)
	}
	if len(d.Body) != 2 {
		t.Fatalf("%d paragraphs, want 2: %+v", len(d.Body), d.Body)
	}
	title := d.Body[0]
	if title.Style.Align != iwa.AlignCenter || title.Style.SpaceAfter != 6 || title.Style.SpaceBefore != 3 ||
		len(title.Runs) != 1 || title.Runs[0].Text != "Title" || !title.Runs[0].Style.Bold || title.Runs[0].Style.Size != 14 || title.Runs[0].Style.Font != "Times" {
		t.Errorf("the title is %+v", title)
	}
	body := d.Body[1]
	if body.Style.Align != iwa.AlignLeft || len(body.Runs) != 2 {
		t.Fatalf("the body is %+v", body)
	}
	red := body.Runs[1].Style
	if body.Runs[0].Text != "Plain " || body.Runs[1].Text != "italic\nnext" ||
		!red.Italic || red.Bold || red.Color == nil || *red.Color != (iwa.Color{R: 1}) || red.Size != 14 {
		t.Errorf("the body's runs are %+v", body.Runs)
	}
}

// A Numbers document reads as its sheets' tables: their size and name,
// their texts, their numbers in their formats (a decimal's places and
// thousands, a percentage), their dates and truth values in the older
// cell layout, and their columns' widths.
func TestANumbersDocumentReadsItsTables(t *testing.T) {
	d := read(t, parts(iwatest.NumbersObjects(), nil))
	if d.Kind != iwa.Numbers || len(d.Sheets) != 1 || d.Sheets[0].Name != "Budget" || len(d.Sheets[0].Tables) != 1 {
		t.Fatalf("a %v document of sheets %+v", d.Kind, d.Sheets)
	}
	tb := d.Sheets[0].Tables[0]
	if tb.Name != "Table 1" || tb.Rows != 3 || tb.Cols != 2 || !reflect.DeepEqual(tb.ColWidths, []float32{0, 90}) {
		t.Errorf("the table is %q of %dx%d, columns %v", tb.Name, tb.Rows, tb.Cols, tb.ColWidths)
	}
	want := []iwa.Cell{
		{Row: 0, Col: 0, Text: "Item"},
		{Row: 0, Col: 1, Text: "Share"},
		{Row: 1, Col: 0, Text: "123,456.8", Numeric: true},
		{Row: 1, Col: 1, Text: "25%", Numeric: true},
		{Row: 2, Col: 0, Text: "2019-01-01", Numeric: true},
		{Row: 2, Col: 1, Text: "TRUE", Numeric: true},
	}
	if !reflect.DeepEqual(tb.Cells, want) {
		t.Errorf("the cells are\n%+v\nwant\n%+v", tb.Cells, want)
	}
}

// A Keynote document reads as its slide size and its slides: a title
// placeholder's text, its text boxes, those in groups among them, each
// in its frame, and its pictures from the package's data.
func TestAKeynoteDocumentReadsItsSlides(t *testing.T) {
	objects, extra := iwatest.KeynoteObjects()
	d := read(t, parts(objects, extra))
	if d.Kind != iwa.Keynote || d.SlideSize != (iwa.Size{W: 800, H: 600}) || len(d.Slides) != 1 {
		t.Fatalf("a %v document of %v and %d slides", d.Kind, d.SlideSize, len(d.Slides))
	}
	s := d.Slides[0]
	var texts []string
	for _, b := range s.Boxes {
		texts = append(texts, b.Paragraphs[0].Runs[0].Text)
	}
	if !reflect.DeepEqual(texts, []string{"A Title", "A box", "Grouped"}) || s.Boxes[1].Frame != (iwa.Rect{X: 50, Y: 200, W: 300, H: 100}) {
		t.Errorf("the boxes are %v, the second framed %+v", texts, s.Boxes[1].Frame)
	}
	if len(s.Pictures) != 1 || s.Pictures[0].Name != "Data/pic.png" || string(s.Pictures[0].Data) != "png bytes" || s.Pictures[0].Frame.W != 300 {
		t.Errorf("the pictures are %+v", s.Pictures)
	}
}

// A document that does not read fails as what it is: an object whose
// message is not well formed is invalid, a document of an unknown kind
// or of no objects unsupported; styles that are each other's parents
// and slide lists that hold each other end.
func TestADamagedIWorkDocumentFails(t *testing.T) {
	bad := []iwatest.Object{obj(1, 10000, []byte{0x22, 0x10})}
	s, err := iwa.Open(parts(bad, nil))
	if err == nil {
		_, err = iwa.Read(s)
	}
	if !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("a malformed document: %v, want invalid", err)
	}
	s, err = iwa.Open(parts([]iwatest.Object{obj(1, 77, nil)}, nil))
	if err == nil {
		_, err = iwa.Read(s)
	}
	if !errors.Is(err, iwa.ErrUnsupported) {
		t.Errorf("a document of an unknown kind: %v, want unsupported", err)
	}
	if _, err := iwa.Open(iwa.Parts{Names: []string{"preview.jpg"}, Read: func(string) ([]byte, error) { return nil, nil }}); !errors.Is(err, iwa.ErrUnsupported) {
		t.Errorf("a document of no archive: %v, want unsupported", err)
	}
	loop := []iwatest.Object{
		obj(1, 10000, ref(4, 10)),
		obj(10, 2001, msg(field(3, []byte("x")), iwatest.AttrTable(5, [2]uint64{0, 20}))),
		obj(20, 2022, field(1, ref(3, 21))),
		obj(21, 2022, msg(field(1, ref(3, 20)), field(11, vint(1, 1)))),
	}
	if d := read(t, parts(loop, nil)); len(d.Body) != 1 {
		t.Errorf("styles that are each other's parents: %+v", d.Body)
	}
	lists := []iwatest.Object{obj(1, 1, ref(2, 20)), obj(20, 2, field(3, ref(1, 21))), obj(21, 4, ref(1, 22)), obj(22, 4, ref(1, 21))}
	if d := read(t, parts(lists, nil)); d.Kind != iwa.Keynote || len(d.Slides) != 0 {
		t.Errorf("slide lists that hold each other: %+v", d)
	}
}

// numbersWithFormat is NumbersObjects with format for the format its number
// takes, index 1 of its format list.
func numbersWithFormat(format []byte) []iwatest.Object {
	objects := iwatest.NumbersObjects()
	for i, o := range objects {
		if o.ID == 14 {
			objects[i] = obj(o.ID, 6005, msg(vint(1, 2), field(3, msg(vint(1, 1), field(6, format)))))
		}
	}
	return objects
}

// A cell whose format is not well formed fails its document, as any other
// message does, and is not shown as a plain number.
func TestAMalformedCellFormatIsInvalid(t *testing.T) {
	s, err := iwa.Open(parts(numbersWithFormat([]byte{0x08, 0x80}), nil))
	if err != nil {
		t.Fatal(err)
	}
	if d, err := iwa.Read(s); !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("a document of a format cut short = %+v, %v; want invalid", d, err)
	}
	for name, format := range map[string][]byte{"no field": nil, "an unknown kind": vint(1, 9999)} {
		d := read(t, parts(numbersWithFormat(format), nil))
		if got := d.Sheets[0].Tables[0].Cells[2].Text; got != "123456.78" {
			t.Errorf("a number in a format of %s reads %q", name, got)
		}
	}
}

// Package metadata that is not well formed is invalid: the data files it
// lists would else be missing without a word.
func TestMalformedPackageMetadataIsInvalid(t *testing.T) {
	objects, extra := iwatest.KeynoteObjects()
	extra["Index/Metadata.iwa"] = iwatest.Archive(iwatest.Stream(obj(2, 11006, []byte{0x22, 0x10})), 1<<10)
	if _, err := iwa.Open(parts(objects, extra)); !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("package metadata cut short: %v, want invalid", err)
	}
}

// A document whose archives older versions keep in Index.zip reads
// from it.
func TestAnIndexZipReads(t *testing.T) {
	inner := iwatest.Zip(map[string][]byte{"Index/Document.iwa": iwatest.Archive(iwatest.Stream(iwatest.PagesObjects()...), 1<<10)})
	p := iwa.Parts{Names: []string{"Index.zip"}, Read: func(string) ([]byte, error) { return inner, nil }}
	if d := read(t, p); d.Kind != iwa.Pages || len(d.Body) != 2 {
		t.Errorf("a %v document of %d paragraphs", d.Kind, len(d.Body))
	}
}

func FuzzRead(f *testing.F) {
	f.Add(iwatest.Stream(iwatest.PagesObjects()...))
	f.Add(iwatest.Stream(iwatest.NumbersObjects()...))
	objects, _ := iwatest.KeynoteObjects()
	f.Add(iwatest.Stream(objects...))
	f.Add(iwatest.Stream(iwatest.ListObjects()...))
	f.Add(iwatest.Stream(iwatest.StyledTableObjects()...))
	f.Add(iwatest.Stream(iwatest.ShapeSlideObjects()...))
	for _, source := range iwatest.MergeSources {
		f.Add(iwatest.Stream(iwatest.MergedTable{Rows: 4, Cols: 4, Merges: map[iwatest.MergeSource][]iwatest.Range{source: {{Row0: 0, Col0: 0, Row1: 0, Col1: 1}, {Row0: 2, Col0: 0, Row1: 3, Col1: 1}}}}.Objects()...))
	}
	f.Add(iwatest.Stream(iwatest.MergedTable{Rows: 4, Cols: 4}.Objects()...))
	f.Fuzz(func(t *testing.T, stream []byte) {
		p := iwa.Parts{Names: []string{"Index/Document.iwa"}, Read: func(string) ([]byte, error) { return iwatest.Archive(stream, 1<<12), nil }}
		s, err := iwa.Open(p)
		if err != nil {
			return
		}
		if _, err := iwa.Read(s); err != nil && !errors.Is(err, iwa.ErrInvalid) && !errors.Is(err, iwa.ErrUnsupported) {
			t.Fatalf("a failure of no kind the package defines: %v", err)
		}
	})
}

// A list's paragraphs take their level and their label: a number in the
// level's format, counted on and restarted under a lower level, or the
// level's bullet.
func TestAListLabelsItsParagraphs(t *testing.T) {
	d := read(t, parts(iwatest.ListObjects(), nil))
	var got [][2]any
	for _, p := range d.Body {
		got = append(got, [2]any{p.Level, p.Label})
	}
	want := [][2]any{{1, "1."}, {1, "2."}, {2, "–"}, {1, "3."}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the paragraphs' levels and labels are %v, want %v", got, want)
	}
}

// A table's cells take their style: a cell style's fill, vertical
// alignment and borders, a text style's characters and alignment, and
// the grid lines' borders, which style a cell of no text too.
func TestATablesCellsTakeTheirStyle(t *testing.T) {
	d := read(t, parts(iwatest.StyledTableObjects(), nil))
	tb := d.Sheets[0].Tables[0]
	if len(tb.Cells) != 3 {
		t.Fatalf("the cells are %+v, want three", tb.Cells)
	}
	head := tb.Cells[0]
	red, blue := iwa.Color{R: 1}, iwa.Color{B: 1}
	if head.Text != "Head" || head.Style.Fill == nil || *head.Style.Fill != red || head.Style.VAlign != iwa.VAlignMiddle ||
		head.Style.Border[0] == nil || *head.Style.Border[0] != (iwa.Stroke{Color: blue, Width: 2}) ||
		!head.Style.Text.Bold || !head.Style.Aligned || head.Style.Align != iwa.AlignCenter {
		t.Errorf("the head cell is %+v", head)
	}
	for _, c := range tb.Cells[1:] {
		if c.Col != 1 || c.Text != "" || c.Style.Border[3] == nil || *c.Style.Border[3] != (iwa.Stroke{Color: blue, Width: 1}) {
			t.Errorf("a cell the grid lines rule is %+v", c)
		}
	}
}

// A table reads the merged ranges its merge owner's formulas, the merge
// owners' range dependencies on it or its merge region map keep, across
// columns, down rows and over both, and keeps every cell where it is;
// range dependencies on another table, or of an owner of another kind,
// are not its merges. A range of one cell, one past the
// table's edge and one overlapping a range before it are dropped, and
// past MaxTableMerges ranges the rest.
func TestATablesMergedRangesRead(t *testing.T) {
	across, down, block := iwatest.Range{Row0: 0, Col0: 0, Row1: 0, Col1: 1}, iwatest.Range{Row0: 1, Col0: 3, Row1: 2, Col1: 3}, iwatest.Range{Row0: 2, Col0: 0, Row1: 3, Col1: 1}
	want := []iwa.Merge{{Row: 0, Col: 0, Rows: 1, Cols: 2}, {Row: 1, Col: 3, Rows: 2, Cols: 1}, {Row: 2, Col: 0, Rows: 2, Cols: 2}}
	for name, merges := range map[string][]iwatest.Range{
		"spans": {across, down, block},
		"dropped": {
			across,
			{Row0: 3, Col0: 2, Row1: 4, Col1: 2},
			{Row0: 0, Col0: 3, Row1: 0, Col1: 4},
			{Row0: 0, Col0: 1, Row1: 1, Col1: 2},
			{Row0: 1, Col0: 1, Row1: 1, Col1: 1},
			down,
			block,
			{Row0: 1, Col0: 0, Row1: 2, Col1: 0},
		},
	} {
		for _, source := range iwatest.MergeSources {
			tb := read(t, parts(iwatest.MergedTable{Rows: 4, Cols: 4, Merges: map[iwatest.MergeSource][]iwatest.Range{source: merges}}.Objects(), nil)).Sheets[0].Tables[0]
			if !reflect.DeepEqual(tb.Merges, want) {
				t.Errorf("%s from the %s: the merges are %+v, want %+v", name, source, tb.Merges, want)
			}
			if len(tb.Cells) != 16 {
				t.Fatalf("%s from the %s: %d cells, want 16", name, source, len(tb.Cells))
			}
			for i, c := range tb.Cells {
				row, col := uint32(i/4), uint32(i%4)
				if c.Row != int(row) || c.Col != int(col) || c.Text != iwatest.MergedCellText(row, col) {
					t.Errorf("%s from the %s: cell %d is %+v", name, source, i, c)
				}
			}
		}
	}
}

// A table takes its merged ranges from the first place that keeps one:
// its merge owner's formulas, the merge owners' range dependencies on
// it, its merge region map; a place whose ranges are all dropped keeps
// none.
func TestATablesMergesComeFromTheFirstPlaceKeepingOne(t *testing.T) {
	formulas, dependencies, regions := iwatest.Range{Row0: 0, Col0: 0, Row1: 0, Col1: 1}, iwatest.Range{Row0: 1, Col0: 0, Row1: 1, Col1: 1}, iwatest.Range{Row0: 2, Col0: 0, Row1: 2, Col1: 1}
	single := iwatest.Range{Row0: 3, Col0: 3, Row1: 3, Col1: 3}
	for _, c := range []struct {
		name   string
		merges map[iwatest.MergeSource][]iwatest.Range
		want   int
	}{
		{"all three", map[iwatest.MergeSource][]iwatest.Range{iwatest.MergeFormulas: {formulas}, iwatest.MergeDependencies: {dependencies}, iwatest.MergeRegionMap: {regions}}, 0},
		{"dependencies and region map", map[iwatest.MergeSource][]iwatest.Range{iwatest.MergeDependencies: {dependencies}, iwatest.MergeRegionMap: {regions}}, 1},
		{"dropped formulas", map[iwatest.MergeSource][]iwatest.Range{iwatest.MergeFormulas: {single}, iwatest.MergeDependencies: {dependencies}, iwatest.MergeRegionMap: {regions}}, 1},
		{"dropped dependencies", map[iwatest.MergeSource][]iwatest.Range{iwatest.MergeDependencies: {single}, iwatest.MergeRegionMap: {regions}}, 2},
	} {
		tb := read(t, parts(iwatest.MergedTable{Rows: 4, Cols: 4, Merges: c.merges}.Objects(), nil)).Sheets[0].Tables[0]
		if want := []iwa.Merge{{Row: c.want, Col: 0, Rows: 1, Cols: 2}}; !reflect.DeepEqual(tb.Merges, want) {
			t.Errorf("%s: the merges are %+v, want %+v", c.name, tb.Merges, want)
		}
	}
	if tb := read(t, parts(iwatest.MergedTable{Rows: 4, Cols: 4}.Objects(), nil)).Sheets[0].Tables[0]; len(tb.Merges) != 0 {
		t.Errorf("a table of no merges reads %+v", tb.Merges)
	}
}

// A table reads no more than MaxTableMerges merged ranges.
func TestATablesMergesAreBounded(t *testing.T) {
	const rows, cols = 9, 1024
	var merges []iwatest.Range
	for r := range uint32(rows) {
		for c := uint32(0); c < cols; c += 2 {
			merges = append(merges, iwatest.Range{Row0: r, Col0: c, Row1: r, Col1: c + 1})
		}
	}
	if len(merges) <= iwa.MaxTableMerges {
		t.Fatalf("%d ranges reach no bound", len(merges))
	}
	for _, source := range iwatest.MergeSources {
		tb := read(t, parts(iwatest.MergedTable{Rows: rows, Cols: cols, Merges: map[iwatest.MergeSource][]iwatest.Range{source: merges}}.Objects(), nil)).Sheets[0].Tables[0]
		if len(tb.Merges) != iwa.MaxTableMerges {
			t.Errorf("from the %s: %d merges, want %d", source, len(tb.Merges), iwa.MaxTableMerges)
		}
		last := tb.Merges[len(tb.Merges)-1]
		if wantRow, wantCol := (iwa.MaxTableMerges-1)/(cols/2), (iwa.MaxTableMerges-1)%(cols/2)*2; last != (iwa.Merge{Row: wantRow, Col: wantCol, Rows: 1, Cols: 2}) {
			t.Errorf("from the %s: the last merge is %+v", source, last)
		}
	}
}

// A slide's shapes take their geometry, their graphic style's fill over
// its parent's line, and a group's members the place it frames them in.
func TestASlidesShapesTakeTheirGeometryAndStyle(t *testing.T) {
	d := read(t, parts(iwatest.ShapeSlideObjects(), nil))
	shapes := d.Slides[0].Shapes
	if len(shapes) != 4 {
		t.Fatalf("the shapes are %+v, want four", shapes)
	}
	kinds := []iwa.GeometryKind{iwa.GeomRoundRect, iwa.GeomPolygon, iwa.GeomPath, iwa.GeomRoundRect}
	for i, s := range shapes {
		if s.Geometry.Kind != kinds[i] || s.Fill == nil || *s.Fill != (iwa.Color{R: 1}) || s.Stroke == nil || s.Stroke.Width != 3 {
			t.Errorf("shape %d is %+v", i, s)
		}
	}
	if shapes[0].Geometry.Radius != 12 || shapes[1].Geometry.Points != 6 {
		t.Errorf("the rounded rectangle's radius is %v and the polygon's sides %d", shapes[0].Geometry.Radius, shapes[1].Geometry.Points)
	}
	if p := shapes[2].Geometry.Path; len(p) != 4 || p[2].Pts[0] != 100 || p[0].Pts[1] != 80 {
		t.Errorf("the triangle's path is %+v, want it scaled to its 100 by 80 frame", p)
	}
	if f := shapes[3].Frame; f.X != 110 || f.Y != 60 {
		t.Errorf("the grouped shape is at %+v, want its group's place added", f)
	}
}

// A group's members take its turn, its stretch over the box they cover
// and its flip, each about its centre, a member's own turn added to it
// and mirrored with it.
func TestAGroupTurnsStretchesAndFlipsItsMembers(t *testing.T) {
	d := read(t, parts(iwatest.TurnedGroupSlideObjects(), nil))
	want := []iwa.Rect{
		{X: 150, Y: 150, W: 100, H: 80, Angle: 270},
		{X: 150, Y: 50, W: 100, H: 80, Angle: 270},
		{X: 540, Y: 100, W: 40, H: 40, FlipH: true},
		{X: 500, Y: 100, W: 40, H: 40, Angle: 90, FlipH: true},
	}
	shapes := d.Slides[0].Shapes
	if len(shapes) != len(want) {
		t.Fatalf("the shapes are %+v, want %d", shapes, len(want))
	}
	for i, s := range shapes {
		if !near(s.Frame, want[i]) {
			t.Errorf("shape %d is framed %+v, want %+v", i, s.Frame, want[i])
		}
	}
}

// near reports a and b the same frame to within a hundredth of a point
// or of a degree.
func near(a, b iwa.Rect) bool {
	close := func(x, y float32) bool { return math.Abs(float64(x-y)) < 0.01 }
	return a.FlipH == b.FlipH && close(a.X, b.X) && close(a.Y, b.Y) && close(a.W, b.W) && close(a.H, b.H) && close(a.Angle, b.Angle)
}
