package text

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	"github.com/stubbedev/lys/lib/testbuild"
)

const (
	familyEmoji = "👨‍👩‍👧"   // 5 runes, 1 cluster
	flagEmoji   = "🇩🇪"      // 2 runes, 1 cluster
	tonedEmoji  = "👍🏽"      // 2 runes, 1 cluster
	accentedE   = "e\u0301" // 2 runes, 1 cluster
)

func TestClusterStarts(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []int
	}{
		{"empty", "", []int{0}},
		{"ascii is one cluster per rune", "abc", []int{0, 1, 2, 3}},
		{"zwj family is one cluster", familyEmoji, []int{0, 5}},
		{"family between letters", "a" + familyEmoji + "b", []int{0, 1, 6, 7}},
		{"flag is one cluster", "x" + flagEmoji, []int{0, 1, 3}},
		{"skin tone joins its base", tonedEmoji + "!", []int{0, 2, 3}},
		{"combining mark joins its base", "caf" + accentedE + "x", []int{0, 1, 2, 3, 5, 6}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClusterStarts([]rune(tt.in))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ClusterStarts(%q) = %v, want %v", tt.in, got, tt.want)
			}
			if n := uniseg.GraphemeClusterCount(tt.in); n != len(tt.want)-1 {
				t.Errorf("sanity: uniseg sees %d clusters in %q, want %d", n, tt.in, len(tt.want)-1)
			}
		})
	}
}

// ClusterRun segments only around at, and finds at every position the
// cluster the whole-line table holds: across ZWJ joins, regional
// indicator runs of either parity, combining marks, CR LF, Indic
// conjuncts, Hangul syllables, prepended marks, and a cluster longer
// than the scan's buffer.
func TestClusterRunMatchesTheWholeLine(t *testing.T) {
	zalgo := "a" + strings.Repeat("\u0301", 100)
	lines := []string{
		"",
		"a",
		"plain ascii words",
		"x" + familyEmoji + "y" + familyEmoji + familyEmoji + "z",
		"a🇩🇪🇫🇷🇺b",
		"🇩🇪🇫🇷🇺🇸🇩🇪",
		"ab🇩🇪c🇫🇷🇺d",
		"caf" + accentedE + "s" + tonedEmoji + "!",
		"line\r\nnext\r\r\n\n",
		"\u0915\u094D\u0937a\u0915\u094D\u200D\u0937",
		"\u1100\u1161\u11A8a\uAC00\u11A8",
		"a\u0600\u0661b\u0600a",
		"ab" + zalgo + "cd" + zalgo,
		"a\u200D" + familyEmoji + "\u200D\u2764\uFE0Fb",
		"中文" + accentedE + "字\u3099z",
	}
	for _, line := range lines {
		rs := []rune(line)
		starts := ClusterStarts(rs)
		for at := -1; at <= len(rs)+1; at++ {
			wantStart, wantEnd := 0, 0
			if len(rs) > 0 {
				k := clusterIndex(starts, min(max(at, 0), len(rs)-1))
				wantStart, wantEnd = starts[k], starts[k+1]
			}
			if start, end := ClusterRun(rs, at); start != wantStart || end != wantEnd {
				t.Errorf("ClusterRun(%q, %d) = [%d, %d), want [%d, %d)", line, at, start, end, wantStart, wantEnd)
			}
		}
	}
}

// A caret step segments the runes around the caret, so it costs the
// same on a short line as on a long one, and allocates nothing.
func TestClusterRunCostIsLocal(t *testing.T) {
	scannedAt := func(n int) int {
		rs := []rune(strings.Repeat("word ", n) + familyEmoji + strings.Repeat(" word", n))
		_, _, scanned := clusterRun(rs, 5*n+2)
		return scanned
	}
	short, long := scannedAt(1000), scannedAt(100000)
	if short != long {
		t.Errorf("a step mid-line segmented %d runes on a short line and %d on a long one, want the same", short, long)
	}
	if long > clusterBuf {
		t.Errorf("a step segmented %d runes, want at most the %d-byte buffer's worth", long, clusterBuf)
	}
	rs := []rune(strings.Repeat("word ", 10000))
	if allocs := testbuild.AllocsPerRun(100, func() { NextCluster(rs, 25000) }); allocs != 0 {
		t.Errorf("a caret step allocates %v, want 0", allocs)
	}
}

func TestClusterStepping(t *testing.T) {
	rs := []rune("a" + familyEmoji + "b") // boundaries 0, 1, 6, 7
	tests := []struct {
		at            int
		prev, next    int
		snap, snapFwd int
	}{
		{at: 0, prev: 0, next: 1, snap: 0, snapFwd: 0},
		{at: 1, prev: 0, next: 6, snap: 1, snapFwd: 1},
		{at: 3, prev: 1, next: 6, snap: 1, snapFwd: 6}, // mid-family is not a caret position
		{at: 6, prev: 1, next: 7, snap: 6, snapFwd: 6},
		{at: 7, prev: 6, next: 7, snap: 7, snapFwd: 7},
		{at: 99, prev: 6, next: 7, snap: 7, snapFwd: 7},
		{at: -3, prev: 0, next: 1, snap: 0, snapFwd: 0},
	}
	for _, tt := range tests {
		if got := PrevCluster(rs, tt.at); got != tt.prev {
			t.Errorf("PrevCluster(at=%d) = %d, want %d", tt.at, got, tt.prev)
		}
		if got := NextCluster(rs, tt.at); got != tt.next {
			t.Errorf("NextCluster(at=%d) = %d, want %d", tt.at, got, tt.next)
		}
		if got := SnapCluster(rs, tt.at); got != tt.snap {
			t.Errorf("SnapCluster(at=%d) = %d, want %d", tt.at, got, tt.snap)
		}
		if got := SnapClusterForward(rs, tt.at); got != tt.snapFwd {
			t.Errorf("SnapClusterForward(at=%d) = %d, want %d", tt.at, got, tt.snapFwd)
		}
	}

	if start, end := ClusterRun(rs, 3); start != 1 || end != 6 {
		t.Errorf("ClusterRun(mid-family) = %d..%d, want 1..6", start, end)
	}
	if start, end := ClusterRun(nil, 2); start != 0 || end != 0 {
		t.Errorf("ClusterRun(empty) = %d..%d, want 0..0", start, end)
	}

	// Every primitive output is a valid caret position for every input:
	// stepping from anywhere lands on cluster boundaries and progresses.
	for at := range len(rs) + 1 {
		if p := PrevCluster(rs, at); p > 0 && !isClusterStart(rs, p) {
			t.Errorf("PrevCluster(at=%d) = %d, not a cluster start", at, p)
		}
		if n := NextCluster(rs, at); n < len(rs) && !isClusterStart(rs, n) {
			t.Errorf("NextCluster(at=%d) = %d, not a cluster start", at, n)
		}
	}
}

func isClusterStart(rs []rune, at int) bool {
	return slices.Contains(ClusterStarts(rs), at)
}

func TestContinuesCluster(t *testing.T) {
	tests := []struct {
		name      string
		prev, r   rune
		continues bool
	}{
		{"combining mark completes its base", 'e', '\u0301', true},
		{"skin tone completes its emoji", '\U0001F44D', '\U0001F3FD', true},
		{"zwj joins", '\U0001F468', '\u200d', true},
		{"plain letters start fresh clusters", 'a', 'b', false},
		{"word rune then emoji starts fresh", 'e', '\U0001F468', false},
	}
	for _, tt := range tests {
		if got := ContinuesCluster(tt.prev, tt.r); got != tt.continues {
			t.Errorf("ContinuesCluster(%q, %q) = %v, want %v", tt.prev, tt.r, got, tt.continues)
		}
	}
}

// The stubbedev/lys-ui#56 composition: with clusters as the unit under
// the word class rule, a combining mark after a word rune no longer reads as a
// boundary — the accented cluster is one word unit for stepping,
// deletion, and double-click alike.
func TestWordsOverClusters(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"an accented cluster is one word unit", "caf" + accentedE + " blues", []string{"caf" + accentedE, "blues"}},
		{"a family emoji is one gap cluster", "hi " + familyEmoji + "!", []string{"hi"}},
		{"a flag is one gap cluster", flagEmoji + " x", []string{"x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wordsOf([]rune(tt.in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("words = %q, want %q", got, tt.want)
			}
		})
	}

	// Stepping lands past the accented cluster, not before its mark.
	cafe := []rune("caf" + accentedE + " blues")
	if got := WordEnd(cafe, 0); got != 5 {
		t.Errorf("WordEnd = %d, want 5 (past the accented cluster)", got)
	}
	if got := WordStart(cafe, 7); got != 6 {
		t.Errorf("WordStart = %d, want 6 (start of blues)", got)
	}
	if got := WordEnd([]rune("x "+accentedE), 1); got != 4 {
		t.Errorf("WordEnd = %d, want 4 (past the accented cluster)", got)
	}

	// Double-click grabs the accented cluster's whole word.
	if start, end := WordRun(cafe, 2); start != 0 || end != 5 {
		t.Errorf("WordRun = %d..%d, want 0..5", start, end)
	}

	// The ctrl+arrows / double-click agreement holds over clusters.
	for _, in := range []string{"caf" + accentedE + ".blues", familyEmoji + "  x", "👍🏽_ok"} {
		rs := []rune(in)
		for _, w := range wordSpans(rs) {
			start, end := w[0], w[1]
			if got := WordEnd(rs, start); got != end {
				t.Errorf("%q: WordEnd(%d) = %d, want the WordRun end %d", in, start, got, end)
			}
			if got := WordStart(rs, end); got != start {
				t.Errorf("%q: WordStart(%d) = %d, want the WordRun start %d", in, end, got, start)
			}
		}
	}
}

// joins reports whether uniseg segments a directly followed by b as one
// cluster.
func joins(a, b rune) bool {
	return uniseg.GraphemeClusterCount(string([]rune{a, b})) == 1
}

// Every standalone rune is one uniseg never joins to a standalone rune
// on either side, nor to a Hangul jamo, a regional indicator, an emoji
// or a line feed after it: no Prepend, Extend, ZWJ, SpacingMark, Hangul
// or regional indicator hides in the class, so a boundary between two
// of them is safe whatever surrounds it.
func TestStandaloneRunesNeverJoin(t *testing.T) {
	after := []rune{'x', 'א', '中', 'ᄀ', 'ᅡ', 'ᆨ', '가', '각', '🇦', '😀', '\n'}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !standalone(r) {
			continue
		}
		if joins('x', r) {
			t.Errorf("standalone %U joins the rune before it", r)
		}
		for _, b := range after {
			if joins(r, b) {
				t.Errorf("standalone %U joins %U after it", r, b)
			}
		}
	}
}

// A rune with a joining Grapheme_Cluster_Break is never standalone.
func TestJoiningRunesAreNotStandalone(t *testing.T) {
	for _, r := range []rune{'́', 'ִ', '‍', 'ः', 'ำ', '؀', 'ൎ', 'ᄀ', '가', '🇦', '\U0001f3fb', 'ﾞ', '\r', '\n'} {
		if standalone(r) {
			t.Errorf("%U is standalone", r)
		}
	}
}

// A caret step on a long line of CJK or unpointed Hebrew, which holds
// no ASCII pair, segments a bounded number of runes, and lands where
// the whole-line segmentation does.
func TestClusterRunIsLocalOnNonASCIIProse(t *testing.T) {
	for _, unit := range []string{"中文字", "שלום עולם ", "日本語のテキスト。"} {
		rs := []rune(strings.Repeat(unit, 500000/utf8.RuneCountInString(unit)))
		at := len(rs) / 2
		if _, _, scanned := clusterRun(rs, at); scanned > clusterBuf {
			t.Errorf("a step in %q prose segmented %d runes, want at most %d", unit, scanned, clusterBuf)
		}
		starts := ClusterStarts(rs[:1000])
		for i := range 1000 {
			k := clusterIndex(starts, i)
			if start, end := ClusterRun(rs, i); start != starts[k] || end != starts[k+1] {
				t.Errorf("ClusterRun(%q prose, %d) = [%d, %d), want [%d, %d)", unit, i, start, end, starts[k], starts[k+1])
			}
		}
	}
}
