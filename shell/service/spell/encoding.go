package spell

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// utf8BOM is the byte order mark some UTF-8 dictionaries start with.
var utf8BOM = []byte{0xef, 0xbb, 0xbf}

// charsets are the single-byte encodings SET may name, by the names
// hunspell(5) gives them and their common spellings.
var charsets = map[string]encoding.Encoding{
	"ISO8859-1": charmap.ISO8859_1, "ISO8859-2": charmap.ISO8859_2, "ISO8859-3": charmap.ISO8859_3,
	"ISO8859-4": charmap.ISO8859_4, "ISO8859-5": charmap.ISO8859_5, "ISO8859-6": charmap.ISO8859_6,
	"ISO8859-7": charmap.ISO8859_7, "ISO8859-8": charmap.ISO8859_8, "ISO8859-9": charmap.ISO8859_9,
	"ISO8859-10": charmap.ISO8859_10, "ISO8859-13": charmap.ISO8859_13, "ISO8859-14": charmap.ISO8859_14,
	"ISO8859-15": charmap.ISO8859_15, "KOI8-R": charmap.KOI8R, "KOI8-U": charmap.KOI8U,
	"cp1251": charmap.Windows1251, "microsoft-cp1251": charmap.Windows1251,
}

// decoder turns a dictionary file's bytes into UTF-8 text.
type decoder func([]byte) (string, error)

// decoderOf is the decoder for the SET aff names; without one,
// ISO8859-1, as Hunspell reads it.
func decoderOf(aff []byte) (decoder, error) {
	name, ok := setOf(aff)
	if !ok {
		name = defaultSet
	}
	if name == "UTF-8" {
		return decodeUTF8, nil
	}
	enc, ok := charsets[name]
	if !ok {
		return nil, fmt.Errorf("SET %q: not an encoding this reader knows", name)
	}
	return func(b []byte) (string, error) {
		out, err := enc.NewDecoder().Bytes(b)
		if err != nil {
			return "", fmt.Errorf("decode %s: %w", name, err)
		}
		return string(out), nil
	}, nil
}

// defaultSet is the encoding of an affix file naming none.
const defaultSet = "ISO8859-1"

// decodeUTF8 is b, valid UTF-8, without a byte order mark.
func decodeUTF8(b []byte) (string, error) {
	b = bytes.TrimPrefix(b, utf8BOM)
	if !utf8.Valid(b) {
		return "", errors.New("not valid UTF-8, which SET names")
	}
	return string(b), nil
}

// setOf is the encoding the affix file's SET line names. The names are
// ASCII, which every encoding SET may name writes the same.
func setOf(aff []byte) (string, bool) {
	return firstValue(string(bytes.TrimPrefix(aff, utf8BOM)), "SET")
}

// firstValue is the value of the first line of text naming directive.
func firstValue(text, directive string) (string, bool) {
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == directive {
			return fields[1], true
		}
	}
	return "", false
}
