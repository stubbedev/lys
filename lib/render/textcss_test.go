package render

// The CSS text property tests at the render seam: word spacing rides
// the shaped advances, feature specs pick the OpenType features, the
// wrap options trade UAX #14 for break-all/keep-all/hyphens/space
// preservation, and justify knows its separator count.

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/text"
)

func fixtureFace(t *testing.T) *Typeface {
	t.Helper()
	f, err := LoadFont(FixtureFontData())
	if err != nil {
		t.Fatalf("load fixture font: %v", err)
	}
	return f
}

func TestWordSpacingAdvances(t *testing.T) {
	f := fixtureFace(t)
	plain := f.Shape("a b c", 20)
	wide := WithSpacing(f, Spacing{Word: 4}).Shape("a b c", 20)
	if got := wide.Advance() - plain.Advance(); got < 7.9 || got > 8.1 {
		t.Errorf("word spacing 4px over 2 separators grew %v, want 8", got)
	}
	noSpaces := WithSpacing(f, Spacing{Word: 4}).Shape("abc", 20)
	if noSpaces.Advance() != f.Shape("abc", 20).Advance() {
		t.Error("word spacing changed a run without separators")
	}
}

func TestFeatureSpec(t *testing.T) {
	f := fixtureFace(t)
	tab := f.WithFeatureSpec("tnum=1")
	if tab == f {
		t.Fatal("tnum spec returned the base face")
	}
	a := tab.Shape("1111", 20).Advance()
	b := tab.Shape("9999", 20).Advance()
	if a != b {
		t.Errorf("tnum digits advance %v vs %v, want uniform", a, b)
	}
	if f.WithFeatureSpec("") != f {
		t.Error("empty spec is not the base face")
	}
	if f.WithFeatureSpec("bad") != f {
		t.Error("malformed spec is not the base face")
	}
	if f.WithFeatureSpec("tnum=1") != tab {
		t.Error("WithFeatureSpec is not memoized")
	}
	if c := testChain(t); c.WithFeatureSpec("tnum=1") == c {
		t.Error("chain spec returned the base chain")
	}
}

func TestWrapOptions(t *testing.T) {
	f := fixtureFace(t)
	t.Run("hyphens none hides the soft hyphen", func(t *testing.T) {
		rows := WrapTextOpts(f, "auto\u00admatic", 40, 12, WrapOptions{Hyphens: HyphensOff})
		for _, r := range rows {
			if strings.Contains(r, "\u00ad") {
				t.Errorf("row %q kept a soft hyphen", r)
			}
		}
	})
	t.Run("hyphens manual renders the hyphen at the break", func(t *testing.T) {
		rows := WrapTextOpts(f, "photo\u00adgrapher", 40, 12, WrapOptions{Hyphens: HyphensManual})
		if len(rows) < 2 || !strings.HasSuffix(rows[0], "-") {
			t.Errorf("rows = %q, want a first row ending in -", rows)
		}
		for _, r := range rows[1:] {
			if strings.Contains(r, "\u00ad") {
				t.Errorf("row %q kept an interior soft hyphen", r)
			}
		}
	})
	t.Run("break-all breaks inside the long word", func(t *testing.T) {
		rows := WrapTextOpts(f, "abcdefghijklm", 40, 12, WrapOptions{Break: WrapWordBreakAll})
		if len(rows) < 2 {
			t.Fatalf("rows = %q, want the word split", rows)
		}
		for _, r := range rows {
			if f.Shape(r, 12).Advance() > 40.5 {
				t.Errorf("row %q overflows", r)
			}
		}
	})
	t.Run("keep-all keeps a run of ideographs whole", func(t *testing.T) {
		rows := WrapTextOpts(f, "日本語 日本語", f.ShapeRune('日', 12).Advance()*2, 12, WrapOptions{Break: WrapWordKeepAll})
		if want := []string{"日本語", "日本語"}; !slices.Equal(rows, want) {
			t.Errorf("rows = %q, want %q", rows, want)
		}
	})
	t.Run("keep-all keeps the words whole", func(t *testing.T) {
		rows := WrapTextOpts(f, "one two three", 40, 12, WrapOptions{Break: WrapWordKeepAll})
		whole := map[string]bool{"one": true, "two": true, "three": true}
		for _, r := range rows {
			for w := range strings.SplitSeq(strings.TrimRight(r, " "), " ") {
				if !whole[w] {
					t.Errorf("row %q broke the word %q", r, w)
				}
			}
		}
	})
	t.Run("preserved spaces ride the rows", func(t *testing.T) {
		rows := WrapTextOpts(f, "aa bb", 100, 12, WrapOptions{Spaces: SpacesPreserve})
		if len(rows) != 1 || rows[0] != "aa bb" {
			t.Errorf("rows = %q, want the untouched row", rows)
		}
	})
	t.Run("plain WrapText is the zero options", func(t *testing.T) {
		a := WrapText(f, "one two three", 40, 12)
		b := WrapTextOpts(f, "one two three", 40, 12, WrapOptions{})
		if strings.Join(a, "|") != strings.Join(b, "|") {
			t.Errorf("default rows %q != %q", a, b)
		}
	})
}

// countingShaper counts the shapes a wrap asks of its font.
type countingShaper struct {
	textShaper
	shapes int
}

func (c *countingShaper) Shape(s string, px float64) *ShapedText {
	c.shapes++
	return c.textShaper.Shape(s, px)
}

func (c *countingShaper) ShapeDir(s string, px float64, d text.Direction) *ShapedText {
	c.shapes++
	return c.textShaper.ShapeDir(s, px, d)
}

func TestWrapUnlimitedShapesNothing(t *testing.T) {
	label := strings.Repeat("the quick brown fox jumps over the lazy dog ", 8)
	txt := label + "\n" + label + "\r\n" + label
	for _, o := range []WrapOptions{{}, {Break: WrapWordBreakAll}, {Break: WrapWordKeepAll}, {Spaces: SpacesBreak}, {BreakWords: true}} {
		c := &countingShaper{textShaper: fixtureFace(t)}
		rows := wrapLines(c, txt, math.Inf(1), 12, o)
		if len(rows) != 3 {
			t.Errorf("%+v: rows = %d, want one per hard line (3)", o, len(rows))
		}
		if c.shapes != 0 {
			t.Errorf("%+v: an unlimited wrap of 3 hard lines shaped %d times, want 0", o, c.shapes)
		}
	}
	c := &countingShaper{textShaper: fixtureFace(t)}
	if rows := wrapLines(c, label, 200, 12, WrapOptions{}); len(rows) < 2 || c.shapes == 0 {
		t.Errorf("a finite wrap gave %d rows from %d shapes, want it broken by shaping", len(rows), c.shapes)
	}
}

// A finite wrap measures its candidate rows in the line shaped whole, so
// it shapes each hard line once however many break opportunities the
// line has (#577), and the rows it fills are the greedy ones: each row
// that holds a break fits the width when shaped alone, and the next
// row's first word would not have fit after it.
func TestAFiniteWrapShapesEachHardLineOnce(t *testing.T) {
	label := strings.Repeat("the quick brown fox jumps over the lazy dog ", 8)
	txt := label + "\n" + label + "\r\n" + label
	f := fixtureFace(t)
	const width = 120.0
	for _, o := range []WrapOptions{{}, {Break: WrapWordBreakAll}, {Break: WrapWordKeepAll}, {Spaces: SpacesBreak}, {BreakWords: true}} {
		c := &countingShaper{textShaper: f}
		rows := wrapLines(c, txt, width, 12, o)
		if c.shapes != 3 {
			t.Errorf("%+v: a wrap of 3 hard lines into %d rows shaped %d times, want once a hard line", o, len(rows), c.shapes)
		}
		if len(rows) < 6 {
			t.Errorf("%+v: %d rows, want each hard line broken", o, len(rows))
		}
	}
	rows := wrapLines(f, label, width, 12, WrapOptions{})
	for i, row := range rows {
		if adv := f.Shape(row, 12).Advance(); adv > width {
			t.Errorf("row %d %q is %.2f px wide, over the %.0f px width", i, row, adv, width)
		}
		if i+1 == len(rows) {
			continue
		}
		next, _, _ := strings.Cut(rows[i+1], " ")
		if adv := f.Shape(row+" "+next, 12).Advance(); adv <= width {
			t.Errorf("row %d %q closed before %q, which fits after it at %.2f px", i, row, next, adv)
		}
	}
}

func TestWrapUnlimitedMatchesWideWrap(t *testing.T) {
	texts := []string{
		"", " ", "   ", "one", "  lead and trail  ", "one two  three",
		"auto\u00admatic photo\u00ad", "a\nb\r\n\n  c  ", "שלום world مرحبا", "漢字かな混じり文です",
		"bad \xff\xfe utf8 ", "\xff", "x\u00ad",
	}
	for _, f := range []textShaper{fixtureFace(t), testChain(t)} {
		for _, s := range texts {
			for _, o := range allWrapOptions() {
				got := wrapLines(f, s, math.Inf(1), 12, o)
				want := wrapLines(f, s, 1e9, 12, o)
				if strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
					t.Errorf("%q %+v: unlimited rows %q, wide rows %q", s, o, got, want)
				}
			}
		}
	}
}

// allWrapOptions is every combination of the wrap options, the indent
// varying with them.
func allWrapOptions() []WrapOptions {
	var opts []WrapOptions
	for _, br := range []WrapWordMode{WrapWordNormal, WrapWordBreakAll, WrapWordKeepAll} {
		for _, h := range []HyphensMode{HyphensLegacy, HyphensOff, HyphensManual} {
			for _, sp := range []SpacesMode{SpacesCollapse, SpacesPreserve, SpacesBreak} {
				for bits := range 4 {
					opts = append(opts, WrapOptions{
						Break: br, Hyphens: h, Spaces: sp, Anywhere: bits&1 != 0,
						BreakWords: bits&2 != 0, Indent: float64(bits) * 3,
					})
				}
			}
		}
	}
	return opts
}

func TestWrapLeadingSpacesKeepEveryWord(t *testing.T) {
	lines := []string{" ", "   ", "  a", "   ab cd", " \u00a0x  y ", "    abcdefghijklmnop qr"}
	f := fixtureFace(t)
	for _, line := range lines {
		for _, o := range allWrapOptions() {
			for _, w := range []float64{1, 15, 40, 200} {
				rows := wrapLines(f, line, w, 12, o)
				if len(rows) == 0 {
					t.Fatalf("%q at %v %+v: no rows", line, w, o)
				}
				joined := strings.Join(rows, "")
				if o.Spaces.preserved() && joined != line {
					t.Errorf("%q at %v %+v: preserved rows %q lost text", line, w, o, rows)
				}
				if strings.ReplaceAll(joined, " ", "") != strings.ReplaceAll(line, " ", "") {
					t.Errorf("%q at %v %+v: rows %q lost a word", line, w, o, rows)
				}
			}
		}
	}
}

func TestJustifySeparatorCount(t *testing.T) {
	f := fixtureFace(t)
	s := f.Shape("a b c", 12)
	if got := s.SeparatorCount(); got != 2 {
		t.Errorf("separators = %d, want 2", got)
	}
	if got := f.Shape("abc", 12).SeparatorCount(); got != 0 {
		t.Errorf("separators without spaces = %d", got)
	}
}

func TestDrawJustifiedPaints(t *testing.T) {
	f := fixtureFace(t)
	s := f.Shape("a b", 12)
	white := Color(0xffffffff)
	cvData := make([]byte, Stride(60)*20)
	cv := New(cvData, Stride(60), 60, 20)
	s.Draw(cv, 0, 14, white)
	blankData := make([]byte, Stride(60)*20)
	s.DrawJustified(New(blankData, Stride(60), 60, 20), 0, 14, white, 6)
	if string(cvData) == string(blankData) {
		t.Error("justify with a gap painted the plain draw")
	}
	zeroData := make([]byte, Stride(60)*20)
	s.DrawJustified(New(zeroData, Stride(60), 60, 20), 0, 14, white, 0)
	if string(cvData) != string(zeroData) {
		t.Error("justify with zero gap differs from Draw")
	}
}
