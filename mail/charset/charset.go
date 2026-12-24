// Package charset turns the text of a message into UTF-8 by the charset its
// sender named, or, where that is missing or wrong, by the one its bytes
// show.
package charset

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/encoding/unicode/utf32"
)

// Charset decodes text of one charset.
type Charset interface{ NewDecoder() *encoding.Decoder }

var (
	utf16BE = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	utf16LE = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	utf32BE = utf32.UTF32(utf32.BigEndian, utf32.IgnoreBOM)
	utf32LE = utf32.UTF32(utf32.LittleEndian, utf32.IgnoreBOM)
)

// squeezed are labels less their hyphens, underscores, dots and spaces,
// which senders set as they like.
var squeezed = strings.NewReplacer("-", "", "_", "", ".", "", " ", "")

// vague are the squeezed labels that say nothing about bytes past ASCII, of
// those the web gives a charset.
var vague = map[string]bool{"ascii": true, "usascii": true, "ansix341968": true, "xuserdefined": true}

// named are the charsets of mail the web has no label for, or refuses, by
// their squeezed labels.
var named = map[string]Charset{
	"euccn":           simplifiedchinese.GBK,
	"xeuccn":          simplifiedchinese.GBK,
	"hz":              simplifiedchinese.HZGB2312,
	"hzgb2312":        simplifiedchinese.HZGB2312,
	"iso2022jp1":      japanese.ISO2022JP,
	"iso2022jp2":      japanese.ISO2022JP,
	"iso2022jp3":      japanese.ISO2022JP,
	"iso2022jpms":     japanese.ISO2022JP,
	"iso2022kr":       iso2022KR{},
	"csiso2022kr":     iso2022KR{},
	"macroman":        charmap.Macintosh,
	"ucs2":            utf16BE,
	"iso10646ucs2":    utf16BE,
	"ucs4":            utf32BE,
	"iso10646ucs4":    utf32BE,
	"utf32":           utf32BE,
	"utf32be":         utf32BE,
	"utf32le":         utf32LE,
	"utf7":            utf7{},
	"csunicode11utf7": utf7{},
	"unicode11utf7":   utf7{},
	"unicode20utf7":   utf7{},
	"xunicode20utf7":  utf7{},
	"utf8mb4":         unicode.UTF8,
	"unicode11utf8":   unicode.UTF8,
	"windowsthai":     charmap.Windows874,
	"thai":            charmap.Windows874,
}

// pages are the code pages of DOS and Windows by their numbers, which
// follow cp, ibm, ms, win, windows or nothing at all.
var pages = map[string]Charset{
	"437":   charmap.CodePage437,
	"850":   charmap.CodePage850,
	"852":   charmap.CodePage852,
	"855":   charmap.CodePage855,
	"858":   charmap.CodePage858,
	"860":   charmap.CodePage860,
	"862":   charmap.CodePage862,
	"863":   charmap.CodePage863,
	"865":   charmap.CodePage865,
	"866":   charmap.CodePage866,
	"874":   charmap.Windows874,
	"932":   japanese.ShiftJIS,
	"936":   simplifiedchinese.GBK,
	"949":   korean.EUCKR,
	"950":   traditionalchinese.Big5,
	"1250":  charmap.Windows1250,
	"1251":  charmap.Windows1251,
	"1252":  charmap.Windows1252,
	"1253":  charmap.Windows1253,
	"1254":  charmap.Windows1254,
	"1255":  charmap.Windows1255,
	"1256":  charmap.Windows1256,
	"1257":  charmap.Windows1257,
	"1258":  charmap.Windows1258,
	"50220": japanese.ISO2022JP,
	"50221": japanese.ISO2022JP,
	"65001": unicode.UTF8,
}

// Lookup is the charset label names, as the web reads it (the Encoding
// Standard) and, past that, as mail does. ok is false for a label that is
// unknown or names no more than ASCII.
func Lookup(label string) (set Charset, ok bool) {
	label = strings.ToLower(strings.Trim(label, " \t\"'"))
	key := squeezed.Replace(label)
	if vague[key] {
		return nil, false
	}
	if set, ok = named[key]; ok {
		return set, true
	}
	tries := []string{label, key}
	if part, ok := strings.CutPrefix(strings.TrimPrefix(key, "iso"), "8859"); ok {
		tries = append(tries, "iso-8859-"+part)
	}
	for _, name := range tries {
		if e, err := htmlindex.Get(name); err == nil && e != encoding.Replacement {
			return e, true
		}
	}
	set, ok = pages[strings.TrimLeft(key, "abcdefghijklmnopqrstuvwxyz")]
	return set, ok
}

// A Guess is the charset of text that is not UTF-8 and names none.
type Guess func(text []byte) Charset

// Western guesses windows-1252, as the web does.
func Western([]byte) Charset { return charmap.Windows1252 }

var marks = []struct {
	mark []byte
	set  Charset
}{
	{[]byte("\xef\xbb\xbf"), unicode.UTF8},
	{[]byte("\xff\xfe\x00\x00"), utf32LE},
	{[]byte("\x00\x00\xfe\xff"), utf32BE},
	{[]byte("\xff\xfe"), utf16LE},
	{[]byte("\xfe\xff"), utf16BE},
}

// Decode is b in UTF-8, less a byte order mark. The mark says the charset,
// or else label does, unless the bytes show it wrong: UTF-8 is easily told,
// so text that is UTF-8 is read as that where label is missing or names
// UTF-8 or the Western default, as senders do for text of any charset.
func Decode(label string, b []byte, guess Guess) []byte {
	for _, m := range marks {
		if rest, ok := bytes.CutPrefix(b, m.mark); ok {
			return decoded(m.set, rest)
		}
	}
	set, known := Lookup(label)
	western := known && set == Charset(charmap.Windows1252)
	if known && !western && set != Charset(unicode.UTF8) {
		return bytes.TrimPrefix(decoded(set, b), marks[0].mark)
	}
	wide, bad := utf8Shape(b)
	switch {
	case wide > 0 && (bad == 0 || !western && wide >= bad):
		return decoded(unicode.UTF8, b)
	case western:
		return decoded(set, b)
	}
	return decoded(guess(b), b)
}

// utf8Shape counts the characters of b past ASCII that are UTF-8, and the
// bytes that are not.
func utf8Shape(b []byte) (wide, bad int) {
	for len(b) > 0 {
		if b[0] < utf8.RuneSelf {
			b = b[1:]
			continue
		}
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n == 1 {
			bad++
		} else {
			wide++
		}
		b = b[n:]
	}
	return wide, bad
}

// decoded is b read as set, each byte set does not allow a replacement
// character.
func decoded(set Charset, b []byte) []byte {
	out, err := set.NewDecoder().Bytes(b)
	if err != nil {
		return bytes.ToValidUTF8(b, []byte(string(utf8.RuneError)))
	}
	return out
}

// NewReader is what r holds, decoded as Decode does: a CharsetReader for
// the parsers of the standard library.
func NewReader(label string, r io.Reader) (io.Reader, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(Decode(label, b, Western)), nil
}
