package text

import "testing"

func TestASequenceWantsEmojiWhereItsCharactersSaySo(t *testing.T) {
	for _, c := range []struct {
		name, cluster string
		want          bool
	}{
		{"a letter", "a", false},
		{"a heart alone", "\u2764", false},
		{"a heart with the emoji selector", "\u2764\ufe0f", true},
		{"a heart with the text selector", "\u2764\ufe0e", false},
		{"a keycap", "1\ufe0f\u20e3", true},
		{"a keycap without its selector", "1\u20e3", true},
		{"a skin tone", "\U0001f44d\U0001f3fd", true},
		{"a joined family", "\U0001f468\u200d\U0001f469\u200d\U0001f467", true},
		{"a joined pair without its selector", "\u26d3\u200d\U0001f4a5", true},
		{"a flag", "\U0001f1e9\U0001f1f0", true},
		{"half a flag with a mark", "\U0001f1e9\u0301", false},
		{"a letter and a mark", "z\u0351", false},
		{"a Devanagari joiner", "\u0915\u094d\u200d\u0937", false},
		{"nothing", "", false},
	} {
		if got := WantsEmoji([]rune(c.cluster)); got != c.want {
			t.Errorf("%s wants emoji %v, want %v", c.name, got, c.want)
		}
	}
}
