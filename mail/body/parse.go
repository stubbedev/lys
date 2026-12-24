package body

import (
	"bytes"
	"errors"
	"fmt"
	"net/textproto"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mailpart"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/envelope"
)

const (
	MaxMessage    = 64 << 20
	MaxText       = 1 << 20
	MaxHTML       = 4 << 20
	MaxExcerpt    = 8 << 10
	maxDepth      = 16
	maxParts      = 1000
	maxAttachment = 200
)

var (
	ErrTooLarge = errors.New("the message is too large")
	ErrDamaged  = errors.New("the message is damaged")
)

// Attachment is a part of a message beside its text: its part number,
// type, file name, size, and the Content-ID an HTML text names it by,
// "" for none.
type Attachment struct {
	Part      string `json:"part"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	ContentID string `json:"cid,omitempty"`
}

type Body struct {
	Text        string       `json:"text"`
	HTML        string       `json:"html"`
	Attachments []Attachment `json:"attachments"`
}

type inline struct {
	part  string
	cid   string
	media string
	data  []byte
}

type walker struct {
	text, html  []byte
	attachments []Attachment
	inline      []inline
	parts       int
	truncated   bool
	want        *string
	found       []byte
	located     bool
	skipped     []string
}

// typeOf is the type a part declares and its parameters: plain text for one
// without a type, and for one whose type does not read (RFC 2045 section
// 5.2), unless that part is a file.
func typeOf(h textproto.MIMEHeader) structured {
	v := h.Get("Content-Type")
	if v == "" {
		return structured{value: mediatype.Text}
	}
	t := parseStructured(v)
	if top, sub, ok := strings.Cut(t.value, "/"); ok && top != "" && sub != "" {
		return t
	}
	t.value = mediatype.Text
	if fileName(h, t.params) != "" {
		t.value = mediatype.Bytes
	}
	return t
}

func utf8Text(charset string, b []byte) []byte {
	charset = firstToken(charset)
	if charset != "" && !strings.EqualFold(charset, "utf-8") && !strings.EqualFold(charset, "us-ascii") {
		if enc, err := htmlindex.Get(charset); err == nil {
			if out, err := enc.NewDecoder().Bytes(b); err == nil {
				b = out
			}
		}
	}
	return bytes.ToValidUTF8(b, []byte("�"))
}

func clip(b []byte, limit int) []byte {
	if len(b) <= limit {
		return b
	}
	b = b[:limit]
	for i := len(b) - 1; i >= max(0, len(b)-utf8.UTFMax); i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				b = b[:i]
			}
			break
		}
	}
	return b
}

func fileName(h textproto.MIMEHeader, params map[string]string) string {
	name := params["name"]
	if given := parseStructured(h.Get("Content-Disposition")).params["filename"]; given != "" {
		name = given
	}
	if decoded, err := envelope.NewWordDecoder().DecodeHeader(name); err == nil {
		name = decoded
	}
	return envelope.FileName(name)
}

func isAttachment(h textproto.MIMEHeader) bool {
	return parseStructured(h.Get("Content-Disposition")).value == "attachment"
}

func (w *walker) walk(h textproto.MIMEHeader, body []byte, part string, depth int) error {
	w.parts++
	if w.parts > maxParts {
		return fmt.Errorf("%w: more than %d parts", ErrTooLarge, maxParts)
	}
	if depth > maxDepth {
		return fmt.Errorf("%w: parts nested deeper than %d", ErrTooLarge, maxDepth)
	}
	declared := typeOf(h)
	if strings.HasPrefix(declared.value, "multipart/") {
		return w.multipart(declared.params["boundary"], body, part, depth)
	}
	return w.leaf(h, declared, body, part)
}

// leaf takes in a part that holds no others.
func (w *walker) leaf(h textproto.MIMEHeader, declared structured, body []byte, part string) error {
	media, params := declared.value, declared.params
	decoded := transferDecoded(h.Get("Content-Transfer-Encoding"), body)
	if w.want != nil && part == *w.want {
		w.found, w.located = decoded, true
	}
	cid := contentID(h.Get("Content-ID"))
	if cid != "" && !isAttachment(h) && !strings.HasPrefix(media, "text/") {
		w.inline = append(w.inline, inline{part: part, cid: cid, media: media, data: decoded})
	}
	switch {
	case !isAttachment(h) && media == mediatype.Text && w.text == nil:
		w.text = clip(utf8Text(params["charset"], decoded), MaxText)
	case !isAttachment(h) && media == mediatype.HTML && w.html == nil:
		w.html = clip(utf8Text(params["charset"], decoded), MaxHTML)
	case len(w.attachments) < maxAttachment:
		w.attachments = append(w.attachments, Attachment{Part: part, Type: media, Name: fileName(h, params), Size: int64(len(decoded)), ContentID: cid})
	}
	return nil
}

func child(part string, i int) string {
	if part == "" {
		return strconv.Itoa(i)
	}
	return fmt.Sprintf("%s.%d", part, i)
}

// multipart takes in the parts of body between the lines of boundary. Where
// no line of it is there, the first line that looks like a delimiter and
// comes again stands in for it, and a body with none is shown as it is.
func (w *walker) multipart(boundary string, body []byte, part string, depth int) error {
	if boundary != "" {
		if n, err := w.split(boundary, body, part, depth); n > 0 || err != nil || w.truncated {
			return err
		}
	}
	if found, ok := recurringDelimiter(body); ok && found != boundary {
		_, err := w.split(found, body, part, depth)
		return err
	}
	return w.leaf(nil, structured{value: mediatype.Text}, body, part)
}

// split takes in the parts of body and reports how many there are.
func (w *walker) split(boundary string, body []byte, part string, depth int) (n int, err error) {
	for p, cut := range mailpart.Split(body, boundary) {
		if errors.Is(cut, mailheader.ErrTooLarge) {
			w.truncated = true
			return n, nil
		}
		n++
		w.skipped = append(w.skipped, p.Header.Skipped...)
		if err := w.walk(p.Header.Fields, p.Body, child(part, n), depth+1); err != nil {
			return n, err
		}
		if cut != nil {
			w.truncated = true
		}
		if w.truncated {
			return n, nil
		}
	}
	return n, nil
}

// recurringDelimiter is the boundary of the first line of body to come a
// second time that could be a delimiter: two dashes and what is more than a
// rule, a letter or a digit among it.
func recurringDelimiter(body []byte) (string, bool) {
	seen := map[string]bool{}
	for line := range bytes.Lines(body) {
		boundary, ok := bytes.CutPrefix(bytes.TrimRight(line, " \t\r\n"), []byte("--"))
		if !ok || !bytes.ContainsFunc(boundary, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		name := string(bytes.TrimSuffix(boundary, []byte("--")))
		if seen[name] {
			return name, true
		}
		seen[name] = true
	}
	return "", false
}

func walk(raw []byte, want *string) (*walker, textproto.MIMEHeader, error) {
	if len(raw) > MaxMessage {
		return nil, nil, fmt.Errorf("%w: %d bytes, past %d", ErrTooLarge, len(raw), MaxMessage)
	}
	h, rest, err := mailheader.Split(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrTooLarge, err)
	}
	w := &walker{want: want, skipped: h.Skipped}
	if err := w.walk(h.Fields, rest, "", 0); err != nil {
		return nil, nil, err
	}
	return w, h.Fields, nil
}

func Parse(raw []byte) (Body, error) {
	w, _, err := walk(raw, nil)
	if err != nil {
		return Body{}, err
	}
	b := Body{Text: string(w.text), HTML: string(w.html), Attachments: w.attachments}
	if b.Attachments == nil {
		b.Attachments = []Attachment{}
	}
	if b.Text == "" && b.HTML != "" {
		b.Text = htmlText([]byte(b.HTML), MaxText)
	}
	return b, nil
}

func htmlText(doc []byte, limit int) string {
	z := html.NewTokenizer(bytes.NewReader(doc))
	var b strings.Builder
	skip := 0
	for b.Len() < limit {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.StartTagToken:
			name, _ := z.TagName()
			switch atom.Lookup(name) {
			case atom.Script, atom.Style, atom.Head, atom.Title:
				skip++
			case atom.Br, atom.P, atom.Div, atom.Tr, atom.Li:
				b.WriteByte('\n')
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch atom.Lookup(name) {
			case atom.Script, atom.Style, atom.Head, atom.Title:
				skip = max(0, skip-1)
			}
		case html.TextToken:
			if skip == 0 {
				b.Write(z.Text())
				b.WriteByte(' ')
			}
		}
	}
	return string(clip([]byte(b.String()), limit))
}

var ErrNoPart = errors.New("the message has no such part")

func ValidPart(part string) bool {
	if part == "" {
		return true
	}
	for n := range strings.SplitSeq(part, ".") {
		if v, err := strconv.Atoi(n); err != nil || v < 1 || strconv.Itoa(v) != n {
			return false
		}
	}
	return true
}

func Part(raw []byte, part string) ([]byte, error) {
	if !ValidPart(part) {
		return nil, fmt.Errorf("part %q: want numbers from 1 joined by dots, or none for a message of one part", part)
	}
	w, _, err := walk(raw, &part)
	if err != nil {
		return nil, err
	}
	if !w.located {
		return nil, fmt.Errorf("part %q: %w", part, ErrNoPart)
	}
	return w.found, nil
}

func contentID(v string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(v), "<"), ">")
}

func Excerpt(raw []byte) string {
	w, _, err := walk(raw, nil)
	if err != nil {
		return ""
	}
	text := string(w.text)
	if text == "" && w.html != nil {
		text = htmlText(w.html, MaxExcerpt*4)
	}
	return envelope.Text(text, MaxExcerpt)
}
