package body

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/mail/charset"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/transfer"
)

// structured is a header value of the shape MIME gives Content-Type and
// Content-Disposition: a value, in lower case, and its parameters by name.
type structured struct {
	value  string
	params map[string]string
}

// parseStructured reads as much of v as reads: stray semicolons and what is
// no parameter are passed over, a parameter's value may lack its quotes, all
// up to the next semicolon being it then, parentheses too, and of a
// parameter given twice the first counts.
func parseStructured(v string) structured {
	token := header.FirstToken(v)
	out := structured{value: strings.ToLower(token)}
	_, rest, _ := strings.Cut(v, token)
	var written parameters
	for {
		rest = strings.TrimLeft(rest, "; \t")
		if rest == "" {
			out.params = written.decoded()
			return out
		}
		end := strings.IndexAny(rest, "=;")
		if end < 0 {
			end = len(rest)
		}
		if end == len(rest) || rest[end] == ';' {
			rest = rest[end:]
			continue
		}
		name := strings.ToLower(strings.TrimSpace(rest[:end]))
		var value string
		value, rest = parameterValue(strings.TrimLeft(rest[end+1:], " \t"))
		written.add(name, value)
	}
}

// parameterValue is the value v starts with, a quoted string or all up to
// the next semicolon, and what follows it.
func parameterValue(v string) (value, rest string) {
	if !strings.HasPrefix(v, `"`) {
		value, rest, _ = strings.Cut(v, ";")
		return strings.TrimSpace(value), rest
	}
	var b strings.Builder
	for i := 1; i < len(v); i++ {
		switch c := v[i]; {
		case c == '"':
			_, rest, _ = strings.Cut(v[i:], ";")
			return b.String(), rest
		case c == '\\' && i+1 < len(v) && (v[i+1] == '"' || v[i+1] == '\\'):
			i++
			b.WriteByte(v[i])
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), ""
}

// parameters are the parameters of a field as they are written: whole ones,
// and those RFC 2231 splits into numbered pieces or writes in a charset.
type parameters struct {
	whole  map[string]string
	pieces map[string]map[int]piece
}

// piece is one piece of a parameter, percent-encoded or as it is.
type piece struct {
	text    string
	encoded bool
}

func (p *parameters) add(name, value string) {
	if p.whole == nil {
		p.whole, p.pieces = map[string]string{}, map[string]map[int]piece{}
	}
	base, mark, extended := strings.Cut(name, "*")
	if base == "" {
		return
	}
	if !extended {
		if _, given := p.whole[base]; !given {
			p.whole[base] = value
		}
		return
	}
	number, encoded := strings.CutSuffix(mark, "*")
	n := 0
	if mark == "" {
		encoded = true
	} else {
		var err error
		if n, err = strconv.Atoi(number); err != nil || n < 0 {
			return
		}
	}
	if p.pieces[base] == nil {
		p.pieces[base] = map[int]piece{}
	}
	if _, given := p.pieces[base][n]; !given {
		p.pieces[base][n] = piece{text: value, encoded: encoded}
	}
}

// decoded are the parameters' values. One RFC 2231 writes counts before the
// plain one a sender gives beside it for readers that know no better.
func (p *parameters) decoded() map[string]string {
	out := make(map[string]string, len(p.whole)+len(p.pieces))
	maps.Copy(out, p.whole)
	for name, pieces := range p.pieces {
		if _, ok := pieces[0]; ok {
			out[name] = joinedPieces(pieces)
		}
	}
	return out
}

// joinedPieces are the pieces in the order of their numbers, up to a gap.
// The first, if encoded, says which charset the whole is in.
func joinedPieces(pieces map[int]piece) string {
	var label string
	var octets []byte
	for i, n := range slices.Sorted(maps.Keys(pieces)) {
		if i != n {
			break
		}
		p := pieces[n]
		if !p.encoded {
			octets = append(octets, p.text...)
			continue
		}
		if n == 0 {
			if parts := strings.SplitN(p.text, "'", 3); len(parts) == 3 {
				label, p.text = parts[0], parts[2]
			}
		}
		octets = transfer.AppendOctets(octets, []byte(p.text), '%')
	}
	return string(charset.Decode(label, octets, charset.Western))
}
