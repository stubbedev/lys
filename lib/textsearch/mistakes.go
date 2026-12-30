package textsearch

import "unicode/utf8"

const (
	// leastLetters is how short a word may be to be taken for a mistyped one,
	// or for a part of one: a shorter one is near to too many.
	leastLetters = 4
	// longWord is from how many letters on two mistakes are likely.
	longWord = 8
	// mostLetters is how long a word may be to be taken for a mistyped one.
	mostLetters = 40
)

// allowed is how many mistakes a word of so many letters may have.
func allowed(letters int) int {
	if letters < longWord {
		return 1
	}
	return 2
}

// letters are a word that was typed.
type letters []rune

// mistakes is how many letters were typed wrong, left out, added or swapped
// with the next one when word was meant, or most+1 when more than most.
func (typed letters) mistakes(word string, most int) int {
	if len(typed) > mostLetters || len(word) < len(typed)-most || len(word) > (len(typed)+most)*utf8.UTFMax {
		return most + 1
	}
	var room [mostLetters + 3]rune
	meant := room[:0]
	for _, r := range word {
		if len(meant) == len(typed)+most {
			return most + 1
		}
		meant = append(meant, r)
	}
	if len(meant) < len(typed)-most {
		return most + 1
	}
	var rows [3][len(room) + 1]int
	last, row, next := &rows[0], &rows[1], &rows[2]
	for j := range len(meant) + 1 {
		row[j] = j
	}
	for i, r := range typed {
		next[0] = i + 1
		least := next[0]
		var before rune
		for j, w := range meant {
			wrong := 1
			if r == w {
				wrong = 0
			}
			d := min(row[j+1]+1, next[j]+1, row[j]+wrong)
			if i > 0 && j > 0 && r == before && typed[i-1] == w {
				d = min(d, last[j-1]+1)
			}
			next[j+1] = d
			least, before = min(least, d), w
		}
		if least > most {
			return most + 1
		}
		last, row, next = row, next, last
	}
	return min(row[len(meant)], most+1)
}
