package textsearch

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// mostHolding is how many words may stand for one that was typed in part.
const mostHolding = 20

// Reach is how far a Search went past what was typed.
type Reach struct {
	// Instead is what was searched for instead, as no text has what was typed,
	// "" for nothing else.
	Instead string
	// Holding are, for each word that was typed, others with it within them.
	// There is none until the search goes on to them.
	Holding [][]string
}

// Search is a search for what was typed, and for more where that finds too
// little. It asks for texts in turns: first for those that Parse finds. When
// that is none and a word was typed that no text has, it asks for what was
// meant most likely, which Reach tells. At last it asks for those that have
// what was typed within their words.
type Search struct {
	words *Vocabulary
	which Beginnings
	typed string
	parse Query
	reach Reach
}

// Search begins a search.
func (v *Vocabulary) Search(typed string, which Beginnings) *Search {
	return v.Resume(typed, which, Reach{})
}

// Resume is a search that went as far as at before.
func (v *Vocabulary) Resume(typed string, which Beginnings, at Reach) *Search {
	s := &Search{words: v, which: which, typed: typed, parse: Parse(typed, which), reach: Reach{Instead: at.Instead}}
	for _, holding := range at.Holding {
		s.reach.Holding = append(s.reach.Holding, words(strings.Join(holding, " ")))
	}
	if slices.ContainsFunc(s.parse.wanted, term.soonGuessed) {
		v.prepare()
	}
	return s
}

// loose reports whether s may go on past what was typed.
func (s *Search) loose() bool { return slices.ContainsFunc(s.parse.wanted, term.guessed) }

// guessed reports whether t may be a mistyped word or a part of one.
func (t term) guessed() bool { return t.guessedFrom(leastLetters) }

// soonGuessed reports whether t may be guessed once a letter more is typed: the
// time to read the words that takes.
func (t term) soonGuessed() bool { return t.guessedFrom(leastLetters - 1) }

func (t term) guessedFrom(letters int) bool {
	return t.alone() && utf8.RuneCountInString(t.words[0]) >= letters && !strings.ContainsFunc(t.words[0], unicode.IsNumber)
}

// Reach is how far s went.
func (s *Search) Reach() Reach { return s.reach }

// Query is what is asked for now.
func (s *Search) Query() Query {
	asked := s.parse
	if s.reach.Instead != "" {
		asked = Parse(s.reach.Instead, s.which)
	}
	if len(s.reach.Holding) == 0 {
		return asked
	}
	out := Query{wanted: slices.Clone(s.parse.wanted), unwanted: s.parse.unwanted, found: [][]term{asked.wanted}}
	for i, words := range s.reach.Holding {
		if i < len(out.wanted) && out.wanted[i].alone() {
			out.wanted[i].holding = words
		}
	}
	return out
}

// Loosen has s ask for what is next, and reports whether there is anything.
// found is whether it found something so far.
func (s *Search) Loosen(ctx context.Context, found bool) (bool, error) {
	if len(s.reach.Holding) > 0 || !s.loose() {
		return false, nil
	}
	if !found {
		if s.reach.Instead != "" {
			s.reach.Instead = ""
		} else if instead, err := s.meant(ctx); err != nil || instead != "" {
			s.reach.Instead = instead
			return instead != "", err
		}
	}
	return s.hold(ctx)
}

// meant is what was typed with each word that no text has as it was meant, ""
// when there are none or one cannot be told.
func (s *Search) meant(ctx context.Context) (string, error) {
	out := s.typed
	for _, t := range slices.Backward(s.parse.wanted) {
		if !t.guessed() {
			continue
		}
		if has, err := s.words.has(ctx, t); err != nil {
			return "", err
		} else if has {
			continue
		}
		word, err := s.words.meant(ctx, t.words[0])
		if err != nil || word == "" {
			return "", err
		}
		out = out[:t.at.From] + word + out[t.at.To:]
	}
	if out == s.typed {
		return "", nil
	}
	return out, nil
}

// hold has s ask for the words that hold what was typed.
func (s *Search) hold(ctx context.Context) (bool, error) {
	all, err := s.words.words(ctx)
	if err != nil {
		return false, err
	}
	s.reach.Holding = make([][]string, len(s.parse.wanted))
	some := false
	for i, t := range s.parse.wanted {
		if t.guessed() {
			s.reach.Holding[i] = all.holding(t, mostHolding)
			some = some || len(s.reach.Holding[i]) > 0
		}
	}
	return some, nil
}

// All are the first limit texts that s finds, those of one turn after those of
// the one before, as find answers a Query with at most so many.
func All[T any](ctx context.Context, s *Search, limit int, find func(q Query, limit int) ([]T, error)) ([]T, error) {
	var out []T
	for {
		some, err := find(s.Query(), limit-len(out))
		if err != nil {
			return nil, err
		}
		out = append(out, some...)
		if len(out) >= limit {
			return out, nil
		}
		if more, err := s.Loosen(ctx, len(out) > 0); err != nil || !more {
			return out, err
		}
	}
}
