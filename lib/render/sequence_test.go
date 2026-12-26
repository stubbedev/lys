package render

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render/fonttest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func recodedTypeface(t *testing.T, data []byte, glyphs map[rune]rune) *Typeface {
	t.Helper()
	recoded, err := fonttest.Recoded(data, glyphs)
	if err != nil {
		t.Fatal(err)
	}
	return parsedTypeface(t, recoded)
}

func parsedTypeface(t *testing.T, data []byte) *Typeface {
	t.Helper()
	tf, err := LoadFont(data)
	if err != nil {
		t.Fatal(err)
	}
	return tf
}

func fixtureData(t *testing.T, path ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"testdata"}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// sequenceFaces is a text face, one with symbols and one with emoji.
func sequenceFaces(t *testing.T) (letters, symbols, emoji *Typeface) {
	t.Helper()
	const grin = '\U0001f601'
	glyphs := map[rune]rune{}
	for _, r := range "1\u20e3\u2764\u26a0\U0001f601\U0001f1e9\U0001f1f0\U0001f3fd\U0001f525" {
		glyphs[r] = grin
	}
	return parsedTypeface(t, goregular.TTF),
		recodedTypeface(t, gomono.TTF, map[rune]rune{'\u2764': 'x', '\u26a0': 'y', grin: 'o'}),
		recodedTypeface(t, fixtureData(t, "color", "twemoji_smiley-sbix.ttf"), glyphs)
}

func TestASequenceIsDrawnFromOneFaceInTheFormItAsksFor(t *testing.T) {
	letters, symbols, emoji := sequenceFaces(t)
	for _, tc := range []struct {
		name string
		want []facedRun
	}{
		{"a keycap", []facedRun{{"1\ufe0f\u20e3", emoji}}},
		{"a digit", []facedRun{{"1", letters}}},
		{"a keycap in text", []facedRun{{"a", letters}, {"1\ufe0f\u20e3", emoji}, {"b1", letters}}},
		{"a heart", []facedRun{{"\u2764", symbols}}},
		{"a heart as an emoji", []facedRun{{"\u2764\ufe0f", emoji}}},
		{"a heart as text", []facedRun{{"\u2764\ufe0e", symbols}}},
		{"a warning as an emoji, then as text", []facedRun{{"\u26a0\ufe0f", emoji}, {"\u26a0", symbols}}},
		{"a grin", []facedRun{{"\U0001f601", emoji}}},
		{"a grin as text", []facedRun{{"\U0001f601\ufe0e", symbols}}},
		{"a grin with a skin tone", []facedRun{{"\U0001f601\U0001f3fd", emoji}}},
		{"a flag", []facedRun{{"\U0001f1e9\U0001f1f0", emoji}}},
		{"a joined heart on fire", []facedRun{{"\u2764\ufe0f\u200d\U0001f525", emoji}}},
	} {
		line := lineOf(tc.want)
		resolving := NewChain(letters).WithResolver(func(cluster string, _ int) *Typeface {
			for _, r := range tc.want {
				if r.text == cluster {
					return r.face
				}
			}
			return nil
		}, nil)
		resolving.PrewarmText(line)
		for name, chain := range map[string]*Chain{
			"symbols before emoji": NewChain(letters, symbols, emoji),
			"emoji before symbols": NewChain(letters, emoji, symbols),
			"a font store":         resolving,
		} {
			if got := facedRuns(chain.Shape(line, 14)); !slices.Equal(got, tc.want) {
				t.Errorf("%s with %s is drawn in %d runs, %v", tc.name, name, len(got), got)
			}
		}
	}
}

func TestALetterKeepsItsMarksInALabel(t *testing.T) {
	letters, marks := parsedTypeface(t, fixtureData(t, "Cantarell-Regular.ttf")), parsedTypeface(t, fixtureData(t, "Quicksand-VF.ttf"))
	want := []facedRun{{"a", letters}, {"l\u0306", marks}, {"e\u0301b", letters}}
	if got := facedRuns(NewChain(letters, marks).Shape("al\u0306e\u0301b", 14)); !slices.Equal(got, want) {
		t.Errorf("the marks are drawn as %v, want %v", got, want)
	}
}

func TestAStoresAnswerIsTakenOnlyWhereItDrawsBetter(t *testing.T) {
	letters, symbols, emoji := sequenceFaces(t)
	const heart = "\u2764\ufe0f"
	for _, tc := range []struct {
		name         string
		answer, want *Typeface
	}{{"an emoji face", emoji, emoji}, {"another text face", recodedTypeface(t, gomono.TTF, map[rune]rune{'\u2764': 'w'}), symbols}, {"none", nil, symbols}} {
		chain := NewChain(letters, symbols).WithResolver(func(string, int) *Typeface { return tc.answer }, nil)
		chain.PrewarmText(heart)
		if got := facedRuns(chain.Shape(heart, 14)); !slices.Equal(got, []facedRun{{heart, tc.want}}) {
			t.Errorf("with %s answered the heart is drawn as %v", tc.name, got)
		}
	}
}

func TestAKnownClusterIsPickedWithoutAllocating(t *testing.T) {
	letters, symbols, emoji := sequenceFaces(t)
	chain := NewChain(letters, symbols, emoji)
	for _, cluster := range []string{"a", "1\ufe0f\u20e3", "\u2764\ufe0f\u200d\U0001f525"} {
		rs := []rune(cluster)
		if n := testbuild.AllocsPerRun(100, func() { chain.faceFor(rs) }); n != 0 {
			t.Errorf("picking a face for %+q again allocates %v times", cluster, n)
		}
	}
}
