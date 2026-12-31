// Grapheme cluster segmentation (UAX #29) for lys-ui's editable text
// widgets: the unit Backspace, Delete, and caret motion move
// (stubbedev/lys-ui#57).
// A cluster is one user-perceived character — an emoji ZWJ family
// (👨‍👩‍👧, five runes), a flag (two regional indicators), a base
// rune with its combining marks or skin-tone modifier — and every
// position these primitives return is a cluster boundary, so a caret
// can never sit inside a character and a delete can never cut one in
// half.
//
// Positions stay rune indexes; segmentation is a mapping on top. The
// shaping caret table, the IME byte offsets, the wrap row cache, and
// the undo snapshots are all rune-indexed, and ClusterRun maps between
// the two views by segmenting only around the position it is asked
// about. The primitives snap defensively in both directions, so even a
// position placed mid-cluster (public SetCursor, a wrap row edge)
// degrades to the enclosing cluster instead of corrupting text.
package text

import (
	"iter"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// ClusterStarts returns the rune indexes where the grapheme clusters of
// rs begin: element 0 is 0, the last element is len(rs), so c clusters
// come back as c+1 boundaries. The slice is segmented from its start,
// which regional-indicator pairs and ZWJ joins need. It is one pass: a
// caller stepping over every cluster (wrapping a long word) takes these
// boundaries once, where NextCluster segments rs per call.
func ClusterStarts(rs []rune) []int {
	starts := make([]int, 1, len(rs)+1)
	i := 0
	for cluster := range Clusters(string(rs)) {
		i += utf8.RuneCountInString(cluster)
		starts = append(starts, i)
	}
	return starts
}

// unchained is the state every cluster is segmented from, that of a
// segmenter that has read nothing. A cluster depends on nothing before
// its start, so no state has to pass from one cluster to the next, and
// the one uniseg hands back must not: it holds the next rune's property
// over the bit that says a conjunct linker was read, which joins an
// Indic consonant to the printable ASCII rune, emoji or regional
// indicator before it.
const unchained = -1

// Clusters are the grapheme clusters of s, in one pass and none copied.
func Clusters(s string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for cluster := range Cells(s) {
			if !yield(cluster) {
				return
			}
		}
	}
}

// Cells are the Clusters of s, each with how many cells of a terminal it
// takes.
func Cells(s string) iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		for rest := s; len(rest) > 0; {
			var cluster string
			var cells int
			cluster, rest, cells, _ = uniseg.FirstGraphemeClusterInString(rest, unchained)
			if !yield(cluster, cells) {
				return
			}
		}
	}
}

// ClusterCount is how many grapheme clusters s has.
func ClusterCount(s string) int {
	n := 0
	for range Clusters(s) {
		n++
	}
	return n
}

// ClusterRun returns the [start, end) rune span of the grapheme cluster
// containing at, with at clamped into [0, len(rs)]. The empty slice
// yields (0, 0). It segments from the nearest boundary at or before at
// that holds whatever precedes it, so a caret step costs what lies
// between that boundary and the cluster, not the whole of rs.
func ClusterRun(rs []rune, at int) (start, end int) {
	start, end, _ = clusterRun(rs, at)
	return start, end
}

// clusterBuf is the bytes clusterRun encodes runes into at once; a
// cluster longer than it grows the buffer.
const clusterBuf = 128

// clusterRun is ClusterRun, also counting the runes it segmented.
// Segmentation restarts at a safe boundary: once a boundary is known,
// no rule reaches back across it (CR LF, ZWJ joins and Indic conjuncts
// never straddle one, and regional-indicator pairing restarts there),
// so segmenting from it yields the clusters segmenting from 0 would.
func clusterRun(rs []rune, at int) (start, end, scanned int) {
	if len(rs) == 0 {
		return 0, 0, 0
	}
	at = min(max(at, 0), len(rs)-1)
	from := safeBoundary(rs, at)
	start = from
	var arr [clusterBuf]byte
	buf, next := arr[:0], start
	for {
		for next < len(rs) && len(buf)+utf8.UTFMax <= cap(buf) {
			buf = utf8.AppendRune(buf, rs[next])
			next++
		}
		cluster, rest, _, _ := uniseg.FirstGraphemeCluster(buf, unchained)
		if len(rest) == 0 && next < len(rs) {
			buf = utf8.AppendRune(buf, rs[next])
			next++
			continue
		}
		end = start + utf8.RuneCount(cluster)
		if end > at {
			return start, end, next - from
		}
		buf = buf[:copy(buf, rest)]
		start = end
	}
}

// safeBoundary returns the last position at or before at that is a
// cluster boundary whatever precedes it: 0, or between two runes that
// Parts.
func safeBoundary(rs []rune, at int) int {
	for p := at; p > 0; p-- {
		if Parts(rs[p-1], rs[p]) {
			return p
		}
	}
	return 0
}

// Parts reports whether a cluster ends between two runes that follow each
// other whatever surrounds them, so that a text can be read from there: two
// ASCII runes other than CR LF, or two standalone runes.
func Parts(a, b rune) bool {
	if a < utf8.RuneSelf && b < utf8.RuneSelf {
		return a != '\r' || b != '\n'
	}
	return standalone(a) && standalone(b)
}

// standalone reports whether r's Grapheme_Cluster_Break is Other and
// no rule joins it to a neighbour that is Other too: a letter, number,
// punctuation, symbol or space outside Hangul and joinNeighbours. A
// boundary between two standalone runes holds whatever surrounds them:
// neither is Prepend, Extend, ZWJ, SpacingMark, a conjunct linker, a
// jamo or a regional indicator, and the rules that reach further back
// (emoji ZWJ sequences, Indic conjuncts, regional-indicator pairs) need
// one of those directly before the later rune. An Indic consonant is
// standalone: only a linker before it joins it. CJK and unpointed
// Hebrew or Arabic prose is standalone throughout.
func standalone(r rune) bool {
	return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S, unicode.Zs) &&
		!unicode.In(r, unicode.Hangul, joinNeighbours)
}

// joinNeighbours holds the letters, numbers, punctuation and symbols
// outside Hangul whose Grapheme_Cluster_Break is neither Other nor
// Extended_Pictographic, or whose Indic_Conjunct_Break is Linker or
// Extend, in the Unicode data of uniseg: Prepend letters, SpacingMark
// letters, Extend letters, conjunct linker letters, the Kirat Rai
// vowels, whose class is a jamo's V, regional indicators and emoji
// modifiers.
var joinNeighbours = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x0d4e, Hi: 0x0d4e, Stride: 1},
		{Lo: 0x0e33, Hi: 0x0e33, Stride: 1},
		{Lo: 0x0eb3, Hi: 0x0eb3, Stride: 1},
		{Lo: 0x1cf5, Hi: 0x1cf6, Stride: 1},
		{Lo: 0xff9e, Hi: 0xff9f, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x111c2, Hi: 0x111c3, Stride: 1},
		{Lo: 0x113d1, Hi: 0x113d1, Stride: 1},
		{Lo: 0x1193f, Hi: 0x1193f, Stride: 1},
		{Lo: 0x11941, Hi: 0x11941, Stride: 1},
		{Lo: 0x11a3a, Hi: 0x11a3a, Stride: 1},
		{Lo: 0x11a84, Hi: 0x11a89, Stride: 1},
		{Lo: 0x11d46, Hi: 0x11d46, Stride: 1},
		{Lo: 0x11f02, Hi: 0x11f02, Stride: 1},
		{Lo: 0x16d63, Hi: 0x16d63, Stride: 1},
		{Lo: 0x16d67, Hi: 0x16d6a, Stride: 1},
		{Lo: 0x1f1e6, Hi: 0x1f1ff, Stride: 1},
		{Lo: 0x1f3fb, Hi: 0x1f3ff, Stride: 1},
	},
}

// clusters segments rs around the positions it is asked about, one
// cluster at a time, and counts the runes it segmented: the work a walk
// over rs costs.
type clusters struct {
	rs      []rune
	scanned int
}

// run is ClusterRun over c.rs.
func (c *clusters) run(at int) (start, end int) {
	start, end, n := clusterRun(c.rs, at)
	c.scanned += n
	return start, end
}

// snap is SnapCluster over c.rs.
func (c *clusters) snap(at int) int {
	if at <= 0 {
		return 0
	}
	if at >= len(c.rs) {
		return len(c.rs)
	}
	start, _ := c.run(at)
	return start
}

// prev is PrevCluster over c.rs.
func (c *clusters) prev(at int) int {
	if at <= 0 {
		return 0
	}
	return c.snap(min(at, len(c.rs)) - 1)
}

// next is NextCluster over c.rs.
func (c *clusters) next(at int) int {
	if at >= len(c.rs) {
		return len(c.rs)
	}
	_, end := c.run(max(at, 0))
	return end
}

// SnapCluster returns at snapped down to the boundary of the cluster
// containing it — the leftmost caret position at or before at.
func SnapCluster(rs []rune, at int) int {
	c := clusters{rs: rs}
	return c.snap(at)
}

// SnapClusterForward returns at snapped up to the nearest cluster
// boundary: at itself when it already sits on one, otherwise the end of
// the cluster containing it. This is the rightmost caret position that
// does not skip past at — splice targets use it to park the caret after
// what was just inserted without eating into the following cluster.
func SnapClusterForward(rs []rune, at int) int {
	if at <= 0 {
		return 0
	}
	if at >= len(rs) {
		return len(rs)
	}
	start, end := ClusterRun(rs, at)
	if start == at {
		return at
	}
	return end
}

// PrevCluster returns the caret-left and Backspace target for position
// at: the start of the cluster before it, stepping out of the cluster
// containing at-1 whole. The slice start comes back unchanged, so a
// caret at 0 stays put.
func PrevCluster(rs []rune, at int) int {
	c := clusters{rs: rs}
	return c.prev(at)
}

// NextCluster returns the caret-right and Delete target for position
// at: the boundary after the cluster containing it, stepping over the
// cluster whole. The slice end comes back unchanged, so a caret at the
// end stays put.
func NextCluster(rs []rune, at int) int {
	c := clusters{rs: rs}
	return c.next(at)
}

// ContinuesCluster reports whether typing next directly after prev
// extends prev's grapheme cluster rather than starting a new one — a
// combining mark completing a base rune, a skin-tone modifier, a ZWJ
// join. It classifies the undo history's typing-run coalescing
// (lys-ui's widget/undo.go), where a mark typed after a word rune must
// not read as a run break. The two-rune test is an approximation at the edges:
// a second regional indicator after a complete flag pair reads as
// continuing, which only coarsens undo grouping, never text.
func ContinuesCluster(prev, next rune) bool {
	return ClusterCount(string([]rune{prev, next})) == 1
}
