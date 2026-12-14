// Package mailpart splits a MIME multipart body (RFC 2046) into its
// parts, each part's header read by mailheader, so a field name RFC 5322
// allows reads in a part as it does in a message.
package mailpart

import (
	"bytes"
	"errors"
	"fmt"
	"iter"

	"github.com/stubbedev/lys/lib/mailheader"
)

// ErrCut is a multipart body that ends before its closing boundary.
var ErrCut = errors.New("the multipart body ends before its closing boundary")

// Part is one part of a multipart body: its header and its bytes.
type Part struct {
	Header mailheader.Header
	Body   []byte
}

// Split yields the parts of body between the delimiter lines of
// boundary, the preamble and the epilogue left out. A body without a
// delimiter line yields nothing. A part the body ends in before the
// closing delimiter is yielded with what it holds and ErrCut, and a part
// whose header is past mailheader.Max with that error; nothing follows
// either.
func Split(body []byte, boundary string) iter.Seq2[Part, error] {
	line := []byte("\n--" + boundary)
	dash := line[1:]
	return func(yield func(Part, error) bool) {
		at := firstDelimiter(body, line)
		if at < 0 {
			return
		}
		end, final := delimiter(body[at:], dash)
		for rest := body[at+end:]; !final; {
			raw, next, found := partEnd(rest, line)
			header, partBody, err := mailheader.Split(raw)
			if err != nil {
				yield(Part{}, fmt.Errorf("a part's header: %w", err))
				return
			}
			p := Part{Header: header, Body: partBody}
			if !found {
				yield(p, ErrCut)
				return
			}
			if !yield(p, nil) {
				return
			}
			end, final = delimiter(rest[next:], dash)
			rest = rest[next+end:]
		}
	}
}

func firstDelimiter(body, line []byte) int {
	if end, _ := delimiter(body, line[1:]); end > 0 {
		return 0
	}
	if i := nextDelimiter(body, line); i >= 0 {
		return i + 1
	}
	return -1
}

func partEnd(rest, line []byte) (raw []byte, next int, found bool) {
	i := nextDelimiter(rest, line)
	if i < 0 {
		return rest, len(rest), false
	}
	return bytes.TrimSuffix(rest[:i], []byte("\r")), i + 1, true
}

func nextDelimiter(b, line []byte) int {
	for from := 0; ; {
		i := bytes.Index(b[from:], line)
		if i < 0 {
			return -1
		}
		at := from + i
		if end, _ := delimiter(b[at+1:], line[1:]); end > 0 {
			return at
		}
		from = at + 1
	}
}

func delimiter(b, dash []byte) (end int, final bool) {
	rest, ok := bytes.CutPrefix(b, dash)
	if !ok {
		return 0, false
	}
	rest, final = bytes.CutPrefix(rest, []byte("--"))
	rest = bytes.TrimLeft(rest, " \t")
	switch {
	case len(rest) == 0:
		return len(b), final
	case rest[0] == '\n':
		return len(b) - len(rest) + 1, final
	case len(rest) > 1 && rest[0] == '\r' && rest[1] == '\n':
		return len(b) - len(rest) + 2, final
	}
	return 0, false
}
