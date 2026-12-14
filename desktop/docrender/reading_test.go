package docrender

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/iwa/iwatest"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/i18n"
)

// reading is the moment the tests' documents are read at.
var reading = time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)

func lineText(l dochelper.Line) string {
	var b strings.Builder
	for _, c := range l.Chars {
		b.WriteRune(c.Rune)
	}
	return b.String()
}

// The reading fixture says how many pages it has and their size, the
// labels it gives them and its outline; a book its pages and the
// outline its headings make, with no labels.
func TestADocumentSaysWhatItHolds(t *testing.T) {
	info, err := open(t, filepath.Join("testdata", "reading.pdf")).Info()
	if err != nil {
		t.Fatal(err)
	}
	letter := dochelper.Size{W: 612, H: 792}
	want := dochelper.Info{
		Sizes:  []dochelper.Size{letter, letter, letter},
		Labels: []string{"i", "1", "2"},
		Outline: []dochelper.Outline{
			{Title: "Start", Page: 0},
			{Title: "Middle", Page: 1, Children: []dochelper.Outline{{Title: "Needles", Page: 2}}},
		},
	}
	if !reflect.DeepEqual(info, want) {
		t.Errorf("reading.pdf holds %+v, want %+v", info, want)
	}
	book, err := open(t, filepath.Join("testdata", "blocks.epub")).Info()
	if err != nil {
		t.Fatal(err)
	}
	if book.Pages() != 2 || len(book.Labels) != 0 || len(book.Outline) != 2 || book.Outline[1].Title != "Two" || book.Outline[1].Page != 1 {
		t.Errorf("blocks.epub holds %+v, want two pages, no labels and an outline of One and Two", book)
	}
}

// A page's text comes line by line in reading order, every character's
// box on the page and the lines running down it; a scanned page says
// nothing.
func TestAPageSaysItsTextWithItsBoxes(t *testing.T) {
	d := open(t, filepath.Join("testdata", "reading.pdf"))
	text, err := d.Text(0)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range text.Lines {
		lines = append(lines, lineText(l))
	}
	if want := []string{"Reading test, page one", "Go to the last page", "Visit example.org"}; !reflect.DeepEqual(lines, want) {
		t.Fatalf("page 1 says %q, want %q", lines, want)
	}
	page := dochelper.Box{X1: 612, Y1: 792}
	lastY := -1.0
	for _, l := range text.Lines {
		lastX := -1.0
		for _, c := range l.Chars {
			b := c.Box
			if b.X0 < page.X0 || b.Y0 < page.Y0 || b.X1 > page.X1 || b.Y1 > page.Y1 || b.X1 <= b.X0 || b.Y1 <= b.Y0 {
				t.Fatalf("%q covers %+v, not an area of the page", c.Rune, b)
			}
			if b.X0 < lastX {
				t.Errorf("%q at %g comes after a character at %g", c.Rune, b.X0, lastX)
			}
			lastX = b.X0
		}
		if y := l.Chars[0].Box.Y0; y <= lastY {
			t.Errorf("line %q at %g is not below the one before at %g", lineText(l), y, lastY)
		}
		lastY = l.Chars[0].Box.Y0
	}
	if first := text.Lines[0].Chars[0].Box; first.Y1 > 100 || first.X0 != 72 {
		t.Errorf("the first character covers %+v, want it at the page's top left margin, 72 pt in", first)
	}
	scan, err := open(t, filepath.Join("testdata", "jbig2.pdf")).Text(0)
	if err != nil || len(scan.Lines) != 0 {
		t.Errorf("a scanned page says %+v, %v, want nothing", scan, err)
	}
	if _, err := d.Text(3); err == nil {
		t.Error("page 4 of 3 has text")
	}
}

// A page's links lead to a page or out to a URI, over the lines they
// cover; a page without links has none.
func TestAPageSaysWhereItLeads(t *testing.T) {
	d := open(t, filepath.Join("testdata", "reading.pdf"))
	links, err := d.Links(0)
	if err != nil {
		t.Fatal(err)
	}
	want := []dochelper.Link{
		{Box: dochelper.Box{X0: 72, Y0: 80, X1: 300, Y1: 102}, Page: 2},
		{Box: dochelper.Box{X0: 72, Y0: 104, X1: 300, Y1: 126}, Page: -1, URI: "https://example.org/"},
	}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("page 1 leads %+v, want %+v", links, want)
	}
	text, err := d.Text(0)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range want {
		c := text.Lines[i+1].Chars[0].Box
		if !l.Box.Contains((c.X0+c.X1)/2, (c.Y0+c.Y1)/2) {
			t.Errorf("the link %+v does not cover line %q at %+v", l, lineText(text.Lines[i+1]), c)
		}
	}
	if none, err := d.Links(1); err != nil || len(none) != 0 {
		t.Errorf("page 2 leads %+v, %v, want nowhere", none, err)
	}
}

// A tile is the part of the page it names, pixel for pixel as the page
// drawn whole at its scale, and a tile of the margin is blank.
func TestATileIsThatPartOfThePage(t *testing.T) {
	d := open(t, filepath.Join("testdata", "cairo.pdf"))
	info, err := d.Info()
	if err != nil {
		t.Fatal(err)
	}
	const scale = 0.5
	whole := image.Rectangle{Max: info.Sizes[0].At(scale)}
	page, err := d.RenderTile(dochelper.Tile{Scale: scale, Rect: whole})
	if err != nil {
		t.Fatal(err)
	}
	if page.Rect.Size() != whole.Size() {
		t.Fatalf("the whole page at %g is %v, want %v", scale, page.Rect.Size(), whole.Size())
	}
	if ink := inkShare(page); ink < minInkShare {
		t.Fatalf("the whole page is %.1f%% ink", 100*ink)
	}
	part := image.Rect(40, 60, 140, 180)
	tile, err := d.RenderTile(dochelper.Tile{Scale: scale, Rect: part})
	if err != nil {
		t.Fatal(err)
	}
	if tile.Rect != (image.Rectangle{Max: part.Size()}) {
		t.Fatalf("the tile is %v, want %v at the origin", tile.Rect, part.Size())
	}
	if share := blockShare(tile, page.SubImage(part)); share > maxBlockShare {
		t.Errorf("%.1f%% of the tile's blocks differ from the page drawn whole", 100*share)
	}
	margin, err := d.RenderTile(dochelper.Tile{Scale: scale, Rect: image.Rect(0, whole.Max.Y-8, 8, whole.Max.Y)})
	if err != nil {
		t.Fatal(err)
	}
	if ink := inkShare(margin); ink != 0 {
		t.Errorf("a tile of the bottom left margin is %.1f%% ink, want blank", 100*ink)
	}
}

// newReader is a Reader in zone speaking the first of langs it can.
func newReader(t *testing.T, zone *time.Location, langs []i18n.LangID) *Reader {
	t.Helper()
	r, err := NewReader(zone, langs)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A Reader shows a document's times in its time zone: a message sent
// at 09:30 +0100 reads 13:30 to a reader five hours east of UTC.
func TestAReaderShowsTimesInItsZone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menu.eml")
	if err := os.WriteFile(path, mailtest.Sample(nil), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newReader(t, time.FixedZone("UTC+5", 5*60*60), nil)
	if _, err := r.Open(dochelper.Opening{Path: path}, reading); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	text, err := r.Text(0)
	if err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	for _, l := range text.Lines {
		said.WriteString(lineText(l) + "\n")
	}
	if !strings.Contains(said.String(), " 1:30 PM") || strings.Contains(said.String(), "9:30 AM") {
		t.Errorf("the message reads %q, want its date at 1:30 PM", said.String())
	}
}

// A Reader with the Options of a language says what a document composes
// in it: a message's header labels and date in German; of no language,
// in English.
func TestAReaderSpeaksItsLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menu.eml")
	if err := os.WriteFile(path, mailtest.Sample(nil), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newReader(t, time.UTC, []i18n.LangID{i18n.MustLangID("de")})
	if _, err := r.Open(dochelper.Opening{Path: path}, reading); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	text, err := r.Text(0)
	if err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	for _, l := range text.Lines {
		said.WriteString(lineText(l) + "\n")
	}
	for _, want := range []string{"Von:", "Betreff:", "Datum: Montag, 02.03.2026, 08:30", "menu.pdf (1,2 kB)"} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("the message reads %q, want %q in it", said.String(), want)
		}
	}
	if strings.Contains(said.String(), "From:") {
		t.Errorf("the message reads %q, in English", said.String())
	}
	english, err := Options(time.UTC, nil)
	if err != nil || english.Words.Label(html.LabelFrom) != "From:" {
		t.Errorf("of no language, the sender is labelled %q, %v, want English", english.Words.Label(html.LabelFrom), err)
	}
}

// A Reader's links lead to the files a document carries, which it hands
// over by the link's path; a path naming none fails.
func TestAReaderHandsOverAnAttachment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.eml")
	if err := os.WriteFile(path, mailtest.Attaching("notes.txt", "text/plain", []byte("Attached notes")), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newReader(t, time.UTC, nil)
	if _, err := r.Open(dochelper.Opening{Path: path}, reading); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	links, err := r.Links(0)
	if err != nil {
		t.Fatal(err)
	}
	var to string
	for _, l := range links {
		if l.Attachment != "" {
			to = l.Attachment
		}
	}
	if data, err := r.Attachment(to); err != nil || string(data) != "Attached notes" {
		t.Fatalf("the attachment at %q of %+v holds %q, %v", to, links, data, err)
	}
	if _, err := r.Attachment("mail/9/other.txt"); err == nil {
		t.Error("a path naming no attachment was handed over")
	}
}

// A Reader opens one document and says what it holds; a second one, or
// one that is no document, it refuses.
func TestAReaderOpensOneDocument(t *testing.T) {
	r := newReader(t, time.UTC, nil)
	info, err := r.Open(dochelper.Opening{Path: filepath.Join("testdata", "jbig2.pdf")}, reading)
	if err != nil || info.Pages() != 3 {
		t.Fatalf("opening jbig2.pdf = %+v, %v, want 3 pages", info, err)
	}
	if _, err := r.Open(dochelper.Opening{Path: filepath.Join("testdata", "cairo.pdf")}, reading); err == nil {
		t.Error("a second document opened")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Open(dochelper.Opening{Path: filepath.Join("testdata", "encrypted.pdf")}, reading); !errors.Is(err, dochelper.ErrEncrypted) {
		t.Errorf("opening an encrypted PDF = %v, want ErrEncrypted", err)
	}
}

// A Numbers document's pages are its sheets and a Keynote document's
// its slides, as a Pages document's are pages.
func TestAnIWorkDocumentSaysHowItsPagesMakeItUp(t *testing.T) {
	keynote, data := iwatest.KeynoteObjects()
	for name, c := range map[string]struct {
		files map[string][]byte
		want  dochelper.Layout
	}{
		"doc.pages":   {iwatest.Document(iwatest.PagesObjects(), nil), dochelper.Paged},
		"doc.numbers": {iwatest.Document(iwatest.NumbersObjects(), nil), dochelper.Sheets},
		"doc.key":     {iwatest.Document(keynote, data), dochelper.Slides},
	} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, iwatest.Zip(c.files), 0o600); err != nil {
			t.Fatal(err)
		}
		info, err := open(t, path).Info()
		if err != nil || info.Layout != c.want {
			t.Errorf("%s is laid out as %v (%v), want %v", name, info.Layout, err, c.want)
		}
	}
}

func TestAReaderOpeningAMessageWithItsHeadingOmittedShowsItsBodyAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menu.eml")
	if err := os.WriteFile(path, mailtest.Sample(nil), 0o600); err != nil {
		t.Fatal(err)
	}
	for heading, want := range map[dochelper.Heading]bool{dochelper.HeadingShown: true, dochelper.HeadingOmitted: false} {
		r := newReader(t, time.UTC, nil)
		if _, err := r.Open(dochelper.Opening{Path: path, Heading: heading}, reading); err != nil {
			t.Fatal(err)
		}
		text, err := r.Text(0)
		if err != nil {
			t.Fatal(err)
		}
		var said strings.Builder
		for _, l := range text.Lines {
			said.WriteString(lineText(l) + "\n")
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(said.String(), "Subject:"); got != want || !strings.Contains(said.String(), "the menu") {
			t.Errorf("heading %d: the message reads %q, want its Subject line %v and its body", heading, said.String(), want)
		}
	}
}
