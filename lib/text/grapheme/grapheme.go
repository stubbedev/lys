// Package grapheme splits text into its grapheme clusters (UAX #29), each
// one character as a reader counts them: an emoji of several runes, a flag,
// a letter with its marks.
package grapheme

import (
	"iter"

	"github.com/rivo/uniseg"
)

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

// Count is how many grapheme clusters s has.
func Count(s string) int {
	n := 0
	for range Clusters(s) {
		n++
	}
	return n
}

// First is the first grapheme cluster of b and what follows it.
func First(b []byte) (cluster, rest []byte) {
	cluster, rest, _, _ = uniseg.FirstGraphemeCluster(b, unchained)
	return cluster, rest
}
