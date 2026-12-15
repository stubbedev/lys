// Package spell checks words against installed Hunspell dictionaries and
// suggests corrections, the .aff and .dic files parsed in Go as
// hunspell(5) describes them: SET, FLAG, AF, TRY, REP, KEY, IGNORE,
// NOSUGGEST, NOSPLITSUGS, FORBIDDENWORD, NEEDAFFIX (PSEUDOROOT),
// ONLYINCOMPOUND, KEEPCASE, and prefixes and suffixes with their cross
// products, conditions and twofold suffix stripping. Compounding
// (COMPOUNDFLAG, COMPOUNDRULE and the rest), n-gram and phonetic
// suggestions, MAP, ICONV and OCONV are not read: their lines are
// skipped.
package spell

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// The bounds of what is read: a dictionary past them is refused rather
// than held in memory.
var (
	affMaxBytes int64 = 8 << 20
	dicMaxBytes int64 = 64 << 20
)

// Dictionary is one parsed Hunspell dictionary: its words and their
// flags, its affix rules, and what its suggestions draw on. It is read
// only once parsed, so safe from any goroutine.
type Dictionary struct {
	name  string
	words map[string][]flagSet
	// prefixes and suffixes are the affix rules by the text they add.
	prefixes, suffixes map[string][]*affix
	// continued are the suffix rules whose continuation classes name
	// another suffix, by the text they add: the inner level of twofold
	// suffix stripping.
	continued map[string][]*affix
	special   specialFlags
	ignore    string
	try       []rune
	rep       []replacement
	key       []string
	// noSplit is NOSPLITSUGS: no suggestion of two words.
	noSplit bool
}

// specialFlags are the flags the affix file gives a meaning, 0 where it
// gives none.
type specialFlags struct {
	forbidden, needAffix, onlyInCompound, keepCase, noSuggest flag
}

// Open reads the dictionary d names.
func Open(d Installed) (*Dictionary, error) {
	aff, err := readFile(d.Aff, affMaxBytes)
	if err != nil {
		return nil, err
	}
	dic, err := readFile(d.Dic, dicMaxBytes)
	if err != nil {
		return nil, err
	}
	dict, err := parse(aff, dic)
	if err != nil {
		return nil, fmt.Errorf("spell: the %s dictionary (%s): %w", d.Name, d.Dic, err)
	}
	dict.name = d.Name
	return dict, nil
}

// Parse reads a dictionary from its affix file and its word list.
func Parse(aff, dic io.Reader) (*Dictionary, error) {
	affBytes, err := readCapped(aff, affMaxBytes, "the affix file")
	if err != nil {
		return nil, err
	}
	dicBytes, err := readCapped(dic, dicMaxBytes, "the dictionary file")
	if err != nil {
		return nil, err
	}
	d, err := parse(affBytes, dicBytes)
	if err != nil {
		return nil, fmt.Errorf("spell: %w", err)
	}
	return d, nil
}

// parse decodes aff and dic from the affix file's SET and reads both.
func parse(aff, dic []byte) (*Dictionary, error) {
	decode, err := decoderOf(aff)
	if err != nil {
		return nil, err
	}
	affText, err := decode(aff)
	if err != nil {
		return nil, fmt.Errorf("the affix file: %w", err)
	}
	d := &Dictionary{prefixes: map[string][]*affix{}, suffixes: map[string][]*affix{}, continued: map[string][]*affix{}}
	flags, err := d.readAff(affText)
	if err != nil {
		return nil, err
	}
	dicText, err := decode(dic)
	if err != nil {
		return nil, fmt.Errorf("the dictionary file: %w", err)
	}
	if err := d.readDic(dicText, flags); err != nil {
		return nil, err
	}
	d.indexContinued()
	return d, nil
}

// readFile reads path, refusing it past limit bytes.
func readFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a dictionary List found, or one the caller names
	if err != nil {
		return nil, fmt.Errorf("spell: %w", err)
	}
	defer f.Close()
	b, err := readCapped(f, limit, path)
	if err != nil {
		return nil, fmt.Errorf("spell: %w", err)
	}
	return b, nil
}

// readCapped reads r whole, what naming it, refusing it past limit
// bytes.
func readCapped(r io.Reader, limit int64, what string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", what, limit)
	}
	return b, nil
}

// Name is the dictionary's name, its file stem ("en_US"); "" for one
// Parse read.
func (d *Dictionary) Name() string { return d.name }

// accepts is what a root word's flags must allow beyond the rules every
// check applies.
type accepts func(flagSet) bool

// anyRoot accepts every root.
func anyRoot(flagSet) bool { return true }

// Check reports whether word is spelled right: a word of the dictionary,
// one its affixes form, or one of those capitalised or in capitals, as
// Hunspell reads them.
func (d *Dictionary) Check(word string) bool {
	return d.checkCased(d.normalize(word), anyRoot)
}

// normalize is word trimmed, the IGNORE characters taken out.
func (d *Dictionary) normalize(word string) string {
	return d.stripIgnored(strings.TrimSpace(word))
}

// stripIgnored is s without the IGNORE characters.
func (d *Dictionary) stripIgnored(s string) string {
	if d.ignore == "" || !strings.ContainsAny(s, d.ignore) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(d.ignore, r) {
			return -1
		}
		return r
	}, s)
}

// checkCased checks w as written, then, for a capitalised word or one
// in capitals, the forms it may stand for, whose roots must not keep
// their case.
func (d *Dictionary) checkCased(w string, accept accepts) bool {
	if w == "" {
		return false
	}
	if d.check(w, accept) {
		return true
	}
	keeps := func(fs flagSet) bool { return !fs.has(d.special.keepCase) && accept(fs) }
	switch caseOf(w) {
	case initialCap:
		return d.check(strings.ToLower(w), keeps)
	case allCaps:
		lower := strings.ToLower(w)
		return d.check(capitalize(lower), keeps) || d.check(lower, keeps)
	}
	return false
}

// check reports whether w, exactly as written, is a word: a root the
// dictionary accepts alone, or one an affix rule, a twofold suffix or a
// prefix and suffix form, from a root accept allows. A form the
// dictionary forbids is no word however it is formed.
func (d *Dictionary) check(w string, accept accepts) bool {
	homonyms, ok := d.words[w]
	if ok {
		for _, fs := range homonyms {
			if fs.has(d.special.forbidden) {
				return false
			}
		}
		for _, fs := range homonyms {
			if d.standsAlone(fs) && accept(fs) {
				return true
			}
		}
	}
	return d.suffixed(w, accept) || d.prefixed(w, accept)
}

// standsAlone reports a root that is a word without an affix.
func (d *Dictionary) standsAlone(fs flagSet) bool {
	return !fs.has(d.special.needAffix) && !fs.has(d.special.onlyInCompound)
}

// rootOf reports a root of w carrying flag that is a word once affixed:
// neither forbidden nor only for compounds, and allowed by accept.
func (d *Dictionary) rootOf(root string, accept accepts, flags ...flag) bool {
	for _, fs := range d.words[root] {
		if fs.has(d.special.forbidden) || fs.has(d.special.onlyInCompound) || !accept(fs) {
			continue
		}
		if fs.hasAll(flags) {
			return true
		}
	}
	return false
}

// usable reports an affix rule that may end a word outside a compound.
func (d *Dictionary) usable(a *affix) bool {
	return !a.cont.has(d.special.onlyInCompound)
}

// last reports an affix rule that may be the last applied.
func (d *Dictionary) last(a *affix) bool {
	return d.usable(a) && !a.cont.has(d.special.needAffix)
}

// suffixed reports w formed by a suffix rule from a root, directly or
// over a second suffix whose continuation classes allow the first.
func (d *Dictionary) suffixed(w string, accept accepts) bool {
	for i := len(w); i >= 0; i-- {
		if !atRuneStart(w, i) {
			continue
		}
		for _, s := range d.suffixes[w[i:]] {
			root, ok := s.suffixRoot(w, i)
			if !ok || !d.usable(s) {
				continue
			}
			if d.last(s) && d.rootOf(root, accept, s.flag) {
				return true
			}
			if d.twofold(root, s, accept) {
				return true
			}
		}
	}
	return false
}

// twofold reports stem formed by an inner suffix rule whose continuation
// classes name outer, from a root.
func (d *Dictionary) twofold(stem string, outer *affix, accept accepts) bool {
	if len(d.continued) == 0 {
		return false
	}
	for j := len(stem); j >= 0; j-- {
		if !atRuneStart(stem, j) {
			continue
		}
		for _, inner := range d.continued[stem[j:]] {
			if !inner.cont.has(outer.flag) || !d.usable(inner) {
				continue
			}
			if root, ok := inner.suffixRoot(stem, j); ok && d.rootOf(root, accept, inner.flag) {
				return true
			}
		}
	}
	return false
}

// prefixed reports w formed by a prefix rule from a root, alone or with
// a suffix when both allow the cross product.
func (d *Dictionary) prefixed(w string, accept accepts) bool {
	for i := 0; i <= len(w); i++ {
		if !atRuneStart(w, i) {
			continue
		}
		for _, p := range d.prefixes[w[:i]] {
			stem, ok := p.prefixRoot(w, i)
			if !ok || !d.usable(p) {
				continue
			}
			if d.last(p) && d.rootOf(stem, accept, p.flag) {
				return true
			}
			if p.cross && d.crossed(stem, p, accept) {
				return true
			}
		}
	}
	return false
}

// crossed reports stem, w with prefix p taken off, formed by a suffix
// rule that allows the cross product from a root carrying both flags,
// p's condition met by that root.
func (d *Dictionary) crossed(stem string, p *affix, accept accepts) bool {
	for j := len(stem); j >= 0; j-- {
		if !atRuneStart(stem, j) {
			continue
		}
		for _, s := range d.suffixes[stem[j:]] {
			if !s.cross || !d.last(s) {
				continue
			}
			root, ok := s.suffixRoot(stem, j)
			if !ok || !p.cond.matchStart(root) {
				continue
			}
			if d.rootOf(root, accept, p.flag, s.flag) || (p.cont.has(s.flag) && d.rootOf(root, accept, p.flag)) {
				return true
			}
		}
	}
	return false
}

// indexContinued files the suffix rules with continuation classes that
// name a suffix under what they add.
func (d *Dictionary) indexContinued() {
	suffixFlags := map[flag]bool{}
	for _, rules := range d.suffixes {
		for _, s := range rules {
			suffixFlags[s.flag] = true
		}
	}
	for add, rules := range d.suffixes {
		for _, s := range rules {
			for _, f := range s.cont {
				if suffixFlags[f] {
					d.continued[add] = append(d.continued[add], s)
					break
				}
			}
		}
	}
}
