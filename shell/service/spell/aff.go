package spell

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxLineBytes bounds one line of either file.
const maxLineBytes = 64 << 10

// maxTableRows bounds a table header's count (REP, AF, an affix class).
const maxTableRows = 1 << 20

// replacement is one REP rule: what is replaced, by what (a space
// where the file wrote `_`), and whether it must start or end the word.
type replacement struct {
	what, with string
	start, end bool
}

// table is a run of lines a header announced: what reads each, and how
// many are left.
type table struct {
	name string
	left int
	row  func(fields []string) error
}

// affReader reads an affix file into a dictionary, one line at a time.
type affReader struct {
	d     *Dictionary
	flags *flagReader
	open  *table
}

// readAff reads the affix file's text into d, returning how its flags
// are read, which the dictionary file's flags are read by too. FLAG
// applies to the whole file wherever it stands, as Hunspell reads it.
func (d *Dictionary) readAff(text string) (*flagReader, error) {
	r := &affReader{d: d, flags: newFlagReader()}
	if v, ok := firstValue(text, "FLAG"); ok {
		typ, err := parseFlagType(v)
		if err != nil {
			return nil, fmt.Errorf("the affix file: %w", err)
		}
		r.flags.typ = typ
	}
	n := 0
	for line := range strings.Lines(text) {
		n++
		if len(line) > maxLineBytes {
			return nil, fmt.Errorf("the affix file, line %d: longer than %d bytes", n, maxLineBytes)
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if err := r.line(fields); err != nil {
			return nil, fmt.Errorf("the affix file, line %d: %w", n, err)
		}
	}
	if r.open != nil && r.open.left > 0 {
		return nil, fmt.Errorf("the affix file: %s announced %d more lines than it has", r.open.name, r.open.left)
	}
	return r.flags, nil
}

// line reads one line's fields: a row of the open table, or a
// directive.
func (r *affReader) line(fields []string) error {
	if t := r.open; t != nil && t.left > 0 && fields[0] == t.name {
		t.left--
		return t.row(fields)
	}
	if r.open != nil && r.open.left > 0 {
		return fmt.Errorf("%s announced %d more lines, found %s", r.open.name, r.open.left, fields[0])
	}
	r.open = nil
	switch fields[0] {
	case "AF":
		return r.header(fields, func(row []string) error {
			if len(row) < 2 {
				return errors.New("AF without flags")
			}
			fs, err := r.flags.parse(row[1])
			if err != nil {
				return err
			}
			r.flags.aliases = append(r.flags.aliases, fs)
			return nil
		})
	case "REP":
		return r.header(fields, r.replacement)
	case "PFX", "SFX":
		return r.affixClass(fields)
	case "TRY":
		return r.arg(fields, func(v string) error { r.d.try = []rune(v); return nil })
	case "KEY":
		return r.arg(fields, func(v string) error { r.d.key = strings.Split(v, "|"); return nil })
	case "IGNORE":
		return r.arg(fields, func(v string) error { r.d.ignore = v; return nil })
	case "NOSPLITSUGS":
		r.d.noSplit = true
	case "FORBIDDENWORD":
		return r.special(fields, &r.d.special.forbidden)
	case "NEEDAFFIX", "PSEUDOROOT":
		return r.special(fields, &r.d.special.needAffix)
	case "ONLYINCOMPOUND":
		return r.special(fields, &r.d.special.onlyInCompound)
	case "KEEPCASE":
		return r.special(fields, &r.d.special.keepCase)
	case "NOSUGGEST":
		return r.special(fields, &r.d.special.noSuggest)
	}
	return nil
}

// arg hands a one-argument directive's argument to set.
func (*affReader) arg(fields []string, set func(string) error) error {
	if len(fields) < 2 {
		return fmt.Errorf("%s without its value", fields[0])
	}
	return set(fields[1])
}

// special reads a directive naming the flag that has a meaning.
func (r *affReader) special(fields []string, dst *flag) error {
	return r.arg(fields, func(v string) error {
		f, err := r.flags.one(v)
		if err != nil {
			return fmt.Errorf("%s: %w", fields[0], err)
		}
		*dst = f
		return nil
	})
}

// header opens the table a `NAME count` line announces.
func (r *affReader) header(fields []string, row func([]string) error) error {
	if len(fields) < 2 {
		return fmt.Errorf("%s without its count", fields[0])
	}
	n, err := tableCount(fields[0], fields[1])
	if err != nil {
		return err
	}
	r.open = &table{name: fields[0], left: n, row: row}
	return nil
}

// tableCount reads a table header's count.
func tableCount(name, s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > maxTableRows {
		return 0, fmt.Errorf("%s count %q: want 0 to %d", name, s, maxTableRows)
	}
	return n, nil
}

// replacement reads a REP row.
func (r *affReader) replacement(fields []string) error {
	if len(fields) < 3 {
		return fmt.Errorf("REP %v: want what and its replacement", fields[1:])
	}
	what, with := fields[1], strings.ReplaceAll(fields[2], "_", " ")
	rep := replacement{with: with}
	what, rep.start = strings.CutPrefix(what, "^")
	what, rep.end = strings.CutSuffix(what, "$")
	if what == "" {
		return fmt.Errorf("REP %q: nothing to replace", fields[1])
	}
	rep.what = what
	r.d.rep = append(r.d.rep, rep)
	return nil
}

// affixClass reads a PFX or SFX class header and opens its rules.
func (r *affReader) affixClass(fields []string) error {
	kind := fields[0]
	if len(fields) < 4 {
		return fmt.Errorf("%s header %v: want a flag, Y or N, and a count", kind, fields[1:])
	}
	f, err := r.flags.one(fields[1])
	if err != nil {
		return fmt.Errorf("%s header: %w", kind, err)
	}
	var cross bool
	switch fields[2] {
	case "Y":
		cross = true
	case "N":
	default:
		return fmt.Errorf("%s header %v: cross product %q is neither Y nor N", kind, fields[1:], fields[2])
	}
	n, err := tableCount(kind, fields[3])
	if err != nil {
		return err
	}
	rules := r.d.suffixes
	if kind == "PFX" {
		rules = r.d.prefixes
	}
	r.open = &table{name: kind, left: n, row: func(row []string) error {
		a, err := r.affixRule(row, f, cross)
		if err != nil {
			return err
		}
		rules[a.add] = append(rules[a.add], a)
		return nil
	}}
	return nil
}

// affixRule reads one rule of the class flagged f.
func (r *affReader) affixRule(fields []string, f flag, cross bool) (*affix, error) {
	kind := fields[0]
	if len(fields) < 4 {
		return nil, fmt.Errorf("%s rule %v: want a flag, a strip and an affix", kind, fields[1:])
	}
	if got, err := r.flags.one(fields[1]); err != nil || got != f {
		return nil, fmt.Errorf("%s rule %v: under another class's header", kind, fields[1:])
	}
	a := &affix{flag: f, cross: cross, strip: zero(fields[2])}
	add, cont, hasCont := strings.Cut(fields[3], "/")
	a.add = r.d.stripIgnored(zero(add))
	a.strip = r.d.stripIgnored(a.strip)
	if hasCont {
		fs, err := r.flags.set(cont)
		if err != nil {
			return nil, fmt.Errorf("%s rule %v: %w", kind, fields[1:], err)
		}
		a.cont = fs
	}
	cond := "."
	if len(fields) >= 5 {
		cond = fields[4]
	}
	c, err := parseCondition(cond)
	if err != nil {
		return nil, fmt.Errorf("%s rule %v: %w", kind, fields[1:], err)
	}
	a.cond = c
	return a, nil
}

// zero is s, or "" for the 0 that writes nothing.
func zero(s string) string {
	if s == "0" {
		return ""
	}
	return s
}
