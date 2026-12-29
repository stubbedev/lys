package emoji

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/gvariant"
	"github.com/stubbedev/lys/lib/posixlocale"
)

// english is an environment that names no language.
func english(string) string { return "" }

func TestAMalformedTableIsRefused(t *testing.T) {
	grinning := gvariant.Tuple{[]any{uint32(0x1f600)}, "grinning", "grinning", []any{"face"}, []any{"face"}, uint32(0)}
	good, err := gvariant.Encode(dataType, []any{grinning})
	if err != nil {
		t.Fatal(err)
	}
	if table, err := parse(good); err != nil || len(table) != 1 {
		t.Errorf("a whole table = %+v, %v", table, err)
	}
	unterminated := bytes.Replace(good, []byte("grinning\x00"), []byte("grinning!"), 1)
	if table, err := parse(unterminated); err == nil {
		t.Errorf("a table whose name has no end = %+v, want an error", table)
	}
}

func TestGlyphs(t *testing.T) {
	if FromCodes([]uint32{0x1f600}) != "😀" || FromCodes([]uint32{0x1f1e9, 0x1f1f0}) != "🇩🇰" {
		t.Error("codepoints to glyphs")
	}
	if FromCodes([]uint32{0x2764, 0}) != "❤️" {
		t.Error("a zero becomes VS16")
	}
	if got := FromCodes([]uint32{0x1f44d, 0x1f3fb}); got != "👍" {
		t.Errorf("thumbs up with no tone = %q, want the default yellow", got)
	}
	if got := FromCodes([]uint32{0x261d, 0x1f3fb}); got != "☝️" {
		t.Errorf("index pointing up with no tone = %q, want it kept an emoji with VS16", got)
	}
	if _, ok := fromRow(row{nameEn: "grinning", name: "grinning"}); ok {
		t.Error("no codepoints is no emoji")
	}
	if _, ok := fromRow(row{codes: []uint32{0xd800}, nameEn: "bad", name: "bad"}); ok {
		t.Error("a surrogate is no emoji")
	}
	if _, ok := fromRow(row{codes: []uint32{0x1f600}}); ok {
		t.Error("an unnamed glyph is no emoji")
	}
}

func TestSkinTones(t *testing.T) {
	thumbs, _ := fromRow(row{codes: []uint32{0x1f44d, 0x1f3fb}, nameEn: "thumbs up"})
	if !thumbs.Toneable() {
		t.Fatal("thumbs up takes no tone")
	}
	want := map[SkinTone]string{ToneNone: "👍", ToneLight: "👍🏻", ToneMediumLight: "👍🏼", ToneMedium: "👍🏽", ToneMediumDark: "👍🏾", ToneDark: "👍🏿"}
	for tone, glyph := range want {
		if got := thumbs.WithTone(tone); got != glyph {
			t.Errorf("tone %d = %q, want %q", tone, got, glyph)
		}
	}
	pair, _ := fromRow(row{codes: []uint32{0x1f9d1, 0x1f3fb, 0x200d, 0x1f91d, 0x200d, 0x1f9d1, 0x1f3fb}, nameEn: "people holding hands"})
	if got := pair.WithTone(ToneDark); got != "🧑🏿‍🤝‍🧑🏿" {
		t.Errorf("both people take the tone: %q", got)
	}
	heart, _ := fromRow(row{codes: []uint32{0x2764, 0}, nameEn: "red heart"})
	if heart.Toneable() || heart.WithTone(ToneMedium) != "❤️" {
		t.Errorf("an emoji without a placeholder changed: toneable %v, %q", heart.Toneable(), heart.WithTone(ToneMedium))
	}
}

func TestTheEmbeddedTableTonesThumbsUp(t *testing.T) {
	found := 0
	for _, e := range Table(english)() {
		switch e.Name {
		case "thumbs up":
			found++
			if e.Glyph != "👍" || e.WithTone(ToneMedium) != "👍🏽" {
				t.Errorf("thumbs up = %q, medium %q", e.Glyph, e.WithTone(ToneMedium))
			}
		case "red heart":
			found++
			if e.Toneable() {
				t.Error("red heart takes a tone")
			}
		}
	}
	if found != 2 {
		t.Errorf("%d of two emoji are in the table", found)
	}
}

func TestNamesAndKeywords(t *testing.T) {
	e, _ := fromRow(row{codes: []uint32{0x1f37a}, nameEn: "beer mug", name: "chope de bière", keywordsEn: []string{"beer"}, keywords: []string{"bière"}})
	if e.Name != "chope de bière" || !reflect.DeepEqual(e.Keywords, []string{"beer mug", "bière", "beer"}) {
		t.Errorf("localized = %+v", e)
	}
	e, _ = fromRow(row{codes: []uint32{0x1f37a}, nameEn: "beer mug", keywordsEn: []string{"beer"}})
	if e.Name != "beer mug" || !reflect.DeepEqual(e.Keywords, []string{"beer"}) {
		t.Errorf("untranslated = %+v", e)
	}
	e, _ = fromRow(row{codes: []uint32{0x1f600}, nameEn: "grin", name: "grin", keywordsEn: []string{"face", "smile"}, keywords: []string{"face"}})
	if !reflect.DeepEqual(e.Keywords, []string{"face", "smile"}) {
		t.Errorf("deduped = %q", e.Keywords)
	}
}

func TestLanguagesWiden(t *testing.T) {
	for locale, want := range map[string][]string{
		"fr_CA.UTF-8": {"fr-ca", "fr", "en"}, "de_DE@euro": {"de-de", "de", "en"}, "fr": {"fr", "en"},
		"C": {"en"}, "C.UTF-8": {"en"}, "POSIX": {"en"}, "": {"en"}, "en_GB.UTF-8": {"en-gb", "en"},
	} {
		if got := languages(func(k string) string { return map[string]string{posixlocale.LangEnv: locale}[k] }); !reflect.DeepEqual(got, want) {
			t.Errorf(posixlocale.LangEnv+"=%q = %q, want %q", locale, got, want)
		}
	}
}

func TestLanguagesPutLANGUAGEBeforeLANG(t *testing.T) {
	env := map[string]string{"LANGUAGE": "de:pt_BR", posixlocale.LangEnv: "en_US.UTF-8"}
	want := []string{"de", "pt-br", "pt", "en-us", "en"}
	if got := languages(func(k string) string { return env[k] }); !reflect.DeepEqual(got, want) {
		t.Errorf("%v = %q, want %q", env, got, want)
	}
}

func TestLanguagesWithoutLANGUAGETakeTheFirstSetCategory(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want []string
	}{
		{map[string]string{posixlocale.AllEnv: "fr_FR.UTF-8", posixlocale.Messages: "de_DE.UTF-8", posixlocale.LangEnv: "nl_NL.UTF-8"}, []string{"fr-fr", "fr", "en"}},
		{map[string]string{posixlocale.AllEnv: "", posixlocale.Messages: "de_DE.UTF-8", posixlocale.LangEnv: "nl_NL.UTF-8"}, []string{"de-de", "de", "en"}},
		{map[string]string{posixlocale.AllEnv: "C", posixlocale.LangEnv: "de_DE.UTF-8"}, []string{"en"}},
	} {
		if got := languages(func(k string) string { return c.env[k] }); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestTheTableLoads(t *testing.T) {
	emojis := Table(english)()
	if len(emojis) < 1000 {
		t.Fatalf("only %d emoji", len(emojis))
	}
	found := false
	for _, e := range emojis {
		if strings.HasPrefix(e.Glyph, "😀") {
			found = true
			break
		}
	}
	if !found {
		t.Error("grinning face missing from the table")
	}
}
