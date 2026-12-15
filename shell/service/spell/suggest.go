package spell

import (
	"strings"
	"unicode"
)

// maxSuggestRunes bounds the word Suggest corrects: past it, no
// suggestion is sought.
const maxSuggestRunes = 64

// maxCandidates bounds the candidates one Suggest checks.
const maxCandidates = 20000

// Suggest is at most limit corrections of word, best first, in the
// word's capitalisation: REP replacements, then two neighbouring
// characters swapped, a KEY neighbour typed for a character, a
// character too many, a TRY character missing, a character that is
// another TRY character, and two words run together. A correct word,
// an empty one and one past maxSuggestRunes characters have none.
func (d *Dictionary) Suggest(word string, limit int) []string {
	w := d.normalize(word)
	if limit <= 0 || w == "" || len([]rune(w)) > maxSuggestRunes || d.checkCased(w, anyRoot) {
		return nil
	}
	s := &suggester{d: d, limit: limit, pattern: caseOf(w), tested: map[string]bool{w: true}, kept: map[string]bool{}}
	bases := []string{w}
	if s.pattern == initialCap || s.pattern == allCaps {
		bases = append(bases, strings.ToLower(w))
	}
	for _, gen := range []func(string, func(string) bool){d.replaced, swapped, d.keyed, deleted, d.inserted, d.retyped, d.split} {
		for _, base := range bases {
			gen(base, s.try)
			if s.done() {
				return s.out
			}
		}
	}
	return s.out
}

// suggester collects the corrections of one word.
type suggester struct {
	d       *Dictionary
	limit   int
	pattern casing
	// tested are the candidates checked, kept the corrections offered.
	tested, kept map[string]bool
	tried        int
	out          []string
}

// done reports enough corrections, or enough candidates checked.
func (s *suggester) done() bool { return len(s.out) >= s.limit || s.tried >= maxCandidates }

// try checks candidate c and keeps it, in the word's capitalisation
// where that is a word too; it reports whether to go on.
func (s *suggester) try(c string) bool {
	if s.done() {
		return false
	}
	if s.tested[c] {
		return true
	}
	s.tested[c] = true
	s.tried++
	if !s.correct(c) {
		return true
	}
	out := c
	if cased := s.cased(c); cased != c && s.correct(cased) {
		out = cased
	}
	if !s.kept[out] {
		s.kept[out] = true
		s.out = append(s.out, out)
	}
	return !s.done()
}

// correct reports c, one word or two, spelled right by roots that may
// be suggested.
func (s *suggester) correct(c string) bool {
	suggestable := func(fs flagSet) bool { return !fs.has(s.d.special.noSuggest) }
	for part := range strings.SplitSeq(c, " ") {
		if !s.d.checkCased(part, suggestable) {
			return false
		}
	}
	return true
}

// cased is c in the word's capitalisation.
func (s *suggester) cased(c string) string {
	switch s.pattern {
	case initialCap:
		return capitalize(c)
	case allCaps:
		return strings.ToUpper(c)
	}
	return c
}

// replaced offers w with each REP rule applied where it may be.
func (d *Dictionary) replaced(w string, try func(string) bool) {
	for _, rep := range d.rep {
		for i := 0; i <= len(w)-len(rep.what); i++ {
			if !strings.HasPrefix(w[i:], rep.what) || (rep.start && i > 0) || (rep.end && i+len(rep.what) != len(w)) {
				continue
			}
			if !try(w[:i] + rep.with + w[i+len(rep.what):]) {
				return
			}
		}
	}
}

// swapped offers w with each two neighbouring characters swapped.
func swapped(w string, try func(string) bool) {
	r := []rune(w)
	for i := 0; i+1 < len(r); i++ {
		if r[i] == r[i+1] {
			continue
		}
		r[i], r[i+1] = r[i+1], r[i]
		ok := try(string(r))
		r[i], r[i+1] = r[i+1], r[i]
		if !ok {
			return
		}
	}
}

// keyed offers w with each character typed as its capital or as a KEY
// neighbour.
func (d *Dictionary) keyed(w string, try func(string) bool) {
	r := []rune(w)
	for i, c := range r {
		for _, n := range d.neighbours(c) {
			r[i] = n
			ok := try(string(r))
			r[i] = c
			if !ok {
				return
			}
		}
	}
}

// neighbours are c's capital and the characters beside it on the KEY
// rows.
func (d *Dictionary) neighbours(c rune) []rune {
	var out []rune
	if u := unicode.ToUpper(c); u != c {
		out = append(out, u)
	}
	for _, row := range d.key {
		keys := []rune(row)
		for k, key := range keys {
			if key != c {
				continue
			}
			if k > 0 {
				out = append(out, keys[k-1])
			}
			if k+1 < len(keys) {
				out = append(out, keys[k+1])
			}
		}
	}
	return out
}

// deleted offers w with each character left out.
func deleted(w string, try func(string) bool) {
	r := []rune(w)
	if len(r) < 2 {
		return
	}
	for i := range r {
		if !try(string(r[:i]) + string(r[i+1:])) {
			return
		}
	}
}

// inserted offers w with each TRY character put at each place.
func (d *Dictionary) inserted(w string, try func(string) bool) {
	r := []rune(w)
	for _, t := range d.try {
		for i := 0; i <= len(r); i++ {
			if !try(string(r[:i]) + string(t) + string(r[i:])) {
				return
			}
		}
	}
}

// retyped offers w with each character replaced by each TRY character.
func (d *Dictionary) retyped(w string, try func(string) bool) {
	r := []rune(w)
	for _, t := range d.try {
		for i, c := range r {
			if c == t {
				continue
			}
			r[i] = t
			ok := try(string(r))
			r[i] = c
			if !ok {
				return
			}
		}
	}
}

// split offers w as two words, unless NOSPLITSUGS.
func (d *Dictionary) split(w string, try func(string) bool) {
	if d.noSplit {
		return
	}
	r := []rune(w)
	for i := 1; i < len(r); i++ {
		if !try(string(r[:i]) + " " + string(r[i:])) {
			return
		}
	}
}
