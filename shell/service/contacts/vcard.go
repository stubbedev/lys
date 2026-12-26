package contacts

import (
	"fmt"
	"io"
	"mime/quotedprintable"
	"strings"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/urischeme"
)

// maxCards bounds what one vCard file or address book yields.
const maxCards = 20000

// ParseVCards reads the cards of a vCard file (RFC 6350, vCard 2.1 and
// 3.0): each its formatted name (or its structured name, or its first
// address), organisation, email addresses and phone numbers. A line that
// is no content line is skipped; a card with no name and no address is
// left out.
func ParseVCards(data string) []Contact {
	var out []Contact
	var card *Contact
	var given, family string
	for _, line := range contentline.UnfoldQuoted(data) {
		p, err := contentline.ParseLine(line)
		if err != nil {
			continue
		}
		name, value := p.Name, propertyValue(p)
		switch {
		case name == "BEGIN" && strings.EqualFold(value, "VCARD"):
			card, given, family = &Contact{}, "", ""
		case card == nil:
		case name == "END" && strings.EqualFold(value, "VCARD"):
			if c, ok := finish(*card, given, family); ok && len(out) < maxCards {
				out = append(out, c)
			}
			card = nil
		case name == "FN":
			card.Name = contentline.Text(value)
		case name == "N":
			parts := components(value)
			family, given = part(parts, 0), part(parts, 1)
		case name == "ORG":
			card.Org = part(components(value), 0)
		case name == "EMAIL":
			if v := strings.TrimSpace(strings.TrimPrefix(contentline.Text(value), urischeme.Mailto)); v != "" {
				card.Emails = append(card.Emails, v)
			}
		case name == "TEL":
			if v := strings.TrimSpace(strings.TrimPrefix(contentline.Text(value), urischeme.Tel)); v != "" {
				card.Phones = append(card.Phones, v)
			}
		}
	}
	return out
}

func finish(c Contact, given, family string) (Contact, bool) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		c.Name = strings.TrimSpace(given + " " + family)
	}
	if c.Name == "" && len(c.Emails) > 0 {
		c.Name = c.Emails[0]
	}
	if c.Name == "" {
		c.Name = c.Org
	}
	return c, c.Name != ""
}

// components are a structured value's parts, split at its unescaped
// semicolons, each with its escapes undone.
func components(v string) []string {
	var out []string
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\' && i+1 < len(v):
			b.WriteString(v[i : i+2])
			i++
		case v[i] == ';':
			out = append(out, strings.TrimSpace(contentline.Text(b.String())))
			b.Reset()
		default:
			b.WriteByte(v[i])
		}
	}
	return append(out, strings.TrimSpace(contentline.Text(b.String())))
}

func part(parts []string, i int) string {
	if i < len(parts) {
		return parts[i]
	}
	return ""
}

// propertyValue is p's value, quoted-printable undone where vCard 2.1
// says it is.
func propertyValue(p contentline.Line) string {
	if !strings.EqualFold(p.Params["ENCODING"], contentline.QuotedPrintable) {
		return p.Value
	}
	b, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(p.Value)))
	if err != nil {
		return p.Value
	}
	return string(b)
}

// errTooLarge is a file or a response past what is read of it.
var errTooLarge = fmt.Errorf("past %d bytes", maxBytes)

// maxBytes bounds a vCard file and an address book's response.
const maxBytes = 32 << 20

// readBounded reads r to its end, at most maxBytes.
func readBounded(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBytes {
		return nil, errTooLarge
	}
	return b, nil
}
