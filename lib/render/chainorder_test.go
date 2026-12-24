package render

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/text"
)

const (
	shalom = "\u05e9\u05dc\u05d5\u05dd"
	olam   = "\u05e2\u05d5\u05dc\u05dd"
)

func fixtureTypeface(t *testing.T, path ...string) *Typeface {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"testdata"}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	tf, err := LoadFont(data)
	if err != nil {
		t.Fatal(err)
	}
	return tf
}

type facedRun struct {
	text string
	face *Typeface
}

func (r facedRun) String() string { return fmt.Sprintf("%+q in %s", r.text, r.face.Family()) }

func lineOf(runs []facedRun) string {
	var line strings.Builder
	for _, r := range runs {
		line.WriteString(r.text)
	}
	return line.String()
}

func facedRuns(s *ShapedText) []facedRun {
	rs := []rune(s.Text())
	out := make([]facedRun, len(s.runs))
	for i, r := range s.runs {
		out[i] = facedRun{string(rs[r.start:r.end]), r.face}
	}
	return out
}

func TestRightToLeftTextOfAFallbackFaceReadsAsInOneFace(t *testing.T) {
	latin, hebrew := fixtureTypeface(t, "Cantarell-Regular.ttf"), fixtureTypeface(t, "NotoSansHebrew-Regular.ttf")
	for _, line := range []string{shalom + " " + olam, shalom + " " + olam + " " + shalom} {
		want := hebrew.Shape(line, 14).CaretPositions()
		if got := NewChain(latin, hebrew).Shape(line, 14).CaretPositions(); !slices.Equal(got, want) {
			t.Errorf("the carets of %q run %.0f, want %.0f as in the one face", line, got, want)
		}
	}
}

func TestTheFacesOfALineAreLaidOutInReadingOrder(t *testing.T) {
	latin, hebrew := fixtureTypeface(t, "Cantarell-Regular.ttf"), fixtureTypeface(t, "NotoSansHebrew-Regular.ttf")
	const sign = "\u00a7"
	if hebrew.Covers('\u00a7') || !latin.Covers('\u00a7') {
		t.Fatal("the section sign is meant to be of the Latin face alone")
	}
	chain := NewChain(latin, hebrew)
	for _, tc := range []struct {
		name string
		text string
		base text.Direction
		want []facedRun
	}{
		{"right to left", shalom + sign + olam, text.DirectionAuto, []facedRun{{olam, hebrew}, {sign, latin}, {shalom, hebrew}}},
		{"brackets and a number", shalom + " (12) " + olam, text.DirectionAuto, []facedRun{{olam, hebrew}, {") ", latin}, {"12", latin}, {" (", latin}, {shalom, hebrew}}},
		{"right to left in Latin text", "a " + shalom + sign + olam + " b", text.DirectionAuto, []facedRun{{"a ", latin}, {olam, hebrew}, {sign, latin}, {shalom, hebrew}, {" b", latin}}},
		{"left to right", "ab, c", text.DirectionAuto, []facedRun{{"ab, c", latin}}},
	} {
		sh := chain.ShapeDir(tc.text, 14, tc.base)
		if got := facedRuns(sh); !slices.Equal(got, tc.want) {
			t.Errorf("%s is laid out as %v, want %v", tc.name, got, tc.want)
		}
	}
	carets := chain.Shape(shalom+sign+olam, 14).CaretPositions()
	if !slices.IsSortedFunc(carets, func(a, b float64) int { return int(b - a) }) {
		t.Errorf("the carets of right-to-left text run %.0f, want each left of the one before", carets)
	}
}

func TestWhatJoinsTwoWordsOfAFallbackFaceIsDrawnInIt(t *testing.T) {
	latin, mono := chainTestTypefaces(t)
	emoji := fixtureTypeface(t, "color", "twemoji_smiley-sbix.ttf")
	const (
		ni, hao = "\u4f60", "\u597d"
		grin    = "\U0001f601"
	)
	chain := NewChain(latin).WithResolver(func(cluster string, _ int) *Typeface {
		switch cluster {
		case ni, hao:
			return mono
		case grin:
			return emoji
		}
		return nil
	}, nil)
	chain.PrewarmText(ni + hao + grin)
	for _, tc := range []struct {
		name string
		want []facedRun
	}{
		{"a comma and a space", []facedRun{{ni + ", " + hao, mono}}},
		{"a digit", []facedRun{{ni, mono}, {" 1 ", latin}, {hao, mono}}},
		{"a letter", []facedRun{{ni, mono}, {" a ", latin}, {hao, mono}}},
		{"a space before Latin text", []facedRun{{ni, mono}, {" b", latin}}},
		{"a space at the end", []facedRun{{ni, mono}, {" ", latin}}},
		{"a space between emoji", []facedRun{{grin, emoji}, {" ", latin}, {grin, emoji}}},
	} {
		if got := facedRuns(chain.Shape(lineOf(tc.want), 14)); !slices.Equal(got, tc.want) {
			t.Errorf("%s is drawn as %v, want %v", tc.name, got, tc.want)
		}
	}
}
