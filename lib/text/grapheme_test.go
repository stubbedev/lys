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
	familyEmoji = "👨‍👩‍👧"              // 5 runes, 1 cluster
	flagEmoji   = "🇩🇪"                 // 2 runes, 1 cluster
	tonedEmoji  = "👍🏽"                 // 2 runes, 1 cluster
	accentedE   = "e\u0301"            // 2 runes, 1 cluster
	conjunct    = "\u0915\u094D\u0937" // 3 runes, 1 cluster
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
		{"a linker joins the consonants of a conjunct", conjunct + "\u0915", []int{0, 3, 4}},
		{"an ascii rune stays out of the conjunct after it", "a " + conjunct, []int{0, 1, 2, 5}},
		{"an emoji stays out of the consonant after it", "\U0001F600\u0915", []int{0, 1, 2}},
		{"a lone regional indicator stays out of the consonant after it", flagEmoji + "\U0001F1FA\u0915", []int{0, 2, 3, 4}},
		{"a prepending letter joins what follows", "a\U000113D1bc", []int{0, 1, 3, 4}},
		{"a linker letter joins the consonant after it", "a\u1CF5\u0915b", []int{0, 1, 3, 4}},
		{"vowels of the jamo class join", "a\U00016D63\U00016D67b", []int{0, 1, 3, 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClusterStarts([]rune(tt.in))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ClusterStarts(%q) = %v, want %v", tt.in, got, tt.want)
			}
			if n := len(stepClusters(tt.in)); n != len(tt.want)-1 {
				t.Errorf("sanity: uniseg sees %d clusters in %q, want %d", n, tt.in, len(tt.want)-1)
			}
		})
	}
}

// sizedCluster is a cluster and the cells it takes.
type sizedCluster struct {
	cluster string
	cells   int
}

func sizedClusters(s string) []sizedCluster {
	var out []sizedCluster
	for cluster, cells := range Cells(s) {
		out = append(out, sizedCluster{cluster, cells})
	}
	return out
}

// stepClusters are the grapheme clusters of s as uniseg's Step reads
// them, its state passed from each cluster to the next.
func stepClusters(s string) []sizedCluster {
	var clusters []sizedCluster
	for state := -1; len(s) > 0; {
		var cluster string
		var boundaries int
		cluster, s, boundaries, state = uniseg.StepString(s, state)
		clusters = append(clusters, sizedCluster{cluster, boundaries >> uniseg.ShiftWidth})
	}
	return clusters
}

// Segmenting each cluster from no state yields the clusters uniseg reads
// with its state passed along, over every text of up to four runes of an
// alphabet holding each class the cluster rules tell apart. A linker
// that is a letter is left out: Step joins it to the consonant after it
// except behind a control, where Clusters still does.
func TestClustersAreThoseOfTheWholeText(t *testing.T) {
	alphabet := []rune{
		'a', ' ', '\r', '\n', '\u0001', '\u0301', '\u200D', '\u0903', '\u0600', '\U000113D1',
		'\u1100', '\u1161', '\u11A8', '\uAC00', '\uAC01', '\U00016D63', '\U0001F1E6', '\U0001F600',
		'\u4E2D', '\u0915', '\u094D',
	}
	const longest = 4
	rs := make([]rune, 0, longest)
	var texts func()
	texts = func() {
		s := string(rs)
		want := stepClusters(s)
		if got := sizedClusters(s); !slices.Equal(got, want) {
			t.Errorf("Cells(%q) = %v, want %v", s, got, want)
		}
		if got := ClusterCount(s); got != len(want) {
			t.Errorf("ClusterCount(%q) = %d, want %d", s, got, len(want))
		}
		if len(rs) == longest {
			return
		}
		for _, r := range alphabet {
			rs = append(rs, r)
			texts()
			rs = rs[:len(rs)-1]
		}
	}
	texts()
}

// ClusterRun segments only around at, and finds at every position the
// cluster the whole-line table holds: across ZWJ joins, regional
// indicator runs of either parity, combining marks, CR LF, Indic
// conjuncts after ASCII, an emoji and a regional indicator, Hangul
// syllables, prepended marks, the letters that join their neighbours,
// and a cluster longer than the scan's buffer.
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
		conjunct + "a\u0915\u094D\u200D\u0937",
		"a " + conjunct + "\U0001F600" + conjunct + flagEmoji + "\U0001F1FA" + conjunct + "\r" + conjunct,
		"ab\U000113D1cd\U00016D63\U00016D67ef\u1CF5\u0915gh\U00011A3A\u0915ij",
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
// on either side, nor to a Hangul jamo, a regional indicator, an emoji,
// an Indic consonant or a line feed after it: no Prepend, Extend, ZWJ,
// SpacingMark, conjunct linker, jamo or regional indicator hides in the
// class, so a boundary between two of them is safe whatever surrounds
// it.
func TestStandaloneRunesNeverJoin(t *testing.T) {
	after := []rune{'x', 'א', '中', 'ᄀ', 'ᅡ', 'ᆨ', '가', '각', '🇦', '😀', 'क', '\n'}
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
	for _, r := range []rune{
		'́', 'ִ', '‍', 'ः', 'ำ', '؀', 'ൎ', 'ᄀ', '가', '🇦', '\U0001f3fb', 'ﾞ', '\r', '\n',
		'\u094D', '\u1CF5', '\U000113D1', '\U00011A3A', '\U00016D63', '\U00016D6A',
	} {
		if standalone(r) {
			t.Errorf("%U is standalone", r)
		}
	}
}

// Every rune of joinNeighbours joins a neighbour, so none is kept from
// the standalone runes for nothing.
func TestJoinNeighboursJoin(t *testing.T) {
	before, after := []rune{'x', 'ᄀ', '🇦'}, []rune{'x', 'क', '🇦'}
	check := func(r rune) {
		if !slices.ContainsFunc(before, func(a rune) bool { return joins(a, r) }) &&
			!slices.ContainsFunc(after, func(b rune) bool { return joins(r, b) }) {
			t.Errorf("%U joins no neighbour", r)
		}
	}
	for _, rng := range joinNeighbours.R16 {
		for r := rune(rng.Lo); r <= rune(rng.Hi); r += rune(rng.Stride) {
			check(r)
		}
	}
	for _, rng := range joinNeighbours.R32 {
		for r := rune(rng.Lo); r <= rune(rng.Hi); r += rune(rng.Stride) {
			check(r)
		}
	}
}

// A caret step on a long line of CJK, unpointed Hebrew or Devanagari,
// which holds no ASCII pair, segments a bounded number of runes, and
// lands where the whole-line segmentation does.
func TestClusterRunIsLocalOnNonASCIIProse(t *testing.T) {
	for _, unit := range []string{"中文字", "שלום עולם ", "日本語のテキスト。", "क्षत्रिय देवनागरी "} {
		n := utf8.RuneCountInString(unit)
		rs := []rune(strings.Repeat(unit, 500000/n))
		at := len(rs) / 2
		if _, _, scanned := clusterRun(rs, at); scanned > clusterBuf {
			t.Errorf("a step in %q prose segmented %d runes, want at most %d", unit, scanned, clusterBuf)
		}
		head := rs[:1000/n*n]
		starts := ClusterStarts(head)
		for i := range head {
			k := clusterIndex(starts, i)
			if start, end := ClusterRun(rs, i); start != starts[k] || end != starts[k+1] {
				t.Errorf("ClusterRun(%q prose, %d) = [%d, %d), want [%d, %d)", unit, i, start, end, starts[k], starts[k+1])
			}
		}
	}
}
