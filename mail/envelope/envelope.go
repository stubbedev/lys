package envelope

import (
	"fmt"
	"mime"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/mail/charset"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/third_party/goimap"
)

const (
	maxName      = 256
	maxFileName  = 255
	maxAddrLen   = 320
	maxAddresses = 100
)

type Address struct {
	Name string `json:"name,omitempty"`
	Addr string `json:"addr"`
}

type Recipients struct {
	To      []Address `json:"to,omitempty"`
	Cc      []Address `json:"cc,omitempty"`
	ReplyTo []Address `json:"reply_to,omitempty"`
}

type Envelope struct {
	MessageID  string
	InReplyTo  string
	References []string
	Date       time.Time
	From       Address
	Subject    string
	Recipients Recipients
}

// embeds reports a mark that sets the direction of the text after it, up to
// one that ends it: a sender could turn around what is written behind.
func embeds(r rune) bool { return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 }

// Text is s on one line of up to limit characters, for a name, a subject or
// an excerpt among others.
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
		if embeds(r) {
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

// FileName is the name an attachment is shown and saved under: the last
// element of name, whichever system's separators it holds, without the
// characters nobody sees, which could make it read as another. The joiners
// some scripts are spelled with stay.
func FileName(name string) string {
	seen := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) && !unicode.In(r, unicode.Join_Control, unicode.Prepended_Concatenation_Mark) {
			return -1
		}
		return r
	}, name[strings.LastIndexAny(name, `/\`)+1:])
	return Text(seen, maxFileName)
}

func address(name, addr string) (Address, bool) {
	if addr == "" || len(addr) > maxAddrLen || !utf8.ValidString(addr) || strings.ContainsFunc(addr, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '<' || r == '>' }) {
		return Address{}, false
	}
	return Address{Name: Text(name, maxName), Addr: addr}, true
}

func addresses(list []imap.Address) []Address {
	out := make([]Address, 0, min(len(list), maxAddresses))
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

var addressParser = mail.AddressParser{WordDecoder: &mime.WordDecoder{CharsetReader: charset.NewReader}}

func AddressList(raw []byte, name string) ([]Address, error) {
	v := header.Field(raw, name)
	if v == "" {
		return nil, nil
	}
	list, err := addressParser.ParseList(v)
	if err != nil {
		return nil, fmt.Errorf("the %s field: %w", name, err)
	}
	out := make([]Address, 0, min(len(list), maxAddresses))
	for _, a := range list[:min(len(list), maxAddresses)] {
		s, ok := address(a.Name, a.Address)
		if !ok {
			return nil, fmt.Errorf("the %s field: %q is no address", name, a.Address)
		}
		out = append(out, s)
	}
	return out, nil
}

func first(lists ...[]imap.Address) Address {
	for _, list := range lists {
		if got := addresses(list); len(got) > 0 {
			return got[0]
		}
	}
	return Address{}
}

func FromIMAP(e *imap.Envelope, received time.Time, raw []byte) Envelope {
	if e == nil {
		e = &imap.Envelope{}
	}
	date := e.Date
	if date.IsZero() {
		date = received
	}
	out := Envelope{
		References: header.References(raw),
		Date:       date.UTC(),
		From:       first(e.From, e.Sender),
		Subject:    Text(e.Subject, mailapi.MaxSubject),
		Recipients: Recipients{To: addresses(e.To), Cc: addresses(e.Cc), ReplyTo: addresses(e.ReplyTo)},
	}
	if id, ok := header.MessageID(e.MessageID); ok {
		out.MessageID = id
	}
	for _, r := range e.InReplyTo {
		if id, ok := header.MessageID(r); ok {
			out.InReplyTo = id
			break
		}
	}
	return out
}
