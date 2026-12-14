package html

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mailpart"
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
			if !ok || !mailheader.IsName(name) {
				return false
			}
			field := strings.ToLower(string(name))
			marked = marked || mailMarks[field]
			from = from || field == "from"
			date = date || field == "date"
		}
	}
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
	pieces  []mailPiece
	files   []mailFile
	served  map[string]mailServed
	cids    map[string]string
	count   int
	skipped []string
}

// openMail reads an Internet message: its header (From, To, Cc,
// Subject, Date) decoded over its body, the HTML body chosen over the
// plain one where it has both, its pictures named by Content-ID served
// from the message, the pictures it carries otherwise drawn after it, and
// a list of its attachments, each a link to it (Attachment). Nothing is
// fetched: a picture it names on the network does not draw. A part
// damaged in its transfer encoding shows what of it decodes, and a
// message cut short the parts before the cut. Its labels and date are
// o's.
func openMail(r io.ReaderAt, size int64, o Options) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	head, body, err := mailheader.Split(b)
	if err != nil {
		return nil, fmt.Errorf("%w: reading the message's header: %w", ErrInvalid, err)
	}
	h := mail.Header(head.Fields)
	m := &mailReader{served: map[string]mailServed{}, cids: map[string]string{}, skipped: head.Skipped}
	if err := m.walk(head.Fields, body, 0, true); err != nil {
		return nil, err
	}
	page, err := m.page(h, o)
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
	d.meta.Title = decodedField(h.Get("Subject"))
	d.meta.Author = decodedField(h.Get("From"))
	if t, err := h.Date(); err == nil {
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
			if inner, _, err := mailheader.Split(data); err == nil {
				name = cmp.Or(decodedField(inner.Fields.Get("Subject")), "message") + ".eml"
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
	parts := m.splitMultipart(body, params["boundary"])
	switch media {
	case "multipart/alternative":
		best := -1
		for i, p := range parts {
			if best < 0 || alternativeRank(p.Header.Fields) >= alternativeRank(parts[best].Header.Fields) {
				best = i
			}
		}
		for i, p := range parts {
			if err := m.walk(p.Header.Fields, p.Body, depth+1, i == best); err != nil {
				return err
			}
		}
	case "multipart/related":
		root := 0
		if start := contentID(params["start"]); start != "" {
			for i, p := range parts {
				if contentID(p.Header.Fields.Get("Content-ID")) == start {
					root = i
				}
			}
		}
		for i, p := range parts {
			if i != root {
				if err := m.walk(p.Header.Fields, p.Body, depth+1, false); err != nil {
					return err
				}
			}
		}
		if root < len(parts) {
			return m.walk(parts[root].Header.Fields, parts[root].Body, depth+1, true)
		}
	default:
		for _, p := range parts {
			if err := m.walk(p.Header.Fields, p.Body, depth+1, true); err != nil {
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
// or damaged, each part's header lines that are no field kept in skipped.
func (m *mailReader) splitMultipart(body []byte, boundary string) []mailpart.Part {
	if boundary == "" {
		return nil
	}
	var parts []mailpart.Part
	for p, err := range mailpart.Split(body, boundary) {
		if errors.Is(err, mailheader.ErrTooLarge) || len(parts) > mailPartsMax {
			return parts
		}
		m.skipped = append(m.skipped, p.Header.Skipped...)
		parts = append(parts, p)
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

// mailBox is the style of the boxes around a message's header and its
// attachments.
const mailBox = "font-family:sans-serif;font-size:13px;line-height:1.4"

// page is the markup of a message: its header, labelled and dated as o
// says, the lines of its headers that are no field, its body's pieces,
// and its attachments.
func (m *mailReader) page(h mail.Header, o Options) ([]byte, error) {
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
	b.WriteString(`</head><body>`)
	if o.Heading == HeadingShown {
		m.header(&b, h, o)
	}
	b.WriteString(string(rewriteMarkup([]byte(body.String()), nil, m.cids)))
	if len(m.files) > 0 {
		b.WriteString(`<div style="` + mailBox + `;border-top:1px solid #c8c8c8;padding-top:8px;margin-top:12px">`)
		for _, f := range m.files {
			b.WriteString(`<div><a href="` + xhtml.EscapeString(f.path) + `">` + xhtml.EscapeString(f.name) + "</a> (" + xhtml.EscapeString(o.Words.Size(f.size)) + ")</div>")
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

func (m *mailReader) header(b *strings.Builder, h mail.Header, o Options) {
	b.WriteString(`<div style="` + mailBox + `;border-bottom:1px solid #c8c8c8;padding-bottom:8px;margin-bottom:12px">`)
	for _, l := range mailLabels {
		v := h.Get(labelNames[l])
		if v == "" {
			continue
		}
		b.WriteString(`<div><b>` + xhtml.EscapeString(o.Words.Label(l)) + `</b> `)
		switch l {
		case LabelFrom, LabelTo, LabelCc:
			b.WriteString(addressMarkup(v))
		case LabelDate:
			if t, err := mail.ParseDate(v); err == nil {
				b.WriteString(xhtml.EscapeString(o.Words.DateTime(t.In(o.Zone))))
			} else {
				b.WriteString(xhtml.EscapeString(decodedField(v)))
			}
		default:
			b.WriteString(xhtml.EscapeString(decodedField(v)))
		}
		b.WriteString("</div>")
	}
	for _, line := range m.skipped {
		b.WriteString(`<div style="color:#808080;font-family:monospace;white-space:pre-wrap">` + xhtml.EscapeString(strings.ToValidUTF8(line, "\uFFFD")) + "</div>")
	}
	b.WriteString("</div>")
}
