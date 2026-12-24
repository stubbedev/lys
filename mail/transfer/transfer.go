// Package transfer reads the octets a message writes as base64 or
// quoted-printable, whatever is wrong with how they are written.
package transfer

import (
	"bytes"
	"strings"

	"github.com/stubbedev/lys/mail/header"
)

// Decoded is b decoded from its Content-Transfer-Encoding. No input
// fails or ends it early: what an encoding does not allow is read past as
// RFC 2045 has a tolerant decoder do.
func Decoded(encoding string, b []byte) []byte {
	switch strings.ToLower(header.FirstToken(encoding)) {
	case "base64":
		return Base64(b)
	case "quoted-printable":
		return QuotedPrintable(b)
	}
	return b
}

// Base64 reads past every byte outside the alphabet (RFC 2045
// section 6.8). Padding ends a run of base64 and the next one may follow, as
// where a sender joined two; the last may lack its padding.
func Base64(b []byte) []byte {
	out := make([]byte, 0, len(b)/4*3+3)
	var quad [4]byte
	n := 0
	flush := func() {
		octets := [...]byte{quad[0]<<2 | quad[1]>>4, quad[1]<<4 | quad[2]>>2, quad[2]<<6 | quad[3]}
		out = append(out, octets[:max(0, n-1)]...)
		quad, n = [4]byte{}, 0
	}
	for _, c := range b {
		if c == '=' {
			flush()
			continue
		}
		v, ok := Sextet(c)
		if !ok {
			continue
		}
		quad[n] = v
		if n++; n == len(quad) {
			flush()
		}
	}
	flush()
	return out
}

// Sextet is the six bits a letter of the base64 alphabet stands for.
func Sextet(c byte) (byte, bool) {
	switch {
	case 'A' <= c && c <= 'Z':
		return c - 'A', true
	case 'a' <= c && c <= 'z':
		return c - 'a' + 26, true
	case '0' <= c && c <= '9':
		return c - '0' + 52, true
	case c == '+':
		return 62, true
	case c == '/':
		return 63, true
	}
	return 0, false
}

// QuotedPrintable reads lines of any length, passes bytes the
// encoding does not allow through, and keeps an equals sign that begins no
// octet as text (RFC 2045 section 6.7).
func QuotedPrintable(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for len(b) > 0 {
		var line []byte
		end := bytes.IndexByte(b, '\n') + 1
		if end == 0 {
			end = len(b)
		}
		line, b = b[:end], b[end:]
		text := bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		ending := line[len(text):]
		text = bytes.TrimRight(text, " \t")
		text, soft := bytes.CutSuffix(text, []byte("="))
		out = AppendOctets(out, text, '=')
		if !soft {
			out = append(out, ending...)
		}
	}
	return out
}

// AppendOctets appends text to out, each octet that mark and two
// hexadecimal digits write as that octet, and a mark without them as it is.
func AppendOctets(out, text []byte, mark byte) []byte {
	for {
		i := bytes.IndexByte(text, mark)
		if i < 0 {
			return append(out, text...)
		}
		out = append(out, text[:i]...)
		if c, ok := octet(text[i+1:]); ok {
			out, text = append(out, c), text[i+3:]
			continue
		}
		out, text = append(out, mark), text[i+1:]
	}
}

// octet is the byte two hexadecimal digits at the start of b write.
func octet(b []byte) (byte, bool) {
	if len(b) < 2 {
		return 0, false
	}
	high, ok := hexDigit(b[0])
	low, ok2 := hexDigit(b[1])
	return high<<4 | low, ok && ok2
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
