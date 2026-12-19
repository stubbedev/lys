package doc

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/iwa"
	"github.com/stubbedev/lys/lib/iwa/iwatest"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
)

// writeFiles writes files under dir.
func writeFiles(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, b := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// An iWork document shows the preview it carries, as a zip or as a
// package directory: a current one its first page's picture, at its
// size, once its document's archive reads whole; an older one its full
// Preview.pdf, its text read.
func TestAnIWorkDocumentShowsItsPreview(t *testing.T) {
	pages := iwatest.Pages(64, 48, color.NRGBA{255, 0, 0, 255})
	dir := filepath.Join(t.TempDir(), "notes.pages")
	writeFiles(t, dir, pages)
	for name, open := range map[string]func() (Document, error){
		"zip":     func() (Document, error) { return Load(iwatest.Zip(pages)) },
		"package": func() (Document, error) { return Open(dir, html.Plain) },
	} {
		t.Run(name, func(t *testing.T) {
			d, err := open()
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if d.Kind() != KindSVG || d.NumPages() != 1 {
				t.Fatalf("the document is %v of %d pages, want its preview's one", d.Kind(), d.NumPages())
			}
			p, err := d.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			if b := p.Bounds(); b.X1-b.X0 != 64 || b.Y1-b.Y0 != 48 {
				t.Errorf("the page is %gx%g, want its preview's 64x48", b.X1-b.X0, b.Y1-b.Y0)
			}
			img, err := p.ImageDPI(96)
			if err != nil {
				t.Fatal(err)
			}
			if c := img.RGBAAt(32, 24); c.R < 240 || c.G > 20 || c.B > 20 {
				t.Errorf("the preview's middle is %v, want red", c)
			}
		})
	}
	old, err := Load(iwatest.Zip(iwatest.OldPages("An older page")))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if old.Kind() != KindPDF {
		t.Fatalf("the older document is %v, want its Preview.pdf", old.Kind())
	}
	p, err := old.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if text, err := p.Text(); err != nil || !strings.Contains(text, "An older page") {
		t.Errorf("the older document's preview reads %q (%v), want its text", text, err)
	}
}

// An iWork document whose archive does not read is damaged, as the
// archive's error says, and one carrying no preview is unsupported.
func TestAnIWorkDocumentWithoutItsPreviewOrWholeArchiveFails(t *testing.T) {
	damaged := iwatest.Pages(8, 8, color.NRGBA{A: 255})
	damaged["Index/Document.iwa"] = damaged["Index/Document.iwa"][:10]
	if _, err := Load(iwatest.Zip(damaged)); !errors.Is(err, iwa.ErrInvalid) {
		t.Errorf("a document of a cut archive opens with %v, want the archive invalid", err)
	}
	bare := iwatest.Pages(8, 8, color.NRGBA{A: 255})
	delete(bare, "preview.jpg")
	if _, err := Load(iwatest.Zip(bare)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a document of no preview opens with %v, want unsupported", err)
	}
}

// An iWork document whose archives read shows its own content, as a zip
// or a package directory: a Pages document its text on its page, a
// Numbers document a sheet for each table, a Keynote document its
// slides with their text and pictures, each read and found.
func TestAnIWorkDocumentShowsItsContent(t *testing.T) {
	keynote, data := iwatest.KeynoteObjects()
	for name, c := range map[string]struct {
		files map[string][]byte
		kind  html.Kind
		pages int
		text  string
	}{
		"pages":   {iwatest.Document(iwatest.PagesObjects(), nil), html.KindPages, 1, "Plain italic"},
		"numbers": {iwatest.Document(iwatest.NumbersObjects(), nil), html.KindNumbers, 1, "123,456.8"},
		"keynote": {iwatest.Document(keynote, data), html.KindKeynote, 1, "Grouped"},
	} {
		dir := filepath.Join(t.TempDir(), "doc."+name)
		writeFiles(t, dir, c.files)
		for how, open := range map[string]func() (Document, error){
			"zip":     func() (Document, error) { return Load(iwatest.Zip(c.files)) },
			"package": func() (Document, error) { return Open(dir, html.Plain) },
		} {
			d, err := open()
			if err != nil {
				t.Fatalf("%s %s: %v", name, how, err)
			}
			book, ok := d.Underlying().(*html.Document)
			if !ok || book.Kind() != c.kind || d.NumPages() != c.pages {
				t.Errorf("%s %s: a %v document of %d pages, want %v of %d", name, how, d.Kind(), d.NumPages(), c.kind, c.pages)
				d.Close()
				continue
			}
			if text, err := book.Text(); err != nil || !strings.Contains(text, c.text) {
				t.Errorf("%s %s: the text is %q (%v), want %q among it", name, how, text, err, c.text)
			}
			if c.kind == html.KindKeynote && !slices.ContainsFunc(book.Manifest(), func(i html.Item) bool { return i.Type == "image/png" }) {
				t.Errorf("%s %s: no picture among %v", name, how, book.Manifest())
			}
			d.Close()
		}
	}
}

// An iWork document shows its styling: a list's labels, a table's
// cells' fills and borders, a slide's shapes drawn in their geometry and
// colours, turned and flipped as their groups and they are.
func TestAnIWorkDocumentShowsItsStyling(t *testing.T) {
	open := func(objects []iwatest.Object) *html.Document {
		t.Helper()
		d, err := Load(iwatest.Zip(iwatest.Document(objects, nil)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d.Underlying().(*html.Document)
	}
	if text, err := open(iwatest.ListObjects()).Text(); err != nil || !strings.Contains(text, "1.") || !strings.Contains(text, "–") || !strings.Contains(text, "3.") {
		t.Errorf("the list reads %q (%v), want its labels", text, err)
	}
	sheet := open(iwatest.StyledTableObjects())
	part, err := sheet.Read(sheet.Spine()[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if lower := strings.ToLower(string(part)); !strings.Contains(lower, "ff0000") || !strings.Contains(lower, "0000ff") {
		t.Errorf("the sheet shows no red fill or blue border:\n%s", part)
	}
	slides := open(iwatest.ShapeSlideObjects())
	var svgs int
	for _, it := range slides.Manifest() {
		if it.Type != "image/svg+xml" {
			continue
		}
		svgs++
		b, err := slides.Read(it.Path)
		if err != nil || !strings.Contains(string(b), `fill="#ff0000"`) || !strings.Contains(string(b), `stroke="#0000ff"`) {
			t.Errorf("the shape %s draws %s (%v)", it.Path, b, err)
		}
	}
	if svgs != 4 {
		t.Errorf("%d shapes drawn, want 4", svgs)
	}
	turned := open(iwatest.TurnedGroupSlideObjects())
	page, err := turned.Read(turned.Spine()[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "left:160px;top:140px;width:80px;height:100px") {
		t.Errorf("the slide does not stand the turned group's first shape upright over its turned box:\n%s", page)
	}
	var drawn []string
	for _, it := range turned.Manifest() {
		if it.Type == "image/svg+xml" {
			b, err := turned.Read(it.Path)
			if err != nil {
				t.Fatal(err)
			}
			drawn = append(drawn, string(b))
		}
	}
	if len(drawn) != 4 || !strings.Contains(drawn[0], "rotate(270)") || !strings.Contains(drawn[2], "scale(-1 1)") || !strings.Contains(drawn[3], "rotate(90)") {
		t.Errorf("the turned and flipped shapes draw %q", drawn)
	}
}

// A Numbers table's merged ranges show as one cell each, spanning their
// columns and rows, the cells they cover not shown and every other cell
// in its place; ranges past the table's edge or overlapping another are
// dropped and the table shows still.
func TestANumbersTablesMergedCellsSpan(t *testing.T) {
	across, down, block := iwatest.Range{Row0: 0, Col0: 0, Row1: 0, Col1: 1}, iwatest.Range{Row0: 1, Col0: 3, Row1: 2, Col1: 3}, iwatest.Range{Row0: 2, Col0: 0, Row1: 3, Col1: 1}
	covered := []iwatest.Range{{Row0: 0, Col0: 1, Row1: 0, Col1: 1}, {Row0: 2, Col0: 3, Row1: 2, Col1: 3}, {Row0: 2, Col0: 1, Row1: 2, Col1: 1}, {Row0: 3, Col0: 0, Row1: 3, Col1: 0}, {Row0: 3, Col0: 1, Row1: 3, Col1: 1}}
	for name, merges := range map[string][]iwatest.Range{
		"spans":   {across, down, block},
		"dropped": {across, down, block, {Row0: 3, Col0: 2, Row1: 4, Col1: 2}, {Row0: 0, Col0: 1, Row1: 1, Col1: 2}},
	} {
		d, err := Load(iwatest.Zip(iwatest.Document(iwatest.MergedTable{Rows: 4, Cols: 4, Merges: map[iwatest.MergeSource][]iwatest.Range{iwatest.MergeRegionMap: merges}}.Objects(), nil)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		book := d.Underlying().(*html.Document)
		part, err := book.Read(book.Spine()[0].Path)
		d.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		page := string(part)
		for _, span := range []string{`<td colspan="2" style`, `<td rowspan="2" style`, `<td colspan="2" rowspan="2" style`} {
			if strings.Count(page, span) != 1 {
				t.Errorf("%s: the sheet holds %d of %s, want one:\n%s", name, strings.Count(page, span), span, page)
			}
		}
		hidden := func(row, col uint32) bool {
			return slices.ContainsFunc(covered, func(r iwatest.Range) bool { return r.Row0 == row && r.Col0 == col })
		}
		for row := range uint32(4) {
			for col := range uint32(4) {
				text := ">" + iwatest.MergedCellText(row, col) + "<"
				if shown := strings.Contains(page, text); shown == hidden(row, col) {
					t.Errorf("%s: cell %s shown %v", name, text, shown)
				}
			}
		}
	}
}
