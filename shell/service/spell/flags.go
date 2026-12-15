package spell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// flag is one affix or word flag; 0 is no flag.
type flag uint32

// flagSet is a word's or a rule's flags, sorted.
type flagSet []flag

// has reports whether s holds f; never for the 0 of an unset flag.
func (s flagSet) has(f flag) bool {
	if f == 0 {
		return false
	}
	_, ok := slices.BinarySearch(s, f)
	return ok
}

// hasAll reports whether s holds every flag of fs.
func (s flagSet) hasAll(fs []flag) bool {
	for _, f := range fs {
		if !s.has(f) {
			return false
		}
	}
	return true
}

// flagType is how the affix file writes flags (FLAG).
type flagType uint8

// The flag types.
const (
	// flagChar is one character a flag, the default.
	flagChar flagType = iota
	// flagLong is two characters a flag.
	flagLong
	// flagNum is decimal numbers, separated by commas.
	flagNum
	// flagUTF8 is one Unicode character a flag.
	flagUTF8
)

// maxNumFlag is the largest decimal flag.
const maxNumFlag = 65000

// parseFlagType reads FLAG's value.
func parseFlagType(s string) (flagType, error) {
	switch s {
	case "long":
		return flagLong, nil
	case "num":
		return flagNum, nil
	case "UTF-8":
		return flagUTF8, nil
	}
	return 0, fmt.Errorf("FLAG %q: want long, num or UTF-8", s)
}

// flagReader reads flag fields: the flag type, the AF aliases a field
// may name instead, and the sets read so far, shared by every word and
// rule with the same field.
type flagReader struct {
	typ      flagType
	aliases  []flagSet
	interned map[string]flagSet
}

// newFlagReader reads flags of the default type.
func newFlagReader() *flagReader { return &flagReader{interned: map[string]flagSet{}} }

// one reads a field naming a single flag, as FORBIDDENWORD's and an
// affix class's do.
func (r *flagReader) one(field string) (flag, error) {
	fs, err := r.parse(field)
	if err != nil {
		return 0, err
	}
	if len(fs) != 1 {
		return 0, fmt.Errorf("flag %q: want one flag, it holds %d", field, len(fs))
	}
	return fs[0], nil
}

// set reads a word's or a rule's flag field: an AF alias's number when
// the affix file has aliases, else the flags themselves.
func (r *flagReader) set(field string) (flagSet, error) {
	if fs, ok := r.interned[field]; ok {
		return fs, nil
	}
	var fs flagSet
	if len(r.aliases) > 0 {
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 || n > len(r.aliases) {
			return nil, fmt.Errorf("flag alias %q: want 1 to %d", field, len(r.aliases))
		}
		fs = r.aliases[n-1]
	} else {
		parsed, err := r.parse(field)
		if err != nil {
			return nil, err
		}
		fs = parsed
	}
	r.interned[field] = fs
	return fs, nil
}

// parse reads field as flags of the reader's type, sorted, each once.
func (r *flagReader) parse(field string) (flagSet, error) {
	if field == "" || !utf8.ValidString(field) {
		return nil, fmt.Errorf("flags %q: empty or not text", field)
	}
	var out flagSet
	switch r.typ {
	case flagChar, flagUTF8:
		for _, c := range field {
			out = append(out, flag(c)) //nolint:gosec // a rune of valid UTF-8 is never negative
		}
	case flagLong:
		runes := []rune(field)
		if len(runes)%2 != 0 {
			return nil, fmt.Errorf("long flags %q: an odd number of characters", field)
		}
		for i := 0; i < len(runes); i += 2 {
			if runes[i] > 0xffff || runes[i+1] > 0xffff {
				return nil, fmt.Errorf("long flags %q: a character past U+FFFF", field)
			}
			out = append(out, flag(runes[i])<<16|flag(runes[i+1]))
		}
	case flagNum:
		for part := range strings.SplitSeq(field, ",") {
			n, err := strconv.Atoi(part)
			if err != nil || n < 1 || n > maxNumFlag {
				return nil, fmt.Errorf("numeric flags %q: %q is not 1 to %d", field, part, maxNumFlag)
			}
			out = append(out, flag(n))
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
