package body

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/mail/envelope"
)

const (
	MaxMessage    = 64 << 20
	MaxText       = 1 << 20
	MaxHTML       = 4 << 20
	MaxExcerpt    = 8 << 10
	maxDepth      = 16
	maxParts      = 1000
	maxHeader     = 256 << 10
	maxName       = 255
	maxAttachment = 200
)

var (
	ErrTooLarge = errors.New("the message is too large")
	ErrDamaged  = errors.New("the message is damaged")
)

type Attachment struct {
	Part string `json:"part"`
	Type string `json:"type"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type Body struct {
	Text        string       `json:"text"`
	HTML        string       `json:"html"`
	Attachments []Attachment `json:"attachments"`
}

type inline struct {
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
}

func readHeader(r *bufio.Reader) (textproto.MIMEHeader, error) {
	h, err := textproto.NewReader(bufio.NewReader(io.LimitReader(r, maxHeader))).ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: its header: %w", ErrDamaged, err)
	}
	return h, nil
}

func split(raw []byte) (textproto.MIMEHeader, []byte, error) {
	if rest, ok := bytes.CutPrefix(raw, []byte("\r\n")); ok {
		return textproto.MIMEHeader{}, rest, nil
	}
	if rest, ok := bytes.CutPrefix(raw, []byte("\n")); ok {
		return textproto.MIMEHeader{}, rest, nil
	}
	end := bytes.Index(raw, []byte("\r\n\r\n"))
	sep := 4
	if lf := bytes.Index(raw, []byte("\n\n")); lf >= 0 && (end < 0 || lf < end) {
		end, sep = lf, 2
	}
	head, rest := raw, []byte(nil)
	if end >= 0 {
		head, rest = raw[:end+sep], raw[end+sep:]
	}
	if len(head) > maxHeader {
		return nil, nil, fmt.Errorf("%w: a header of %d bytes", ErrTooLarge, len(head))
	}
	if end < 0 {
		head = append(bytes.Clone(head), "\r\n\r\n"...)
	}
	h, err := readHeader(bufio.NewReader(bytes.NewReader(head)))
	if err != nil {
		return nil, nil, err
	}
	return h, rest, nil
}

func mediaType(h textproto.MIMEHeader) (string, map[string]string) {
	v := h.Get("Content-Type")
	if v == "" {
		return "text/plain", map[string]string{}
	}
	media, params, err := mime.ParseMediaType(v)
	if err != nil {
		return "application/octet-stream", map[string]string{}
	}
	return media, params
}

func transferDecoded(encoding string, b []byte) []byte {
	var r io.Reader
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		clean := bytes.Join(bytes.Fields(b), nil)
		clean = clean[:len(clean)/4*4]
		r = base64.NewDecoder(base64.StdEncoding, bytes.NewReader(clean))
	case "quoted-printable":
		r = quotedprintable.NewReader(bytes.NewReader(b))
	default:
		return b
	}
	out, _ := io.ReadAll(r)
	return out
}

func utf8Text(charset string, b []byte) []byte {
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
	if _, dp, err := mime.ParseMediaType(h.Get("Content-Disposition")); err == nil && dp["filename"] != "" {
		name = dp["filename"]
	}
	if decoded, err := envelope.NewWordDecoder().DecodeHeader(name); err == nil {
		name = decoded
	}
	name = envelope.Text(name, maxName)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func isAttachment(h textproto.MIMEHeader) bool {
	disp, _, err := mime.ParseMediaType(h.Get("Content-Disposition"))
	return err == nil && disp == "attachment"
}

func (w *walker) walk(h textproto.MIMEHeader, body []byte, part string, depth int) error {
	w.parts++
	if w.parts > maxParts {
		return fmt.Errorf("%w: more than %d parts", ErrTooLarge, maxParts)
	}
	if depth > maxDepth {
		return fmt.Errorf("%w: parts nested deeper than %d", ErrTooLarge, maxDepth)
	}
	media, params := mediaType(h)
	if strings.HasPrefix(media, "multipart/") {
		return w.multipart(params["boundary"], body, part, depth)
	}
	decoded := transferDecoded(h.Get("Content-Transfer-Encoding"), body)
	if w.want != nil && part == *w.want {
		w.found, w.located = decoded, true
	}
	if cid := contentID(h.Get("Content-ID")); cid != "" && !isAttachment(h) && !strings.HasPrefix(media, "text/") {
		w.inline = append(w.inline, inline{cid: cid, media: media, data: decoded})
	}
	switch {
	case !isAttachment(h) && media == "text/plain" && w.text == nil:
		w.text = clip(utf8Text(params["charset"], decoded), MaxText)
	case !isAttachment(h) && media == "text/html" && w.html == nil:
		w.html = clip(utf8Text(params["charset"], decoded), MaxHTML)
	case len(w.attachments) < maxAttachment:
		w.attachments = append(w.attachments, Attachment{Part: part, Type: media, Name: fileName(h, params), Size: int64(len(decoded))})
	}
	return nil
}

func child(part string, i int) string {
	if part == "" {
		return strconv.Itoa(i)
	}
	return fmt.Sprintf("%s.%d", part, i)
}

func (w *walker) multipart(boundary string, body []byte, part string, depth int) error {
	if boundary == "" {
		return fmt.Errorf("%w: a multipart part without a boundary", ErrDamaged)
	}
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	for i := 1; ; i++ {
		p, err := mr.NextRawPart()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			w.truncated = true
			return nil
		}
		b, err := io.ReadAll(p)
		if err != nil {
			w.truncated = true
		}
		if err := w.walk(p.Header, b, child(part, i), depth+1); err != nil {
			return err
		}
		if w.truncated {
			return nil
		}
	}
}

func walk(raw []byte, want *string) (*walker, textproto.MIMEHeader, error) {
	if len(raw) > MaxMessage {
		return nil, nil, fmt.Errorf("%w: %d bytes, past %d", ErrTooLarge, len(raw), MaxMessage)
	}
	h, rest, err := split(raw)
	if err != nil {
		return nil, nil, err
	}
	w := &walker{want: want}
	if err := w.walk(h, rest, "", 0); err != nil {
		return nil, nil, err
	}
	return w, h, nil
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
