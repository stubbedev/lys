package compose

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	MaxReferences  = 20
	lineLimit      = 78
	textLineLimit  = 998
	base64Line     = 76
	idRandomBytes  = 16
	maxWord        = 60
	wordBytes      = 45
	boundaryPrefix = "=_lys_"
	htmlType       = mediatype.HTML + "; charset=utf-8"
	// headerRoom is the most a message's header, its parts' headers and
	// their boundaries take beside the bodies.
	headerRoom = 1 << 20
)

// MaxAttached is the most bytes of attachments one message carries:
// what base64, at 4 bytes for 3 and a line break each 76, leaves of the
// largest message the parser reads beside the header and the longest
// text and HTML it reads, quoted-printable at 3 bytes for each.
const MaxAttached = (body.MaxMessage - 3*(body.MaxText+body.MaxHTML) - headerRoom) / 26 * 19

var (
	ErrNoRecipients = errors.New("the message has no recipient")
	ErrTooLarge     = body.ErrTooLarge
)

// MediaType is the type a part is sent as, its parameters left out, but for
// the method of a calendar, which is what has a reader take it for an
// invitation or an answer (RFC 6047 section 2.4). The zero one is that of
// bytes of which nothing is known.
type MediaType struct{ name, method string }

// ParseMediaType reads the type s names, "" being the zero one.
func ParseMediaType(s string) (MediaType, error) {
	if s == "" {
		return MediaType{}, nil
	}
	name, params, err := mime.ParseMediaType(s)
	if err != nil {
		return MediaType{}, fmt.Errorf("media type %q: %w", s, err)
	}
	if !strings.Contains(name, "/") {
		return MediaType{}, fmt.Errorf("media type %q: want a type and a subtype", s)
	}
	media := MediaType{name: name}
	if name == mediatype.Calendar {
		media.method = params["method"]
	}
	if strings.IndexFunc(media.method, func(r rune) bool { return r < 'A' || r > 'Z' }) >= 0 {
		return MediaType{}, fmt.Errorf("media type %q: no method of a calendar", s)
	}
	return media, nil
}

func (m MediaType) String() string { return cmp.Or(m.name, mediatype.Bytes) }

type Attachment struct {
	Name string
	Type MediaType
	Data []byte
}

// Picture is an attachment a message's HTML shows inline, naming it by
// its Content-ID as a cid: URL.
type Picture struct {
	ContentID string
	Attachment
}

type Message struct {
	From        mail.Address
	To          []mail.Address
	Cc          []mail.Address
	Bcc         []mail.Address
	Subject     string
	Text        string
	HTML        string
	Date        time.Time
	MessageID   string
	InReplyTo   string
	References  []string
	Attachments []Attachment
	Pictures    []Picture
}

type Mode uint8

const (
	Submission Mode = iota
	Draft
)

func NewMessageID(from string, random io.Reader) (string, error) {
	_, domain, ok := strings.Cut(from, "@")
	if !ok || domain == "" {
		return "", fmt.Errorf("a message id for %q: the address has no domain", from)
	}
	b := make([]byte, idRandomBytes)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", fmt.Errorf("a message id for %q: %w", from, err)
	}
	return hex.EncodeToString(b) + "@" + domain, nil
}

func checkAddress(what string, a mail.Address) error {
	parsed, err := mail.ParseAddress(a.Address)
	if err != nil || parsed.Address != a.Address || parsed.Name != "" {
		return fmt.Errorf("%s %q: want a bare address", what, a.Address)
	}
	if len(a.Address) > envelope.MaxAddress {
		return fmt.Errorf("%s %.40q…: an address of %d bytes, past %d", what, a.Address, len(a.Address), envelope.MaxAddress)
	}
	if strings.ContainsFunc(a.Address, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return fmt.Errorf("%s %q: an address of letters beyond ASCII cannot be sent", what, a.Address)
	}
	if strings.ContainsFunc(a.Name, unicode.IsControl) || !utf8.ValidString(a.Name) {
		return fmt.Errorf("%s %q: the name %q holds a control character", what, a.Address, a.Name)
	}
	return nil
}

func checkID(what, id string) error {
	if got := header.MessageIDs("<" + id + ">"); len(got) != 1 || got[0] != id {
		return fmt.Errorf("%s %q: want a message id", what, id)
	}
	return nil
}

func (m Message) Recipients() []string {
	out := make([]string, 0, len(m.To)+len(m.Cc)+len(m.Bcc))
	seen := make(map[string]bool, cap(out))
	for _, a := range slices.Concat(m.To, m.Cc, m.Bcc) {
		key := strings.ToLower(a.Address)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, a.Address)
	}
	return out
}

func (m Message) check(mode Mode) error {
	if err := checkAddress("from", m.From); err != nil {
		return err
	}
	for _, list := range [...]struct {
		what string
		list []mail.Address
	}{{"to", m.To}, {"cc", m.Cc}, {"bcc", m.Bcc}} {
		for _, a := range list.list {
			if err := checkAddress(list.what, a); err != nil {
				return err
			}
		}
	}
	switch n := len(m.Recipients()); {
	case n == 0 && mode == Submission:
		return ErrNoRecipients
	case n > mailapi.MaxRecipients:
		return fmt.Errorf("%d recipients: want at most %d", n, mailapi.MaxRecipients)
	}
	if utf8.RuneCountInString(m.Subject) > mailapi.MaxSubject || !utf8.ValidString(m.Subject) {
		return fmt.Errorf("a subject of %d bytes: want valid text of at most %d characters", len(m.Subject), mailapi.MaxSubject)
	}
	if !utf8.ValidString(m.Text) {
		return errors.New("the text is not valid UTF-8")
	}
	if !utf8.ValidString(m.HTML) {
		return errors.New("the HTML is not valid UTF-8")
	}
	if m.Date.IsZero() {
		return errors.New("the message has no date")
	}
	if err := checkID("message id", m.MessageID); err != nil {
		return err
	}
	if m.InReplyTo != "" {
		if err := checkID("in-reply-to", m.InReplyTo); err != nil {
			return err
		}
	}
	if len(m.References) > MaxReferences {
		return fmt.Errorf("%d references: want at most %d", len(m.References), MaxReferences)
	}
	for _, r := range m.References {
		if err := checkID("reference", r); err != nil {
			return err
		}
	}
	for _, a := range m.Attachments {
		if err := checkAttachment(a); err != nil {
			return err
		}
	}
	return checkPictures(m)
}

func checkAttachment(a Attachment) error {
	if envelope.FileName(a.Name) == "" {
		return fmt.Errorf("an attachment named %q: want a file name", a.Name)
	}
	return nil
}

// checkPictures refuses pictures a message's HTML cannot show: without
// HTML, of a type not a picture's, or named by a Content-ID that is no
// one's or another picture's too.
func checkPictures(m Message) error {
	if len(m.Pictures) > 0 && m.HTML == "" {
		return fmt.Errorf("%d pictures in a message of no HTML", len(m.Pictures))
	}
	seen := make(map[string]bool, len(m.Pictures))
	for _, p := range m.Pictures {
		if err := checkAttachment(p.Attachment); err != nil {
			return err
		}
		if !body.IsPicture(p.Type.String()) {
			return fmt.Errorf("picture %q: type %s is no picture's", p.Name, p.Type)
		}
		if !body.ValidContentID(p.ContentID) || seen[p.ContentID] {
			return fmt.Errorf("picture %q: content id %q: want one of its own", p.Name, p.ContentID)
		}
		seen[p.ContentID] = true
	}
	return nil
}

func Subject(s string) string { return envelope.Text(s, mailapi.MaxSubject) }

func ascii(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf || s[i] < ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

func needsWords(s string) bool {
	if !ascii(s) || strings.Contains(s, "=?") {
		return true
	}
	for word := range strings.SplitSeq(s, " ") {
		if len(word) > maxWord {
			return true
		}
	}
	return false
}

func words(s string) string {
	var b strings.Builder
	for s != "" {
		n := min(len(s), wordBytes)
		for n < len(s) && !utf8.RuneStart(s[n]) {
			n--
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("=?utf-8?b?")
		b.WriteString(base64.StdEncoding.EncodeToString([]byte(s[:n])))
		b.WriteString("?=")
		s = s[n:]
	}
	return b.String()
}

func headerText(s string) string {
	if needsWords(s) {
		return words(s)
	}
	return s
}

func formatAddress(a mail.Address) string {
	if a.Name != "" && needsWords(a.Name) {
		return words(a.Name) + " <" + a.Address + ">"
	}
	return a.String()
}

func addressList(list []mail.Address) string {
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = formatAddress(a)
	}
	return strings.Join(parts, ", ")
}

func idList(ids []string) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = "<" + id + ">"
	}
	return strings.Join(parts, " ")
}

type writer struct{ b []byte }

func (w *writer) put(s string) { w.b = append(w.b, s...) }

func (w *writer) Write(p []byte) (int, error) {
	w.b = append(w.b, p...)
	return len(p), nil
}

func (w *writer) field(name, value string) {
	w.put(name)
	w.put(":")
	line := len(name) + 1
	for word := range strings.SplitSeq(value, " ") {
		if line+1+len(word) > lineLimit && line > len(name)+1 {
			w.put("\r\n")
			line = 0
		}
		w.put(" ")
		w.put(word)
		line += 1 + len(word)
	}
	w.put("\r\n")
}

func (w *writer) fieldIf(name, value string) {
	if value != "" {
		w.field(name, value)
	}
}

func lines(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return strings.ReplaceAll(text, "\n", "\r\n")
}

func plain(text string) bool {
	if !ascii(strings.ReplaceAll(text, "\r\n", "")) || strings.Contains(text, boundaryPrefix) {
		return false
	}
	for line := range strings.SplitSeq(text, "\r\n") {
		if len(line) > textLineLimit {
			return false
		}
	}
	return true
}

// plainText writes the plain text of a message, its lines broken to be joined
// again.
func (w *writer) plainText(text string) error {
	return w.text(mediatype.Text+"; charset=utf-8; format=flowed", flowed(text))
}

func (w *writer) text(contentType, text string) error {
	text = lines(text)
	w.field("Content-Type", contentType)
	if plain(text) {
		w.field("Content-Transfer-Encoding", "7bit")
		w.put("\r\n")
		w.put(text)
		return nil
	}
	w.field("Content-Transfer-Encoding", "quoted-printable")
	w.put("\r\n")
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(text)); err != nil {
		return fmt.Errorf("encode the text: %w", err)
	}
	if err := qp.Close(); err != nil {
		return fmt.Errorf("encode the text: %w", err)
	}
	if !bytes.HasSuffix(w.b, []byte("\r\n")) {
		w.put("\r\n")
	}
	return nil
}

// body writes the message's text: plain, or with its HTML as the
// alternative a reader shows in its place, after it as RFC 2046 wants
// the richer one.
func (w *writer) body(m Message) error {
	if m.HTML == "" {
		return w.plainText(m.Text)
	}
	b := boundary(m.MessageID + "/alternative")
	w.field("Content-Type", mime.FormatMediaType(mediatype.Alternative, map[string]string{"boundary": b}))
	w.put("\r\n--" + b + "\r\n")
	if err := w.plainText(m.Text); err != nil {
		return err
	}
	w.put("\r\n--" + b + "\r\n")
	if err := w.html(m); err != nil {
		return err
	}
	w.put("\r\n--" + b + "--\r\n")
	return nil
}

// html writes the message's HTML, and with pictures the multipart/related
// of RFC 2387 holding it before them.
func (w *writer) html(m Message) error {
	if len(m.Pictures) == 0 {
		return w.text(htmlType, m.HTML)
	}
	b := boundary(m.MessageID + "/related")
	w.field("Content-Type", mime.FormatMediaType(mediatype.Related, map[string]string{"boundary": b, "type": mediatype.HTML}))
	w.put("\r\n--" + b + "\r\n")
	if err := w.text(htmlType, m.HTML); err != nil {
		return err
	}
	for _, p := range m.Pictures {
		w.put("\r\n--" + b + "\r\n")
		w.file(p.Attachment, "inline")
		w.field("Content-ID", "<"+p.ContentID+">")
		w.encoded(p.Data)
	}
	w.put("\r\n--" + b + "--\r\n")
	return nil
}

// attachment writes a as a part. A message goes as one only where it needs no
// encoding, which RFC 2046 section 5.2.1 does not allow it, and else as a file.
func (w *writer) attachment(a Attachment) {
	if a.Type.String() == mediatype.Mail {
		if plain(string(a.Data)) {
			w.file(a, "attachment")
			w.field("Content-Transfer-Encoding", "7bit")
			w.put("\r\n")
			w.b = append(w.b, a.Data...)
			return
		}
		a.Type = MediaType{}
	}
	w.file(a, "attachment")
	w.encoded(a.Data)
}

// file writes the fields naming a file's type, name and disposition.
func (w *writer) file(a Attachment, disposition string) {
	name := envelope.FileName(a.Name)
	media := named(a.Type.String(), "name", name)
	if a.Type.method != "" {
		media += "; charset=utf-8; method=" + a.Type.method
	}
	w.field("Content-Type", media)
	w.field("Content-Disposition", named(disposition, "filename", name))
}

// maxNamePiece is the most bytes of one parameter's value on a line.
const maxNamePiece = 60

// named is value with name as its parameter key: in pieces on lines of their
// own where it is long (RFC 2231 section 3).
func named(value, key, name string) string {
	whole := mime.FormatMediaType(value, map[string]string{key: name})
	if len(whole) <= maxNamePiece+len(value)+len(key) {
		return whole
	}
	var b strings.Builder
	b.WriteString(value)
	piece := "utf-8''"
	pieces := 0
	flush := func() {
		fmt.Fprintf(&b, "; %s*%d*=%s", key, pieces, piece)
		pieces, piece = pieces+1, ""
	}
	for _, c := range []byte(name) {
		if len(piece)+len("%00") > maxNamePiece {
			flush()
		}
		if isAttributeChar(c) {
			piece += string(rune(c))
		} else {
			piece += fmt.Sprintf("%%%02X", c)
		}
	}
	flush()
	return b.String()
}

// isAttributeChar reports a byte an extended parameter holds as it is (RFC
// 5987 section 3.2.1).
func isAttributeChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte("!#$&+-.^_`|~", c) >= 0
}

// encoded ends a part's header and writes its data in base64 lines.
func (w *writer) encoded(data []byte) {
	w.field("Content-Transfer-Encoding", "base64")
	w.put("\r\n")
	enc := base64.StdEncoding
	encoded := make([]byte, enc.EncodedLen(len(data)))
	enc.Encode(encoded, data)
	for len(encoded) > 0 {
		n := min(base64Line, len(encoded))
		w.b = append(w.b, encoded[:n]...)
		w.put("\r\n")
		encoded = encoded[n:]
	}
}

// AttachmentPart is the part number of attachment i of a message as
// Build writes it.
func AttachmentPart(i int) string { return strconv.Itoa(i + 2) }

// PicturePart is the part number of picture i of m as Build writes it:
// after the HTML in the related part that follows the plain text in the
// alternative, which a message with attachments holds first.
func PicturePart(m Message, i int) string {
	related := "2"
	if len(m.Attachments) > 0 {
		related = "1.2"
	}
	return related + "." + strconv.Itoa(i+2)
}

func boundary(id string) string {
	sum := sha256.Sum256([]byte(id))
	return boundaryPrefix + hex.EncodeToString(sum[:12])
}

func Build(m Message, mode Mode) ([]byte, error) {
	if err := m.check(mode); err != nil {
		return nil, fmt.Errorf("compose message %s: %w", m.MessageID, err)
	}
	var w writer
	w.field("Date", m.Date.UTC().Format(time.RFC1123Z))
	w.field("From", formatAddress(m.From))
	w.fieldIf("To", addressList(m.To))
	w.fieldIf("Cc", addressList(m.Cc))
	if mode == Draft {
		w.fieldIf("Bcc", addressList(m.Bcc))
	}
	w.fieldIf("Subject", headerText(Subject(m.Subject)))
	w.field("Message-ID", "<"+m.MessageID+">")
	if m.InReplyTo != "" {
		w.field("In-Reply-To", "<"+m.InReplyTo+">")
	}
	w.fieldIf("References", idList(m.References))
	w.field("MIME-Version", "1.0")
	if len(m.Attachments) == 0 {
		if err := w.body(m); err != nil {
			return nil, fmt.Errorf("compose message %s: %w", m.MessageID, err)
		}
		return finish(m, w.b)
	}
	b := boundary(m.MessageID)
	w.field("Content-Type", mime.FormatMediaType("multipart/mixed", map[string]string{"boundary": b}))
	w.put("\r\n--" + b + "\r\n")
	if err := w.body(m); err != nil {
		return nil, fmt.Errorf("compose message %s: %w", m.MessageID, err)
	}
	for _, a := range m.Attachments {
		w.put("\r\n--" + b + "\r\n")
		w.attachment(a)
	}
	w.put("\r\n--" + b + "--\r\n")
	return finish(m, w.b)
}

func finish(m Message, raw []byte) ([]byte, error) {
	if len(raw) > body.MaxMessage {
		return nil, fmt.Errorf("compose message %s: %w: %d bytes, past %d", m.MessageID, ErrTooLarge, len(raw), body.MaxMessage)
	}
	return raw, nil
}
