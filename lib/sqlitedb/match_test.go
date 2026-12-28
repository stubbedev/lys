package sqlitedb

import "testing"

func TestMatchWordsReadsNothingAsTheQueryLanguage(t *testing.T) {
	for terms, want := range map[string]string{
		"one":             `"one"`,
		"  one\ttwo ":     `"one" "two"`,
		`a"b OR col:x* -`: `"a""b" "OR" "col:x*" "-"`,
	} {
		if got, err := MatchWords(terms); err != nil || got != want {
			t.Errorf("%q: %s (%v), want %s", terms, got, err, want)
		}
	}
	if got, err := MatchWords(" \n"); err == nil {
		t.Errorf("no words gave %q", got)
	}
}
