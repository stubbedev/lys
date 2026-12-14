package html

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// pageLinks are the addresses a page's links lead out to.
func pageLinks(t *testing.T, d *Document, i int) []string {
	t.Helper()
	p, err := d.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range p.Links() {
		out = append(out, l.URI)
	}
	return out
}

// colourBox is the bounds of the pixels exactly of a colour.
func colourBox(img *image.NRGBA, c color.NRGBA) image.Rectangle {
	box := image.Rectangle{}
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if img.NRGBAAt(x, y) == c {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// A message reads as its page: its header decoded (the sender's name
// and the subject from their encoded words, the recipients, the date in
// the reader's time zone), the HTML alternative over the plain one, in
// its charset, styled by its own style element, drawing the picture it
// names by Content-ID, its links and its addresses links, and its
// attachment listed with its size. The picture it names on the network
// is not fetched.
func TestAMessageReadsAsItsPage(t *testing.T) {
	var fetched atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetched.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte(pngOf(t, 4, 4, color.NRGBA{0, 255, 0, 255})))
	}))
	defer srv.Close()
	red := color.NRGBA{255, 0, 0, 255}
	eml := bytes.Replace(mailtest.Sample([]byte(pngOf(t, 4, 4, red))), []byte("https://example.com/remote.png"), []byte(srv.URL+"/remote.png"), 1)
	d, err := NewReaderWith(bytes.NewReader(eml), int64(len(eml)), Options{Zone: time.FixedZone("UTC+5", 5*60*60), Words: Plain.Words})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Kind() != KindMail || d.Metadata().Title != "Café menu" || !strings.Contains(d.Metadata().Author, "André") {
		t.Errorf("the message is %v titled %q by %q, want mail titled Café menu by André", d.Kind(), d.Metadata().Title, d.Metadata().Author)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"From: André <andre@example.com>", "To: Bea <bea@example.com>, carl@example.com", "Subject: Café menu", "Date: Monday 2026-03-02 13:30", "Café", "the menu", "menu.pdf (1 KB)"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	if strings.Contains(plain, "Plain alternative") {
		t.Errorf("the page reads %q, want the HTML alternative alone", plain)
	}
	links := strings.Join(pageLinks(t, d, 0), " ")
	for _, want := range []string{"mailto:andre@example.com", "mailto:bea@example.com", "mailto:carl@example.com", "https://example.com/menu"} {
		if !strings.Contains(links, want) {
			t.Errorf("the page leads to %s, want %s among them", links, want)
		}
	}
	img := pageImage(t, d, 0)
	if box := colourBox(img, red); box.Dx() < 39 || box.Dy() < 39 || box.Dx() > 40 || box.Dy() > 40 {
		t.Errorf("the picture named by Content-ID fills %v, want 40 by 40", box)
	}
	if box := colourBox(img, color.NRGBA{0, 255, 0, 255}); !box.Empty() {
		t.Errorf("the picture on the network drew at %v, want it not fetched", box)
	}
	if n := fetched.Load(); n != 0 {
		t.Errorf("the page fetched from the network %d times, want none", n)
	}
	blue := 0
	for k := 0; k+3 < len(img.Pix); k += 4 {
		if img.Pix[k] < 64 && img.Pix[k+1] < 64 && img.Pix[k+2] > 192 {
			blue++
		}
	}
	if blue == 0 {
		t.Error("the heading draws in no blue, want its style element's colour")
	}
}

// A message's attachment is a link to the file it carries, which the
// document hands over by that link's path, named as the message names
// it; a part of the message that is no attachment, such as its page or a
// picture it names, is not handed over.
func TestAMessagesAttachmentIsALinkToIt(t *testing.T) {
	d, err := Load(mailtest.Attaching("notes.txt", "text/plain", []byte("Attached notes")))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	var to string
	for _, l := range p.Links() {
		if l.URI == "" && l.Path != "" {
			to = l.Path
		}
	}
	if path.Base(to) != "notes.txt" || !d.Attached(to) {
		t.Fatalf("the page links %+v, want one to notes.txt", p.Links())
	}
	if data, err := d.Attachment(to); err != nil || string(data) != "Attached notes" {
		t.Errorf("the attachment holds %q, %v, want its notes", data, err)
	}
	for _, other := range []string{htmlPath, "mail/9/notes.txt", ""} {
		if _, err := d.Attachment(other); !errors.Is(err, ErrNotFound) || d.Attached(other) {
			t.Errorf("%q is handed over as an attachment: %v", other, err)
		}
	}
}

// An attachment's name becomes a file's: its separators, control
// characters and the characters that end a link's path replaced, a name
// of dots alone or none named "attachment", a long one cut to the bound
// with its extension kept.
func TestAnAttachmentsNameIsAFilesName(t *testing.T) {
	long := strings.Repeat("é", maxFileName) + ".pdf"
	for name, want := range map[string]string{
		"notes.txt":         "notes.txt",
		"../../etc/passwd":  ".._.._etc_passwd",
		`a\b#c?d` + "\x01e": "a_b_c_d_e",
		"..":                "attachment",
		"  ":                "attachment",
		"bad\xffbyte.txt":   "bad_byte.txt",
	} {
		if got := fileName(name); got != want {
			t.Errorf("fileName(%q) = %q, want %q", name, got, want)
		}
	}
	got := fileName(long)
	if len(got) > maxFileName || !strings.HasSuffix(got, ".pdf") || !utf8.ValidString(got) {
		t.Errorf("fileName of %d bytes = %d bytes %q, want at most %d ending .pdf", len(long), len(got), got, maxFileName)
	}
}

// A message read without a time zone shows its date in UTC.
func TestAMessagesDateShowsInUTCByDefault(t *testing.T) {
	d, err := Load(mailtest.Sample(nil))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if plain, _ := pageText(t, d, 0); !strings.Contains(plain, "Date: Monday 2026-03-02 08:30") {
		t.Errorf("the page reads %q, want its date in UTC", plain)
	}
}

// shoutingWords label and date in capitals, size in bytes, and a
// repeating event by its frequency's number.
type shoutingWords struct{}

func (shoutingWords) Label(l Label) string { return strings.ToUpper(labelNames[l]) + ":" }

func (shoutingWords) DateTime(t time.Time) string {
	return strings.ToUpper(t.Format("Mon Jan 2 15:04"))
}

func (shoutingWords) Date(t time.Time) string { return strings.ToUpper(t.Format("Mon Jan 2")) }

func (shoutingWords) Time(t time.Time) string { return t.Format("15.04") }

func (shoutingWords) Size(n int) string { return strconv.Itoa(n) + " B" }

func (shoutingWords) Day(t time.Time) string { return strings.ToUpper(t.Format("Jan 2 2006")) }

func (shoutingWords) Place(p Place) string { return strings.ToLower(placeNames[p]) }

func (shoutingWords) Localized(key string, entries map[string]string) string {
	return cmp.Or(entries[key+"[en]"], entries[key])
}

func (shoutingWords) Repeats(r Recurrence, _ *time.Location) string {
	return "REPEATS " + strconv.Itoa(int(r.Every))
}

// A message's page says what it composes in its reader's words: its
// header fields' labels, its date and its attachments' sizes. A reader
// given no zone or no words is refused.
func TestAMessageSpeaksItsReadersWords(t *testing.T) {
	eml := mailtest.Sample(nil)
	d, err := NewReaderWith(bytes.NewReader(eml), int64(len(eml)), Options{Zone: time.UTC, Words: shoutingWords{}})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"FROM: André", "SUBJECT: Café menu", "DATE: MON MAR 2 08:30", "menu.pdf (1200 B)"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	for _, o := range []Options{{Words: shoutingWords{}}, {Zone: time.UTC}} {
		if _, err := NewReaderWith(bytes.NewReader(eml), int64(len(eml)), o); err == nil {
			t.Errorf("options %+v were taken", o)
		}
	}
}

// A plain message shows its text: its flowed lines joined, a line
// ending in a space being one with the next, and the addresses it writes
// out links. A picture it carries inline draws after it.
func TestAPlainMessageShowsItsText(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	pic := []byte(pngOf(t, 40, 40, red))
	eml := "From: Bea <bea@example.com>\r\nDate: Tue, 3 Mar 2026 10:00:00 +0000\r\nSubject: Notes\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain; charset=utf-8; format=flowed\r\n\r\n" +
		"One line that \r\nflows on.\r\nSee www.example.com/notes, or https://example.com/a.\r\n" +
		"--b\r\nContent-Type: image/png\r\n\r\n" + string(pic) + "\r\n--b--\r\n"
	d, err := Load([]byte(eml))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Kind() != KindMail {
		t.Fatalf("the message reads as %v, want mail", d.Kind())
	}
	plain, _ := pageText(t, d, 0)
	if !strings.Contains(plain, "One line that flows on.") {
		t.Errorf("the page reads %q, want the flowed line joined", plain)
	}
	links := strings.Join(pageLinks(t, d, 0), " ")
	for _, want := range []string{"http://www.example.com/notes", "https://example.com/a"} {
		if !strings.Contains(links, want) || strings.Contains(links, want+",") || strings.Contains(links, want+".") {
			t.Errorf("the page leads to %s, want %s alone among them", links, want)
		}
	}
	if box := colourBox(pageImage(t, d, 0), red); box.Dx() < 39 {
		t.Errorf("the inline picture fills %v, want it drawn", box)
	}
}

// Only the head of a message reads as one: header fields up to a blank
// line, naming a field a message alone has, or From and Date. Text that
// begins like a header but is none is text.
func TestOnlyAMessagesHeadReadsAsAMessage(t *testing.T) {
	for head, want := range map[string]bool{
		"From: a@example.com\nDate: Mon, 2 Mar 2026 09:30:00 +0100\n\nHi": true,
		"Received: from x\n\tby y\nSubject: s\n\nHi":                      true,
		"Message-ID: <1@x>\n":             true,
		"Notes: buy milk\nFrom: me\n\nHi": false,
		"From: me\nTo: you\n\nHi":         false,
		" Received: from x\n\nHi":         false,
		"Received from x\n\nHi":           false,
		"Received: x\nnot a header\n\nHi": false,
		"":                                false,
	} {
		if got := IsMessage([]byte(head)); got != want {
			t.Errorf("IsMessage(%q) is %v, want %v", head, got, want)
		}
	}
	d, err := Load([]byte("Notes: buy milk\nFrom: me\n\nHi"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindText {
		t.Errorf("a note reads as %v, want text", d.Kind())
	}
}

// A damaged message shows what of it reads: a part whose base64 breaks
// off what decodes before the break; a multipart body cut short the
// parts before the cut. One nested past the bound does not read.
func TestADamagedMessageShowsWhatReads(t *testing.T) {
	head := "Message-ID: <1@x>\r\nSubject: Damaged\r\n"
	broken := head + "Content-Type: text/plain\r\nContent-Transfer-Encoding: base64\r\n\r\n" + "SGVsbG8gdGhlcmU=" + "!!!!\r\n"
	d, err := Load([]byte(broken))
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := pageText(t, d, 0); !strings.Contains(plain, "Hello there") {
		t.Errorf("the broken part reads %q, want what decodes", plain)
	}
	cut := head + "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nFirst part\r\n--b\r\nContent-Type: text/plain\r\n\r\nSecond, cut"
	d, err = Load([]byte(cut))
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := pageText(t, d, 0); !strings.Contains(plain, "First part") {
		t.Errorf("the cut message reads %q, want its first part", plain)
	}
	var deep strings.Builder
	deep.WriteString(head)
	for i := range mailDepth + 2 {
		deep.WriteString("Content-Type: multipart/mixed; boundary=b" + string(rune('a'+i)) + "\r\n\r\n--b" + string(rune('a'+i)) + "\r\n")
	}
	deep.WriteString("Content-Type: text/plain\r\n\r\nDeep\r\n")
	if _, err := Load([]byte(deep.String())); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a message nested past the bound reads with %v, want it unsupported", err)
	}
}

// A message's header reads by RFC 5322, whose field names are any
// printable ASCII but the colon: names with a slash, brackets or an at
// sign do not hide the message.
func TestAMessageOfAnyRFC5322FieldNameReads(t *testing.T) {
	eml := "Message-ID: <1@x>\r\nFrom: Ada <ada@example.com>\r\nX-CopenhostA/S-Class: ham\r\nX-Foo[1]: x\r\nX-A@B: y\r\nSubject: Kept\r\n\r\nThe body\r\n"
	d, err := Load([]byte(eml))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindMail || d.Metadata().Title != "Kept" || !strings.Contains(d.Metadata().Author, "Ada") {
		t.Errorf("the message is %v titled %q by %q, want mail titled Kept by Ada", d.Kind(), d.Metadata().Title, d.Metadata().Author)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"From: Ada <ada@example.com>", "Subject: Kept", "The body"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
}

// A line of a message's header that is no field shows on its page, and
// the message around it shows as it would without it; a header past
// mailheader.Max does not read.
func TestAHeaderLineThatIsNoFieldShowsOnThePage(t *testing.T) {
	head := "Received: from " + strings.Repeat("relay.example ", 40) + "\r\n"
	d, err := Load([]byte(head + "From: ada@example.com\r\nno colon here\r\nSubject: Kept\r\n\r\nThe body\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"From: ada@example.com", "Subject: Kept", "no colon here", "The body"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	clean, err := Load([]byte(head + "From: ada@example.com\r\nSubject: Kept\r\n\r\nThe body\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := pageText(t, clean, 0); strings.Contains(plain, "no colon here") {
		t.Errorf("a header of fields alone reads %q", plain)
	}
	huge := "Message-ID: <1@x>\r\nX: " + strings.Repeat("a", mailheader.Max) + "\r\n\r\nThe body\r\n"
	if _, err := Load([]byte(huge)); !errors.Is(err, mailheader.ErrTooLarge) || !errors.Is(err, ErrInvalid) {
		t.Errorf("a header past %d bytes reads with %v, want it invalid and too large", mailheader.Max, err)
	}
}

// A part's header reads by RFC 5322 as the message's does: a field name
// with a slash does not hide the part, and a line that is no field shows
// on the page.
func TestAPartOfAnyRFC5322FieldNameShows(t *testing.T) {
	eml := "Message-ID: <1@x>\r\nSubject: Kept\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nX-A/B: y\r\nContent-Type: text/plain\r\n\r\nThe part\r\n--b\r\nstray part line\r\nContent-Type: text/plain\r\n\r\nThe second\r\n--b--\r\n"
	d, err := Load([]byte(eml))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Subject: Kept", "The part", "The second", "stray part line"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
}

func FuzzMail(f *testing.F) {
	f.Add(mailtest.Sample([]byte{0x89, 'P', 'N', 'G'}))
	f.Add([]byte("Message-ID: <1@x>\r\nContent-Type: multipart/related; boundary=r; start=\"<a>\"\r\n\r\n--r\r\nContent-ID: <a>\r\nContent-Type: text/html\r\n\r\n<img src=cid:b>\r\n--r\r\nContent-ID: <b>\r\nContent-Type: image/png\r\n\r\nx\r\n--r--\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		for i := range min(d.NumPages(), 2) {
			if p, err := d.Page(i); err == nil {
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}

// A message laid out continuous at a width is one column cut into pages
// as tall as the stretch each holds: back to back they are the column's
// height, none past the page height asked for, and every one as wide as
// asked. Laid out as pages, every page has the page height.
func TestAMessageLaidOutContinuousIsOneColumn(t *testing.T) {
	var body strings.Builder
	body.WriteString("From: a@example.com\r\nSubject: Long\r\nContent-Type: text/plain\r\n\r\n")
	for i := range 200 {
		body.WriteString("Line " + strconv.Itoa(i) + " of a message long enough to run past one page.\r\n")
	}
	eml := []byte(body.String())
	open := func(o LayoutOptions) []raster.Rect {
		t.Helper()
		d, err := NewReaderWith(bytes.NewReader(eml), int64(len(eml)), Options{Zone: time.UTC, Words: Plain.Words})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Close() })
		n, err := d.Layout(&o)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]raster.Rect, n)
		for i := range n {
			p, err := d.Page(i)
			if err != nil {
				t.Fatal(err)
			}
			out[i] = p.Bounds()
		}
		return out
	}
	const width, height = 480, 600
	column := open(LayoutOptions{Width: width, Height: height, Continuous: true})
	paged := open(LayoutOptions{Width: width, Height: height})
	if len(column) < 2 || len(column) != len(paged) {
		t.Fatalf("the message makes %d continuous pages and %d paged ones, want the same number over one", len(column), len(paged))
	}
	var shorter bool
	for i, b := range column {
		if b.X1 != width*pxPerPoint || b.Y1 <= 0 || b.Y1 > height*pxPerPoint {
			t.Errorf("continuous page %d is %v, want %g wide and at most %g tall", i+1, b, width*pxPerPoint, height*pxPerPoint)
		}
		shorter = shorter || b.Y1 < height*pxPerPoint
		if p := paged[i]; p.Y1 != height*pxPerPoint {
			t.Errorf("page %d laid out as pages is %v, want %g tall", i+1, p, height*pxPerPoint)
		}
	}
	if !shorter {
		t.Error("every continuous page is the page height, want the last at least as short as what it holds")
	}
}

func TestAMessageWithItsHeadingOmittedShowsItsBodyAlone(t *testing.T) {
	eml := mailtest.Sample(nil)
	for head, want := range map[Heading]bool{HeadingShown: true, HeadingOmitted: false} {
		d, err := NewReaderWith(bytes.NewReader(eml), int64(len(eml)), Options{Zone: time.UTC, Words: Plain.Words, Heading: head})
		if err != nil {
			t.Fatal(err)
		}
		plain, _ := pageText(t, d, 0)
		_ = d.Close()
		for _, field := range []string{"From: André", "To: Bea", "Subject: Café menu", "Date: "} {
			if strings.Contains(plain, field) != want {
				t.Errorf("heading %d: the page reads %q, want %q in it %v", head, plain, field, want)
			}
		}
		for _, body := range []string{"Café", "the menu", "menu.pdf"} {
			if !strings.Contains(plain, body) {
				t.Errorf("heading %d: the page reads %q, want its body's %q", head, plain, body)
			}
		}
	}
}
