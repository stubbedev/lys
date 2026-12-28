package html

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/vcard"
)

// contactDir is where a vCard's photos are served.
const contactDir = "contact/"

// contactRow is a line of a contact's card: its label, its value as
// markup, and whose it is, if its card says.
type contactRow struct {
	label  Label
	markup string
	place  Place
	placed bool
}

// contact is what a card shows: its name, organisation and title, the
// path its photo is served at, its lines, and its note.
type contact struct {
	name, org, title, photo, note string
	rows                          []contactRow
}

// openContacts reads a vCard file: one page of its cards, in order,
// each its photo where it carries one (one it names on the network is
// not fetched), its name, organisation and title, its phones, email
// addresses and websites as tel:, mailto: and web links, its addresses,
// birthday and note. Its labels and dates are o's.
func openContacts(r io.ReaderAt, size int64, o Options) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	read, err := vcard.Read(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	photos := map[string]photo{}
	cards := make([]contact, len(read))
	for i, c := range read {
		cards[i] = readContact(c, photos, o)
	}
	if len(cards) == 0 {
		return nil, fmt.Errorf("%w: no card in a vCard file", ErrInvalid)
	}
	page := contactsPage(cards, o)
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindContacts, spine: []Item{item}, manifest: []Item{item}}
	for _, p := range slices.Sorted(maps.Keys(photos)) {
		d.manifest = append(d.manifest, Item{Path: p, Type: photos[p].mime})
	}
	d.meta.Title = cards[0].name
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		if ph, ok := photos[p]; ok {
			return ph.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// photo is a card's photo: its media type and its bytes.
type photo struct {
	mime string
	data []byte
}

// readContact is what a card shows, its photo served into photos.
func readContact(c vcard.Card, photos map[string]photo, o Options) contact {
	ct := contact{name: c.DisplayName(), title: c.Title, note: c.Note}
	ct.org = strings.Join(nonEmpty(append([]string{c.Organization}, c.Units...)), ", ")
	if ph, ok := photoOf(c.Photo); ok {
		path := contactDir + strconv.Itoa(len(photos)+1) + extensionOf(ph.mime)
		photos[path] = ph
		ct.photo = path
	}
	for _, p := range c.Phones {
		label := LabelPhone
		switch {
		case p.Is(vcard.Mobile):
			label = LabelMobile
		case p.Is(vcard.Fax):
			label = LabelFax
		}
		href := urischeme.Tel + strings.Map(func(r rune) rune {
			if r == ' ' || r == '(' || r == ')' || r == '.' {
				return -1
			}
			return r
		}, p.Value)
		ct.add(p.Tag, label, `<a href="`+xhtml.EscapeString(href)+`">`+xhtml.EscapeString(p.Value)+"</a>")
	}
	for _, e := range c.Emails {
		ct.add(e.Tag, LabelEmail, `<a href="`+urischeme.Mailto+xhtml.EscapeString(e.Value)+`">`+xhtml.EscapeString(e.Value)+"</a>")
	}
	for _, a := range c.Addresses {
		ct.add(a.Tag, LabelAddress, addressLines(a))
	}
	for _, l := range c.Links {
		ct.add(l.Tag, LabelWebsite, linkedText(l.Value))
	}
	if !c.Birthday.IsZero() {
		ct.add(vcard.Tag{}, LabelBirthday, xhtml.EscapeString(birthday(c.Birthday, o)))
	}
	return ct
}

// add adds a line to the card, of the place its tag names.
func (ct *contact) add(tag vcard.Tag, label Label, markup string) {
	if markup == "" {
		return
	}
	row := contactRow{label: label, markup: markup}
	for p, name := range placeTypes {
		if tag.Is(name) {
			row.place, row.placed = Place(p), true
		}
	}
	ct.rows = append(ct.rows, row)
}

// addressLines is an address as lines of markup: the box, the extended address
// and the street each on its own, the postal code before the city, then the
// region and the country.
func addressLines(a vcard.Address) string {
	lines := nonEmpty([]string{a.Box, a.Extended, a.Street, strings.TrimSpace(a.Code + " " + a.City), a.Region, a.Country})
	for i, l := range lines {
		lines[i] = xhtml.EscapeString(l)
	}
	return strings.Join(lines, "<br>")
}

// photoOf is a card's photo, when it holds a PNG, JPEG or GIF; false for any
// other, and for one it names elsewhere, which is not fetched.
func photoOf(p vcard.Photo) (photo, bool) {
	b, err := p.Data()
	if err != nil {
		return photo{}, false
	}
	for magic, mime := range photoMagic {
		if bytes.HasPrefix(b, []byte(magic)) {
			return photo{mime: mime, data: b}, true
		}
	}
	return photo{}, false
}

// photoMagic are the pictures a photo may be, by how they begin.
var photoMagic = map[string]string{"\x89PNG": "image/png", "\xff\xd8\xff": "image/jpeg", "GIF8": "image/gif"}

// birthday is a birthday as a day, or as its card has it where it is no full
// date (a day of no year, or text).
func birthday(d vcard.Date, o Options) string {
	if d.Year == 0 || d.Month == 0 || d.Day == 0 {
		return d.String()
	}
	return o.Words.Day(time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC))
}

// contactsPage is the markup of a file's cards.
func contactsPage(cards []contact, o Options) []byte {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + xhtml.EscapeString(cards[0].name) + `</title></head><body>`)
	for i, ct := range cards {
		style := composedBox + ";overflow:hidden"
		if i > 0 {
			style += ";border-top:1px solid #c8c8c8;padding-top:12px;margin-top:12px"
		}
		b.WriteString(`<div style="` + style + `">`)
		if ct.photo != "" {
			b.WriteString(`<img src="` + ct.photo + `" style="float:left;width:64px;height:64px;margin:0 12px 6px 0">`)
		}
		b.WriteString(`<div style="font-size:17px;font-weight:bold">` + xhtml.EscapeString(ct.name) + "</div>")
		if sub := strings.Join(nonEmpty([]string{ct.title, ct.org}), ", "); sub != "" {
			b.WriteString(`<div style="color:#666">` + xhtml.EscapeString(sub) + "</div>")
		}
		b.WriteString(`<div style="clear:left;padding-top:6px">`)
		for _, r := range ct.rows {
			b.WriteString(`<div><b>` + xhtml.EscapeString(o.Words.Label(r.label)) + `</b> ` + r.markup)
			if r.placed {
				b.WriteString(` <span style="color:#666">(` + xhtml.EscapeString(o.Words.Place(r.place)) + ")</span>")
			}
			b.WriteString("</div>")
		}
		if ct.note != "" {
			b.WriteString(`<pre style="white-space:pre-wrap;font-family:sans-serif;font-size:13px;margin:8px 0 0">` + linkedText(ct.note) + "</pre>")
		}
		b.WriteString("</div></div>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}
