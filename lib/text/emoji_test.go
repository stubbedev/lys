package text

import "testing"

func TestAClusterAsksForThePresentationItsCharactersSay(t *testing.T) {
	for _, c := range []struct {
		name, cluster string
		want          Presentation
	}{
		{"a letter", "a", AnyPresentation},
		{"a digit", "1", AnyPresentation},
		{"a letter and a mark", "z\u0351", AnyPresentation},
		{"a star that is no emoji", "\u2726", AnyPresentation},
		{"an ideograph", "\u4e2d", AnyPresentation},
		{"nothing", "", AnyPresentation},
		{"a Devanagari joiner", "\u0915\u094d\u200d\u0937", AnyPresentation},
		{"a grin", "\U0001f600", EmojiPresentation},
		{"high voltage", "\u26a1", EmojiPresentation},
		{"an umbrella with rain", "\u2614", EmojiPresentation},
		{"a star with the text selector", "\u2b50\ufe0e", TextPresentation},
		{"a star", "\u2b50", EmojiPresentation},
		{"a frown", "\u2639", DefaultTextPresentation},
		{"a stopwatch", "\u23f1", DefaultTextPresentation},
		{"circled congratulation", "\u3297", DefaultTextPresentation},
		{"a copyright sign", "\u00a9", DefaultTextPresentation},
		{"a heart", "\u2764", DefaultTextPresentation},
		{"a heart with the emoji selector", "\u2764\ufe0f", EmojiPresentation},
		{"a heart with the text selector", "\u2764\ufe0e", TextPresentation},
		{"a keycap", "1\ufe0f\u20e3", EmojiPresentation},
		{"a keycap without its selector", "1\u20e3", EmojiPresentation},
		{"a skin tone on a hand shown as text", "\u261d\U0001f3fd", EmojiPresentation},
		{"a joined family", "\U0001f468\u200d\U0001f469\u200d\U0001f467", EmojiPresentation},
		{"a joined pair without its selector", "\u26d3\u200d\U0001f4a5", EmojiPresentation},
		{"a flag", "\U0001f1e9\U0001f1f0", EmojiPresentation},
	} {
		if got := PresentationOf([]rune(c.cluster)); got != c.want {
			t.Errorf("%s asks for presentation %d, want %d", c.name, got, c.want)
		}
	}
}

func TestAPresentationSuitsTheFontsThatDrawIt(t *testing.T) {
	for _, c := range []struct {
		form        Presentation
		color, mono bool
	}{
		{AnyPresentation, true, true},
		{DefaultTextPresentation, false, true},
		{TextPresentation, false, true},
		{EmojiPresentation, true, false},
	} {
		if c.form.Suits(true) != c.color || c.form.Suits(false) != c.mono {
			t.Errorf("presentation %d suits a colour font %v and another %v, want %v and %v", c.form, c.form.Suits(true), c.form.Suits(false), c.color, c.mono)
		}
	}
}
