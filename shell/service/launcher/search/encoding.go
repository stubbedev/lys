package search

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// iconEncoding leads every encoding row.
var iconEncoding launcher.Icon = launcher.IconName(symbolic.Binary)

// codec is one typed encoding: the word that asks for it, encoding text,
// and decoding it, false for text that is not in it.
type codec struct {
	word   string
	name   string
	encode func(string) string
	decode func(string) (string, bool)
}

// codecs are the encodings answered, each both ways.
var codecs = []codec{
	{word: "base64 ", name: "Base64", encode: func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }, decode: decodeBase64},
	{word: "url ", name: "URL", encode: url.QueryEscape, decode: func(s string) (string, bool) {
		out, err := url.QueryUnescape(s)
		return out, err == nil && out != s && readable(out)
	}},
	{word: "hex ", name: "Hex", encode: func(s string) string { return hex.EncodeToString([]byte(s)) }, decode: func(s string) (string, bool) {
		out, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
		return string(out), err == nil && readable(string(out))
	}},
}

// base64Encodings are the alphabets and paddings a decode tries.
var base64Encodings = []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding}

func decodeBase64(s string) (string, bool) {
	for _, enc := range base64Encodings {
		if out, err := enc.DecodeString(s); err == nil && readable(string(out)) {
			return string(out), true
		}
	}
	return "", false
}

// readable reports text a person can read: UTF-8 with no control
// characters but line breaks and tabs.
func readable(s string) bool {
	if s == "" || !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' })
}

// jwtWord asks for a JSON Web Token's header and claims.
const jwtWord = "jwt "

// Encoding answers `base64 …`, `url …` and `hex …` with the text
// encoded and, where it decodes to readable text, decoded; and `jwt …`
// with a token's header and claims, never verified. Any other query
// costs a few comparisons.
type Encoding struct{}

// NewEncoding builds it.
func NewEncoding() *Encoding { return &Encoding{} }

// Spec implements Provider.
func (*Encoding) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*Encoding) prefixes() []string { return []string{"base64", "url", "hex", "jwt"} }

// Answer implements Answerer.
func (*Encoding) Answer(query string) []Entry {
	if token, ok := typedArg(query, jwtWord); ok && token != "" {
		return jwtRows(token)
	}
	for _, c := range codecs {
		text, ok := typedArg(query, c.word)
		if !ok || text == "" {
			continue
		}
		out := []Entry{textAnswer("encode:"+c.word, shelllocale.T("launcher-encoding-encoded", i18n.Str("encoding", c.name)), iconEncoding, c.encode(text))}
		if decoded, ok := c.decode(text); ok {
			out = append(out, textAnswer("decode:"+c.word, shelllocale.T("launcher-encoding-decoded", i18n.Str("encoding", c.name)), iconEncoding, decoded))
		}
		return out
	}
	return nil
}

// Actions implements Provider.
func (*Encoding) Actions(e Entry) []Action { return textActions(e) }

// jwtParts is a compact JWS's part count (RFC 7515 §7.1): header,
// payload, signature.
const jwtParts = 3

// jwtRows are token's header and claims, each its JSON, labelled as not
// verified; none when token is not a compact JWS whose header and
// payload are base64url JSON objects.
func jwtRows(token string) []Entry {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != jwtParts {
		return nil
	}
	header, ok := jwtSegment(parts[0])
	if !ok {
		return nil
	}
	claims, ok := jwtSegment(parts[1])
	if !ok {
		return nil
	}
	preview := launcher.Preview{Text: shelllocale.T("launcher-jwt-unverified") + "\n\n" + header + "\n\n" + claims}
	head := textAnswer("jwt:header", shelllocale.T("launcher-jwt-header"), iconEncoding, header)
	body := textAnswer("jwt:claims", shelllocale.T("launcher-jwt-claims"), iconEncoding, claims)
	head.Preview, body.Preview = preview, preview
	return []Entry{head, body}
}

// jwtSegment is a base64url segment (unpadded, RFC 7515 §2) holding a
// JSON object, indented.
func jwtSegment(segment string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(segment, "="))
	if err != nil {
		return "", false
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil {
		return "", false
	}
	var out bytes.Buffer
	if json.Indent(&out, raw, "", "  ") != nil {
		return "", false
	}
	return out.String(), true
}
