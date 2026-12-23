package dictionary

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTheIndexFindsWhatALookAtEveryEntryFinds(t *testing.T) {
	type spelled struct{ headword, folded, otherFolded string }
	rng := rand.New(rand.NewPCG(1, 2))
	word := func() string {
		letters := []rune("aAbBéÉßσςΣ -")
		out := make([]rune, 1+rng.IntN(3))
		for i := range out {
			out[i] = letters[rng.IntN(len(letters))]
		}
		return string(out)
	}
	entries := make([]spelled, 2000)
	b := newIndexBuilder(0, 0)
	for i := range entries {
		headword, other := word(), ""
		if rng.IntN(3) == 0 {
			other = word()
		}
		entries[i] = spelled{headword: headword, folded: fold(headword), otherFolded: fold(other)}
		b.add(entry{headword: headword, offset: uint64(i) << 32, size: uint32(i)}, other)
	}
	x := b.index()
	found := 0
	for range 2000 {
		query := word()
		folded := fold(query)
		var want []int32
		for i, e := range entries {
			if e.folded == folded || e.otherFolded == folded {
				want = append(want, int32(i))
			}
		}
		if got := x.find(query); !slices.Equal(got, want) {
			t.Fatalf("%q finds %v, want %v", query, got, want)
		}
		for _, at := range want {
			if got, want := x.entry(at), (entry{headword: entries[at].headword, offset: uint64(at) << 32, size: uint32(at)}); got != want {
				t.Fatalf("entry %d is %+v, want %+v", at, got, want)
			}
		}
		found += len(want)
	}
	if found == 0 {
		t.Fatal("no query found anything")
	}
	if got := x.find("absent word"); got != nil {
		t.Errorf("a word no entry has finds %v", got)
	}
	empty := newIndexBuilder(0, 0).index()
	if got := empty.find("a"); got != nil {
		t.Errorf("an empty index finds %v", got)
	}
}
