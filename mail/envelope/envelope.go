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
	maxAddresses = 100
)

// MaxAddress is the most bytes of an address: 64 before the @ and 255 behind
// it (RFC 5321 section 4.5.3.1).
const MaxAddress = 64 + 1 + 255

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

// Seen is s without the characters nobody sees. The joiners stay between two
// letters or two emoji, where a script is spelled and an emoji made with
// them, and so do the tags of a flag; the blank letters of Braille and Hangul
// are spaces.
func Seen(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	var last, joiner rune
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Join_Control, r):
			joiner = r
			continue
		case unicode.Is(blankLetters, r):
			r = ' '
		case unicode.Is(flagTags, r):
			if !unicode.Is(unicode.So, last) {
				continue
			}
			b.WriteRune(r)
			continue
		case r == combiningGraphemeJoiner || unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r):
			continue
		}
		if joiner != 0 && joins(last) && joins(r) {
			b.WriteRune(joiner)
		}
		b.WriteRune(r)
		last, joiner = r, 0
	}
	return b.String()
}

const combiningGraphemeJoiner = '\u034f'

var (
	blankLetters = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x115f, Hi: 0x1160, Stride: 1}, {Lo: 0x2800, Hi: 0x2800, Stride: 1}, {Lo: 0x3164, Hi: 0x3164, Stride: 1}, {Lo: 0xffa0, Hi: 0xffa0, Stride: 1}}}
	flagTags     = &unicode.RangeTable{R32: []unicode.Range32{{Lo: 0xe0020, Hi: 0xe007f, Stride: 1}}}
)

// joins reports a character a joiner acts on: a letter with its marks, or an
// emoji with its skin tone and variation selector.
func joins(r rune) bool { return unicode.In(r, unicode.L, unicode.M, unicode.So, unicode.Sk) }

// FileName is the name an attachment is shown and saved under: the last
// element of name, whichever system's separators it holds, without the
// characters nobody sees, which could make it read as another.
func FileName(name string) string {
	return Text(Seen(name[strings.LastIndexAny(name, `/\`)+1:]), maxFileName)
}

func address(name, addr string) (Address, bool) {
	if addr == "" || len(addr) > MaxAddress || !utf8.ValidString(addr) || strings.ContainsFunc(addr, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '<' || r == '>' }) {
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
