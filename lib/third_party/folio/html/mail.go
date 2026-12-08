package html

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/htmlindex"
)

// mailDir is where a message's parts are served.
const mailDir = "mail/"

// mailDepth bounds how deep a message's parts nest, and mailPartsMax how
// many it holds.
const (
	mailDepth    = 16
	mailPartsMax = 1 << 10
)

// mailMarks are header fields only a message's head has.
var mailMarks = map[string]bool{"received": true, "return-path": true, "delivered-to": true, "message-id": true, "mime-version": true}

// IsMessage reports the head of an Internet message (RFC 5322), a
// .eml file: lines that are all header fields, folded or not, up to the
// blank line before the body or the end of the head, naming a field only
// a message has, or both From and Date.
func IsMessage(head []byte) bool {
	marked, from, date := false, false, false
	for i := 0; ; i++ {
		end := bytes.IndexByte(head, '\n')
		if end < 0 {
			return i > 0 && (marked || from && date)
		}
		line := bytes.TrimSuffix(head[:end], []byte("\r"))
		head = head[end+1:]
		switch {
		case len(line) == 0:
			return i > 0 && (marked || from && date)
		case line[0] == ' ' || line[0] == '\t':
			if i == 0 {
				return false
			}
		default:
			name, _, ok := bytes.Cut(line, []byte(":"))
			if !ok || !isFieldName(name) {
				return false
			}
			field := strings.ToLower(string(name))
			marked = marked || mailMarks[field]
			from = from || field == "from"
			date = date || field == "date"
		}
	}
}

// isFieldName reports a header field's name: printable ASCII but the colon.
func isFieldName(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c < 33 || c > 126 {
			return false
		}
	}
	return true
}

// mailWords decodes a header's encoded words (RFC 2047) in any charset
// the WHATWG encoding standard names.
var mailWords = &mime.WordDecoder{CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
	enc, err := htmlindex.Get(charset)
	if err != nil {
		return nil, fmt.Errorf("the charset %q: %w", charset, err)
	}
	return enc.NewDecoder().Reader(input), nil
}}

// mailPieceKind is what a piece of a message's body is.
type mailPieceKind int

const (
	mailHTML mailPieceKind = iota
	mailPlain
	mailPicture
)

// mailPiece is a part of a message's body that shows: its markup or its
// text, decoded, or the path its picture is served at and its
// Content-ID.
type mailPiece struct {
	kind      mailPieceKind
	text      string
	path, cid string
}

// mailFile is an attachment: its name, its size, and the path it is
// served at.
type mailFile struct {
	name, path string
	size       int
}

// mailServed is a part a message's page names: its media type and bytes.
type mailServed struct {
	mime string
	data []byte
}

// mailReader gathers a message's parts as it walks them.
type mailReader struct {
	pieces []mailPiece
	files  []mailFile
	served map[string]mailServed
	cids   map[string]string
	count  int
}

// mailPart is one part of a multipart body: its header and its bytes.
type mailPart struct {
	header textproto.MIMEHeader
	body   []byte
}

// openMail reads an Internet message: its header (From, To, Cc,
// Subject, Date) decoded over its body, the HTML body chosen over the
// plain one where it has both, its pictures named by Content-ID served
// from the message, the pictures it carries otherwise drawn after it, and
// a list of its attachments, each a link to it (Attachment). Nothing is
// fetched: a picture it names on the network does not draw. A part
// damaged in its transfer encoding shows what of it decodes, and a
// message cut short the parts before the cut. Its date shows in zone.
func openMail(r io.ReaderAt, size int64, zone *time.Location) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	msg, err := mail.ReadMessage(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%w: reading the message's header: %w", ErrInvalid, err)
	}
	body, err := io.ReadAll(msg.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the message's body: %w", ErrInvalid, err)
	}
	m := &mailReader{served: map[string]mailServed{}, cids: map[string]string{}}
	if err := m.walk(textproto.MIMEHeader(msg.Header), body, 0, true); err != nil {
		return nil, err
	}
	page, err := m.page(msg.Header, zone)
	if err != nil {
		return nil, fmt.Errorf("%w: laying out the message: %w", ErrInvalid, err)
	}
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindMail, spine: []Item{item}, manifest: []Item{item}, attached: map[string]bool{}}
	for _, f := range m.files {
		d.attached[f.path] = true
	}
	for _, p := range slices.Sorted(maps.Keys(m.served)) {
		d.manifest = append(d.manifest, Item{Path: p, Type: m.served[p].mime})
	}
	d.meta.Title = decodedField(msg.Header.Get("Subject"))
	d.meta.Author = decodedField(msg.Header.Get("From"))
	if t, err := msg.Header.Date(); err == nil {
		d.meta.Created = t
	}
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		if s, ok := m.served[p]; ok {
			return s.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// walk reads a part of a message into the reader; shows is false for a
// part only named from another, such as a related part's pictures.
func (m *mailReader) walk(h textproto.MIMEHeader, body []byte, depth int, shows bool) error {
	m.count++
	if m.count > mailPartsMax || depth > mailDepth {
		return fmt.Errorf("%w: a message of more than %d parts, or nested deeper than %d", ErrUnsupported, mailPartsMax, mailDepth)
	}
	media, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		media, params = "text/plain", nil
	}
	data := transferDecoded(h.Get("Content-Transfer-Encoding"), body)
	if strings.HasPrefix(media, "multipart/") {
		return m.multipart(media, params, data, depth)
	}
	cid := contentID(h.Get("Content-ID"))
	if cid != "" {
		m.cids["cid:"+cid] = m.serve(media, data, "")
	}
	if !shows {
		return nil
	}
	disposition, dparams, _ := mime.ParseMediaType(h.Get("Content-Disposition"))
	name := decodedField(cmp.Or(dparams["filename"], params["name"]))
	attached := disposition == "attachment"
	switch {
	case media == "text/html" && !attached:
		m.pieces = append(m.pieces, mailPiece{kind: mailHTML, text: string(decodeText(data, params["charset"]))})
	case media == "text/plain" && !attached:
		text := string(decodeText(data, params["charset"]))
		if strings.EqualFold(params["format"], "flowed") {
			text = unflowed(text, strings.EqualFold(params["delsp"], "yes"))
		}
		m.pieces = append(m.pieces, mailPiece{kind: mailPlain, text: text})
	case strings.HasPrefix(media, "image/") && extensionOf(media) != "" && !attached:
		p := m.cids["cid:"+cid]
		if p == "" {
			p = m.serve(media, data, "")
		}
		m.pieces = append(m.pieces, mailPiece{kind: mailPicture, path: p, cid: cid})
		if name != "" {
			m.attach(media, data, name)
		}
	default:
		if name == "" && media == "message/rfc822" {
			name = "message.eml"
			if inner, err := mail.ReadMessage(bytes.NewReader(data)); err == nil {
				name = cmp.Or(decodedField(inner.Header.Get("Subject")), "message") + ".eml"
			}
		}
		m.attach(media, data, cmp.Or(name, "attachment"+extensionOf(media)))
	}
	return nil
}

// serve serves a part's data at a path of its own, by its number and
// the extension of its type, or under name in a directory of its
// number.
func (m *mailReader) serve(media string, data []byte, name string) string {
	p := mailDir + strconv.Itoa(len(m.served)+1)
	if name == "" {
		p += extensionOf(media)
	} else {
		p += "/" + fileName(name)
	}
	m.served[p] = mailServed{mime: media, data: data}
	return p
}

// attach lists a part as an attachment, served under its name.
func (m *mailReader) attach(media string, data []byte, name string) {
	m.files = append(m.files, mailFile{name: name, path: m.serve(media, data, name), size: len(data)})
}

// maxFileName bounds the bytes of an attachment's file name.
const maxFileName = 200

// fileName is an attachment's name made one a file can have and a link
// can name: no separators, control characters, or the characters that
// end a link's path; neither empty, "." nor ".."; at most maxFileName
// bytes, its extension kept.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || strings.ContainsRune(`/\#?`, r) || r == utf8.RuneError {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if strings.Trim(name, ".") == "" {
		name = "attachment"
	}
	if len(name) > maxFileName {
		ext := path.Ext(name)
		if len(ext) > maxFileName/4 {
			ext = ""
		}
		cut := maxFileName - len(ext)
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut] + ext
	}
	return name
}

// multipart reads a multipart body: of alternatives the one that shows
// best, the last of the best; of related parts the root, the others
// served to it; of any other kind every part.
func (m *mailReader) multipart(media string, params map[string]string, body []byte, depth int) error {
	parts := splitMultipart(body, params["boundary"])
	switch media {
	case "multipart/alternative":
		best := -1
		for i, p := range parts {
			if best < 0 || alternativeRank(p.header) >= alternativeRank(parts[best].header) {
				best = i
			}
		}
		for i, p := range parts {
			if err := m.walk(p.header, p.body, depth+1, i == best); err != nil {
				return err
			}
		}
	case "multipart/related":
		root := 0
		if start := contentID(params["start"]); start != "" {
			for i, p := range parts {
				if contentID(p.header.Get("Content-ID")) == start {
					root = i
				}
			}
		}
		for i, p := range parts {
			if i != root {
				if err := m.walk(p.header, p.body, depth+1, false); err != nil {
					return err
				}
			}
		}
		if root < len(parts) {
			return m.walk(parts[root].header, parts[root].body, depth+1, true)
		}
	default:
		for _, p := range parts {
			if err := m.walk(p.header, p.body, depth+1, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// alternativeRank is how well an alternative shows: HTML best, then a
// multipart one, then plain text, then anything else.
func alternativeRank(h textproto.MIMEHeader) int {
	media, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	switch {
	case media == "text/html":
		return 3
	case strings.HasPrefix(media, "multipart/"):
		return 2
	case media == "text/plain" || media == "":
		return 1
	}
	return 0
}

// splitMultipart is the parts of a multipart body, up to where it is cut
// or damaged.
func splitMultipart(body []byte, boundary string) []mailPart {
	if boundary == "" {
		return nil
	}
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	var parts []mailPart
	for len(parts) <= mailPartsMax {
		p, err := mr.NextRawPart()
		if err != nil {
			return parts
		}
		b, err := io.ReadAll(p)
		parts = append(parts, mailPart{header: p.Header, body: b})
		if err != nil {
			return parts
		}
	}
	return parts
}

// transferDecoded is a part's body undone from its transfer encoding, as
// much of it as decodes.
func transferDecoded(encoding string, b []byte) []byte {
	var r io.Reader
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, bytes.NewReader(bytes.Join(bytes.Fields(b), nil)))
	case "quoted-printable":
		r = quotedprintable.NewReader(bytes.NewReader(b))
	default:
		return b
	}
	out, _ := io.ReadAll(r)
	return out
}

// contentID is a Content-ID without its angle brackets.
func contentID(v string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(v), "<"), ">")
}

// decodedField is a header field's value with its encoded words decoded,
// or as it stands where they do not decode.
func decodedField(v string) string {
	s, err := mailWords.DecodeHeader(v)
	if err != nil {
		return v
	}
	return s
}

// unflowed is format=flowed text (RFC 3676) with its soft line breaks,
// those after a space, joined, and its space stuffing undone; delsp
// drops the space before each soft break too.
func unflowed(text string, delsp bool) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if line != "-- " {
			line = strings.TrimPrefix(line, " ")
		}
		if strings.HasSuffix(line, " ") && line != "-- " {
			if delsp {
				line = line[:len(line)-1]
			}
			b.WriteString(line)
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// mailFieldsShown are the header fields a message's page shows, in order.
var mailFieldsShown = []string{"From", "To", "Cc", "Subject", "Date"}

// mailBox is the style of the boxes around a message's header and its
// attachments.
const mailBox = "font-family:sans-serif;font-size:13px;line-height:1.4"

// page is the markup of a message: its header, its date in zone, its
// body's pieces, and its attachments.
func (m *mailReader) page(h mail.Header, zone *time.Location) ([]byte, error) {
	var b, body, styles strings.Builder
	for _, p := range m.pieces {
		switch p.kind {
		case mailHTML:
			if err := mailMarkup(p.text, &styles, &body); err != nil {
				return nil, err
			}
		case mailPlain:
			body.WriteString(`<pre style="white-space:pre-wrap;font-family:sans-serif;font-size:13px;margin:0">`)
			body.WriteString(linkedText(p.text))
			body.WriteString("</pre>")
		case mailPicture:
			if p.cid != "" && slices.ContainsFunc(m.pieces, func(q mailPiece) bool { return q.kind == mailHTML && strings.Contains(q.text, "cid:"+p.cid) }) {
				continue
			}
			body.WriteString(`<p><img src="` + xhtml.EscapeString(p.path) + `" style="max-width:100%"></p>`)
		}
	}
	subject := decodedField(h.Get("Subject"))
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>`)
	b.WriteString(xhtml.EscapeString(subject))
	b.WriteString("</title>")
	b.WriteString(styles.String())
	b.WriteString(`</head><body><div style="` + mailBox + `;border-bottom:1px solid #c8c8c8;padding-bottom:8px;margin-bottom:12px">`)
	for _, field := range mailFieldsShown {
		v := h.Get(field)
		if v == "" {
			continue
		}
		b.WriteString(`<div><b>` + field + `:</b> `)
		switch field {
		case "From", "To", "Cc":
			b.WriteString(addressMarkup(v))
		case "Date":
			if t, err := mail.ParseDate(v); err == nil {
				b.WriteString(xhtml.EscapeString(t.In(zone).Format("Monday 2 January 2006 15:04")))
			} else {
				b.WriteString(xhtml.EscapeString(decodedField(v)))
			}
		default:
			b.WriteString(xhtml.EscapeString(decodedField(v)))
		}
		b.WriteString("</div>")
	}
	b.WriteString("</div>")
	b.WriteString(string(rewriteMarkup([]byte(body.String()), nil, m.cids)))
	if len(m.files) > 0 {
		b.WriteString(`<div style="` + mailBox + `;border-top:1px solid #c8c8c8;padding-top:8px;margin-top:12px">`)
		for _, f := range m.files {
			b.WriteString(`<div><a href="` + xhtml.EscapeString(f.path) + `">` + xhtml.EscapeString(f.name) + "</a> (" + byteSize(f.size) + ")</div>")
		}
		b.WriteString("</div>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String()), nil
}

// mailMarkup writes an HTML body's style elements to styles and what its
// body holds to body, in a block of the body's own style.
func mailMarkup(page string, styles, body *strings.Builder) error {
	root, err := xhtml.Parse(strings.NewReader(page))
	if err != nil {
		return fmt.Errorf("parsing the HTML body: %w", err)
	}
	var walk func(n *xhtml.Node) error
	walk = func(n *xhtml.Node) error {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.DataAtom == atom.Style:
				if err := xhtml.Render(styles, c); err != nil {
					return fmt.Errorf("writing the HTML body's style: %w", err)
				}
			case c.DataAtom == atom.Body:
				style := ""
				for _, a := range c.Attr {
					if a.Key == "style" {
						style = a.Val
					}
				}
				body.WriteString(`<div style="` + xhtml.EscapeString(style) + `">`)
				for k := c.FirstChild; k != nil; k = k.NextSibling {
					if err := xhtml.Render(body, k); err != nil {
						return fmt.Errorf("writing the HTML body: %w", err)
					}
				}
				body.WriteString("</div>")
			default:
				if err := walk(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(root)
}

// addressMarkup is an address list, each address a mailto: link, or the
// field decoded where it does not parse.
func addressMarkup(v string) string {
	list, err := (&mail.AddressParser{WordDecoder: mailWords}).ParseList(v)
	if err != nil {
		return xhtml.EscapeString(decodedField(v))
	}
	var b strings.Builder
	for i, a := range list {
		if i > 0 {
			b.WriteString(", ")
		}
		link := `<a href="mailto:` + xhtml.EscapeString(a.Address) + `">`
		if a.Name == "" {
			b.WriteString(link + xhtml.EscapeString(a.Address) + "</a>")
			continue
		}
		b.WriteString(link + xhtml.EscapeString(a.Name) + "</a> &lt;" + xhtml.EscapeString(a.Address) + "&gt;")
	}
	return b.String()
}

// textLink is a link written out in plain text.
var textLink = regexp.MustCompile(`(?:https?://|mailto:|www\.)[^\s<>"]+`)

// linkedText is plain text escaped as markup, the links it writes out
// made links.
func linkedText(text string) string {
	var b strings.Builder
	at := 0
	for _, loc := range textLink.FindAllStringIndex(text, -1) {
		end := loc[1]
		for end > loc[0] && strings.ContainsRune(".,;:!?)]'", rune(text[end-1])) {
			end--
		}
		link := text[loc[0]:end]
		href := link
		if strings.HasPrefix(link, "www.") {
			href = "http://" + link
		}
		b.WriteString(xhtml.EscapeString(text[at:loc[0]]))
		b.WriteString(`<a href="` + xhtml.EscapeString(href) + `">` + xhtml.EscapeString(link) + "</a>")
		at = end
	}
	b.WriteString(xhtml.EscapeString(text[at:]))
	return b.String()
}

// byteSize is a size in bytes as a person reads it, in decimal units.
func byteSize(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n) + " bytes"
	case n < 1000*1000:
		return strconv.Itoa((n+500)/1000) + " KB"
	}
	return strconv.FormatFloat(float64(float64(n)/1e6), 'f', 1, 64) + " MB"
}

// Attached reports whether path names a file the document carries, an
// attachment of a message, which a link to it leads to (Attachment).
func (d *Document) Attached(path string) bool { return d.attached[path] }

// Attachment is the file the document carries at path, an attachment
// of a message; ErrNotFound for a path that names none.
func (d *Document) Attachment(path string) ([]byte, error) {
	if !d.attached[path] {
		return nil, fmt.Errorf("%w: no attachment at %s", ErrNotFound, path)
	}
	return d.Read(path)
}
