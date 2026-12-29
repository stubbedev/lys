package shell

import (
	"regexp"
	"strings"
)

// value is what a flag takes with it.
type value int

const (
	// alone is a flag without a value.
	alone value = iota
	// attached is one whose value, if any, is in the same word.
	attached
	// text is one with a value that names no file.
	text
	// file is one with a file to read.
	file
)

// style is how a program tells its flags from the rest. The zero style is
// getopt's: letters may share a dash, and -- ends the flags.
type style int

const (
	// separate is as the zero one, but the value of a letter is a word of its own
	// and the letter shares its dash with none.
	separate style = iota + 1
	// expression is a flag for each word, one dash before its name and
	// nothing that ends them.
	expression
)

// digits is the flag that is a number, as in head -5.
const digits = "-#"

// many is no limit to the operands.
const many = -1

// grammar is what may be said to a program. All it does not hold is
// refused, so what a manual adds or this package missed is asked about.
type grammar struct {
	style style
	flags map[string]value
	// most is how many operands there may be.
	most int
	// literal takes every word for an operand.
	literal bool
	// still is a program that no flag of its own makes change or run
	// anything: only then may a wildcard stand where a file called like a
	// flag would become one.
	still bool
	// fixed takes no wildcards at all.
	fixed bool
}

// flagsOf reads the table form of flags: words like -a, -n= with a value, -f<
// with a file to read and --color? with a value that is part of the word.
func flagsOf(lines ...string) map[string]value {
	flags := map[string]value{}
	for _, line := range lines {
		for word := range strings.FieldsSeq(line) {
			switch name, last := word[:len(word)-1], word[len(word)-1]; last {
			case '=':
				flags[name] = text
			case '<':
				flags[name] = file
			case '?':
				flags[name] = attached
			default:
				flags[word] = alone
			}
		}
	}
	return flags
}

// said is what a program was given.
type said struct {
	operands []word
	// values are those of flags, reads the ones that are files.
	values, reads []string
	// given are the flags, each with its last value.
	given map[string]string
}

// names are the operands as they were written.
func (s said) names() []string {
	out := make([]string, len(s.operands))
	for i, w := range s.operands {
		out[i] = w.text
	}
	return out
}

// flag is the value of a flag that has two names.
func (s said) flag(short, long string) (string, bool) {
	if value, ok := s.given[short]; ok {
		return value, true
	}
	value, ok := s.given[long]
	return value, ok
}

func (s said) has(short, long string) bool {
	_, ok := s.flag(short, long)
	return ok
}

func dashed(text string) bool { return len(text) > 1 && text[0] == '-' }

// vast is a number that a program may take for the memory it is to use.
var vast = regexp.MustCompile("[0-9]{8}")

func isNumber(text string) bool { return text != "" && strings.Trim(text, "0123456789") == "" }

// read takes args apart, false when the grammar does not hold them all.
func (g grammar) read(args []word) (said, bool) {
	r := reading{grammar: g, rest: args, given: map[string]string{}}
	for len(r.rest) > 0 {
		if !r.next() {
			return said{}, false
		}
	}
	if g.most != many && (len(r.operands) > g.most || r.wild) {
		return said{}, false
	}
	return r.said, true
}

type reading struct {
	grammar
	said
	rest []word
	// ended is set after --, and wild once a wildcard was an operand.
	ended, wild bool
}

func (r *reading) next() bool {
	w := r.rest[0]
	r.rest = r.rest[1:]
	if w.glob >= 0 {
		r.wild = true
		r.operands = append(r.operands, w)
		return !r.fixed && (r.ended || r.still || w.glob > 0 && !dashed(w.text))
	}
	switch {
	case r.literal || r.ended || !dashed(w.text):
		r.operands = append(r.operands, w)
		return true
	case w.text == "--":
		r.ended = true
		return r.style != expression
	case isNumber(w.text[1:]):
		_, ok := r.flags[digits]
		return ok
	case r.style == expression || strings.HasPrefix(w.text, "--"):
		name, given, has := strings.Cut(w.text, "=")
		return r.flag(name, given, has)
	}
	return r.letters(w.text[1:])
}

func (r *reading) letters(cluster string) bool {
	for i := range len(cluster) {
		kind, ok := r.flags["-"+cluster[i:i+1]]
		switch {
		case !ok:
			return false
		case kind == alone:
			r.given["-"+cluster[i:i+1]] = ""
			continue
		case r.style == separate && len(cluster) > 1:
			return false
		}
		return r.flag("-"+cluster[i:i+1], cluster[i+1:], i+1 < len(cluster))
	}
	return true
}

// flag takes the flag name, whose value is given when has is set and else the
// next word.
func (r *reading) flag(name, given string, has bool) bool {
	kind, ok := r.flags[name]
	if !ok {
		return false
	}
	r.given[name] = given
	switch kind {
	case alone:
		return !has
	case attached:
		r.values = append(r.values, given)
		return !vast.MatchString(given)
	}
	if !has {
		if len(r.rest) == 0 || r.rest[0].glob >= 0 {
			return false
		}
		given = r.rest[0].text
		r.given[name] = given
		r.rest = r.rest[1:]
		if dashed(given) && (given[1] < '0' || given[1] > '9') {
			return false
		}
	}
	if vast.MatchString(given) {
		return false
	}
	r.values = append(r.values, given)
	if kind == file {
		r.reads = append(r.reads, given)
	}
	return true
}
