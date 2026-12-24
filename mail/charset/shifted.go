package charset

import (
	"encoding/binary"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/transform"

	"github.com/stubbedev/lys/mail/transfer"
)

// machine reads a charset that shifts between two ways of writing text,
// one byte at a time: the first n bytes of out are what c adds.
type machine interface {
	next(c byte) (out [4]byte, n int)
	Reset()
}

type shifted struct{ machine }

func (s shifted) Transform(dst, src []byte, _ bool) (nDst, nSrc int, err error) {
	for _, c := range src {
		if len(dst)-nDst < 4 {
			return nDst, nSrc, transform.ErrShortDst
		}
		out, n := s.next(c)
		nDst += copy(dst[nDst:], out[:n])
		nSrc++
	}
	return nDst, nSrc, nil
}

func decoderOf(m machine, rest Charset) *encoding.Decoder {
	return &encoding.Decoder{Transformer: transform.Chain(shifted{m}, rest.NewDecoder())}
}

// utf7 is UTF-7 (RFC 2152): ASCII, with runs of UTF-16 in base64 between a
// plus and the first byte that is none.
type utf7 struct{}

func (utf7) NewDecoder() *encoding.Decoder { return decoderOf(&fromUTF7{}, utf16BE) }

// fromUTF7 turns UTF-7 into UTF-16BE.
type fromUTF7 struct {
	inRun, empty bool
	bits         uint32
	held         int
}

func (m *fromUTF7) Reset() { *m = fromUTF7{} }

func (m *fromUTF7) next(c byte) (out [4]byte, n int) {
	if m.inRun {
		if v, ok := transfer.Sextet(c); ok {
			return m.sextet(v)
		}
		m.inRun = false
		if m.empty {
			out[1], n = '+', 2
		}
		if c == '-' {
			return out, n
		}
	}
	switch {
	case c == '+':
		*m = fromUTF7{inRun: true, empty: true}
		return out, n
	case c < 0x80:
		out[n+1] = c
	default:
		out[n], out[n+1] = 0xff, 0xfd
	}
	return out, n + 2
}

func (m *fromUTF7) sextet(v byte) (out [4]byte, n int) {
	m.empty = false
	m.bits = m.bits<<6 | uint32(v)
	if m.held += 6; m.held < 16 {
		return out, 0
	}
	binary.BigEndian.PutUint32(out[:], m.bits<<(32-m.held))
	m.held -= 16
	return out, 2
}

// iso2022KR is ISO-2022-KR (RFC 1557): ASCII, with Korean between a shift
// out and a shift in, or the end of the line.
type iso2022KR struct{}

func (iso2022KR) NewDecoder() *encoding.Decoder { return decoderOf(&fromISO2022KR{}, korean.EUCKR) }

const (
	escape   = 0x1b
	shiftOut = 0x0e
	shiftIn  = 0x0f
	// designator is how many bytes follow the escape that names the Korean
	// set, once at the head of the text.
	designator = 3
)

// fromISO2022KR turns ISO-2022-KR into EUC-KR.
type fromISO2022KR struct {
	out  bool
	skip int
}

func (m *fromISO2022KR) Reset() { *m = fromISO2022KR{} }

func (m *fromISO2022KR) next(c byte) (out [4]byte, n int) {
	switch {
	case m.skip > 0:
		m.skip--
		return out, 0
	case c == escape:
		m.skip = designator
		return out, 0
	case c == shiftOut || c == shiftIn:
		m.out = c == shiftOut
		return out, 0
	case c == '\n':
		m.out = false
	case m.out && c > ' ' && c < 0x7f:
		c |= 0x80
	}
	out[0] = c
	return out, 1
}
