// Package textsearch makes what somebody types to find a text by into a query
// of SQLite's FTS5, and tells where in a text that query finds something. An
// index it is for is made with Option.
//
// Parse is what was typed and no more. A Search goes on where that finds too
// little: it takes a word that no text has for a mistyped one, and then for a
// part of others.
package textsearch

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Option is the option of an FTS5 table that takes its texts apart as this
// package does what was typed: into runs of letters and digits, in small
// letters and without accents.
const Option = `tokenize = 'unicode61 remove_diacritics 2'`

// Beginnings says which of the words typed find those they begin.
type Beginnings uint8

const (
	// LastBegins has the last one do so, which may be half typed.
	LastBegins Beginnings = iota
	// EachBegins has each do so.
	EachBegins
)

// term is what stands together: words in quotes, or the parts of one with
// something else than letters in it.
type term struct {
	words []string
	// begins is that the last of words is the beginning of one.
	begins bool
	// at is where in what was typed the only one of words is, unless it is in
	// quotes: such a word may be mistyped, or a part of one.
	at Span
	// holding are words that do as well, each with the only one of words within
	// it.
	holding []string
}

// alone is that t is one word that is not in quotes.
func (t term) alone() bool { return t.at.To > 0 }

// Query is what a text has to have and must not have.
type Query struct {
	wanted, unwanted []term
	// found is what finds the texts that were found before.
	found [][]term
}

// closing is what closes the quotes that r opens, "" for no quote.
func closing(r rune) string {
	switch r {
	case '"':
		return `"`
	case '“':
		return `”`
	case '„':
		return `“”`
	case '«':
		return `»`
	case '»':
		return `«`
	}
	return ""
}

// Parse is what was typed: words that a text has, "words in quotes" that stand
// together in it, and -word or -"some words" for what it has not. Quotes that
// are not closed go to the end. There is nothing that cannot be typed: what is
// no word is passed over.
func Parse(typed string, which Beginnings) Query {
	var q Query
	all := len(typed)
	for typed = strings.TrimLeftFunc(typed, unicode.IsSpace); typed != ""; typed = strings.TrimLeftFunc(typed, unicode.IsSpace) {
		rest, not := strings.CutPrefix(typed, "-")
		said, quoted, after := cut(rest)
		typed = after
		one := term{words: words(said)}
		switch {
		case len(one.words) == 0:
		case not:
			q.unwanted = append(q.unwanted, one)
		default:
			one.begins = !quoted && (which == EachBegins || strings.IndexFunc(after, isLetter) < 0)
			if !quoted && len(one.words) == 1 {
				from := all - len(after) - len(said)
				one.at = nextWord(said, 0)
				one.at.From, one.at.To = one.at.From+from, one.at.To+from
			}
			q.wanted = append(q.wanted, one)
		}
	}
	return q
}

// Words is the query for a text with every word of s, none of which means
// anything else.
func Words(s string) Query {
	var q Query
	for _, w := range words(s) {
		q.wanted = append(q.wanted, term{words: []string{w}})
	}
	return q
}

// cut is what stands first in typed, a word or what is in quotes, and what is
// after it. Of quotes that are not closed the last word may be half typed, so
// they are none.
func cut(typed string) (said string, quoted bool, after string) {
	first, size := utf8.DecodeRuneInString(typed)
	if closes := closing(first); closes != "" {
		inside := typed[size:]
		end := strings.IndexAny(inside, closes)
		if end < 0 {
			return inside, false, ""
		}
		_, size = utf8.DecodeRuneInString(inside[end:])
		return inside[:end], true, inside[end+size:]
	}
	end := strings.IndexFunc(typed, unicode.IsSpace)
	if end < 0 {
		end = len(typed)
	}
	return typed[:end], false, typed[end:]
}

// Empty is that q asks for nothing, as it does with only what a text must not
// have: it finds none.
func (q Query) Empty() bool { return len(q.wanted) == 0 }

// nothing is the query that finds none.
const nothing = `""`

// Match is q for the MATCH of an FTS5 table.
func (q Query) Match() string { return q.match("") }

// MatchIn is q for texts that have what is asked for in one column, and what is
// not to be there in none.
func (q Query) MatchIn(column string) string { return q.match(column + " : ") }

func (q Query) match(in string) string {
	if q.Empty() {
		return nothing
	}
	var b strings.Builder
	b.WriteString(in)
	list(&b, q.wanted, and)
	if len(q.unwanted) > 0 {
		b.WriteString(" NOT ")
		list(&b, q.unwanted, " OR ")
	}
	for _, found := range q.found {
		b.WriteString(" NOT ")
		list(&b, found, and)
	}
	return b.String()
}

const and = " AND "

func list(b *strings.Builder, terms []term, between string) {
	b.WriteByte('(')
	for i, t := range terms {
		if i > 0 {
			b.WriteString(between)
		}
		t.write(b)
	}
	b.WriteByte(')')
}

func (t term) write(b *strings.Builder) {
	if len(t.holding) > 0 {
		b.WriteByte('(')
	}
	phrase(b, t.words)
	if t.begins {
		b.WriteByte('*')
	}
	for _, w := range t.holding {
		b.WriteString(" OR ")
		phrase(b, []string{w})
	}
	if len(t.holding) > 0 {
		b.WriteByte(')')
	}
}

func phrase(b *strings.Builder, words []string) {
	b.WriteByte('"')
	for i, w := range words {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
	}
	b.WriteByte('"')
}

// Span is where in a text something is, in bytes.
type Span struct{ From, To int }

// Find is where text has what q asks for, in order: words, and of those that
// were typed only in part that part.
func (q Query) Find(text string) []Span {
	var out []Span
	for at := nextWord(text, 0); at.From < len(text); at = nextWord(text, at.To) {
		if len(out) > 0 && at.From < out[len(out)-1].To {
			continue
		}
		var most Span
		for _, t := range q.wanted {
			if one := t.reaches(text, at); one.To > most.To {
				most = one
			}
		}
		if most.To > 0 {
			out = append(out, most)
		}
	}
	return out
}

// reaches is where t is that starts with the word of text at or is within it,
// nowhere when it does neither.
func (t term) reaches(text string, at Span) Span {
	if one := t.stands(text, at); one.To > 0 || len(t.holding) == 0 {
		return one
	}
	word := text[at.From:at.To]
	if !slices.Contains(t.holding, folded(word)) {
		return Span{}
	}
	for from := range word {
		if n := begins(word[from:], t.words[0]); n > 0 {
			return Span{From: at.From + from, To: at.From + from + n}
		}
	}
	return Span{}
}

// stands is where the words of t are that start with the word of text at.
func (t term) stands(text string, at Span) Span {
	out := at
	for i, w := range t.words {
		if i > 0 {
			at = nextWord(text, at.To)
		}
		n := begins(text[at.From:at.To], w)
		if n == 0 || at.From+n < at.To && (!t.begins || i < len(t.words)-1) {
			return Span{}
		}
		out.To = at.From + n
	}
	return out
}

// begins is how many bytes of s are the word w, 0 when s does not begin with
// it.
func begins(s, w string) int {
	at := 0
	for _, want := range w {
		r, size := utf8.DecodeRuneInString(s[at:])
		if size == 0 || plain(r) != want {
			return 0
		}
		for at += size; ; at += size {
			if r, size = utf8.DecodeRuneInString(s[at:]); !isAccent(r) {
				break
			}
		}
	}
	return at
}

// words are the words of s as the tokenizer writes them.
func words(s string) []string {
	var out []string
	for at := nextWord(s, 0); at.From < len(s); at = nextWord(s, at.To) {
		out = append(out, folded(s[at.From:at.To]))
	}
	return slices.Clip(out)
}

// folded is a word as the tokenizer writes it.
func folded(word string) string {
	return strings.Map(func(r rune) rune {
		if isAccent(r) {
			return -1
		}
		return plain(r)
	}, word)
}

// nextWord is the first word of s that starts at from or after it, or the end
// of s.
func nextWord(s string, from int) Span {
	start := strings.IndexFunc(s[from:], isLetter)
	if start < 0 {
		return Span{From: len(s), To: len(s)}
	}
	start += from
	end := strings.IndexFunc(s[start:], func(r rune) bool { return !isLetter(r) && !isAccent(r) })
	if end < 0 {
		return Span{From: start, To: len(s)}
	}
	return Span{From: start, To: start + end}
}
