package html

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime/quotedprintable"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

// composedBox is the style of the boxes a page composed rather than
// read (a certificate's, a calendar's, a contact's, a shortcut's) sets
// its entries in.
const composedBox = "font-family:sans-serif;font-size:13px;line-height:1.4"

// transferDecoded is a body undone from its transfer encoding, as much
// of it as decodes.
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
