package body

import (
	"strings"
	"testing"
)

func TestASnippetIsWhatTheSenderWrote(t *testing.T) {
	const zwnj, zwj = "\u200c", "\u200d"
	for name, c := range map[string]struct{ text, want string }{
		"filler":                    {"Short preview" + strings.Repeat("\u00a0"+zwnj, 150) + strings.Repeat("\u034f\u00a0", 150) + strings.Repeat("\u2007\u034f\u00ad", 150) + "\nHello Robin", "Short preview Hello Robin"},
		"a Persian word":            {"نامه" + zwnj + "ها", "نامه" + zwnj + "ها"},
		"a family":                  {"Us: 👨" + zwj + "👩" + zwj + "👧", "Us: 👨" + zwj + "👩" + zwj + "👧"},
		"a heart":                   {"❤\ufe0f" + zwj + "🔥 ok", "❤\ufe0f" + zwj + "🔥 ok"},
		"a flag":                    {"🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f ok", "🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f ok"},
		"rules":                     {"==========\nNews\n* * *\n-----  -----\n────────\nof March", "News * * * of March"},
		"a quote above":             {"Ada wrote:\n\n> Will it run?\n>> no\n\nIt will.", "It will."},
		"an attribution in two":     {"Yes.\nOn Mon, 2 Mar 2026 at 10:00, Ada Lovelace\n<ada@example.org> wrote:\n> Will it?", "Yes."},
		"a heading over a list":     {"See you at 10:00\nBring these:\n- a hat", "See you at 10:00 Bring these: - a hat"},
		"addresses in brackets":     {"The plan <https://example.org/a> [https://example.org/b] (mailto:a@example.org) is out", "The plan is out"},
		"an address on its own":     {"See https://example.org/a", "See https://example.org/a"},
		"a signature":               {"Thanks\n-- \nAda\nCEO", "Thanks"},
		"nothing but a quote":       {"> Will it run?", "> Will it run?"},
		"nothing but a rule":        {"-----", "-----"},
		"nothing but the invisible": {"\u200b\u00a0\u034f\n\ufeff", ""},
		"nothing":                   {"", ""},
	} {
		if got := Snippet(c.text); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
