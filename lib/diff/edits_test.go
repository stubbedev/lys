package diff

import (
	"slices"
	"testing"
)

func TestEdits(t *testing.T) {
	for name, tt := range map[string]struct {
		before, after string
		want          []Change
		ok            bool
	}{
		"the same":               {"one two", "one two", nil, true},
		"a word becomes other":   {"leaves at nine", "leaves at ten", []Change{{Span{10, 14}, Span{10, 13}}}, true},
		"words apart by space":   {"we bring a red tent home", "we bring the big tent home", []Change{{Span{9, 14}, Span{9, 16}}}, true},
		"a word goes":            {"the big tent", "the tent", []Change{{Span{4, 8}, Span{4, 4}}}, true},
		"beyond one byte":        {"für Öl 😀 da", "für Öl 🎉 da", []Change{{Span{7, 8}, Span{7, 8}}}, true},
		"too little in common":   {"one two three", "four five six", nil, false},
		"both of no word at all": {"", "", nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := Edits(tt.before, tt.after)
			if ok != tt.ok || !slices.Equal(got, tt.want) {
				t.Errorf("%v, %v, want %v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func FuzzEditsMakeTheTextAfter(f *testing.F) {
	f.Add("the big tent is here", "the tent was here")
	f.Fuzz(func(t *testing.T, before, after string) {
		if len(before)+len(after) > 1<<10 {
			return
		}
		edits, ok := Edits(before, after)
		if !ok {
			return
		}
		old, now := []rune(before), []rune(after)
		var got []rune
		at := 0
		for _, e := range edits {
			got = append(append(got, old[at:e.Old.From]...), now[e.New.From:e.New.To]...)
			at = e.Old.To
		}
		if got = append(got, old[at:]...); string(got) != string(now) {
			t.Errorf("%q to %q makes %q", before, after, string(got))
		}
	})
}

func TestWordsChanged(t *testing.T) {
	for name, tt := range map[string]struct {
		before, after string
		want          int
	}{
		"nothing":             {"a b\n", "a b\n", 0},
		"a mark":              {"a tent\n", "a tent.\n", 0},
		"one of a line":       {"leaves at nine\n", "leaves at ten\n", 1},
		"a line more":         {"one\n", "one\ntwo words\n", 2},
		"a line less":         {"one\ntwo words\n", "one\n", 2},
		"all of a line":       {"one two three\n", "four five\n", 5},
		"from nothing":        {"", "# A title\n", 2},
		"a todo that is done": {"- [ ] buy the tickets\n", "- [x] buy the tickets\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			if got := WordsChanged(tt.before, tt.after); got != tt.want {
				t.Errorf("%d, want %d", got, tt.want)
			}
		})
	}
}
