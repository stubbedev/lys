package envelope

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/mail/store"
)

const (
	MaxHeader    = 64 << 10
	maxIDs       = 1000
	maxIDLen     = 998
	maxSubject   = 998
	maxName      = 256
	maxAddrLen   = 320
	maxAddresses = 100
)

func NewWordDecoder() *mime.WordDecoder { return &mime.WordDecoder{CharsetReader: charsetReader} }

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	enc, err := htmlindex.Get(charset)
	if err != nil {
		return nil, fmt.Errorf("charset %q: %w", charset, err)
	}
	return enc.NewDecoder().Reader(input), nil
}

func Text(s string, limit int) string {
	s = strings.ToValidUTF8(s, "�")
	var b strings.Builder
	b.Grow(min(len(s), limit*utf8.UTFMax))
	space, n := false, 0
	for _, r := range s {
		if n == limit {
			break
		}
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			space = b.Len() > 0
			continue
		}
		if space {
			if n+2 > limit {
				break
			}
			b.WriteByte(' ')
			n++
			space = false
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func messageID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">")
	if s == "" || len(s) > maxIDLen || !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if r <= ' ' || r == '<' || r == '>' || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

func MessageIDs(v string) []string {
	var out []string
	for len(out) < maxIDs {
		open := strings.IndexByte(v, '<')
		if open < 0 {
			break
		}
		end := strings.IndexByte(v[open+1:], '>')
		if end < 0 {
			break
		}
		if id, ok := messageID(v[open+1 : open+1+end]); ok {
			out = append(out, id)
		}
		v = v[open+1+end+1:]
	}
	return out
}

func Field(header []byte, name string) string {
	if len(header) > MaxHeader {
		header = header[:MaxHeader]
	}
	var value []byte
	in := false
	for line := range bytes.Lines(header) {
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if in {
				value = append(append(value, ' '), bytes.TrimSpace(line)...)
			}
			continue
		}
		if in {
			break
		}
		key, rest, ok := bytes.Cut(line, []byte(":"))
		if ok && strings.EqualFold(string(bytes.TrimSpace(key)), name) {
			in = true
			value = append(value[:0], bytes.TrimSpace(rest)...)
		}
	}
	return string(value)
}

func References(header []byte) []string {
	return MessageIDs(Field(header, "References"))
}

func address(name, addr string) (store.Address, bool) {
	if addr == "" || len(addr) > maxAddrLen || !utf8.ValidString(addr) || strings.ContainsFunc(addr, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '<' || r == '>' }) {
		return store.Address{}, false
	}
	return store.Address{Name: Text(name, maxName), Addr: addr}, true
}

func addresses(list []imap.Address) []store.Address {
	out := make([]store.Address, 0, min(len(list), maxAddresses))
	for _, a := range list {
		if len(out) == maxAddresses {
			break
		}
		if s, ok := address(a.Name, a.Addr()); ok {
			out = append(out, s)
		}
	}
	return out
}

var addressParser = mail.AddressParser{WordDecoder: NewWordDecoder()}

func AddressList(header []byte, name string) ([]store.Address, error) {
	v := Field(header, name)
	if v == "" {
		return nil, nil
	}
	list, err := addressParser.ParseList(v)
	if err != nil {
		return nil, fmt.Errorf("the %s field: %w", name, err)
	}
	out := make([]store.Address, 0, min(len(list), maxAddresses))
	for _, a := range list[:min(len(list), maxAddresses)] {
		s, ok := address(a.Name, a.Address)
		if !ok {
			return nil, fmt.Errorf("the %s field: %q is no address", name, a.Address)
		}
		out = append(out, s)
	}
	return out, nil
}

func first(lists ...[]imap.Address) store.Address {
	for _, list := range lists {
		if got := addresses(list); len(got) > 0 {
			return got[0]
		}
	}
	return store.Address{}
}

func FromIMAP(e *imap.Envelope, received time.Time, header []byte) store.Envelope {
	if e == nil {
		e = &imap.Envelope{}
	}
	date := e.Date
	if date.IsZero() {
		date = received
	}
	out := store.Envelope{
		References: References(header),
		Date:       date.UTC(),
		From:       first(e.From, e.Sender),
		Subject:    Text(e.Subject, maxSubject),
		Recipients: store.Recipients{To: addresses(e.To), Cc: addresses(e.Cc), ReplyTo: addresses(e.ReplyTo)},
	}
	if id, ok := messageID(e.MessageID); ok {
		out.MessageID = id
	}
	for _, r := range e.InReplyTo {
		if id, ok := messageID(r); ok {
			out.InReplyTo = id
			break
		}
	}
	return out
}
