package envelope

import (
	"strings"

	"github.com/stubbedev/lys/mail/charset"
	"github.com/stubbedev/lys/mail/transfer"
)

// word is an encoded word of a header (RFC 2047): what it holds, and in
// which charset, less the language RFC 2231 lets follow it.
type word struct {
	charset string
	octets  []byte
}

// Words is the value of a header field with its encoded words decoded, each
// for itself: one that is none stays as it is. Words that follow each other
// are one text, a character split between two of them whole.
func Words(v string) string {
	var b strings.Builder
	var run word
	flush := func() {
		b.Write(charset.Decode(run.charset, run.octets, charset.Western))
		run = word{}
	}
	inRun := false
	for v != "" {
		start, w, rest, ok := nextWord(v)
		if !ok {
			break
		}
		if between := v[:start]; !inRun || strings.Trim(between, " \t\r\n") != "" {
			flush()
			b.WriteString(rawText(between))
		}
		if !strings.EqualFold(run.charset, w.charset) {
			flush()
		}
		run, inRun = word{charset: w.charset, octets: append(run.octets, w.octets...)}, true
		v = rest
	}
	flush()
	b.WriteString(rawText(v))
	return b.String()
}

func rawText(v string) string { return string(charset.Decode("", []byte(v), charset.Western)) }

// nextWord is the first encoded word of v, which starts at start, and what
// follows it.
func nextWord(v string) (start int, w word, rest string, ok bool) {
	for {
		i := strings.Index(v[start:], "=?")
		if i < 0 {
			return 0, word{}, "", false
		}
		start += i
		if w, rest, ok = wordAt(v[start+len("=?"):]); ok {
			return start, w, rest, true
		}
		start += len("=?")
	}
}

func wordAt(v string) (w word, rest string, ok bool) {
	label, v, _ := strings.Cut(v, "?")
	encoding, v, _ := strings.Cut(v, "?")
	text, rest, ok := strings.Cut(v, "?=")
	if !ok || label == "" || strings.ContainsAny(label, " \t\r\n") {
		return word{}, "", false
	}
	w.charset, _, _ = strings.Cut(label, "*")
	switch strings.ToLower(encoding) {
	case "b":
		w.octets = transfer.Base64([]byte(text))
	case "q":
		w.octets = transfer.AppendOctets(nil, []byte(strings.ReplaceAll(text, "_", " ")), '=')
	default:
		return word{}, "", false
	}
	return w, rest, true
}
