package symbolfont

import (
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/text"
)

func TestASymbolFontsTextIsThePicturesItDraws(t *testing.T) {
	for _, tc := range []struct{ family, text, want string }{
		{"Symbol", "\u00b7 \uf0b7", "\u2022 \u2022"},
		{"Symbol", "abG \u00ae", "αβΓ →"},
		{"symbol", "\uf020x", " ξ"},
		{"Wingdings", "J \uf04a", "☺ ☺"},
		{"WINGDINGS", "à \uf0e0", "→ →"},
		{"Wingdings", "§\u00a0Ø ü l n q v", "▪\u00a0➢ ✓ ● ■ ❑ ❖"},
		{"Wingdings", "C\uf04b", "\U0001f44d\ufe0e\U0001f610\ufe0e"},
		{"Wingdings", "\u0178", "•"},
		{"Wingdings 2", "P O R", "✓ ✗ ☑"},
		{"Wingdings 3", "}", "▸"},
		{"Webdings", "a r", "✔ ✕"},
		{"Symbol", "\uf080\uf0f0\ue000", "\uf080\uf0f0\ue000"},
		{"Wingdings", "\t\n\u00ad日\u0301", "\t\n\u00ad日\u0301"},
	} {
		font, ok := Named(tc.family)
		if !ok {
			t.Fatalf("%s is no symbol font", tc.family)
		}
		if got := font.Unicode(tc.text); got != tc.want {
			t.Errorf("%+q in %s is %+q, want %+q", tc.text, tc.family, got, tc.want)
		}
	}
	for _, family := range []string{"", "Arial", "Wingdings 4", "Symbola", "Segoe UI Symbol"} {
		if IsName(family) {
			t.Errorf("%q is a symbol font", family)
		}
	}
}

func TestASymbolFontHasOnePictureACode(t *testing.T) {
	for family, pictures := range map[string]int{"Symbol": 189, "Webdings": 223, "Wingdings": 223, "Wingdings 2": 217, "Wingdings 3": 208} {
		font, _ := Named(family)
		if len(font) != 0x100-firstSymbol {
			t.Fatalf("%s has %d codes, want those from %#x to 0xff", family, len(font), firstSymbol)
		}
		got := 0
		for code := range 0x100 {
			r := PrivateOf(byte(code))
			if _, ok := font.Private(r); !ok {
				continue
			}
			got++
			picture, _ := utf8.DecodeRune(font.AppendUnicode(nil, r))
			if text.IsPrivateUse(picture) || !unicode.IsGraphic(picture) && unicode.In(picture, unicode.C) {
				t.Errorf("%s draws %#x as %U", family, code, picture)
			}
		}
		if got != pictures {
			t.Errorf("%s has %d pictures, want %d", family, got, pictures)
		}
	}
}
