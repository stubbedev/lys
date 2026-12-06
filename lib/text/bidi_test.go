package text

// The bidirectional resolution tests: level and reordering vectors from
// UAX #9 (uppercase letters stand for right-to-left letters, the spec's
// own convention, realized here as Hebrew), a cross-check against
// x/text's independent resolution of the same paragraphs, and the
// visual caret mapping lys-ui's editable widgets move by.

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"

	"github.com/stubbedev/lys/lib/testbuild"
)

// expand repeats each run's direction over its span: the per-rune
// levels as parity, the only part UAX #9 conformance requires.
func expand(rs []rune, runs []Run) []int {
	levels := make([]int, len(rs))
	for _, r := range runs {
		lvl := 0
		if r.RTL {
			lvl = 1
		}
		for i := r.Start; i < r.End; i++ {
			levels[i] = lvl
		}
	}
	return levels
}

// upperIsRTL replaces uppercase ASCII with Hebrew letters, standing in
// for the spec's uppercase-means-RTL convention so the classic vectors
// read like the spec.
func upperIsRTL(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			b.WriteRune(r - 'A' + '\u05d0')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// xtextLevels resolves s through x/text's own UAX #9 — the independent
// reference implementation this package's levels must agree with — and
// returns the per-rune level parity.
func xtextLevels(t *testing.T, s string, d Direction) []int {
	t.Helper()
	p := new(bidi.Paragraph)
	if d == DirectionRTL {
		if _, err := p.SetString(s, bidi.DefaultDirection(bidi.RightToLeft)); err != nil {
			t.Fatalf("x/text SetString: %v", err)
		}
	} else {
		if _, err := p.SetString(s); err != nil {
			t.Fatalf("x/text SetString: %v", err)
		}
	}
	o, err := p.Order()
	if err != nil {
		t.Fatalf("x/text Order: %v", err)
	}
	var levels []int
	for i := range o.NumRuns() {
		r := o.Run(i)
		lvl := 0
		if r.Direction() == bidi.RightToLeft {
			lvl = 1
		}
		for range utf8.RuneCountInString(r.String()) {
			levels = append(levels, lvl)
		}
	}
	return levels
}

func TestBidiRunsLevels(t *testing.T) {
	tests := []struct {
		name string
		text string
		dir  Direction
		want string // per-rune level parity
		rtl  bool
	}{
		{"pure LTR is one even run", "car means car.", DirectionAuto, "00000000000000", false},
		{"pure RTL is one odd run", "אבג אבג.", DirectionAuto, "11111111", true},
		{
			"UAX #9 3.1.1: car is THE CAR in arabic",
			upperIsRTL("car is THE CAR in arabic"),
			DirectionAuto,
			"0000000" + "1111111" + "0000000000",
			false,
		},
		{
			"weak types: digits stay even inside RTL",
			"hello אבג 123",
			DirectionAuto,
			"000000" + "1111" + "000",
			false,
		},
		{
			"punctuation takes the surrounding RTL",
			"שלום, world!",
			DirectionAuto,
			"111111" + "00000" + "1",
			true,
		},
		{
			"forced RTL keeps Latin at an even level",
			"car means car.",
			DirectionRTL,
			"0000000000000" + "1",
			true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs := []rune(tt.text)
			runs := BidiRuns(tt.text, tt.dir)
			if len(runs) == 0 && tt.text != "" {
				t.Fatalf("no runs for %q", tt.text)
			}
			if levelsString(expand(rs, runs)) != tt.want {
				t.Errorf("levels = %s, want %s", levelsString(expand(rs, runs)), tt.want)
			}
			if got := RTL(tt.text, tt.dir); got != tt.rtl {
				t.Errorf("RTL = %v, want %v", got, tt.rtl)
			}
			for _, r := range runs {
				if (r.Level%2 == 1) != r.RTL {
					t.Errorf("run %+v: level parity and RTL disagree", r)
				}
				if r.Start >= r.End {
					t.Errorf("run %+v: empty span", r)
				}
			}
		})
	}
}

func levelsRunes(levels []int) []rune {
	out := make([]rune, len(levels))
	for i, l := range levels {
		out[i] = rune('0' + l)
	}
	return out
}

func levelsString(levels []int) string { return string(levelsRunes(levels)) }

// TestBidiRunsAutoDetect pins the first-strong rule the Direction API
// documents: forced directions always answer, auto reads the first
// strong character, and neutrals-only text never flips.
func TestBidiRunsAutoDetect(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"hello", false},
		{"אבג", true},
		{"123 - 456", false},           // neutrals only: rule P3 defaults LTR
		{"... !!!", false},             // neutrals only
		{"      אבג", true},            // leading whitespace skipped
		{"אבג hello", true},            // first strong wins
		{"hello אבג", false},           // first strong wins
		{"aאb", false},                 // first strong character decides
		{"\u2067אבג\u2069 abc", false}, // isolated letters skipped (P2)
		{"\u2066abc\u2069 אבג", true},  // isolated letters skipped (P2)
		{"\u2067אבג", false},           // an unmatched isolate runs to the end
		{"\u2067abc\nאבג", true},       // an isolate closes at its paragraph's end
		{"", false},                    // empty: LTR, no runs
	}
	for _, c := range cases {
		if got := RTL(c.text, DirectionAuto); got != c.want {
			t.Errorf("RTL(%q, auto) = %v, want %v", c.text, got, c.want)
		}
	}
	if RTL("אבג", DirectionLTR) {
		t.Error("forced LTR must resolve left to right even for RTL text")
	}
	if !RTL("hello", DirectionRTL) {
		t.Error("forced RTL must resolve right to left even for LTR text")
	}
	if !RTL("", DirectionRTL) {
		t.Error("an empty paragraph forced RTL resolved left to right")
	}
	if RTL("", DirectionLTR) {
		t.Error("an empty paragraph forced LTR resolved right to left")
	}
	if runs := BidiRuns("", DirectionAuto); len(runs) != 0 {
		t.Errorf("empty text runs = %v, want none", runs)
	}
}

// TestBidiRunsResolvesEachParagraph holds multi-paragraph text to rule
// P1: every paragraph resolves as it would alone, offset to its place,
// its separator (CR LF as one) at the paragraph embedding level, no
// rune dropped and each paragraph's runs in its own visual order.
func TestBidiRunsResolvesEachParagraph(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		d    Direction
		want []Run
	}{
		{"two LTR paragraphs", "a\nb", DirectionAuto, []Run{{0, 2, 0, false}, {2, 3, 0, false}}},
		{"mixed directions", "abc אבג\nאבג abc", DirectionAuto, []Run{
			{0, 4, 0, false},
			{4, 7, 1, true},
			{7, 8, 0, false},
			{12, 15, 2, false},
			{8, 12, 1, true},
		}},
		{"RTL paragraph then LTR", "אבג\nabc", DirectionAuto, []Run{{0, 4, 1, true}, {4, 7, 0, false}}},
		{"forced RTL", "abc\nאבג", DirectionRTL, []Run{
			{3, 4, 1, true}, {0, 3, 2, false}, {4, 7, 1, true},
		}},
		{"lone separator", "\n", DirectionAuto, []Run{{0, 1, 0, false}}},
		{"lone separator forced RTL", "\n", DirectionRTL, []Run{{0, 1, 1, true}}},
		{"empty paragraphs", "\n\n", DirectionAuto, []Run{{0, 1, 0, false}, {1, 2, 0, false}}},
		{"CRLF is one separator", "a\r\nb", DirectionAuto, []Run{{0, 3, 0, false}, {3, 4, 0, false}}},
		{"CR CR is two", "\r\r", DirectionAuto, []Run{{0, 1, 0, false}, {1, 2, 0, false}}},
		{"LF CR is two", "a\n\rb", DirectionAuto, []Run{{0, 2, 0, false}, {2, 3, 0, false}, {3, 4, 0, false}}},
		{"trailing separator", "אבג\u2029", DirectionAuto, []Run{{0, 4, 1, true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := BidiRuns(tc.s, tc.d); !slices.Equal(got, tc.want) {
				t.Errorf("BidiRuns(%q, %d) = %v, want %v", tc.s, tc.d, got, tc.want)
			}
		})
	}
}

// TestBidiRunsParagraphsMatchTheResolver checks each paragraph of
// multi-paragraph text against the resolver run over that paragraph
// alone: the same per-rune levels, every rune covered once.
func TestBidiRunsParagraphsMatchTheResolver(t *testing.T) {
	paragraphs := []string{"abc אבג 123", "אבג (abc) ١٢٣", "", "12.5% אבג", "\u2067אבג\u2069 def", "plain"}
	for _, sep := range []string{"\n", "\r\n", "\r", "\u2029", "\u0085", "\u001c"} {
		for _, d := range []Direction{DirectionAuto, DirectionLTR, DirectionRTL} {
			s := strings.Join(paragraphs, sep)
			got := runLevels(t, s, BidiRuns(s, d))
			at := 0
			for i, para := range paragraphs {
				n := utf8.RuneCountInString(para)
				want := runLevels(t, para, resolveUncached(para, d).runs)
				if !slices.Equal(got[at:at+n], want) {
					t.Errorf("sep %q dir %d paragraph %q: levels %v, alone %v", sep, d, para, got[at:at+n], want)
				}
				at += n
				if i == len(paragraphs)-1 {
					break
				}
				lvl := 0
				if firstStrongRTL(para, d) {
					lvl = 1
				}
				for k := range utf8.RuneCountInString(sep) {
					if got[at+k] != lvl {
						t.Errorf("sep %q dir %d after %q: level %d, want the paragraph's %d", sep, d, para, got[at+k], lvl)
					}
				}
				at += utf8.RuneCountInString(sep)
			}
		}
	}
}

// runLevels expands runs over s into per-rune levels, failing on a rune
// covered twice or not at all.
func runLevels(t *testing.T, s string, runs []Run) []int {
	t.Helper()
	levels := make([]int, utf8.RuneCountInString(s))
	seen := make([]bool, len(levels))
	for _, r := range runs {
		for i := r.Start; i < r.End; i++ {
			if seen[i] {
				t.Fatalf("%q: rune %d covered twice by %v", s, i, runs)
			}
			seen[i] = true
			levels[i] = r.Level
		}
	}
	if i := slices.Index(seen, false); i >= 0 {
		t.Fatalf("%q: rune %d dropped by %v", s, i, runs)
	}
	return levels
}

// TestBidiRunsMatchesXText cross-checks the per-rune level parity
// against x/text's resolution of the same paragraphs — two ports of the
// reference implementation agreeing rule by rule.
func TestBidiRunsMatchesXText(t *testing.T) {
	cases := []struct {
		text string
		dir  Direction
	}{
		{"car means CAR.", DirectionAuto},
		{"hello אבג 123", DirectionAuto},
		{"שלום, world!", DirectionAuto},
		{"he said \"I NEED WATER!\", and expired.", DirectionAuto},
		{"ערכים 123, 456, 789, בסדר?", DirectionAuto},
		{"אבג hello אבג", DirectionAuto},
		{"car means CAR.", DirectionRTL},
		{"hello אבג 123", DirectionRTL},
		{"123 - 456", DirectionRTL},
	}
	for _, c := range cases {
		rs := []rune(c.text)
		mine := expand(rs, BidiRuns(c.text, c.dir))
		ref := xtextLevels(t, c.text, c.dir)
		if !slices.Equal(mine, ref) {
			t.Errorf("%q (dir %d): levels %v, x/text %v", c.text, c.dir, levelsString(mine), levelsString(ref))
		}
	}
}

// TestBidiRunsDisplayOrder pins the visual composition: runs in the
// order BidiRuns returns them, RTL pieces reversed the way the shaper
// draws them, read off the classic UAX #9 §3.4 displays and their
// weak-type refinements.
func TestBidiRunsDisplayOrder(t *testing.T) {
	cases := []struct {
		name string
		text string
		dir  Direction
		want string
	}{
		{
			// §3.4 example 1: levels 00000000001110, display car means
			// RAC — the Hebrew word reversed, the period left alone.
			"UAX #9 3.4 example 1", upperIsRTL("car means CAR."), DirectionAuto,
			"car means סאג.",
		},
		{
			// The digits keep their order and sit between the Latin and
			// the reversed Hebrew.
			"mixed line with weak types", "hello אבג 123", DirectionAuto,
			"hello 123 גבא",
		},
		{
			// An RTL paragraph reads right to left: the last word comes
			// back leftmost, the Latin island keeps its order, and the
			// neutral spaces ride with the Hebrew runs.
			"RTL base with Latin island", "אבג hello אבג", DirectionAuto,
			"גבא hello גבא",
		},
		{
			// Forced RTL: the trailing period takes the paragraph
			// direction and lands leftmost.
			"forced RTL over Latin", "car means car.", DirectionRTL,
			".car means car",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rs := []rune(c.text)
			var b strings.Builder
			for _, r := range BidiRuns(c.text, c.dir) {
				piece := string(rs[r.Start:r.End])
				if r.RTL {
					b.Write(bidi.AppendReverse(nil, []byte(piece)))
					continue
				}
				b.WriteString(piece)
			}
			if got := b.String(); got != c.want {
				t.Errorf("visual = %q, want %q", got, c.want)
			}
		})
	}
}

// visualSequence is the caret boundary sequence VisualStep walks over
// rs, leftmost first: stepped left from 0 until it stays put, then
// right until it does.
func visualSequence(rs []rune, runs []Run) []int {
	b := 0
	for {
		l, ok := VisualStep(rs, runs, b, -1)
		if !ok {
			break
		}
		b = l
	}
	seq := []int{b}
	for {
		r, ok := VisualStep(rs, runs, b, 1)
		if !ok {
			return seq
		}
		seq = append(seq, r)
		b = r
	}
}

// TestVisualOrder pins the caret boundary sequence the arrow keys walk.
func TestVisualOrder(t *testing.T) {
	t.Run("pure LTR is the logical order", func(t *testing.T) {
		rs := []rune("abc def")
		order := visualSequence(rs, BidiRuns(string(rs), DirectionAuto))
		want := []int{0, 1, 2, 3, 4, 5, 6, 7}
		if !slices.Equal(order, want) {
			t.Errorf("order = %v, want %v", order, want)
		}
	})
	t.Run("pure RTL reads right to left", func(t *testing.T) {
		rs := []rune("אבג")
		order := visualSequence(rs, BidiRuns(string(rs), DirectionAuto))
		want := []int{3, 2, 1, 0}
		if !slices.Equal(order, want) {
			t.Errorf("order = %v, want %v", order, want)
		}
	})
	t.Run("mixed line crosses at the run junction", func(t *testing.T) {
		rs := []rune("abc אבג")
		order := visualSequence(rs, BidiRuns(string(rs), DirectionAuto))
		want := []int{0, 1, 2, 3, 4, 7, 6, 5}
		if !slices.Equal(order, want) {
			t.Errorf("order = %v, want %v", order, want)
		}
	})
	t.Run("numbers stay left to right inside RTL", func(t *testing.T) {
		rs := []rune("אבג 123")
		order := visualSequence(rs, BidiRuns(string(rs), DirectionAuto))
		// Visual: the digits leftmost (logical 4..6 in order), then the
		// Hebrew word reversed.
		want := []int{4, 5, 6, 7, 3, 2, 1, 0}
		if !slices.Equal(order, want) {
			t.Errorf("order = %v, want %v", order, want)
		}
	})
	t.Run("every boundary appears exactly once", func(t *testing.T) {
		rs := []rune("hello אבג 123 world")
		order := visualSequence(rs, BidiRuns(string(rs), DirectionAuto))
		got := slices.Clone(order)
		slices.Sort(got)
		want := make([]int, len(rs)+1)
		for i := range want {
			want[i] = i
		}
		if !slices.Equal(got, want) {
			t.Errorf("order is not a permutation of 0..%d: %v", len(rs), order)
		}
	})
}

func TestVisualStep(t *testing.T) {
	rs := []rune("abc אבג")
	runs := BidiRuns(string(rs), DirectionAuto)
	t.Run("LTR side steps logically", func(t *testing.T) {
		if got, _ := VisualStep(rs, runs, 1, 1); got != 2 {
			t.Errorf("right from 1 = %d, want 2", got)
		}
		if got, _ := VisualStep(rs, runs, 1, -1); got != 0 {
			t.Errorf("left from 1 = %d, want 0", got)
		}
	})
	t.Run("crossing the junction walks around the Hebrew block", func(t *testing.T) {
		if got, _ := VisualStep(rs, runs, 3, 1); got != 4 {
			t.Errorf("right from 3 = %d, want 4", got)
		}
		// Boundary 4 sits at the Hebrew block's left edge; the next
		// boundary to the right is the block's other edge, logical 7.
		if got, _ := VisualStep(rs, runs, 4, 1); got != 7 {
			t.Errorf("right from 4 = %d, want 7", got)
		}
		if got, _ := VisualStep(rs, runs, 4, -1); got != 3 {
			t.Errorf("left from 4 = %d, want 3", got)
		}
	})
	t.Run("inside the Hebrew run arrows move visually", func(t *testing.T) {
		// Boundaries 5 and 6 sit between the Hebrew letters, visually
		// ordered after 7: right from 6 climbs toward א, left from 5
		// drops toward ג.
		if got, _ := VisualStep(rs, runs, 5, -1); got != 6 {
			t.Errorf("left from 5 = %d, want 6", got)
		}
		if got, _ := VisualStep(rs, runs, 6, 1); got != 5 {
			t.Errorf("right from 6 = %d, want 5", got)
		}
		if got, _ := VisualStep(rs, runs, 7, 1); got != 6 {
			t.Errorf("right from 7 = %d, want 6", got)
		}
	})
	t.Run("the visual ends come back unchanged and not ok", func(t *testing.T) {
		if got, ok := VisualStep(rs, runs, 0, -1); got != 0 || ok {
			t.Errorf("left from 0 = %d, %v, want 0, false", got, ok)
		}
		if got, ok := VisualStep(rs, runs, 5, 1); got != 5 || ok {
			t.Errorf("right from the visual end = %d, %v, want 5, false", got, ok)
		}
	})
	t.Run("a step inside the line is ok", func(t *testing.T) {
		if _, ok := VisualStep(rs, runs, 0, 1); !ok {
			t.Error("right from 0 is not ok")
		}
		if _, ok := VisualStep(rs, runs, 5, -1); !ok {
			t.Error("left from the visual end is not ok")
		}
	})
	t.Run("positions inside a cluster snap first", func(t *testing.T) {
		marked := []rune("a\u0301ב")
		mRuns := BidiRuns(string(marked), DirectionAuto)
		// Rune 1 is the combining mark inside "á": stepping right
		// crosses the whole cluster to the next boundary.
		if got, _ := VisualStep(marked, mRuns, 1, 1); got != 2 {
			t.Errorf("right from the mark = %d, want 2", got)
		}
		if got, _ := VisualStep(marked, mRuns, 1, -1); got != 0 {
			t.Errorf("left from the mark = %d, want 0", got)
		}
	})
}

func TestVisualWordStep(t *testing.T) {
	newRuns := func(s string) ([]rune, []Run) {
		rs := []rune(s)
		return rs, BidiRuns(string(rs), DirectionAuto)
	}
	t.Run("word ends rightward, stops at the end", func(t *testing.T) {
		rs, runs := newRuns("alpha beta")
		for _, c := range []struct{ at, want int }{{0, 5}, {5, 10}, {10, 10}, {3, 5}, {6, 10}} {
			if got := VisualWordStep(rs, runs, c.at, 1); got != c.want {
				t.Errorf("word right from %d = %d, want %d", c.at, got, c.want)
			}
		}
	})
	t.Run("word starts leftward, stops at the start", func(t *testing.T) {
		rs, runs := newRuns("alpha beta")
		for _, c := range []struct{ at, want int }{{10, 6}, {6, 0}, {0, 0}, {8, 6}} {
			if got := VisualWordStep(rs, runs, c.at, -1); got != c.want {
				t.Errorf("word left from %d = %d, want %d", c.at, got, c.want)
			}
		}
	})
	t.Run("mixed line steps through the Hebrew block", func(t *testing.T) {
		rs, runs := newRuns("alpha אבג beta")
		// From after "alpha" (5, the Hebrew block's left edge): word
		// right steps across the block to its far edge (9); word right
		// again lands at beta's end.
		if got := VisualWordStep(rs, runs, 5, 1); got != 9 {
			t.Errorf("word right from 5 = %d, want 9 (far edge of the Hebrew word)", got)
		}
		if got := VisualWordStep(rs, runs, 9, 1); got != 14 {
			t.Errorf("word right from 9 = %d, want 14 (end of beta)", got)
		}
		// Word left from beta's start (10) crosses the block to its
		// start boundary (6); from there on to the line start.
		if got := VisualWordStep(rs, runs, 10, -1); got != 6 {
			t.Errorf("word left from 10 = %d, want 6 (start of the Hebrew word)", got)
		}
		if got := VisualWordStep(rs, runs, 6, -1); got != 0 {
			t.Errorf("word left from 6 = %d, want 0", got)
		}
	})
}

// TestBidiCache pins the (text, direction) keyed reuse: the second
// resolution of the same paragraph is the identical, shared result,
// and a direction change resolves separately.
func TestBidiCache(t *testing.T) {
	first := BidiRuns("hello אבג 123", DirectionAuto)
	second := BidiRuns("hello אבג 123", DirectionAuto)
	if &first[0] != &second[0] {
		t.Error("second resolution returned a fresh slice, want the cached one")
	}
	if forced := BidiRuns("hello אבג 123", DirectionRTL); &forced[0] == &first[0] {
		t.Error("a direction change must not serve the auto resolution")
	}
	if other := BidiRuns("hello אבג 456", DirectionAuto); &other[0] == &first[0] {
		t.Error("a text change must not serve the cached resolution")
	}
}

// TestPlainLTRTextResolvesAsTheResolverDoes holds the fast path to the
// resolver over every code point, at a paragraph's start, middle and
// end: text the scan passes resolves to one level-0 run spanning it,
// the run BidiRuns hands back without resolving.
func TestPlainLTRTextResolvesAsTheResolverDoes(t *testing.T) {
	passed := 0
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		s := string(r) + "a" + string(r) + " 1." + string(r)
		for _, d := range []Direction{DirectionAuto, DirectionLTR} {
			if !plainLTR(s, d) {
				continue
			}
			passed++
			want := resolveUncached(s, d)
			got := BidiRuns(s, d)
			if want.rtl || !slices.Equal(got, want.runs) {
				t.Fatalf("U+%04X under %d: fast path %v, resolver %v (rtl %v)", r, d, got, want.runs, want.rtl)
			}
			if RTL(s, d) {
				t.Fatalf("U+%04X under %d: RTL true for plain left-to-right text", r, d)
			}
		}
	}
	if passed == 0 {
		t.Fatal("no code point took the fast path")
	}
}

// TestPlainLTRRejectsWhatOpensAnotherLevel names the classes the fast
// path leaves to the resolver: right-to-left letters, Arabic digits,
// explicit formatting characters, paragraph separators, a forced
// right-to-left base and the empty paragraph.
func TestPlainLTRRejectsWhatOpensAnotherLevel(t *testing.T) {
	for _, tc := range []struct {
		s string
		d Direction
	}{
		{"abc אבג", DirectionAuto},
		{"abc مرحبا", DirectionLTR},
		{"abc ١٢٣", DirectionAuto},
		{"abc \u200f", DirectionAuto},
		{"abc \u202b def", DirectionAuto},
		{"abc \u2067 def \u2069", DirectionAuto},
		{"abc\ndef", DirectionAuto},
		{"abc", DirectionRTL},
		{"", DirectionAuto},
	} {
		if plainLTR(tc.s, tc.d) {
			t.Errorf("plainLTR(%q, %d) = true, want the resolver", tc.s, tc.d)
		}
	}
	if !plainLTR("Region & language: 12.5% (en_US)", DirectionAuto) {
		t.Error("plain Latin text left the fast path")
	}
}

// TestResolvingLTRTextAllocatesOnlyItsRun gates the per-string cost of
// fresh left-to-right labels, the bulk of a page's text: BidiRuns
// allocates its one run and nothing else, RTL nothing at all. Mixed
// text still pays the full resolution.
func TestResolvingLTRTextAllocatesOnlyItsRun(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const n = 64
	ltr := make([]string, n)
	mixed := make([]string, n)
	for i := range n {
		ltr[i] = "Label number " + strconv.Itoa(i) + ", plain text"
		mixed[i] = "Label " + strconv.Itoa(i) + " שלום עולם"
	}
	if got := testbuild.Mallocs(func() {
		for _, s := range ltr {
			BidiRuns(s, DirectionAuto)
		}
	}); got > n {
		t.Errorf("BidiRuns over %d fresh LTR strings allocated %d times, want at most one each", n, got)
	}
	if got := testbuild.Mallocs(func() {
		for _, s := range ltr {
			RTL(s, DirectionAuto)
		}
	}); got != 0 {
		t.Errorf("RTL over %d fresh LTR strings allocated %d times, want none", n, got)
	}
	if got := testbuild.Mallocs(func() {
		for _, s := range mixed {
			BidiRuns(s, DirectionAuto)
		}
	}); got <= 2*n {
		t.Errorf("BidiRuns over %d fresh mixed strings allocated %d times, want the resolver's full cost", n, got)
	}
}
