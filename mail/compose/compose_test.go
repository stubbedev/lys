package compose

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
)

var sent = time.Date(2026, 3, 2, 12, 30, 0, 0, time.FixedZone("CET", 3600))

func message() Message {
	return Message{
		From:      mail.Address{Name: "Ada Lovelace", Address: "ada@example.org"},
		To:        []mail.Address{{Name: "Grace", Address: "grace@navy.example"}},
		Cc:        []mail.Address{{Address: "alan@example.net"}},
		Bcc:       []mail.Address{{Address: "charles@example.com"}},
		Subject:   "Engines",
		Text:      "Dear Grace,\nthe engine runs.\n",
		Date:      sent,
		MessageID: "1234@example.org",
	}
}

type readBack struct {
	header mail.Header
	body   body.Body
	raw    []byte
}

func build(t *testing.T, m Message, mode Mode) readBack {
	t.Helper()
	raw, err := Build(m, mode)
	if err != nil {
		t.Fatal(err)
	}
	return parse(t, raw)
}

func parse(t testing.TB, raw []byte) readBack {
	t.Helper()
	for line := range bytes.SplitSeq(raw, []byte("\r\n")) {
		if len(line) > textLineLimit {
			t.Fatalf("a line of %d bytes: %q", len(line), line[:80])
		}
	}
	if bytes.Contains(bytes.ReplaceAll(raw, []byte("\r\n"), nil), []byte("\n")) {
		t.Fatal("a bare line feed in the message")
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read the message back: %v\n%s", err, raw)
	}
	b, err := body.Parse(raw)
	if err != nil {
		t.Fatalf("parse the message back: %v\n%s", err, raw)
	}
	return readBack{header: msg.Header, body: b, raw: raw}
}

func (r readBack) addresses(t *testing.T, key string) []mail.Address {
	t.Helper()
	if r.header.Get(key) == "" {
		return nil
	}
	list, err := r.header.AddressList(key)
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	out := make([]mail.Address, len(list))
	for i, a := range list {
		out[i] = *a
	}
	return out
}

func (r readBack) subject(t *testing.T) string {
	t.Helper()
	s, err := new(mime.WordDecoder).DecodeHeader(r.header.Get("Subject"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAMessageReadsBackWithItsHeaderAndText(t *testing.T) {
	m := message()
	m.InReplyTo = "parent@navy.example"
	m.References = []string{"root@navy.example", "parent@navy.example"}
	r := build(t, m, Submission)
	if got := r.addresses(t, "From"); !slices.Equal(got, []mail.Address{m.From}) {
		t.Errorf("From %v", got)
	}
	if got := r.addresses(t, "To"); !slices.Equal(got, m.To) {
		t.Errorf("To %v", got)
	}
	if got := r.addresses(t, "Cc"); !slices.Equal(got, m.Cc) {
		t.Errorf("Cc %v", got)
	}
	if got := r.header.Get("Bcc"); got != "" {
		t.Errorf("a message to send names its Bcc: %q", got)
	}
	for key, want := range map[string]string{
		"Subject": "Engines", "Message-ID": "<1234@example.org>", "In-Reply-To": "<parent@navy.example>",
		"References": "<root@navy.example> <parent@navy.example>", "MIME-Version": "1.0",
		"Date": "Mon, 02 Mar 2026 11:30:00 +0000", "Content-Transfer-Encoding": "7bit",
	} {
		if got := r.header.Get(key); got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	if r.body.Text != "Dear Grace,\r\nthe engine runs.\r\n" || len(r.body.Attachments) != 0 {
		t.Errorf("body %+v", r.body)
	}
	if got := m.Recipients(); !slices.Equal(got, []string{"grace@navy.example", "alan@example.net", "charles@example.com"}) {
		t.Errorf("recipients %v", got)
	}
}

func TestADraftKeepsItsBccAndNeedsNoRecipient(t *testing.T) {
	m := message()
	if got := build(t, m, Draft).addresses(t, "Bcc"); !slices.Equal(got, m.Bcc) {
		t.Errorf("a draft's Bcc: %v", got)
	}
	m.To, m.Cc, m.Bcc = nil, nil, nil
	r := build(t, m, Draft)
	if r.header.Get("To") != "" || r.header.Get("Cc") != "" {
		t.Errorf("an empty draft names recipients: %v", r.header)
	}
	if _, err := Build(m, Submission); !errors.Is(err, ErrNoRecipients) {
		t.Errorf("a message to nobody: %v", err)
	}
}

func TestTextAndNamesBeyondASCIIAreEncodedAndReadBack(t *testing.T) {
	m := message()
	m.From.Name = "Ada Lovelace, Countess"
	m.To = []mail.Address{{Name: "Grâce Höpper", Address: "grace@navy.example"}, {Name: `"Quoted" =?utf-8?q?x?=`, Address: "q@example.org"}}
	m.Subject = "Über die Maschine: " + strings.Repeat("Ä", 120) + " =?utf-8?q?not_a_word?="
	m.Text = "Grüße,\r\n" + strings.Repeat("x", 1200) + "\nline   \n=_lys_ boundary-looking\n"
	r := build(t, m, Submission)
	if got := r.header.Get("Content-Transfer-Encoding"); got != "quoted-printable" {
		t.Errorf("transfer encoding %q", got)
	}
	if got := r.addresses(t, "To"); !slices.Equal(got, m.To) {
		t.Errorf("To %q, want %q", got, m.To)
	}
	if got := r.addresses(t, "From"); !slices.Equal(got, []mail.Address{m.From}) {
		t.Errorf("From %q", got)
	}
	if got := r.subject(t); got != m.Subject {
		t.Errorf("subject %q, want %q", got, m.Subject)
	}
	if want := "Grüße,\r\n" + strings.Repeat("x", 1200) + "\r\nline\r\n=_lys_ boundary-looking\r\n"; r.body.Text != want {
		t.Errorf("text %q, want %q", r.body.Text, want)
	}
}

func TestALineOfTheLongestLengthStaysSevenBit(t *testing.T) {
	m := message()
	m.Text = strings.Repeat("a", textLineLimit)
	r := build(t, m, Submission)
	if got := r.header.Get("Content-Transfer-Encoding"); got != "7bit" || r.body.Text != m.Text+"\r\n" {
		t.Errorf("encoding %q, text of %d bytes", got, len(r.body.Text))
	}
	m.Text += "a"
	if got := build(t, m, Submission).header.Get("Content-Transfer-Encoding"); got != "quoted-printable" {
		t.Errorf("a line past the limit went %q", got)
	}
}

func TestAMediaTypeReadsWithoutItsParametersOrIsRefused(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		refused  bool
	}{
		{in: "", want: mediatype.Bytes},
		{in: mediatype.PDF, want: mediatype.PDF},
		{in: "Application/X-Thing; foo=bar", want: "application/x-thing"},
		{in: "text/calendar; method=REQUEST", want: mediatype.Calendar},
		{in: "text/calendar; method=\"A;B\"", refused: true},
		{in: "///", refused: true},
		{in: "pdf", refused: true},
		{in: "application/", refused: true},
		{in: "image/p@ng", refused: true},
		{in: "application/x\r\nBcc: a@example.org", refused: true},
		{in: "application/x; foo", refused: true},
	} {
		got, err := ParseMediaType(tc.in)
		if tc.refused {
			if err == nil || !strings.Contains(err.Error(), strconv.Quote(tc.in)) {
				t.Errorf("%q reads as %s, %v; want it refused by name", tc.in, got, err)
			}
			continue
		}
		if err != nil || got.String() != tc.want {
			t.Errorf("%q reads as %s, %v; want %s", tc.in, got, err, tc.want)
		}
	}
}

func TestACalendarSaysItsMethod(t *testing.T) {
	media, err := ParseMediaType(mediatype.Calendar + "; method=REPLY")
	if err != nil {
		t.Fatal(err)
	}
	m := message()
	m.Attachments = []Attachment{{Name: "answer.ics", Type: media, Data: []byte("BEGIN:VCALENDAR\r\n")}}
	if r := build(t, m, Submission); !bytes.Contains(r.raw, []byte("method=REPLY")) || r.body.Attachments[0].Type != mediatype.Calendar {
		t.Errorf("it went as %s, and reads back as %+v", r.raw, r.body.Attachments)
	}
}

func TestAttachmentsReadBackByNameTypeAndBytes(t *testing.T) {
	m := message()
	pdf := bytes.Repeat([]byte{0, 1, 2, 0xff, '\r', '\n'}, 300)
	m.Attachments = []Attachment{
		{Name: "/home/ada/notes/Bericht über Maschinen.pdf", Type: MediaType{name: mediatype.PDF}, Data: pdf},
		{Name: "plain.txt", Data: []byte("hello")},
		{Name: "empty.bin", Type: MediaType{name: "application/x-thing"}, Data: nil},
	}
	r := build(t, m, Draft)
	want := []body.Attachment{
		{Part: AttachmentPart(0), Type: mediatype.PDF, Name: "Bericht über Maschinen.pdf", Size: int64(len(pdf))},
		{Part: AttachmentPart(1), Type: mediatype.Bytes, Name: "plain.txt", Size: 5},
		{Part: AttachmentPart(2), Type: "application/x-thing", Name: "empty.bin", Size: 0},
	}
	if !slices.Equal(r.body.Attachments, want) {
		t.Fatalf("attachments %+v, want %+v", r.body.Attachments, want)
	}
	if r.body.Text != "Dear Grace,\r\nthe engine runs.\r\n" {
		t.Errorf("text %q", r.body.Text)
	}
	got, err := body.Part(r.raw, "2")
	if err != nil || !bytes.Equal(got, pdf) {
		t.Errorf("the pdf read back as %d bytes: %v", len(got), err)
	}
}

func TestHTMLGoesAsTheAlternativeToTheTextBesideTheAttachments(t *testing.T) {
	m := message()
	m.HTML = "<html><body><div>Dear <b>Grace</b>,</div><div>" + strings.Repeat("the engine runs ", 100) + "</div></body></html>"
	for _, attached := range [][]Attachment{nil, {{Name: "plan.txt", Data: []byte("plan")}}} {
		m.Attachments = attached
		r := build(t, m, Submission)
		if r.body.Text != "Dear Grace,\r\nthe engine runs.\r\n" {
			t.Errorf("with %d attachments the text reads %q", len(attached), r.body.Text)
		}
		if r.body.HTML != m.HTML+"\r\n" {
			t.Errorf("with %d attachments the HTML reads %q", len(attached), r.body.HTML)
		}
		if len(r.body.Attachments) != len(attached) {
			t.Errorf("with %d attachments %d read back: %+v", len(attached), len(r.body.Attachments), r.body.Attachments)
		}
		if len(attached) > 0 && r.body.Attachments[0].Part != AttachmentPart(0) {
			t.Errorf("the attachment is part %s, want %s", r.body.Attachments[0].Part, AttachmentPart(0))
		}
	}
	m.Attachments = nil
	if media := build(t, m, Submission).header.Get("Content-Type"); !strings.HasPrefix(media, "multipart/alternative;") {
		t.Errorf("a message with HTML is a %q", media)
	}
	m.HTML = ""
	if media := build(t, m, Submission).header.Get("Content-Type"); media != "text/plain; charset=utf-8; format=flowed" {
		t.Errorf("a message without HTML is a %q", media)
	}
}

func TestWhatCannotBeSentIsRefusedWithWhy(t *testing.T) {
	for name, change := range map[string]func(*Message){
		"from with a name in its address": func(m *Message) { m.From.Address = "Ada <ada@example.org>" },
		"no from":                         func(m *Message) { m.From.Address = "" },
		"recipient not an address":        func(m *Message) { m.To[0].Address = "grace" },
		"recipient beyond ascii":          func(m *Message) { m.Cc[0].Address = "jürgen@example.de" },
		"an address without end":          func(m *Message) { m.Cc[0].Address = "a@" + strings.Repeat("d", envelope.MaxAddress) },
		"a newline in a name":             func(m *Message) { m.To[0].Name = "Grace\r\nBcc: x@y" },
		"text not utf-8":                  func(m *Message) { m.Text = "\xff\xfe" },
		"html not utf-8":                  func(m *Message) { m.HTML = "<b>\xff</b>" },
		"subject not utf-8":               func(m *Message) { m.Subject = "\xff" },
		"subject too long":                func(m *Message) { m.Subject = strings.Repeat("s", mailapi.MaxSubject+1) },
		"no date":                         func(m *Message) { m.Date = time.Time{} },
		"no message id":                   func(m *Message) { m.MessageID = "" },
		"message id with a space":         func(m *Message) { m.MessageID = "a b@c" },
		"in-reply-to not an id":           func(m *Message) { m.InReplyTo = "<x>" },
		"too many references":             func(m *Message) { m.References = slices.Repeat([]string{"r@x"}, MaxReferences+1) },
		"attachment without a name":       func(m *Message) { m.Attachments = []Attachment{{Name: "dir/", Data: []byte("x")}} },
		"a picture without HTML":          func(m *Message) { m.Pictures = []Picture{catPicture()} },
		"a picture not of a picture's type": func(m *Message) {
			m.HTML, m.Pictures = catHTML, []Picture{catPicture()}
			m.Pictures[0].Type = MediaType{name: mediatype.PDF}
		},
		"a picture without a content id": func(m *Message) {
			m.HTML, m.Pictures = catHTML, []Picture{catPicture()}
			m.Pictures[0].ContentID = ""
		},
		"a picture's content id in brackets": func(m *Message) {
			m.HTML, m.Pictures = catHTML, []Picture{catPicture()}
			m.Pictures[0].ContentID = "<cat@x>"
		},
		"two pictures of one content id": func(m *Message) { m.HTML, m.Pictures = catHTML, []Picture{catPicture(), catPicture()} },
		"too many recipients": func(m *Message) {
			m.To = nil
			for i := range mailapi.MaxRecipients + 1 {
				m.To = append(m.To, mail.Address{Address: "r" + strings.Repeat("x", i) + "@example.org"})
			}
		},
	} {
		m := message()
		change(&m)
		if raw, err := Build(m, Draft); err == nil {
			t.Errorf("%s: built\n%s", name, raw)
		}
	}
}

func TestAMessagePastTheParsersLimitIsTooLarge(t *testing.T) {
	m := message()
	m.Attachments = []Attachment{{Name: "big.bin", Data: make([]byte, body.MaxMessage/4*3)}}
	if _, err := Build(m, Submission); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a message past %d bytes: %v", body.MaxMessage, err)
	}
}

func TestAttachmentsUpToTheirLimitFitBesideTheLongestText(t *testing.T) {
	m := message()
	m.Text = strings.Repeat("é", body.MaxText/2)
	m.HTML = strings.Repeat("<b>é</b>", body.MaxHTML/9)
	m.Attachments = []Attachment{{Name: "a.bin", Data: make([]byte, MaxAttached/2)}, {Name: "b.bin", Data: make([]byte, MaxAttached-MaxAttached/2)}}
	if _, err := Build(m, Submission); err != nil {
		t.Fatalf("%d bytes of attachments: %v", MaxAttached, err)
	}
}

func TestRecipientsAreEachAddressOnce(t *testing.T) {
	m := message()
	m.Cc = append(m.Cc, mail.Address{Address: "Grace@Navy.example"})
	m.Bcc = []mail.Address{{Address: "alan@example.net"}}
	if got := m.Recipients(); !slices.Equal(got, []string{"grace@navy.example", "alan@example.net"}) {
		t.Errorf("recipients %v", got)
	}
}

func TestAMessageIDIsRandomAtTheSendersDomain(t *testing.T) {
	id, err := NewMessageID("ada@example.org", bytes.NewReader(bytes.Repeat([]byte{0xab}, idRandomBytes)))
	if err != nil || id != strings.Repeat("ab", idRandomBytes)+"@example.org" {
		t.Errorf("id %q, %v", id, err)
	}
	if _, err := NewMessageID("ada", bytes.NewReader(make([]byte, idRandomBytes))); err == nil {
		t.Error("an id for an address without a domain")
	}
	if _, err := NewMessageID("ada@example.org", iotest.ErrReader(io.ErrUnexpectedEOF)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("a failing source of randomness: %v", err)
	}
}

// joined is text as a reader of its flowed lines has it: a space behind the
// marks of a quote, and none at the end of a line.
func joined(text string) string {
	var b strings.Builder
	for line := range strings.SplitSeq(strings.TrimSuffix(lines(text), "\r\n"), "\r\n") {
		said := strings.TrimLeft(line, ">")
		marks := line[:len(line)-len(said)]
		if marks != "" {
			said = strings.TrimPrefix(said, " ")
		}
		if said != mailapi.SignatureMark {
			said = strings.TrimRight(said, " ")
		}
		b.WriteString(marks)
		if marks != "" && said != "" {
			b.WriteByte(' ')
		}
		b.WriteString(said + "\r\n")
	}
	if text == "" {
		return ""
	}
	return b.String()
}

func FuzzBuild(f *testing.F) {
	f.Add("Ada", "grace@navy.example", "Engines", "Dear Grace,\nthe engine runs.\n", "notes.pdf", []byte("%PDF"))
	f.Add("Grâce, \"Q\"", "a@b.c", "Über =?utf-8?q?x?=", "\r\r\n\x00=_lys_\xe2\x82", "../ü/x", []byte{})
	f.Add("", "x@y.z", strings.Repeat("long", 100), strings.Repeat("y", 2000), "", []byte{0xff})
	f.Fuzz(func(t *testing.T, name, to, subject, text, file string, data []byte) {
		m := message()
		m.From.Name, m.To[0].Address, m.Subject, m.Text = name, to, subject, text
		if file != "" {
			m.Attachments = []Attachment{{Name: file, Data: data}}
		}
		raw, err := Build(m, Draft)
		if err != nil {
			return
		}
		r := parse(t, raw)
		if got := r.subject(t); got != Subject(subject) {
			t.Fatalf("subject %q, want %q", got, Subject(subject))
		}
		list, err := r.header.AddressList("To")
		if err != nil || len(list) != 1 || list[0].Address != to {
			t.Fatalf("To %v (%v), want %q", list, err, to)
		}
		from, err := r.header.AddressList("From")
		if err != nil || len(from) != 1 || from[0].Name != name {
			t.Fatalf("From %v (%v), want the name %q", from, err, name)
		}
		if want := joined(text); r.body.Text != want {
			t.Fatalf("text %q, want %q", r.body.Text, want)
		}
		if file == "" {
			return
		}
		if len(r.body.Attachments) != 1 || r.body.Attachments[0].Name != envelope.FileName(file) || r.body.Attachments[0].Size != int64(len(data)) {
			t.Fatalf("attachments %+v", r.body.Attachments)
		}
	})
}

// catHTML shows the picture catPicture is.
const catHTML = `<html><body><div>Look:</div><div><img src="cid:cat.1@lys.example" alt="cat.png"></div></body></html>`

func catPicture() Picture {
	return Picture{ContentID: "cat.1@lys.example", Name: "cat.png", Type: MediaType{name: mediatype.PNG}, Data: []byte("\x89PNG\r\n\x1a\n cat")}
}

func TestPicturesGoRelatedToTheHTMLAndShowDrawnNotListed(t *testing.T) {
	for _, attached := range [][]Attachment{nil, {{Name: "plan.pdf", Type: MediaType{name: mediatype.PDF}, Data: []byte("%PDF")}}} {
		m := message()
		m.HTML, m.Pictures, m.Attachments = catHTML, []Picture{catPicture()}, attached
		r := build(t, m, Submission)
		if r.body.HTML != catHTML+"\r\n" || r.body.Text != "Dear Grace,\r\nthe engine runs.\r\n" {
			t.Errorf("with %d attachments the HTML reads %q and the text %q", len(attached), r.body.HTML, r.body.Text)
		}
		at := slices.IndexFunc(r.body.Attachments, func(a body.Attachment) bool { return a.ContentID == "cat.1@lys.example" })
		if at < 0 || r.body.Attachments[at].Part != PicturePart(m, 0) || r.body.Attachments[at].Name != "cat.png" {
			t.Fatalf("with %d attachments the parts are %+v, want the picture at %s", len(attached), r.body.Attachments, PicturePart(m, 0))
		}
		if got, err := body.Part(r.raw, PicturePart(m, 0)); err != nil || !bytes.Equal(got, m.Pictures[0].Data) {
			t.Errorf("part %s reads %q, %v; want the picture", PicturePart(m, 0), got, err)
		}
		d, err := body.Show(r.raw)
		if err != nil {
			t.Fatal(err)
		}
		want := make([]body.Attachment, len(attached))
		for i, a := range attached {
			want[i] = body.Attachment{Part: AttachmentPart(i), Type: a.Type.String(), Name: a.Name, Size: int64(len(a.Data))}
		}
		if !slices.Equal(d.Attachments, want) {
			t.Errorf("with %d attachments the message shows %+v listed, want %+v", len(attached), d.Attachments, want)
		}
		shown, err := body.ReadDisplay(d.Message)
		if err != nil {
			t.Fatal(err)
		}
		markup, ok := shown.(body.Markup)
		if !ok || !bytes.Equal(markup.Pictures[body.ContentURL("cat.1@lys.example")], m.Pictures[0].Data) {
			t.Errorf("with %d attachments the message shows %T without the picture drawn", len(attached), shown)
		}
	}
}

func TestTextGoesInLinesThatJoinAgain(t *testing.T) {
	long := strings.Repeat("a paragraph of words  and gaps ", 30) + "end"
	for name, text := range map[string]string{
		"a paragraph":           long,
		"a quote":               ">> " + long + "\n> short\n>\nmine",
		"marks at a line start": " indented\n  twice\nFrom here on " + long + "\nfrom",
		"a mark after a break":  strings.Repeat("x", 76) + " > " + strings.Repeat("y", 60) + " From " + strings.Repeat("z", 90),
		"a signature":           "Bye\n-- \nAda",
		"a long word":           "see " + strings.Repeat("w", 300) + " there",
		"beyond ASCII":          strings.Repeat("blåbærgrød på en tallerken ", 30) + "slut",
		"quotes past breaking":  strings.Repeat(">", 200) + " " + long,
		"nothing":               "",
	} {
		m := message()
		m.Text = text
		r := build(t, m, Submission)
		if got, want := strings.TrimSuffix(strings.ReplaceAll(r.body.Text, "\r\n", "\n"), "\n"), text; got != want {
			t.Errorf("%s reads back as %q, want %q", name, got, want)
		}
	}
	for line := range strings.SplitSeq(flowed(long+"\n>> "+long), "\r\n") {
		if len(line) > lineLimit {
			t.Errorf("a line of %d characters: %q", len(line), line)
		}
	}
}

func TestALongLineIsBrokenInOnePass(t *testing.T) {
	text := strings.Repeat("word ", body.MaxText/5-1) + "word"
	if got := strings.Count(flowed(text), "\r\n"); got < len(text)/lineLimit || got > len(text)/(lineLimit-5)+1 {
		t.Errorf("%d bytes are %d lines", len(text), got)
	}
}

func TestLongFileNamesGoInPieces(t *testing.T) {
	m := message()
	for _, name := range []string{"short.pdf", strings.Repeat("n", 251) + ".pdf", strings.Repeat("ß", 200) + ".pdf", "a 'b' (c); *d=100%" + strings.Repeat(" e", 60) + ".pdf"} {
		m.Attachments = []Attachment{{Name: name, Type: MediaType{name: mediatype.PDF}, Data: []byte("%PDF")}}
		r := build(t, m, Submission)
		if len(r.body.Attachments) != 1 || r.body.Attachments[0].Name != name {
			t.Errorf("%q reads back as %+v", name, r.body.Attachments)
		}
		header, _, _ := bytes.Cut(r.raw[bytes.Index(r.raw, []byte("Content-Type: application/pdf")):], []byte("\r\n\r\n"))
		for line := range bytes.SplitSeq(header, []byte("\r\n")) {
			if len(line) > 2*lineLimit {
				t.Errorf("a header line of %d bytes: %s", len(line), line)
			}
		}
	}
}

func TestAMessageGoesAsOneOnlyUnencoded(t *testing.T) {
	const simple = "From: a@example.org\r\nSubject: x\r\n\r\nhello\r\n"
	for name, c := range map[string]struct{ data, media, encoding string }{
		"plain":           {simple, mediatype.Mail, "7bit"},
		"without an end":  {strings.TrimSuffix(simple, "\r\n"), mediatype.Mail, "7bit"},
		"beyond ASCII":    {simple + "blåbær\r\n", mediatype.Bytes, "base64"},
		"a long line":     {simple + strings.Repeat("x", textLineLimit+1) + "\r\n", mediatype.Bytes, "base64"},
		"bare line feeds": {strings.ReplaceAll(simple, "\r\n", "\n"), mediatype.Bytes, "base64"},
	} {
		m := message()
		m.Attachments = []Attachment{{Name: "x.eml", Type: MediaType{name: mediatype.Mail}, Data: []byte(c.data)}}
		r := build(t, m, Submission)
		if len(r.body.Attachments) != 1 || r.body.Attachments[0].Type != c.media || r.body.Attachments[0].Name != "x.eml" {
			t.Fatalf("%s: the attachments %+v, want a %s", name, r.body.Attachments, c.media)
		}
		if !bytes.Contains(r.raw, []byte("filename=x.eml\r\nContent-Transfer-Encoding: "+c.encoding)) {
			t.Errorf("%s: not sent %s:\n%s", name, c.encoding, r.raw)
		}
		if got, err := body.Part(r.raw, AttachmentPart(0)); err != nil || string(got) != c.data {
			t.Errorf("%s: read back as %q, %v", name, got, err)
		}
	}
}
