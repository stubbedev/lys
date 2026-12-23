package launchermatch

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// drawnText is up to n letters of few, so queries match often and nearly
// match as often, some of them outside ASCII.
func drawnText(r *rand.Rand, n int) string {
	letters := []rune("aabbcABx- .1éÆ日")
	var b strings.Builder
	for range r.IntN(n) {
		b.WriteRune(letters[r.IntN(len(letters))])
	}
	return b.String()
}

// Misses is right whenever it says a row does not match, and says so of
// every ASCII one that does not.
func TestMissesAgreesWithTheScore(t *testing.T) {
	r := rand.New(rand.NewPCG(1046, 1))
	matched, missed := 0, 0
	for range 20_000 {
		q := NewFuzzyQuery(drawnText(r, 6))
		title, folder := drawnText(r, 8), drawnText(r, 8)
		_, ok := q.Score(Haystack(title + " " + folder))
		ascii := !strings.ContainsFunc(title+folder, func(c rune) bool { return c >= 0x80 })
		split := q.Misses(q.AppendNeeds(nil, Haystack(" "+folder)), title)
		whole := q.Misses(nil, title, folder)
		if ok && (split || whole) {
			t.Fatalf("%v matches %q in %q, passed over (split %v, whole %v)", q, title, folder, split, whole)
		}
		if !ok && ascii && (!split || !whole) {
			t.Fatalf("%v misses %q in %q, not passed over (split %v, whole %v)", q, title, folder, split, whole)
		}
		if ok {
			matched++
		} else {
			missed++
		}
	}
	if matched < 1000 || missed < 1000 {
		t.Errorf("%d matched and %d missed, want both tried", matched, missed)
	}
}

func TestPositionsInATextAreThoseInItsHaystack(t *testing.T) {
	q := NewFuzzyQuery("vsc code")
	for text, want := range map[string][]int{
		"Visual Studio Code":       {0, 7, 14, 15, 16, 17},
		"V\u0301isual Studio Code": {0, 7, 14, 15, 16, 17},
		"Firefox":                  nil,
	} {
		if got := q.AppendTextPositions(nil, text); !slices.Equal(got, want) {
			t.Errorf("positions in %q = %v, want %v", text, got, want)
		}
	}
}
