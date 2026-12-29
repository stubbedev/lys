package op

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/locale"
)

// JSON is what a frontend writes of a Result's Data, or of arguments, for a
// program to read. What would act on who reads it as text is escaped in it.
func JSON(data any, options ...json.Options) (jsontext.Value, error) {
	text, err := json.Marshal(data, append([]json.Options{json.Deterministic(true), jsontext.AllowInvalidUTF8(true)}, options...)...)
	if err != nil {
		return nil, locale.Wrap(err, "ctl-error-write-json")
	}
	return escape(text), nil
}

// Pictured is a result that has a picture in it, or is about one, for a
// frontend that can show it.
type Pictured interface {
	// Picture is the image file, nil for none, and what to tell beside it.
	// It is read here, so that a frontend that shows none does not pay for it.
	Picture() (image []byte, beside any, err error)
}

// Content is what a file holds: a text, or data that is none.
type Content struct {
	Text string `json:"text,omitzero"`
	Data []byte `json:"data,omitzero"`
}

// ContentOf is data, as a text when it is one.
func ContentOf(data []byte) Content {
	if utf8.Valid(data) {
		return Content{Text: string(data)}
	}
	return Content{Data: data}
}

// Binary is the content when it is no text, which JSON has as base64.
func (c Content) Binary() []byte { return c.Data }

// Raw is the content byte for byte.
func (c Content) Raw() Document {
	if c.Data != nil {
		return Document{Raw(c.Data)}
	}
	return Document{Raw(c.Text)}
}

// Clean is text without what would act on a terminal, or on the text around
// it, rather than show: a window title or a mail's subject is somebody else's.
func Clean(text string) string {
	if !strings.ContainsFunc(text, unprintable) && utf8.ValidString(text) {
		return text
	}
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unprintable(r):
			return -1
		default:
			return r
		}
	}, strings.ToValidUTF8(text, string(utf8.RuneError)))
}

// Visible is text as it is, with what would not show or would change how the
// text around it does written as an escape: for text that somebody is to judge.
func Visible(text string) string {
	if !strings.ContainsFunc(text, hides) && utf8.ValidString(text) {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == '\r' && strings.HasPrefix(text[i+size:], "\n"):
			out.WriteRune(r)
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&out, `\x%02x`, text[i])
		case hides(r):
			quoted := strconv.QuoteRuneToASCII(r)
			out.WriteString(quoted[1 : len(quoted)-1])
		default:
			out.WriteRune(r)
		}
		i += size
	}
	return out.String()
}

func hides(r rune) bool {
	return r != '\n' && r != '\t' && (unprintable(r) || unicode.Is(unicode.Cf, r))
}

func unprintable(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }

// escape writes what JSON lets stand in a string and is unprintable as an
// escape sequence.
func escape(text []byte) []byte {
	unsafe := func(r rune) bool { return r >= utf8.RuneSelf && unprintable(r) }
	if !bytes.ContainsFunc(text, unsafe) {
		return text
	}
	var out bytes.Buffer
	for _, r := range string(text) {
		if unsafe(r) {
			fmt.Fprintf(&out, `\u%04x`, r)
			continue
		}
		out.WriteRune(r)
	}
	return out.Bytes()
}
