package launchermatch

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// FuzzyQuery is typed text compiled for searching: each word a fuzzy
// atom taken literally, none of rofi's or fzf's syntax, so a query like
// "what's" or "!important" means those characters. It is case-sensitive
// only when the text has an uppercase letter, and folds accents. Set
// reuses its memory, so compiling per keystroke allocates nothing once
// warm; a query belongs to one goroutine.
type FuzzyQuery struct {
	atoms []atom
	// hay is the text the positions were last asked of, and beside the one
	// beside it.
	hay, beside []rune
}

// NewFuzzyQuery compiles text.
func NewFuzzyQuery(text string) *FuzzyQuery {
	q := &FuzzyQuery{}
	q.Set(text)
	return q
}

// Set recompiles the query for text, over the memory it already has.
func (q *FuzzyQuery) Set(text string) {
	folding := caseFolding{ignoreCase: !hasUpper(text), normalize: true}
	n := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		end := i + size
		for end < len(text) {
			r, size := utf8.DecodeRuneInString(text[end:])
			if unicode.IsSpace(r) {
				break
			}
			end += size
		}
		if n == cap(q.atoms) {
			q.atoms = append(q.atoms[:n], atom{})
		}
		q.atoms = q.atoms[:n+1]
		// A shorter query keeps the words past its end, memory and all, for
		// the next longer one.
		if q.atoms[n].cfg.scratch == nil {
			q.atoms[n] = atom{kind: atomFuzzy, cfg: matchConfig{scratch: &matchScratch{}}}
		}
		q.atoms[n].setLiteral(text[i:end], folding)
		n++
		i = end
	}
	q.atoms = q.atoms[:n]
}

func hasUpper(text string) bool {
	for _, r := range text {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// setLiteral makes the atom match word's characters, over its memory.
func (a *atom) setLiteral(word string, f caseFolding) {
	a.cfg.caseFolding = f
	a.needle = AppendHaystack(a.needle[:0], word)
	for i, c := range a.needle {
		if f.ignoreCase {
			c = unicode.ToLower(c)
			a.needle[i] = c
		}
		if c >= 0x80 && normalizeRune(c) != c {
			a.cfg.normalize = false
		}
	}
}

// Empty reports a query with no words.
func (q *FuzzyQuery) Empty() bool { return len(q.atoms) == 0 }

// Work is how many characters and matrix cells Score has examined so far,
// which no clock or load changes.
func (q *FuzzyQuery) Work() uint64 {
	var total uint64
	for _, a := range q.atoms[:cap(q.atoms)] {
		if a.cfg.scratch != nil {
			total += a.cfg.scratch.work
		}
	}
	return total
}

// Score is hay's match quality, false when any word does not match.
func (q *FuzzyQuery) Score(hay []rune) (int, bool) { return patternScore(q.atoms, hay) }

// Fit is how a word lies in the text beside a title.
type Fit uint8

const (
	// FitWhole is in one piece: in prose, letters far apart say nothing.
	FitWhole Fit = iota
	// FitFolder is the folder of the file that the title names: letter by letter
	// as in a title, or some letters from the start of one of its folders and
	// then some from the start of the title, a path typed in short.
	FitFolder
)

// Place is where the words of a query were found, the best first.
type Place uint8

const (
	// InTitle is all of them in the title.
	InTitle Place = iota
	// Beside is one that is only in the text beside it.
	Beside
	// Across is one that begins in the folder and goes on in the title.
	Across
)

// ScoreBeside is the match quality of title beside other, the texts that go
// with it: a word matches title as Score has it, else other as fit has it. It is
// false when any word matches neither, and place is that of the word found worst.
func (q *FuzzyQuery) ScoreBeside(title, other []rune, fit Fit) (score int, place Place, ok bool) {
	for i := range q.atoms {
		a := &q.atoms[i]
		s, found := a.cfg.fuzzyMatch(title, a.needle)
		if !found {
			var at Place
			if s, at, found = a.matchBeside(title, other, fit); !found {
				return 0, InTitle, false
			}
			place = max(place, at)
		}
		score += s
	}
	return score, place, true
}

func (a *atom) matchBeside(title, other []rune, fit Fit) (score int, place Place, ok bool) {
	if fit == FitWhole {
		score, ok = a.cfg.substringMatch(other, a.needle)
		return score, Beside, ok
	}
	if score, ok = a.cfg.fuzzyMatch(other, a.needle); ok {
		return score, Beside, true
	}
	p, found := a.path(title, other)
	if !found {
		return 0, Beside, false
	}
	folder, _ := a.cfg.fuzzyMatch(other[p.from:], p.folder)
	name, _ := a.cfg.fuzzyMatch(title, p.name)
	return folder + name, Across, true
}

// pathSeparator is between the folders of a path.
const pathSeparator = '/'

// typedPath is a word that is a path in short: folder are its letters in the
// folder from index from on, and name those in the name.
type typedPath struct {
	from         int
	folder, name []rune
}

// path takes the word apart into as few letters of the folder as there can be
// and the rest from the first letter of name on.
func (a *atom) path(name, folder []rune) (typedPath, bool) {
	if len(name) == 0 {
		return typedPath{}, false
	}
	for typed := 1; typed < len(a.needle); typed++ {
		rest := a.needle[typed:]
		if a.cfg.norm(name[0]) != rest[0] || !a.cfg.subsequence(name, rest) {
			continue
		}
		if from := a.lastFolderWith(folder, typed); from >= 0 {
			letters := a.needle[:typed]
			if letters[typed-1] == pathSeparator {
				letters = letters[:typed-1]
			}
			return typedPath{from: from, folder: letters, name: rest}, true
		}
	}
	return typedPath{}, false
}

// lastFolderWith is where the last of the folders in path begins from whose
// first letter on the first typed letters of the word follow each other, -1 for
// none. A separator ends path.
func (a *atom) lastFolderWith(path []rune, typed int) int {
	for i := range slices.Backward(path) {
		if startsFolder(path, i) && a.typedFrom(path, i) >= typed {
			return i
		}
	}
	return -1
}

func startsFolder(path []rune, i int) bool {
	return path[i] != pathSeparator && (i == 0 || path[i-1] == pathSeparator)
}

// typedFrom is how many of the first letters of the word follow each other in
// path, which a separator ends, from the one at start on.
func (a *atom) typedFrom(path []rune, start int) int {
	if a.cfg.norm(path[start]) != a.needle[0] {
		return 0
	}
	typed := 1
	for _, c := range path[start+1:] {
		if typed < len(a.needle) && a.cfg.norm(c) == a.needle[typed] {
			typed++
		}
	}
	if typed < len(a.needle) && a.needle[typed] == pathSeparator {
		typed++
	}
	return typed
}

// AppendBeside appends to dst the positions in other, counted in grapheme
// clusters, of the words that only it has beside title, ascending and distinct.
func (q *FuzzyQuery) AppendBeside(dst []int, title, other string, fit Fit) []int {
	q.hay = AppendHaystack(q.hay[:0], title)
	q.beside = AppendHaystack(q.beside[:0], other)
	start := len(dst)
	for i := range q.atoms {
		a := &q.atoms[i]
		if _, found := a.cfg.fuzzyMatch(q.hay, a.needle); found {
			continue
		}
		if fit == FitFolder {
			dst = a.appendInFolder(dst, q.hay, q.beside)
			continue
		}
		if at := a.cfg.substringAt(q.beside, a.needle); at >= 0 {
			for j := range a.needle {
				dst = append(dst, at+j)
			}
		}
	}
	slices.Sort(dst[start:])
	return dst[:start+len(slices.Compact(dst[start:]))]
}

// appendInFolder appends the positions of the word in folder.
func (a *atom) appendInFolder(dst []int, name, folder []rune) []int {
	if whole := a.appendPositions(dst, folder); len(whole) > len(dst) {
		return whole
	}
	p, found := a.path(name, folder)
	if !found {
		return dst
	}
	return a.part(p.folder).tighten(dst, folder, p.from)
}

// part is the word of only some of its letters.
func (a *atom) part(letters []rune) *atom { return &atom{kind: a.kind, cfg: a.cfg, needle: letters} }

// AppendTitle is AppendTextPositions in title, which other goes with as fit has
// it.
func (q *FuzzyQuery) AppendTitle(dst []int, title, other string, fit Fit) []int {
	if fit != FitFolder {
		return q.AppendTextPositions(dst, title)
	}
	q.hay = AppendHaystack(q.hay[:0], title)
	q.beside = AppendHaystack(q.beside[:0], other)
	start := len(dst)
	for i := range q.atoms {
		a := &q.atoms[i]
		was := len(dst)
		if dst = a.appendPositions(dst, q.hay); len(dst) > was || a.subsequence(q.beside) {
			continue
		}
		if p, found := a.path(q.hay, q.beside); found {
			dst = a.part(p.name).tighten(dst, q.hay, 0)
		}
	}
	slices.Sort(dst[start:])
	return dst[:start+len(slices.Compact(dst[start:]))]
}

func (a *atom) subsequence(hay []rune) bool { return a.cfg.subsequence(hay, a.needle) }

// subsequence reports whether the letters of needle follow each other in hay.
func (cfg matchConfig) subsequence(hay, needle []rune) bool {
	n := 0
	for _, c := range hay {
		if n < len(needle) && cfg.norm(c) == needle[n] {
			n++
		}
	}
	return n == len(needle)
}

// AppendUnseen appends to dst the words of keywords that a word of the query is
// in, for each that neither title nor any of others has.
func (q *FuzzyQuery) AppendUnseen(dst []string, keywords, title string, others ...string) []string {
	q.hay = AppendHaystack(q.hay[:0], title)
	start := len(dst)
	for i := range q.atoms {
		a := &q.atoms[i]
		if _, found := a.cfg.fuzzyMatch(q.hay, a.needle); found || slices.ContainsFunc(others, func(text string) bool { return q.holds(a, text) }) {
			continue
		}
		for word := range strings.FieldsSeq(keywords) {
			if q.holds(a, word) {
				if !slices.Contains(dst[start:], word) {
					dst = append(dst, word)
				}
				break
			}
		}
	}
	return dst
}

// holds reports whether text has a in one piece.
func (q *FuzzyQuery) holds(a *atom, text string) bool {
	q.beside = AppendHaystack(q.beside[:0], text)
	return a.cfg.substringAt(q.beside, a.needle) >= 0
}

// AppendNeeds appends to dst, for each word of the query, how many of its last
// letters a title in folder must hold, in order, to match it with FitFolder: 0
// for a word that folder matches alone. Misses tells by them which titles are not
// worth scoring.
func (q *FuzzyQuery) AppendNeeds(dst []int, folder []rune) []int {
	for i := range q.atoms {
		a := &q.atoms[i]
		if a.subsequence(folder) {
			dst = append(dst, 0)
			continue
		}
		typed := 0
		for at := range folder {
			if startsFolder(folder, at) {
				typed = max(typed, a.typedFrom(folder, at))
			}
		}
		dst = append(dst, len(a.needle)-typed)
	}
	return dst
}

// Misses reports that no haystack of parts, one after the other with a
// space between, matches the query, or for the needs that AppendNeeds gave of a
// folder, that no title of parts in it does. It reads the parts' bytes alone, so a
// search passes over most of a long list without preparing it; false for parts
// that are not ASCII, which only Score can tell.
func (q *FuzzyQuery) Misses(needs []int, parts ...string) bool {
	for i := range q.atoms {
		a := &q.atoms[i]
		need := a.needle
		if needs != nil {
			need = need[len(need)-needs[i]:]
		}
		for _, part := range parts {
			for j := 0; j < len(part) && len(need) > 0; j++ {
				c := rune(part[j])
				if c >= utf8.RuneSelf {
					return false
				}
				if a.cfg.norm(c) == need[0] {
					need = need[1:]
				}
			}
		}
		if len(need) > 0 {
			return true
		}
	}
	return false
}

// AppendTextPositions is AppendPositions in text, counted in grapheme
// clusters.
func (q *FuzzyQuery) AppendTextPositions(dst []int, text string) []int {
	q.hay = AppendHaystack(q.hay[:0], text)
	return q.AppendPositions(dst, q.hay)
}

// AppendPositions appends to dst the indices into hay of the characters
// to highlight, ascending and distinct: each word's match, preferring
// one that starts at a word boundary, then tightened from its end, as a
// person reading the row would pick them. Words that do not match add
// nothing.
func (q *FuzzyQuery) AppendPositions(dst []int, hay []rune) []int {
	start := len(dst)
	for i := range q.atoms {
		dst = q.atoms[i].appendPositions(dst, hay)
	}
	slices.Sort(dst[start:])
	return dst[:start+len(slices.Compact(dst[start:]))]
}

// appendPositions aligns one atom against hay.
func (a *atom) appendPositions(dst []int, hay []rune) []int {
	if len(a.needle) == 0 {
		return dst
	}
	first := -1
	for i := range hay {
		if a.cfg.norm(hay[i]) != a.needle[0] {
			continue
		}
		if a.subsequenceFrom(hay, i) < 0 {
			// Later starts have even less left to match in.
			break
		}
		if first < 0 {
			first = i
		}
		if bonusFor(prevClass(hay, i), classOf(hay[i])) >= bonusBoundary {
			return a.tighten(dst, hay, i)
		}
	}
	if first < 0 {
		return dst
	}
	return a.tighten(dst, hay, first)
}

// subsequenceFrom is the index just past the needle's greedy match of
// hay from start, -1 when it does not fit.
func (a *atom) subsequenceFrom(hay []rune, start int) int {
	n := 0
	for i := start; i < len(hay); i++ {
		if a.cfg.norm(hay[i]) == a.needle[n] {
			n++
			if n == len(a.needle) {
				return i + 1
			}
		}
	}
	return -1
}

// tighten walks back from the greedy match's end so the characters sit
// as close together as they can.
func (a *atom) tighten(dst []int, hay []rune, start int) []int {
	end := a.subsequenceFrom(hay, start)
	at := len(dst)
	dst = slices.Grow(dst, len(a.needle))[:at+len(a.needle)]
	n := len(a.needle) - 1
	for i := end - 1; i >= start && n >= 0; i-- {
		if a.cfg.norm(hay[i]) == a.needle[n] {
			dst[at+n] = i
			n--
		}
	}
	return dst
}

// AppendHaystack appends text as the matcher reads it to dst: one rune
// per grapheme cluster, its positions counting clusters.
func AppendHaystack(dst []rune, text string) []rune {
	i := 0
	for i < len(text) && text[i] < utf8.RuneSelf {
		i++
	}
	if i == len(text) {
		dst = slices.Grow(dst, len(text))
		for k := range len(text) {
			dst = append(dst, rune(text[k]))
		}
		return dst
	}
	state := -1
	for len(text) > 0 {
		var cluster string
		cluster, text, _, state = uniseg.FirstGraphemeClusterInString(text, state)
		r, _ := utf8.DecodeRuneInString(cluster)
		dst = append(dst, r)
	}
	return dst
}

// Haystack is AppendHaystack over fresh memory.
func Haystack(text string) []rune { return AppendHaystack(nil, text) }
