package body

import (
	"bytes"
	"errors"
	"fmt"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	htmlcharset "golang.org/x/net/html/charset"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mailpart"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/charset"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/transfer"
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

type walker struct {
	content     content
	file        content
	room        int
	attachments []Attachment
	// pictures are those the HTML may name, by cid or location, and undrawn
	// those of them shown only where the message shows nothing else.
	pictures []block
	undrawn  []block
	// files are the parts listed as attachments though they are drawn.
	files map[string]bool
	// status is what a report says for programs, shown where it says nothing
	// for people.
	status  content
	notices []Notice
	// base is the location of the message's HTML.
	base      string
	parts     int
	truncated bool
	want      *string
	found     []byte
	located   bool
	skipped   []string
	invited   invitation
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

// utf8Text is b, text of the type declared, in UTF-8.
func utf8Text(declared structured, b []byte) []byte {
	guess := charset.Western
	if declared.value == mediatype.HTML {
		guess = metaCharset
	}
	return charset.Decode(header.FirstToken(declared.params["charset"]), b, guess)
}

// rejoined is text of the type declared, with the lines joined that its
// sender's program broke, where it says it did.
func rejoined(declared structured, text []byte) []byte {
	if !strings.EqualFold(declared.params["format"], "flowed") {
		return text
	}
	return []byte(unflowed(string(text), strings.EqualFold(declared.params["delsp"], "yes")))
}

// metaCharset is the charset the head of an HTML document names, or
// windows-1252 where it names none, or UTF-8, which text whose charset must
// be guessed is not (the HTML Standard, section 13.2.3.2).
func metaCharset(doc []byte) charset.Charset {
	set, name, _ := htmlcharset.DetermineEncoding(doc, "")
	if _, known := charset.Lookup(name); !known || name == "utf-8" {
		return charset.Western(doc)
	}
	return set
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
	return envelope.FileName(envelope.Words(name))
}

func isAttachment(h textproto.MIMEHeader) bool {
	return parseStructured(h.Get("Content-Disposition")).value == "attachment"
}

func isInline(h textproto.MIMEHeader) bool {
	return parseStructured(h.Get("Content-Disposition")).value == "inline"
}

// place is where a part stands among those of the multipart it is in.
type place uint8

const (
	// shownInOrder is a part shown after the ones before it.
	shownInOrder place = iota
	// oneVersion is a version of one text, or the root of a related whole.
	oneVersion
	// beside is a part of a related whole that its root may name.
	beside
	// evidence is a part of a report behind the one for people: what the
	// report says for programs, and what it is about.
	evidence
)

func (w *walker) walk(h textproto.MIMEHeader, body []byte, part string, depth int, at place) (content, error) {
	w.parts++
	if w.parts > maxParts {
		return content{}, fmt.Errorf("%w: more than %d parts", ErrTooLarge, maxParts)
	}
	if depth > maxDepth {
		return content{}, fmt.Errorf("%w: parts nested deeper than %d", ErrTooLarge, maxDepth)
	}
	declared := typeOf(h)
	if strings.HasPrefix(declared.value, multipartPrefix) {
		return w.multipart(declared, body, part, depth, at)
	}
	if declared.value == mediatype.Mail {
		return w.message(h, declared, body, part, depth, at)
	}
	return w.leaf(h, declared, body, part, at), nil
}

// leaf takes in a part that holds no others. One that is not shown in its
// place is listed as an attachment, and so is every file: text with a name,
// unless it is a version of the message, and a picture, drawn or not. A
// picture is one by its first bytes, whatever type it declares (WHATWG MIME
// Sniffing section 6.1).
func (w *walker) leaf(h textproto.MIMEHeader, declared structured, body []byte, part string, at place) content {
	media := declared.value
	decoded := transfer.Decoded(h.Get("Content-Transfer-Encoding"), body)
	if w.want != nil && part == *w.want {
		w.found, w.located = decoded, true
	}
	name, cid, attached := fileName(h, declared.params), contentID(h.Get(contentIDField)), isAttachment(h)
	switch {
	case IsSignature(media), sealing[media]:
		return content{}
	case seals[media]:
		w.note(NoticeEncrypted)
	case at == evidence && statuses[media]:
		if w.status.rich == nil {
			w.status = both(block{media: mediatype.Text, data: clip(utf8Text(declared, decoded), MaxText)})
		}
		return content{}
	case at == evidence:
		at = beside
	case packs[media] || strings.EqualFold(name, "winmail.dat"):
		if w.packed(decoded, part) {
			return content{}
		}
	}
	if media == mediatype.Calendar && at != evidence && (!attached || declared.params["method"] != "") {
		w.invite(declared, decoded, part)
	}
	limit := textLimit(media)
	if limit > 0 && !attached && at != beside && w.room > 0 {
		b := textBlockOf(declared, decoded)
		if limit = min(limit, w.room); len(b.data) > limit {
			w.note(NoticeCut)
			b.data = clip(b.data, limit)
		}
		if b.isHTML() && w.base == "" {
			w.base = location(h)
		}
		if name == "" || at == oneVersion {
			w.room -= len(b.data)
			return both(b)
		}
		if w.file.rich == nil {
			w.file = both(b)
		}
	}
	listed := Attachment{Part: part, Type: media, Name: name, Size: int64(len(decoded)), ContentID: cid}
	if calendars[media] {
		w.listCalendar(listed, declared, decoded)
		return content{}
	}
	w.list(listed)
	kind, ok := pictureType(decoded)
	if !ok {
		return content{}
	}
	p := block{media: kind, data: decoded, part: part, cid: cid, location: location(h)}
	if !ValidContentID(cid) {
		p.cid = "part-" + part + "@lys.invalid"
	}
	w.pictures = append(w.pictures, p)
	shown := !attached && (name == "" || isInline(h))
	if attached || !shown && at != beside {
		w.files[part] = true
	}
	switch {
	case at == beside:
		return content{}
	case !shown:
		w.undrawn = append(w.undrawn, p)
		return content{}
	}
	return content{rich: []block{p}}
}

// list has a listed among the files of the message, up to maxAttachment.
func (w *walker) list(a Attachment) {
	if len(w.attachments) < maxAttachment {
		w.attachments = append(w.attachments, a)
	}
}

// textBlockOf is what the text decoded, of the type declared, shows.
func textBlockOf(declared structured, decoded []byte) block {
	text := utf8Text(declared, decoded)
	switch declared.value {
	case mediatype.HTML:
		return block{media: mediatype.HTML, data: text}
	case enriched:
		text = unenriched(text)
	default:
		text = rejoined(declared, text)
	}
	return block{media: mediatype.Text, data: text}
}

// IsSignature reports a part of type media that signs another, which is no
// file its reader is sent.
func IsSignature(media string) bool {
	switch strings.ToLower(media) {
	case mediatype.PGPSignature, mediatype.SMIMESignature, mediatype.SMIMESignatureX:
		return true
	}
	return false
}

// maxSVG is the most bytes of an SVG document that is drawn: it is, unlike
// the other pictures, where the message shows.
const maxSVG = 1 << 20

// pictureType is the type of the picture data is.
func pictureType(data []byte) (string, bool) {
	if len(data) <= maxSVG && filemagic.SVG(data) {
		return mediatype.SVG, true
	}
	return filemagic.Picture(data)
}

// location is the address the part of h has beside its Content-ID, without
// the white space a long one is folded at (RFC 2557 section 4.4.1).
func location(h textproto.MIMEHeader) string {
	return strings.Join(strings.Fields(h.Get("Content-Location")), "")
}

// textLimit is the most bytes of a text of type media that are shown, 0 for
// a type that is no text of a message.
func textLimit(media string) int {
	switch media {
	case mediatype.Text, enriched:
		return MaxText
	case mediatype.HTML:
		return MaxHTML
	}
	return 0
}

// enriched is text with commands to set it in its angle brackets.
const enriched = "text/enriched"

const (
	multipartPrefix = "multipart/"
	encryptedParts  = multipartPrefix + "encrypted"
	signedParts     = multipartPrefix + "signed"
	reportParts     = multipartPrefix + "report"
)

// multipart takes in the parts of body between the lines of its boundary.
// Where no line of it is there, the first line that looks like a delimiter
// and comes again stands in for it, and a body with none is shown as it is.
func (w *walker) multipart(declared structured, body []byte, part string, depth int, at place) (content, error) {
	boundary := declared.params["boundary"]
	if boundary == "" || !hasParts(body, boundary) {
		var ok bool
		if boundary, ok = recurringDelimiter(body); !ok {
			return w.leaf(nil, structured{value: mediatype.Text}, body, part, at), nil
		}
	}
	places := func(int) place { return at }
	switch declared.value {
	case encryptedParts:
		w.note(NoticeEncrypted)
	case signedParts:
		w.note(NoticeSigned)
	case reportParts:
		places = func(i int) place {
			if i == 1 {
				return shownInOrder
			}
			return evidence
		}
	case mediatype.Alternative:
		places = func(int) place { return oneVersion }
	case mediatype.Related:
		root := rootOf(body, boundary, contentID(declared.params["start"]))
		places = func(i int) place {
			if i == root {
				return oneVersion
			}
			return beside
		}
	default:
		if at == oneVersion {
			places = func(int) place { return shownInOrder }
		}
	}
	parts, err := w.split(boundary, body, part, depth, places)
	if err != nil {
		return content{}, err
	}
	if declared.value == mediatype.Alternative {
		return version(parts), nil
	}
	var out content
	for _, p := range parts {
		out = out.then(p)
	}
	return out, nil
}

func hasParts(body []byte, boundary string) bool {
	for _, err := range mailpart.Split(body, boundary) {
		return err == nil || errors.Is(err, mailpart.ErrCut)
	}
	return false
}

// rootOf is the number of the part of a multipart/related that the others
// belong to (RFC 2387): the one start names, or the first that is text or a
// multipart, or the first.
func rootOf(body []byte, boundary, start string) int {
	i, text := 0, 0
	for p, err := range mailpart.Split(body, boundary) {
		if errors.Is(err, mailheader.ErrTooLarge) {
			break
		}
		i++
		if start != "" && contentID(p.Header.Fields.Get(contentIDField)) == start {
			return i
		}
		media := typeOf(p.Header.Fields).value
		if text == 0 && (textLimit(media) > 0 || strings.HasPrefix(media, multipartPrefix)) {
			text = i
		}
	}
	return max(text, 1)
}

// split takes in the parts of body, each in its place, and is what each
// shows.
func (w *walker) split(boundary string, body []byte, part string, depth int, places func(i int) place) ([]content, error) {
	var out []content
	for p, cut := range mailpart.Split(body, boundary) {
		if errors.Is(cut, mailheader.ErrTooLarge) {
			w.truncated = true
			return out, nil
		}
		w.skipped = append(w.skipped, p.Header.Skipped...)
		i := len(out) + 1
		c, err := w.walk(p.Header.Fields, p.Body, child(part, i), depth+1, places(i))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
		if cut != nil {
			w.truncated = true
		}
		if w.truncated {
			return out, nil
		}
	}
	return out, nil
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
	w := &walker{want: want, skipped: h.Skipped, room: MaxText + MaxHTML, files: map[string]bool{}}
	c, err := w.walk(h.Fields, rest, "", 0, shownInOrder)
	if err != nil {
		return nil, nil, err
	}
	if !slices.ContainsFunc(c.rich, block.visible) {
		if w.file.rich != nil {
			c = w.file
		} else if len(w.undrawn) > 0 {
			c.rich = w.undrawn
		} else if w.status.rich != nil {
			c = w.status
		} else if w.invited.data == nil && !slices.Contains(w.notices, NoticeEncrypted) && !slices.ContainsFunc(c.rich, block.paints) {
			w.note(NoticeEmpty)
		}
	}
	w.content = content{rich: shownBlocks(c.rich), plain: shownBlocks(c.plain)}
	return w, h.Fields, nil
}

// page is what the message shows as one page of HTML, each picture in it
// under a Content-ID.
func (w *walker) page() ([]byte, error) {
	blocks := withoutNamed(w.content.rich)
	for _, b := range blocks {
		if !b.isPicture() {
			continue
		}
		if at := slices.IndexFunc(w.attachments, func(a Attachment) bool { return a.Part == b.part }); at >= 0 {
			w.attachments[at].ContentID = b.cid
		}
	}
	doc, err := document(blocks)
	if err != nil {
		return nil, fmt.Errorf("%w: its HTML: %w", ErrDamaged, err)
	}
	return clip(doc, MaxHTML), nil
}

func Parse(raw []byte) (Body, error) {
	w, _, err := walk(raw, nil)
	if err != nil {
		return Body{}, err
	}
	b := Body{}
	if b.Text, err = textOf(w.content.plain, toRead, MaxText); err != nil {
		return Body{}, err
	}
	if slices.ContainsFunc(w.content.rich, block.isHTML) {
		page, err := w.page()
		if err != nil {
			return Body{}, err
		}
		b.HTML = string(page)
	}
	b.Attachments = w.attachments
	if b.Attachments == nil {
		b.Attachments = []Attachment{}
	}
	return b, nil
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

// Excerpt is the beginning of what a message says, for the search and the
// list, each line of it on one line, "" for a message that cannot be read.
func Excerpt(raw []byte) string {
	w, _, err := walk(raw, nil)
	if err != nil {
		return ""
	}
	text, err := textOf(w.content.plain, toPreview, MaxExcerpt*4)
	if err != nil {
		return ""
	}
	var b strings.Builder
	left := MaxExcerpt
	for line := range strings.SplitSeq(text, "\n") {
		if b.Len() > 0 {
			b.WriteByte('\n')
			left--
		}
		if left <= 0 {
			break
		}
		said := envelope.Text(line, left)
		b.WriteString(said)
		left -= utf8.RuneCountInString(said)
	}
	return strings.TrimRight(b.String(), "\n")
}
