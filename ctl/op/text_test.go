package op

import "testing"

func TestWhatDoesNotShowIsVisible(t *testing.T) {
	for text, want := range map[string]string{
		"make test":              "make test",
		"a\n\tb ø 你":             "a\n\tb ø 你",
		"a\r\nb\rc":              "a\r\nb\\rc",
		"rm \u202egnp.exe":       `rm \u202egnp.exe`,
		"a\x1b[2Kb\x00":          `a\x1b[2Kb\x00`,
		"a\u200bb\xffc":          `a\u200bb\xffc`,
		"\ufffd stays as it was": "\ufffd stays as it was",
	} {
		if got := Visible(text); got != want {
			t.Errorf("%q shows as %q, want %q", text, got, want)
		}
	}
}
