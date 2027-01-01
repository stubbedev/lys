package grapheme

import (
	"slices"
	"testing"

	"github.com/rivo/uniseg"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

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
		if got := Count(s); got != len(want) {
			t.Errorf("Count(%q) = %d, want %d", s, got, len(want))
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
