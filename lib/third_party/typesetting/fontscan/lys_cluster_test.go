package fontscan

import (
	"testing"

	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/typesetting/language"
)

func TestAFaceForATextHasEveryRuneOfIt(t *testing.T) {
	fm := NewFontMap(discardLogger{})
	for _, name := range []string{"Cantarell-Regular.ttf", "Quicksand-VF.ttf", "NotoSansHebrew-Regular.ttf"} {
		if err := fm.AddFont(ot.NewMapped(renderFont(t, name)), name, ""); err != nil {
			t.Fatal(err)
		}
	}
	fm.SetQuery(Query{Families: []string{"Cantarell"}})
	for _, c := range []struct {
		name   string
		texts  []string
		script language.Script
		want   string
	}{
		{"a letter the asked family has", []string{"l"}, language.Latin, "Cantarell-Regular.ttf"},
		{"a letter and a mark it lacks", []string{"l\u0306"}, language.Latin, "Quicksand-VF.ttf"},
		{"a Hebrew letter and its point", []string{"\u05d0\u05b0"}, language.Hebrew, "NotoSansHebrew-Regular.ttf"},
		{"a mark no face has", []string{"l\u0351"}, language.Latin, ""},
		{"two letters no one face has", []string{"l\u05d0"}, language.Latin, ""},
		{"a letter as it is written or composed", []string{"e\u0301", "\u00e9"}, language.Latin, "Cantarell-Regular.ttf"},
		{"nothing", nil, language.Latin, ""},
	} {
		fm.SetScript(c.script)
		var texts [][]rune
		for _, s := range c.texts {
			texts = append(texts, []rune(s))
		}
		got := ""
		if face := fm.ResolveFaceForAny(anyFace, texts...); face != nil {
			got = fm.FontLocation(face.Font).File
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
