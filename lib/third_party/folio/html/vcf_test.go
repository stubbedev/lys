package html

import (
	"bytes"
	"errors"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/third_party/folio/html/vcftest"
)

// A vCard file reads as its cards, in order: each its name (or, of none,
// its N's parts in order, decoded from vCard 2.1's quoted-printable in
// its charset), title and organisation, its phones, email addresses and
// websites as links, of the place their TYPE says, its address in lines,
// its birthday as a day and its note with its link; the photo it carries
// in the line or in a data: URI drawn, the one it names on the network
// neither drawn nor fetched.
func TestAVCardFileReadsAsItsCards(t *testing.T) {
	var fetched atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetched.Add(1)
		_, _ = w.Write([]byte(pngOf(t, 4, 4, color.NRGBA{0, 255, 0, 255})))
	}))
	defer srv.Close()
	red := color.NRGBA{255, 0, 0, 255}
	vcf := bytes.Replace(vcftest.Sample([]byte(pngOf(t, 64, 64, red))), []byte("https://example.com/dora.png"), []byte(srv.URL+"/dora.png"), 1)
	d, err := Load(vcf)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Kind() != KindContacts || d.Metadata().Title != "Ann Andersen" {
		t.Errorf("the file is %v titled %q, want contacts titled Ann Andersen", d.Kind(), d.Metadata().Title)
	}
	plain, _ := pageText(t, d, 0)
	order := []string{
		"Ann Andersen", "Manager, Example A/S, Sales",
		"TEL: +45 12 34 56 78 (WORK)", "TEL CELL: +45 87 65 43 21", "EMAIL: ann@example.com (HOME)",
		"ADR: Main Street 1", "1050 Copenhagen", "Denmark", "URL: https://example.com/ann", "BDAY: 1990-03-02",
		"Met at the fair, 2025.", "See https://example.com/fair.",
		"Jürgen Müller", "TEL: +49 30 1234 (HOME)", "A note that runs on past a soft break.",
		"Carl", "EMAIL: carl@example.com",
		"Dora",
	}
	at := 0
	for _, want := range order {
		i := strings.Index(plain[at:], want)
		if i < 0 {
			t.Fatalf("the page reads %q, want %q after %q", plain, want, plain[:at])
		}
		at += i + len(want)
	}
	links := strings.Join(pageLinks(t, d, 0), " ")
	for _, want := range []string{"tel:+4512345678", "tel:+4587654321", "mailto:ann@example.com", "https://example.com/ann", "https://example.com/fair", "tel:+49301234", "mailto:carl@example.com"} {
		if !strings.Contains(links, want) {
			t.Errorf("the page leads to %s, want %s among them", links, want)
		}
	}
	img := pageImage(t, d, 0)
	n := 0
	for k := 0; k+3 < len(img.Pix); k += 4 {
		if img.Pix[k] == 255 && img.Pix[k+1] == 0 && img.Pix[k+2] == 0 {
			n++
		}
	}
	if n < 2*62*62 || n > 2*64*64 {
		t.Errorf("the photos draw %d red pixels, want two of 64 by 64", n)
	}
	if fetched.Load() != 0 {
		t.Errorf("a photo was fetched %d times, want none", fetched.Load())
	}
}

// A file of no card, or nested past the bound, does not read; the head
// of a vCard file is told from text that only mentions one.
func TestABrokenVCardFileDoesNotRead(t *testing.T) {
	if _, err := Load([]byte("BEGIN:VCARD\r\n")); err != nil {
		t.Errorf("a card cut short = %v, want it read", err)
	}
	if _, err := openContacts(newByteReader([]byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")), 30, Plain); !errors.Is(err, ErrInvalid) {
		t.Errorf("a file of no card = %v, want ErrInvalid", err)
	}
	deep := "BEGIN:VCARD\r\n" + strings.Repeat("BEGIN:X\r\n", contentline.MaxDepth+1)
	if _, err := Load([]byte(deep)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a card nested past the bound = %v, want ErrUnsupported", err)
	}
	if isContact([]byte("See BEGIN:VCARD")) || !isContact([]byte("\r\nbegin:vcard\r\n")) {
		t.Error("the head of a vCard file is not told from text")
	}
}

// A photo is a picture only where it holds a PNG, JPEG or GIF, in the
// line's base64 or a data: URI; one named elsewhere, or of other bytes,
// is none.
func TestAPhotoIsAPictureItHolds(t *testing.T) {
	for _, c := range []struct {
		l    contentline.Line
		mime string
	}{
		{contentline.Line{Params: []contentline.Param{{Name: "ENCODING", Values: []string{"b"}}}, Value: "iVBORw0K"}, "image/png"},
		{contentline.Line{Params: []contentline.Param{{Name: "ENCODING", Values: []string{"BASE64"}}}, Value: "/9j/4A=="}, "image/jpeg"},
		{contentline.Line{Value: "data:image/gif;base64,R0lGODlh"}, "image/gif"},
		{contentline.Line{Value: "data:image/png,raw"}, ""},
		{contentline.Line{Params: []contentline.Param{{Name: "ENCODING", Values: []string{"b"}}}, Value: "aGVsbG8="}, ""},
		{contentline.Line{Params: []contentline.Param{{Name: "VALUE", Values: []string{"uri"}}}, Value: "https://example.com/a.png"}, ""},
	} {
		ph, ok := photoData(c.l)
		if ok != (c.mime != "") || ph.mime != c.mime {
			t.Errorf("%+v is a photo %v of %q, want %q", c.l, ok, ph.mime, c.mime)
		}
	}
}

func FuzzContacts(f *testing.F) {
	f.Add(vcftest.Sample([]byte{0x89, 'P', 'N', 'G'}))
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
