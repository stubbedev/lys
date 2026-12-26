// Package contentline reads the content lines iCalendar and vCard share
// (RFC 5545 section 3.1, RFC 6350 section 3.2): lines folded onto lines
// that begin with a space or a tab, each a name, its parameters and a
// value, text values with their escapes.
package contentline

import (
	"errors"
	"fmt"
	"strings"
)

// ErrMalformed is a line that is no content line.
var ErrMalformed = errors.New("malformed content line")

// Property is one content line: its name in capitals, its parameters by
// their names in capitals, and its value as written.
type Property struct {
	Name   string
	Params map[string]string
	Value  string
}

// Param is the value of the parameter name, "" for none.
func (p Property) Param(name string) string { return p.Params[name] }

// Unfold is data's logical lines: a line beginning with a space or a tab
// continues the one before it; empty lines are dropped.
func Unfold(data string) []string {
	var lines, folds []string
	end := func() {
		if len(folds) > 0 {
			lines = append(lines, strings.Join(folds, ""))
			folds = folds[:0]
		}
	}
	for raw := range strings.Lines(data) {
		line := strings.TrimRight(raw, "\r\n")
		switch {
		case line == "":
		case len(folds) > 0 && (line[0] == ' ' || line[0] == '\t'):
			folds = append(folds, line[1:])
		default:
			end()
			folds = append(folds, line)
		}
	}
	end()
	return lines
}

// Parse reads one logical line, name;param=value;...:value, a
// parameter's value quoted where it holds a colon or a semicolon, and a
// parameter of no name (vCard 2.1's TEL;WORK) a TYPE.
func Parse(line string) (Property, error) {
	end := strings.IndexAny(line, ";:")
	if end <= 0 {
		return Property{}, fmt.Errorf("%w: line %q has no property name", ErrMalformed, line)
	}
	p := Property{Name: strings.ToUpper(line[:end])}
	rest := line[end:]
	for strings.HasPrefix(rest, ";") {
		rest = rest[1:]
		key := "TYPE"
		if eq := strings.IndexByte(rest, '='); eq >= 0 && eq < strings.IndexAny(rest, ";:") {
			if eq == 0 {
				return Property{}, fmt.Errorf("%w: parameter without a name in %q", ErrMalformed, line)
			}
			key, rest = strings.ToUpper(rest[:eq]), rest[eq+1:]
		}
		var value string
		if strings.HasPrefix(rest, `"`) {
			closing := strings.IndexByte(rest[1:], '"')
			if closing < 0 {
				return Property{}, fmt.Errorf("%w: unterminated quote in %q", ErrMalformed, line)
			}
			value, rest = rest[1:closing+1], rest[closing+2:]
		} else {
			stop := strings.IndexAny(rest, ";:")
			if stop < 0 {
				return Property{}, fmt.Errorf("%w: line %q has no value", ErrMalformed, line)
			}
			value, rest = rest[:stop], rest[stop:]
		}
		if p.Params == nil {
			p.Params = map[string]string{}
		}
		p.Params[key] = value
	}
	if !strings.HasPrefix(rest, ":") {
		return Property{}, fmt.Errorf("%w: line %q has no value", ErrMalformed, line)
	}
	p.Value = rest[1:]
	return p, nil
}

var textEscapes = strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)

// Text is a text value with its escapes (\n, \N, \, \; \\) undone.
func Text(value string) string { return textEscapes.Replace(value) }
