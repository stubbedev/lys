package body

import (
	"fmt"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/mail/transfer"
)

// message takes in a message within the message: its header and what it shows
// follow what stands before it, unless its sender attached it as a file or a
// report returns it. It is listed as an attachment either way.
func (w *walker) message(h textproto.MIMEHeader, declared structured, body []byte, part string, depth int, at place) (content, error) {
	head, rest, err := mailheader.Split(transfer.Decoded(h.Get("Content-Transfer-Encoding"), body))
	if err == nil && fileName(h, declared.params) == "" {
		declared.params = map[string]string{"name": said(head.Fields, "Subject") + shelf.MailExtension}
	}
	c := w.leaf(h, declared, body, part, at)
	if err != nil || at == beside || at == evidence || isAttachment(h) {
		return c, nil //nolint:nilerr // what is no message is the file it is listed as
	}
	inner := part
	if !strings.HasPrefix(typeOf(head.Fields).value, multipartPrefix) {
		inner = child(part, 1)
	}
	shown, err := w.walk(head.Fields, rest, inner, depth+1, shownInOrder)
	if err != nil {
		return content{}, err
	}
	return both(headingOf(head.Fields)).then(shown), nil
}

// said is what the field name of h says, for its reader.
func said(h textproto.MIMEHeader, name string) string {
	return envelope.Text(envelope.Words(h.Get(name)), maxField)
}

// headingOf is the header of a message within the message: its subject, who
// wrote it to whom, and when, a line each.
func headingOf(h textproto.MIMEHeader) block {
	people := said(h, "From")
	if to := said(h, "To"); to != "" {
		people += " → " + to
	}
	var lines []string
	for _, line := range []string{said(h, "Subject"), people, said(h, "Date")} {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return block{media: mediatype.Mail, data: []byte(strings.Join(lines, "\n"))}
}

const headingStyle = "margin:1em 0;padding-top:.75em;border-top:1px solid rgba(128,128,128,.5)"

// headingNode is a heading on a page, its first line in bold.
func headingNode(lines []byte) *html.Node {
	n := element(atom.Div, html.Attribute{Key: "style", Val: headingStyle})
	for i, line := range strings.Split(string(lines), "\n") {
		row := element(atom.Div)
		within := row
		if i == 0 {
			within = element(atom.B)
			row.AppendChild(within)
		}
		within.AppendChild(&html.Node{Type: html.TextNode, Data: line})
		n.AppendChild(row)
	}
	return n
}

// The parts that seal a message, the ones that only say how one is sealed,
// what a report says for programs, and what Outlook packs a message into.
var (
	seals    = map[string]bool{mediatype.SMIMEMessage: true, mediatype.SMIMEMessageX: true}
	sealing  = map[string]bool{"application/pgp-encrypted": true}
	statuses = map[string]bool{"message/delivery-status": true, "message/disposition-notification": true, "message/feedback-report": true}
	packs    = map[string]bool{"application/ms-tnef": true, "application/vnd.ms-tnef": true}
)

// packed takes in the files and the text of a winmail.dat in its place; false
// for a part that is none.
func (w *walker) packed(data []byte, part string) bool {
	t, ok := readTNEF(data)
	if !ok {
		return false
	}
	for i, f := range t.files {
		at := child(part, i+1)
		if w.want != nil && at == *w.want {
			w.found, w.located = f.data, true
		}
		media := f.media
		if media == "" {
			media = mediatype.Bytes
		}
		w.list(Attachment{Part: at, Type: media, Name: envelope.FileName(f.name), Size: int64(len(f.data))})
	}
	if w.file.rich != nil {
		return true
	}
	if hasInk(t.text) {
		w.file = both(block{media: mediatype.Text, data: clip(t.text, MaxText)})
	}
	if htmlVisible(t.html) {
		b := block{media: mediatype.HTML, data: clip(utf8Text(structured{value: mediatype.HTML}, t.html), MaxHTML)}
		w.file.rich = []block{b}
		if w.file.plain == nil {
			w.file.plain = w.file.rich
		}
	}
	return true
}

var (
	enrichedParameter = regexp.MustCompile(`(?is)<param>.*?</param>`)
	enrichedBreak     = regexp.MustCompile(`\r?\n(?:\r?\n)*`)
	enrichedCommand   = regexp.MustCompile(`<<|<[^<>]{1,62}>`)
)

// unenriched is the plain text of text/enriched (RFC 1896): without its
// commands, a line break a space and each one after it a break.
func unenriched(text []byte) []byte {
	text = enrichedParameter.ReplaceAll(text, nil)
	text = enrichedBreak.ReplaceAllFunc(text, func(breaks []byte) []byte {
		if n := strings.Count(string(breaks), "\n"); n > 1 {
			return []byte(strings.Repeat("\n", n-1))
		}
		return []byte(" ")
	})
	return enrichedCommand.ReplaceAllFunc(text, func(command []byte) []byte {
		if string(command) == "<<" {
			return []byte("<")
		}
		return nil
	})
}

func child(part string, i int) string {
	if part == "" {
		return strconv.Itoa(i)
	}
	return fmt.Sprintf("%s.%d", part, i)
}
