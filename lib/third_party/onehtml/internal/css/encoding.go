package css

import "unicode/utf8"

// Encodings supplies the character encodings DecodeStylesheet does not handle
// itself. UTF-8 and UTF-16 are built in, so a nil Encodings decodes those and
// treats every other label as unknown.
type Encodings interface {
	// Lookup implements the Encoding Standard's "get an encoding": it returns
	// the canonical lower-case name for a label, or false when the label is unknown.
	Lookup(label string) (name string, ok bool)
	// Decode decodes b with the named encoding, replacing malformed input with U+FFFD.
	Decode(name string, b []byte) string
}

// lookupBuiltin knows only the labels of UTF-8 and UTF-16.
func lookupBuiltin(label string) (string, bool) {
	// Trim ASCII whitespace and fold ASCII case, as "get an encoding" does.
	for len(label) > 0 && isSpaceASCII(label[0]) {
		label = label[1:]
	}
	for len(label) > 0 && isSpaceASCII(label[len(label)-1]) {
		label = label[:len(label)-1]
	}
	switch ASCIILower(label) {
	case "unicode-1-1-utf-8", "unicode11utf8", "unicode20utf8", "utf-8", "utf8", "x-unicode20utf8":
		return "utf-8", true
	case "utf-16be":
		return "utf-16be", true
	case "csunicode", "iso-10646-ucs-2", "ucs-2", "unicode", "unicodefeff", "utf-16", "utf-16le":
		return "utf-16le", true
	}
	return "", false
}

func isSpaceASCII(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func lookup(enc Encodings, label string) (string, bool) {
	if enc != nil {
		return enc.Lookup(label)
	}
	return lookupBuiltin(label)
}

// DetermineEncoding implements "determine the fallback encoding" (3.2) and the
// byte order mark precedence of "decode": it returns the name of the encoding
// b is decoded with and how many leading bytes (a byte order mark) to skip.
// protocol is the encoding label from the transport (HTTP Content-Type), env the
// label the referring document declares; either may be empty.
func DetermineEncoding(b []byte, protocol, env string, enc Encodings) (name string, skip int) {
	switch {
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return "utf-8", 3
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return "utf-16be", 2
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return "utf-16le", 2
	}
	if protocol != "" {
		if n, ok := lookup(enc, protocol); ok {
			return n, 0
		}
	}
	// The first 1024 bytes beginning with: @charset "XX*";
	head := b
	if len(head) > 1024 {
		head = head[:1024]
	}
	const prefix = `@charset "`
	if len(head) >= len(prefix) && string(head[:len(prefix)]) == prefix {
		i := len(prefix)
		for i < len(head) && (head[i] >= 0x01 && head[i] <= 0x21 || head[i] >= 0x23 && head[i] <= 0x7F) {
			i++
		}
		if i+1 < len(head) && head[i] == '"' && head[i+1] == ';' {
			if n, ok := lookup(enc, string(head[len(prefix):i])); ok {
				if n == "utf-16be" || n == "utf-16le" {
					// The declaration is ASCII, so the text is not UTF-16.
					return "utf-8", 0
				}
				return n, 0
			}
		}
	}
	if env != "" {
		if n, ok := lookup(enc, env); ok {
			return n, 0
		}
	}
	return "utf-8", 0
}

// DecodeStylesheet decodes the bytes of a stylesheet (3.2) and returns the text
// and the name of the encoding used. See DetermineEncoding for the arguments.
func DecodeStylesheet(b []byte, protocol, env string, enc Encodings) (text, name string) {
	name, skip := DetermineEncoding(b, protocol, env, enc)
	b = b[skip:]
	switch name {
	case "utf-8":
		return decodeUTF8(b), name
	case "utf-16le":
		return decodeUTF16(b, false), name
	case "utf-16be":
		return decodeUTF16(b, true), name
	}
	if enc != nil {
		return enc.Decode(name, b), name
	}
	return decodeUTF8(b), "utf-8"
}

// decodeUTF8 is the Encoding Standard's UTF-8 decoder: every maximal invalid
// subpart becomes one U+FFFD.
func decodeUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	out := make([]byte, 0, len(b)+8)
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			out = append(out, c)
			i++
			continue
		}
		need, lo, hi := 0, byte(0x80), byte(0xBF)
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need = 1
		case c == 0xE0:
			need, lo = 2, 0xA0
		case c == 0xED:
			need, hi = 2, 0x9F
		case c >= 0xE1 && c <= 0xEF:
			need = 2
		case c == 0xF0:
			need, lo = 3, 0x90
		case c == 0xF4:
			need, hi = 3, 0x8F
		case c >= 0xF1 && c <= 0xF3:
			need = 3
		}
		if need == 0 {
			out = utf8.AppendRune(out, utf8.RuneError)
			i++
			continue
		}
		j := i + 1
		ok := true
		for k := 0; k < need; k++ {
			if j >= len(b) || b[j] < lo || b[j] > hi {
				ok = false
				break
			}
			lo, hi = 0x80, 0xBF
			j++
		}
		if ok {
			out = append(out, b[i:j]...)
		} else {
			out = utf8.AppendRune(out, utf8.RuneError)
		}
		i = j
	}
	return string(out)
}

func decodeUTF16(b []byte, be bool) string {
	out := make([]byte, 0, len(b))
	unit := func(i int) rune {
		if be {
			return rune(b[i])<<8 | rune(b[i+1])
		}
		return rune(b[i+1])<<8 | rune(b[i])
	}
	i := 0
	for ; i+1 < len(b); i += 2 {
		u := unit(i)
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+3 < len(b) {
				if u2 := unit(i + 2); u2 >= 0xDC00 && u2 <= 0xDFFF {
					out = utf8.AppendRune(out, 0x10000+(u-0xD800)<<10+(u2-0xDC00))
					i += 2
					continue
				}
			}
			out = utf8.AppendRune(out, utf8.RuneError)
		case u >= 0xDC00 && u <= 0xDFFF:
			out = utf8.AppendRune(out, utf8.RuneError)
		default:
			out = utf8.AppendRune(out, u)
		}
	}
	if i < len(b) {
		out = utf8.AppendRune(out, utf8.RuneError)
	}
	return string(out)
}
