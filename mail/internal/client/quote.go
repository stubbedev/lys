package client

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/ui/widget/richtext"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

const signatureMark = "-- \n"

func prefixed(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
			return true
		}
	}
	return false
}

func replySubject(s string) string {
	s = strings.TrimSpace(s)
	if prefixed(s, "re:") {
		return s
	}
	return "Re: " + s
}

func forwardSubject(s string) string {
	s = strings.TrimSpace(s)
	if prefixed(s, "fwd:", "fw:") {
		return s
	}
	return "Fwd: " + s
}

func quoted(text string) string {
	text = strings.TrimRight(mailto.PlainLines(text), "\n")
	if text == "" {
		return ""
	}
	var b strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case strings.HasPrefix(line, ">"):
			b.WriteString(">")
		case line != "":
			b.WriteString("> ")
		default:
			b.WriteString(">")
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

func signatureBlock(sig string) string {
	sig = strings.TrimRight(mailto.PlainLines(sig), "\n")
	if sig == "" {
		return ""
	}
	return "\n" + signatureMark + sig + "\n"
}

// withSignature is text with the signature old swapped for sig: the
// last occurrence of old's, else sig's added at the end.
func withSignature(text richtext.Doc, old, sig string) richtext.Doc {
	before, after := signatureBlock(old), signatureBlock(sig)
	if before != "" {
		if out, ok := text.ReplaceLast(before, after); ok {
			return out
		}
	}
	if after == "" {
		return text
	}
	out, _ := text.InsertText(text.End(), text.End(), after, richtext.Style{})
	return out
}

func displayName(a mailapi.Address) string {
	if a.Name != "" {
		return a.Name
	}
	return a.Addr
}

func sentAt(env mailapi.Envelope, zone *time.Location) string {
	return i18n.Shell().DateTime(time.Unix(env.Date, 0).In(zone))
}

func attribution(env mailapi.Envelope, zone *time.Location) string {
	return locale.T().Get("mail-reply-attribution", i18n.Str("date", sentAt(env, zone)), i18n.Str("name", displayName(env.From)))
}

func forwardHeader(env mailapi.Envelope, zone *time.Location) string {
	t := locale.T()
	var b strings.Builder
	b.WriteString(t.Get("mail-forward-header"))
	b.WriteString("\n")
	for _, f := range [...]struct{ key, value string }{
		{"mail-field-subject", env.Subject},
		{"mail-field-date", sentAt(env, zone)},
		{"mail-field-from", mailto.Format([]mailapi.Address{env.From})},
		{"mail-field-to", mailto.Format(env.To)},
		{"mail-field-cc", mailto.Format(env.Cc)},
	} {
		if f.value == "" {
			continue
		}
		b.WriteString(t.Get(f.key))
		b.WriteString(": ")
		b.WriteString(f.value)
		b.WriteString("\n")
	}
	return b.String()
}

func sameAddress(a, b string) bool { return strings.EqualFold(a, b) }

func without(list []mailapi.Address, drop func(mailapi.Address) bool) []mailapi.Address {
	out := make([]mailapi.Address, 0, len(list))
	for _, a := range list {
		if drop(a) || slices.ContainsFunc(out, func(o mailapi.Address) bool { return sameAddress(o.Addr, a.Addr) }) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func replyTo(env mailapi.Envelope, mine func(addr string) bool) []mailapi.Address {
	primary := env.ReplyTo
	if len(primary) == 0 {
		primary = []mailapi.Address{env.From}
	}
	if mine(env.From.Addr) && len(env.ReplyTo) == 0 {
		primary = env.To
	}
	to := without(primary, func(a mailapi.Address) bool { return a.Addr == "" || mine(a.Addr) })
	if len(to) == 0 {
		to = without(primary, func(a mailapi.Address) bool { return a.Addr == "" })
	}
	return to
}

func replyCc(env mailapi.Envelope, mine func(addr string) bool, to []mailapi.Address) []mailapi.Address {
	inTo := func(a mailapi.Address) bool {
		return slices.ContainsFunc(to, func(o mailapi.Address) bool { return sameAddress(o.Addr, a.Addr) })
	}
	return without(slices.Concat(env.To, env.Cc), func(a mailapi.Address) bool { return mine(a.Addr) || inTo(a) })
}

func identityFor(identities []mailapi.Identity, account string, addressed []mailapi.Address) (mailapi.Identity, bool) {
	own := slices.DeleteFunc(slices.Clone(identities), func(id mailapi.Identity) bool { return id.Account != account })
	for _, a := range addressed {
		if at := slices.IndexFunc(own, func(id mailapi.Identity) bool { return sameAddress(a.Addr, id.Address) }); at >= 0 {
			return own[at], true
		}
	}
	if len(own) > 0 {
		return own[0], true
	}
	if len(identities) > 0 {
		return identities[0], true
	}
	return mailapi.Identity{}, false
}
