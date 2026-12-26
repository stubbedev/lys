package html

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"github.com/stubbedev/lys/lib/contentline"
)

// contactDir is where a vCard's photos are served.
const contactDir = "contact/"

// isContact reports the head of a vCard file (RFC 6350, vCard 2.1 and
// 3.0), a .vcf file: its first line begins its first card.
func isContact(b []byte) bool { return contentline.Begins(b, "VCARD") }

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
	root, err := contentline.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	photos := map[string]photo{}
	var cards []contact
	for _, c := range root.Kids {
		if c.Name == "VCARD" {
			cards = append(cards, readContact(c, photos, o))
		}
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

// readContact reads a card, serving its photo into photos.
func readContact(c *contentline.Component, photos map[string]photo, o Options) contact {
	ct := contact{name: cardValue(c, "FN"), title: cardValue(c, "TITLE"), note: cardValue(c, "NOTE")}
	if ct.name == "" {
		if n, ok := c.Prop("N"); ok {
			parts := structured(contactRaw(n))
			order := []int{3, 1, 2, 0, 4}
			var name []string
			for _, i := range order {
				if i < len(parts) && parts[i] != "" {
					name = append(name, parts[i])
				}
			}
			ct.name = strings.Join(name, " ")
		}
	}
	if org, ok := c.Prop("ORG"); ok {
		ct.org = strings.Join(nonEmpty(structured(contactRaw(org))), ", ")
	}
	if p, ok := c.Prop("PHOTO"); ok {
		if ph, ok := photoData(p); ok {
			path := contactDir + strconv.Itoa(len(photos)+1) + extensionOf(ph.mime)
			photos[path] = ph
			ct.photo = path
		}
	}
	for _, l := range c.All("TEL") {
		label := LabelPhone
		switch types := strings.ToUpper(l.Params["TYPE"]); {
		case strings.Contains(types, "CELL"):
			label = LabelMobile
		case strings.Contains(types, "FAX"):
			label = LabelFax
		}
		number := strings.TrimPrefix(contactValue(l), "tel:")
		href := "tel:" + strings.Map(func(r rune) rune {
			if r == ' ' || r == '(' || r == ')' || r == '.' {
				return -1
			}
			return r
		}, number)
		ct.add(l, label, `<a href="`+xhtml.EscapeString(href)+`">`+xhtml.EscapeString(number)+"</a>")
	}
	for _, l := range c.All("EMAIL") {
		address := strings.TrimPrefix(contactValue(l), "mailto:")
		ct.add(l, LabelEmail, `<a href="mailto:`+xhtml.EscapeString(address)+`">`+xhtml.EscapeString(address)+"</a>")
	}
	for _, l := range c.All("ADR") {
		ct.add(l, LabelAddress, addressLines(structured(contactRaw(l))))
	}
	for _, l := range c.All("URL") {
		ct.add(l, LabelWebsite, linkedText(contactValue(l)))
	}
	if l, ok := c.Prop("BDAY"); ok {
		ct.add(l, LabelBirthday, xhtml.EscapeString(birthday(contactValue(l), o)))
	}
	return ct
}

// add adds a line to the card, of the place its TYPE names.
func (ct *contact) add(l contentline.Line, label Label, markup string) {
	if markup == "" {
		return
	}
	row := contactRow{label: label, markup: markup}
	types := strings.ToUpper(l.Params["TYPE"])
	for p, name := range placeNames {
		if strings.Contains(types, name) {
			row.place, row.placed = Place(p), true
		}
	}
	ct.rows = append(ct.rows, row)
}

// cardValue is the text value of the card's first line named name, ""
// for none.
func cardValue(c *contentline.Component, name string) string {
	l, _ := c.Prop(name)
	return contactValue(l)
}

// contactRaw is a line's value undone from its encoding (vCard 2.1's
// QUOTED-PRINTABLE) and decoded from its CHARSET, its escapes kept.
func contactRaw(l contentline.Line) string {
	v := []byte(l.Value)
	if strings.EqualFold(l.Params["ENCODING"], contentline.QuotedPrintable) {
		v = transferDecoded("quoted-printable", v)
	}
	return string(decodeText(v, l.Params["CHARSET"]))
}

// contactValue is a text line's value, decoded with its escapes undone.
func contactValue(l contentline.Line) string {
	return strings.TrimSpace(contentline.Text(contactRaw(l)))
}

// structured is a structured value's components (N, ADR, ORG), split at
// the semicolons not escaped, each with its escapes undone.
func structured(v string) []string {
	var parts []string
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\' && i+1 < len(v):
			b.WriteString(v[i : i+2])
			i++
		case v[i] == ';':
			parts = append(parts, strings.TrimSpace(contentline.Text(b.String())))
			b.Reset()
		default:
			b.WriteByte(v[i])
		}
	}
	return append(parts, strings.TrimSpace(contentline.Text(b.String())))
}

// addressLines is an address (ADR: post office box, extended address,
// street, locality, region, postal code, country) as lines of markup:
// the box, the extended address and the street each on its own, the
// postal code before the locality, then the region and the country.
func addressLines(parts []string) string {
	at := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	lines := nonEmpty([]string{at(0), at(1), at(2), strings.TrimSpace(at(5) + " " + at(3)), at(4), at(6)})
	for i, l := range lines {
		lines[i] = xhtml.EscapeString(l)
	}
	return strings.Join(lines, "<br>")
}

// photoData is a PHOTO's picture: base64 in the line (vCard 2.1's and
// 3.0's ENCODING) or in a data: URI (4.0), when it holds a PNG, JPEG or
// GIF; false for any other, and for one it names elsewhere, which is not
// fetched.
func photoData(l contentline.Line) (photo, bool) {
	v := strings.TrimSpace(l.Value)
	switch enc := strings.ToUpper(l.Params["ENCODING"]); {
	case enc == "B" || enc == "BASE64":
	case strings.HasPrefix(strings.ToLower(v), "data:"):
		head, data, ok := strings.Cut(v, ",")
		if !ok || !strings.HasSuffix(strings.ToLower(head), ";base64") {
			return photo{}, false
		}
		v = data
	default:
		return photo{}, false
	}
	b, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, strings.NewReader(strings.Join(strings.Fields(v), ""))))
	for magic, mime := range photoMagic {
		if bytes.HasPrefix(b, []byte(magic)) {
			return photo{mime: mime, data: b}, true
		}
	}
	return photo{}, false
}

// photoMagic are the pictures a photo may be, by how they begin.
var photoMagic = map[string]string{"\x89PNG": "image/png", "\xff\xd8\xff": "image/jpeg", "GIF8": "image/gif"}

// birthday is a BDAY as a day, or as written where it is no full date
// (a day of no year, or text).
func birthday(v string, o Options) string {
	for _, layout := range []string{"20060102", "2006-01-02"} {
		if len(v) >= len(layout) {
			if t, err := time.Parse(layout, v[:len(layout)]); err == nil {
				return o.Words.Day(t)
			}
		}
	}
	return v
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
