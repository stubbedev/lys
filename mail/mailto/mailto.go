package mailto

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	Scheme      = "mailto"
	MaxURI      = 64 << 10
	nameSpecial = `()<>[]:;@\,."`
)

type Mail struct {
	To      []mailapi.Address
	Cc      []mailapi.Address
	Bcc     []mailapi.Address
	Subject string
	Body    string
}

var ErrNotMailto = errors.New("not a mailto: URI")

func IsURI(s string) bool {
	scheme, _, ok := strings.Cut(s, ":")
	return ok && strings.EqualFold(scheme, Scheme)
}

func Parse(uri string) (Mail, error) {
	if len(uri) > MaxURI {
		return Mail{}, fmt.Errorf("a mailto: URI of %d bytes: want at most %d", len(uri), MaxURI)
	}
	if !IsURI(uri) {
		return Mail{}, fmt.Errorf("%q: %w", uri, ErrNotMailto)
	}
	rest, _, _ := strings.Cut(uri[len(Scheme)+1:], "#")
	path, query, _ := strings.Cut(rest, "?")
	var m Mail
	to, err := url.PathUnescape(path)
	if err != nil {
		return Mail{}, fmt.Errorf("mailto: its addresses: %w", err)
	}
	if m.To, err = Addresses(to); err != nil {
		return Mail{}, fmt.Errorf("mailto: %w", err)
	}
	for field := range strings.SplitSeq(query, "&") {
		if field == "" {
			continue
		}
		key, raw, _ := strings.Cut(field, "=")
		value, err := url.PathUnescape(raw)
		if err != nil {
			return Mail{}, fmt.Errorf("mailto: field %q: %w", key, err)
		}
		if !utf8.ValidString(value) {
			return Mail{}, fmt.Errorf("mailto: field %q is not UTF-8 text", key)
		}
		if err := m.set(strings.ToLower(key), value); err != nil {
			return Mail{}, fmt.Errorf("mailto: %w", err)
		}
	}
	if n := len(m.To) + len(m.Cc) + len(m.Bcc); n > mailapi.MaxRecipients {
		return Mail{}, fmt.Errorf("mailto: %d addresses: want at most %d", n, mailapi.MaxRecipients)
	}
	return m, nil
}

func (m *Mail) set(key, value string) error {
	var list *[]mailapi.Address
	switch key {
	case "to":
		list = &m.To
	case "cc":
		list = &m.Cc
	case "bcc":
		list = &m.Bcc
	case "subject":
		if strings.ContainsFunc(value, unicode.IsControl) || utf8.RuneCountInString(value) > mailapi.MaxSubject {
			return fmt.Errorf("a subject of %d bytes holding control characters or past %d characters", len(value), mailapi.MaxSubject)
		}
		m.Subject = value
		return nil
	case "body":
		m.Body = PlainLines(value)
		return nil
	default:
		return nil
	}
	more, err := Addresses(value)
	if err != nil {
		return fmt.Errorf("field %s: %w", key, err)
	}
	*list = append(*list, more...)
	return nil
}

func PlainLines(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func Addresses(s string) ([]mailapi.Address, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return nil, fmt.Errorf("the addresses %q hold a control character", s)
	}
	list, err := mail.ParseAddressList(s)
	if err != nil {
		return nil, fmt.Errorf("the addresses %q: %w", s, err)
	}
	if len(list) > mailapi.MaxRecipients {
		return nil, fmt.Errorf("%d addresses: want at most %d", len(list), mailapi.MaxRecipients)
	}
	out := make([]mailapi.Address, len(list))
	for i, a := range list {
		if bare, err := mail.ParseAddress(a.Address); err != nil || bare.Address != a.Address {
			return nil, fmt.Errorf("the address %q cannot be written back", a.Address)
		}
		out[i] = mailapi.Address{Name: a.Name, Addr: a.Address}
	}
	return out, nil
}

func Format(list []mailapi.Address) string {
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = formatOne(a)
	}
	return strings.Join(parts, ", ")
}

func formatOne(a mailapi.Address) string {
	switch {
	case a.Name == "":
		return a.Addr
	case strings.ContainsAny(a.Name, nameSpecial) || strings.TrimSpace(a.Name) != a.Name:
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a.Name) + `" <` + a.Addr + ">"
	default:
		return a.Name + " <" + a.Addr + ">"
	}
}
