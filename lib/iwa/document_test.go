package iwa_test

import (
	"errors"
	"fmt"
	"maps"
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
