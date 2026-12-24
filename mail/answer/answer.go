// Package answer makes the answers to a message: whom a reply goes to, from
// which address, and what stands below its text.
package answer

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

var ErrNoIdentity = errors.New("no account to send from")

// Words are how an answer speaks of the message it answers.
type Words struct {
	Wrote     func(date, name string) string
	Forwarded string
	Subject   string
	Date      string
	From      string
	To        string
	Cc        string
	// When writes the date a message was sent.
	When func(time.Time) string
}

// Original is a message to answer, and the addresses its reader sends from.
type Original struct {
	Envelope   mailapi.Envelope
	Body       mailapi.Body
	Identities []mailapi.Identity
}

// Message is an answer without the text its writer gives it.
type Message struct {
	To      []mailapi.Address
	Cc      []mailapi.Address
	Subject string
	// Above is what stands above the message answered, below the text of the
	// answer: who wrote it when, or the header of one that is forwarded.
	Above string
	// Signature is what stands below it, "" for none.
	Signature string
	// original is the message answered as text.
	original string
	// Reply is the message that the answer joins the conversation of, 0 for
	// one that is forwarded.
	Reply int64
	// Attachments are those of the original that go along.
	Attachments []mailapi.Attachment
}

// Below is what stands below the text of an answer written as text: the
// message answered, and the signature.
func (m Message) Below() string { return m.Above + "\n" + m.original + m.Signature }

// Identity is the address that the original came to, which answers it.
func (o Original) Identity() (mailapi.Identity, error) {
	return IdentityFor(o.Identities, o.Envelope.Account, slices.Concat(o.Envelope.To, o.Envelope.Cc))
}

// Answer is the answer that from sends.
func (o Original) Answer(how mailapi.Answer, from mailapi.Identity, words Words) Message {
	signature := SignatureBlock(from.Signature)
	if how == mailapi.AnswerForward {
		return Message{
			Subject:     prefixed(o.Envelope.Subject, "Fwd: ", forwardPrefixes),
			Above:       words.header(o.Envelope),
			original:    trimmed(o.Body.Text) + "\n",
			Signature:   signature,
			Attachments: o.Body.Attachments,
		}
	}
	m := Message{
		To:        o.sender(),
		Subject:   prefixed(o.Envelope.Subject, "Re: ", replyPrefixes),
		Above:     words.Wrote(words.sent(o.Envelope), DisplayName(o.Envelope.From)),
		original:  quoted(o.Body.Text),
		Signature: signature,
		Reply:     o.Envelope.ID,
	}
	if how == mailapi.AnswerReplyAll {
		m.Cc = without(slices.Concat(o.Envelope.To, o.Envelope.Cc), func(a mailapi.Address) bool { return o.mine(a) || holds(m.To, a) })
	}
	return m
}

func (o Original) mine(a mailapi.Address) bool {
	return slices.ContainsFunc(o.Identities, func(id mailapi.Identity) bool { return SameAddress(id.Address, a.Addr) })
}

func (o Original) sender() []mailapi.Address {
	primary := o.Envelope.ReplyTo
	if len(primary) == 0 {
		primary = []mailapi.Address{o.Envelope.From}
		if o.mine(o.Envelope.From) {
			primary = o.Envelope.To
		}
	}
	to := without(primary, func(a mailapi.Address) bool { return a.Addr == "" || o.mine(a) })
	if len(to) == 0 {
		to = without(primary, func(a mailapi.Address) bool { return a.Addr == "" })
	}
	return to
}

// IdentityFor is the address of account that is among addressed, else its
// first, else the first of all.
func IdentityFor(identities []mailapi.Identity, account string, addressed []mailapi.Address) (mailapi.Identity, error) {
	if len(identities) == 0 {
		return mailapi.Identity{}, ErrNoIdentity
	}
	own := slices.DeleteFunc(slices.Clone(identities), func(id mailapi.Identity) bool { return id.Account != account })
	for _, a := range addressed {
		if at := slices.IndexFunc(own, func(id mailapi.Identity) bool { return SameAddress(a.Addr, id.Address) }); at >= 0 {
			return own[at], nil
		}
	}
	if len(own) > 0 {
		return own[0], nil
	}
	return identities[0], nil
}

func SameAddress(a, b string) bool { return strings.EqualFold(a, b) }

// DisplayName is a's name, or its address when it has none.
func DisplayName(a mailapi.Address) string {
	if a.Name != "" {
		return a.Name
	}
	return a.Addr
}

// SignatureBlock is signature as it stands below a text, "" for none.
func SignatureBlock(signature string) string {
	signature = trimmed(signature)
	if signature == "" {
		return ""
	}
	return "\n" + mailapi.SignatureMark + "\n" + signature + "\n"
}

func (w Words) sent(env mailapi.Envelope) string { return w.When(time.Unix(env.Date, 0)) }

func (w Words) header(env mailapi.Envelope) string {
	var b strings.Builder
	b.WriteString(w.Forwarded)
	b.WriteString("\n")
	for _, f := range [...]struct{ label, value string }{
		{w.Subject, env.Subject},
		{w.Date, w.sent(env)},
		{w.From, mailto.Format([]mailapi.Address{env.From})},
		{w.To, mailto.Format(env.To)},
		{w.Cc, mailto.Format(env.Cc)},
	} {
		if f.value == "" {
			continue
		}
		b.WriteString(f.label)
		b.WriteString(": ")
		b.WriteString(f.value)
		b.WriteString("\n")
	}
	return b.String()
}

func trimmed(text string) string { return strings.TrimRight(mailto.PlainLines(text), "\n") }

// The prefixes programs set before the subject of a reply and of a forward in
// their language, some counting them, one or more after one another.
var (
	replyPrefixes   = subjectPrefixes("re|aw|sv|vs|antw|antwort|rif|res|odp|ynt|回复|回覆|答复")
	forwardPrefixes = subjectPrefixes("fwd|fw|wg|vb|tr|enc|rv|doorst|转发|轉寄")
)

// IsReply reports a subject that begins as that of a reply does.
func IsReply(subject string) bool { return replyPrefixes.MatchString(strings.TrimSpace(subject)) }

// IsForward reports a subject that begins as that of a forward does.
func IsForward(subject string) bool { return forwardPrefixes.MatchString(strings.TrimSpace(subject)) }

func subjectPrefixes(words string) *regexp.Regexp {
	return regexp.MustCompile(`^(?i:(?:` + words + `)(?:\[\d+\])?[::]\s*)+`)
}

// prefixed is subject behind prefix in place of those of taken it begins with,
// or as it is where one such word of English is all it begins with.
func prefixed(subject, prefix string, taken *regexp.Regexp) string {
	subject = strings.TrimSpace(subject)
	had := taken.FindString(subject)
	if english := strings.ToLower(strings.TrimSpace(had)); english == "re:" || english == "fwd:" || english == "fw:" {
		return subject
	}
	return prefix + subject[len(had):]
}

// quoted is text behind a ">" a line, the empty lines of a gap as one: a
// text part made from HTML may have several between any two lines.
func quoted(text string) string {
	text = gaps.ReplaceAllString(trimmed(text), "\n\n")
	if text == "" {
		return ""
	}
	var b strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		b.WriteString(">")
		if line != "" && !strings.HasPrefix(line, ">") {
			b.WriteString(" ")
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// gaps are the empty lines between two lines of text.
var gaps = regexp.MustCompile(`\n[ \t]*\n(?:[ \t]*\n)+`)

func holds(list []mailapi.Address, a mailapi.Address) bool {
	return slices.ContainsFunc(list, func(o mailapi.Address) bool { return SameAddress(o.Addr, a.Addr) })
}

// without is list, each address once, but those that drop names.
func without(list []mailapi.Address, drop func(mailapi.Address) bool) []mailapi.Address {
	out := make([]mailapi.Address, 0, len(list))
	for _, a := range list {
		if !drop(a) && !holds(out, a) {
			out = append(out, a)
		}
	}
	return out
}
