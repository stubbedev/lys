package sqlitedb

import (
	"errors"
	"strings"
)

// MatchWords is the FTS5 query for text that holds every word of terms.
// Each word is quoted, so nothing in it is read as the query language.
func MatchWords(terms string) (string, error) {
	words := strings.Fields(terms)
	if len(words) == 0 {
		return "", errors.New("an empty search")
	}
	for i, w := range words {
		words[i] = quoted(w)
	}
	return strings.Join(words, " "), nil
}

// MatchBeginnings is the FTS5 query for text with words that begin as those
// of terms do, "" for none.
func MatchBeginnings(terms string) string {
	words := strings.Fields(terms)
	for i, w := range words {
		words[i] = quoted(w) + "*"
	}
	return strings.Join(words, " ")
}

func quoted(word string) string { return `"` + strings.ReplaceAll(word, `"`, `""`) + `"` }
