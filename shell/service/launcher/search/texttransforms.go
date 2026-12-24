package search

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// ClipboardText is the clipboard history's newest text, false when its
// newest entry is not text or there is none.
type ClipboardText func() (string, bool)

// NewestClipboardText reads history's newest entry as text.
func NewestClipboardText(history modes.ClipboardHistory) ClipboardText {
	return func() (string, bool) {
		snap := history.Entries()
		defer snap.Release()
		all := snap.Entries()
		if len(all) == 0 || all[0].Kind() != clipboard.KindText {
			return "", false
		}
		text, err := history.Read(all[0].ID)
		return string(text), err == nil
	}
}

// transformMaxBytes bounds the text a transform takes: a row is no
// place for a book.
const transformMaxBytes = 1 << 16

// transform is one typed text transform: the word that asks for it,
// the message naming it, and what it makes of a text, false for text it
// does not apply to.
type transform struct {
	word  string
	key   string
	apply func(string) (string, bool)
}

// anyText is a transform of any text.
func anyText(f func(string) string) func(string) (string, bool) {
	return func(s string) (string, bool) { return f(s), true }
}

// transforms are the text transforms answered.
var transforms = []transform{
	{word: "upper ", key: "launcher-transform-upper", apply: anyText(strings.ToUpper)},
	{word: "lower ", key: "launcher-transform-lower", apply: anyText(strings.ToLower)},
	{word: "title ", key: "launcher-transform-title", apply: anyText(titleCase)},
	{word: "snake ", key: "launcher-transform-snake", apply: anyText(func(s string) string { return strings.ToLower(strings.Join(words(s), "_")) })},
	{word: "kebab ", key: "launcher-transform-kebab", apply: anyText(func(s string) string { return strings.ToLower(strings.Join(words(s), "-")) })},
	{word: "camel ", key: "launcher-transform-camel", apply: anyText(camelCase)},
	{word: "json ", key: "launcher-transform-json", apply: func(s string) (string, bool) {
		return rewriteJSON(s, func(out *bytes.Buffer, in []byte) error { return json.Indent(out, in, "", "  ") })
	}},
	{word: "minify ", key: "launcher-transform-minify", apply: func(s string) (string, bool) {
		return rewriteJSON(s, json.Compact)
	}},
	{word: "trim ", key: "launcher-transform-trim", apply: anyText(trimLines)},
	{word: "sort ", key: "launcher-transform-sort", apply: anyText(sortLines)},
}

// iconTransform leads every transform row.
var iconTransform launcher.Icon = launcher.IconName(symbolic.Type)

// TextTransforms answers a transform word and the text after it, or the
// word alone for the clipboard's newest text: `upper`, `lower`, `title`,
// `snake`, `kebab` and `camel` case, `json` pretty-printed and `minify`,
// `trim` each line and `sort` the lines. Any other query costs a few
// comparisons and reads nothing.
type TextTransforms struct{ clipboard ClipboardText }

// NewTextTransforms transforms the query, or what clipboard reads (nil
// offers only the query).
func NewTextTransforms(clipboard ClipboardText) *TextTransforms {
	return &TextTransforms{clipboard: clipboard}
}

// Spec implements Provider.
func (*TextTransforms) Spec() Spec { return Spec{Section: SectionAnswer} }

// Concealed implements Concealed: a transform of nothing
// typed shows the clipboard.
func (*TextTransforms) Concealed() {}

func (*TextTransforms) prefixes() []string {
	return []string{"upper", "lower", "title", "snake", "kebab", "camel", "json", "minify", "trim", "sort"}
}

// Answer implements Answerer.
func (t *TextTransforms) Answer(query string) []Entry {
	for _, tr := range transforms {
		text, ok := typedArg(query, tr.word)
		if !ok {
			continue
		}
		subtitle := shelllocale.T(tr.key)
		if text == "" {
			if text, ok = t.clipboardText(); !ok {
				return nil
			}
			subtitle = shelllocale.T("launcher-transform-of-clipboard", i18n.Str("transform", subtitle))
		}
		out, ok := tr.apply(text)
		if !ok || out == "" {
			return nil
		}
		return []Entry{textAnswer("transform:"+tr.word, subtitle, iconTransform, out)}
	}
	return nil
}

func (t *TextTransforms) clipboardText() (string, bool) {
	if t.clipboard == nil {
		return "", false
	}
	text, ok := t.clipboard()
	return text, ok && text != "" && len(text) <= transformMaxBytes && utf8.ValidString(text)
}

// Actions implements Provider.
func (*TextTransforms) Actions(e Entry) []Action { return textActions(e) }

// rewriteJSON is s as write rewrites it, false when s is not JSON.
func rewriteJSON(s string, write func(out *bytes.Buffer, in []byte) error) (string, bool) {
	var out bytes.Buffer
	if err := write(&out, []byte(s)); err != nil {
		return "", false
	}
	return out.String(), true
}

// titleCase capitalises each word's first letter and lowers the rest.
func titleCase(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	start := true
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			start = true
		case start:
			r, start = unicode.ToTitle(r), false
		default:
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// camelCase is s's words run together, each but the first capitalised.
func camelCase(s string) string {
	var b strings.Builder
	for i, w := range words(s) {
		w = strings.ToLower(w)
		if i > 0 {
			r, size := utf8.DecodeRuneInString(w)
			w = string(unicode.ToUpper(r)) + w[size:]
		}
		b.WriteString(w)
	}
	return b.String()
}

// words splits s into its words: at anything but a letter or a digit,
// where a lower-case letter meets an upper-case one, and before the last
// capital of a run that starts a word ("HTTPServer" is HTTP and Server).
func words(s string) []string {
	var out []string
	runes := []rune(s)
	start := -1
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if start >= 0 {
				out = append(out, string(runes[start:i]))
				start = -1
			}
			continue
		}
		if start >= 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				out = append(out, string(runes[start:i]))
				start = i
			}
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, string(runes[start:]))
	}
	return out
}

// trimLines trims each line's surrounding space and the blank lines
// around the text.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// sortLines is s's lines in byte order.
func sortLines(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}
