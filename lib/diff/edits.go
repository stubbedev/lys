package diff

import (
	"unicode"
	"unicode/utf8"
)

// Edits are the runes of before that went and those of after that stand where
// they stood, by whole words, for both texts to be shown as one; false where
// the texts have too little in common for that. Edits with but space between
// them are one.
func Edits(before, after string) (edits []Change, ok bool) {
	a, b := words(before), words(after)
	if similarity(a, b) < alike {
		return nil, false
	}
	x, y := intern(a, b)
	from := runeStarts(a)
	to := runeStarts(b)
	last := Change{}
	for _, c := range changes(x, y) {
		e := Change{Old: Span{from[c.Old.From], from[c.Old.To]}, New: Span{to[c.New.From], to[c.New.To]}}
		if n := len(edits); n > 0 && c.New.From-last.New.To == 1 && blank(b[last.New.To]) {
			edits[n-1].Old.To, edits[n-1].New.To = e.Old.To, e.New.To
		} else {
			edits = append(edits, e)
		}
		last = c
	}
	return edits, true
}

// runeStarts is where each of words starts in the text they are of, and where
// that ends.
func runeStarts(words []string) []int {
	out := make([]int, 1, len(words)+1)
	for _, w := range words {
		out = append(out, out[len(out)-1]+utf8.RuneCountInString(w))
	}
	return out
}

// countWords is how many words of letters or digits text has.
func countWords(text string) int {
	n := 0
	for _, w := range words(text) {
		if r, _ := utf8.DecodeRuneInString(w); unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// WordsChanged is how many words came, went or became others from before to
// after.
func WordsChanged(before, after string) int {
	d := Lines(before, after)
	count := func(lines []string, i int) int {
		if i == Alone {
			return 0
		}
		return countWords(lines[i])
	}
	n := 0
	for _, c := range d.Changes {
		for _, p := range d.Pairs(c) {
			if p.Old != Alone && p.New != Alone {
				if edits, ok := Edits(d.Old[p.Old], d.New[p.New]); ok {
					n += wordsIn(edits, d.Old[p.Old], d.New[p.New])
					continue
				}
			}
			n += max(count(d.Old, p.Old), count(d.New, p.New))
		}
	}
	return n
}

func wordsIn(edits []Change, before, after string) int {
	old, now := []rune(before), []rune(after)
	n := 0
	for _, e := range edits {
		n += max(countWords(string(old[e.Old.From:e.Old.To])), countWords(string(now[e.New.From:e.New.To])))
	}
	return n
}
