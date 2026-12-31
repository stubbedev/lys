// Package authchallenge reads how a server wants its clients to sign in.
package authchallenge

import "strings"

// Header is the header that holds the challenges of a server.
const Header = "WWW-Authenticate"

// Answer is the header in which a client answers one of them.
const Answer = "Authorization"

// Bearer begins an answer that is a token.
const Bearer = "Bearer "

// Challenge is one way to sign in that a server offers.
type Challenge struct {
	Scheme string
	// Params are by their names in lower case.
	Params map[string]string
}

// Parse reads WWW-Authenticate headers, each of which may hold
// several challenges (RFC 9110 section 11.6.1).
func Parse(headers []string) []Challenge {
	var out []Challenge
	for _, h := range headers {
		for rest := h; ; {
			rest = strings.TrimLeft(rest, " \t,")
			word, after := token(rest)
			if word == "" {
				break
			}
			value, isParam := strings.CutPrefix(strings.TrimLeft(after, " \t"), "=")
			if !isParam || len(out) == 0 {
				out = append(out, Challenge{Scheme: word, Params: map[string]string{}})
				rest = after
				continue
			}
			var text string
			text, rest = paramValue(strings.TrimLeft(value, " \t"))
			out[len(out)-1].Params[strings.ToLower(word)] = text
		}
	}
	return out
}

// token splits off the word s begins with.
func token(s string) (word, rest string) {
	end := strings.IndexAny(s, " \t,=\"")
	if end < 0 {
		end = len(s)
	}
	return s[:end], s[end:]
}

// paramValue splits off the value s begins with, a word or a quoted
// string.
func paramValue(s string) (value, rest string) {
	quoted, ok := strings.CutPrefix(s, `"`)
	if !ok {
		end := strings.IndexAny(s, " \t,")
		if end < 0 {
			end = len(s)
		}
		return s[:end], s[end:]
	}
	var b strings.Builder
	for i := 0; i < len(quoted); i++ {
		switch c := quoted[i]; c {
		case '"':
			return b.String(), quoted[i+1:]
		case '\\':
			if i++; i < len(quoted) {
				b.WriteByte(quoted[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), ""
}
