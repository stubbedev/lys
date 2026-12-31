package cli

import "testing"

func TestFitCutsBetweenCharacters(t *testing.T) {
	for _, c := range []struct {
		name, text string
		width      int
		want       string
	}{
		{"what fits stays", "abc", 3, "abc"},
		{"nothing", "", 0, ""},
		{"no room for any", "abc", 1, "…"},
		{"plain text", "abcdef", 4, "abc…"},
		{"a wide character is not halved", "a日本", 3, "a…"},
		{"a mark stays with its letter", "e\u0301bcd", 3, "e\u0301b…"},
		{"Devanagari after a space", "a कखग", 3, "a …"},
		{"Devanagari after an emoji", "a😀कखग", 5, "a😀क…"},
		{"a conjunct stays whole", "a क्षख", 4, "a …"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := fit(c.text, c.width); got != c.want {
				t.Errorf("fit(%q, %d) = %q, want %q", c.text, c.width, got, c.want)
			}
		})
	}
}

func TestCellsCountEveryCharacter(t *testing.T) {
	for text, want := range map[string]int{"": 0, "abc": 3, "日x": 3, "a क": 3, "a😀क": 4, "a🇩🇰क": 4} {
		if got := cells(text); got != want {
			t.Errorf("%q takes %d cells, want %d", text, got, want)
		}
	}
}
