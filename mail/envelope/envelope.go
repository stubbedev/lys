package envelope

import (
	"fmt"
	"io"
	"mime"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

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

// FileName is the name an attachment is shown and saved under: the last
// element of name, whichever system's separators it holds.
func FileName(name string) string {
	return Text(name[strings.LastIndexAny(name, `/\`)+1:], maxFileName)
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

var addressParser = mail.AddressParser{WordDecoder: NewWordDecoder()}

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
