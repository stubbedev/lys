package diff

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

// alike is the least share of two lines' text that must be the same
// for the lines to be one line changed rather than two lines.
const alike = 0.4

// Words compares two lines word by word: the runes of each that the
// other has not, none where the lines have too little in common for the
// words to say more than that the line changed.
func Words(before, after string) (removed, added []Span, ok bool) {
	a, b := words(before), words(after)
	if similarity(a, b) < alike {
		return nil, nil, false
	}
	x, y := intern(a, b)
	for _, c := range changes(x, y) {
		removed = appendWords(removed, a, c.Old)
		added = appendWords(added, b, c.New)
	}
	return removed, added, true
}

// appendWords appends the runes of words[at] to spans, joined to the
// last where only space stands between.
func appendWords(spans []Span, words []string, at Span) []Span {
	if at.Empty() {
		return spans
	}
	from := runesIn(words[:at.From])
	s := Span{from, from + runesIn(words[at.From:at.To])}
	if n := len(spans); n > 0 && at.From > 0 && s.From-spans[n-1].To == utf8.RuneCountInString(words[at.From-1]) && blank(words[at.From-1]) {
		spans[n-1].To = s.To
		return spans
	}
	return append(spans, s)
}

func runesIn(words []string) int {
	n := 0
	for _, w := range words {
		n += utf8.RuneCountInString(w)
	}
	return n
}

func blank(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	return unicode.IsSpace(r)
}

// words cuts line into runs of letters, digits and underscores, runs of
// space, and every other rune by itself.
func words(line string) []string {
	const (
		word = iota
		space
		other
	)
	kindOf := func(r rune) int {
		switch {
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			return word
		case unicode.IsSpace(r):
			return space
		}
		return other
	}
	var out []string
	from, last := 0, other
	for i, r := range line {
		kind := kindOf(r)
		if i > 0 && (kind != last || kind == other) {
			out = append(out, line[from:i])
			from = i
		}
		last = kind
	}
	if from < len(line) {
		out = append(out, line[from:])
	}
	return out
}

// similarity is the share of the text of a and b, space aside, in words
// they both have, in whatever order: 1 for two lines of the same words.
func similarity(a, b []string) float64 {
	have := make(map[string]int, len(a))
	total, common := 0, 0
	for _, w := range a {
		if !blank(w) {
			have[w]++
			total += len(w)
		}
	}
	for _, w := range b {
		if blank(w) {
			continue
		}
		total += len(w)
		if have[w] > 0 {
			have[w]--
			common += 2 * len(w)
		}
	}
	if total == 0 {
		return 1
	}
	return float64(common) / float64(total)
}

// Pair is a line of the old text beside one of the new, or a line
// alone: Alone stands for the side with none.
type Pair struct{ Old, New int }

// Alone is the line of a Pair on the side that has none.
const Alone = -1

// mostPaired is how many old lines times new lines a change is paired
// by likeness up to; past it, lines pair in order.
const mostPaired = 1 << 12

// Pairs is the lines of c side by side: a line changed beside what it
// became, in order, and the lines that only went or only came alone.
func (d *Diff) Pairs(c Change) []Pair {
	n, h := c.Old.Len(), c.New.Len()
	out := make([]Pair, 0, n+h)
	switch {
	case n == 0 || h == 0:
	case n*h > mostPaired:
		for i := range min(n, h) {
			out = append(out, Pair{c.Old.From + i, c.New.From + i})
		}
		c.Old.From += len(out)
		c.New.From += len(out)
	default:
		return d.likest(c)
	}
	return appendAlone(out, c)
}

func appendAlone(out []Pair, c Change) []Pair {
	for i := c.Old.From; i < c.Old.To; i++ {
		out = append(out, Pair{i, Alone})
	}
	for i := c.New.From; i < c.New.To; i++ {
		out = append(out, Pair{Alone, i})
	}
	return out
}

// likest pairs the lines of c so that the likeness of the pairs adds up
// to the most.
func (d *Diff) likest(c Change) []Pair {
	n, h := c.Old.Len(), c.New.Len()
	cut := func(lines []string) [][]string {
		out := make([][]string, len(lines))
		for i, l := range lines {
			out[i] = words(l)
		}
		return out
	}
	a, b := cut(d.Old[c.Old.From:c.Old.To]), cut(d.New[c.New.From:c.New.To])
	like := make([]float64, n*h)
	best := make([]float64, (n+1)*(h+1))
	at := func(i, j int) *float64 { return &best[i*(h+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := h - 1; j >= 0; j-- {
			s := similarity(a[i], b[j])
			if s < alike {
				s = 0
			}
			like[i*h+j] = s
			*at(i, j) = max(*at(i+1, j), *at(i, j+1), *at(i+1, j+1)+s)
		}
	}
	var out []Pair
	from := Change{Old: Span{c.Old.From, c.Old.From}, New: Span{c.New.From, c.New.From}}
	for i, j := 0, 0; i < n && j < h; {
		s := like[i*h+j]
		switch {
		case s > 0 && *at(i, j) == *at(i+1, j+1)+s:
			from.Old.To, from.New.To = c.Old.From+i, c.New.From+j
			out = append(appendAlone(out, from), Pair{c.Old.From + i, c.New.From + j})
			i++
			j++
			from = Change{Old: Span{c.Old.From + i, 0}, New: Span{c.New.From + j, 0}}
		case *at(i, j) == *at(i+1, j):
			i++
		default:
			j++
		}
	}
	from.Old.To, from.New.To = c.Old.To, c.New.To
	return slices.Clip(appendAlone(out, from))
}
