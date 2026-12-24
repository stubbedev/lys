package op

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// JSON is what a frontend writes of a Result's Data, or of arguments, for a
// program to read. What would act on who reads it as text is escaped in it.
func JSON(data any, options ...json.Options) (jsontext.Value, error) {
	text, err := json.Marshal(data, append([]json.Options{json.Deterministic(true), jsontext.AllowInvalidUTF8(true)}, options...)...)
	if err != nil {
		return nil, fmt.Errorf("write the result as JSON: %w", err)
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

// ContentHelp says of an operation how it prints a Content.
const ContentHelp = "It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text."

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
