package launchermatch

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// drawnText is up to n letters of few, so queries match often and nearly
// match as often, some of them outside ASCII.
func drawnText(r *rand.Rand, n int) string {
	letters := []rune("aabbcABx- /.1éÆ日")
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
		if passed := q.Misses(nil, title, folder); ok && passed || !ok && ascii && !passed {
			t.Fatalf("%v matches %q beside %q: %v, passed over: %v", q, title, folder, ok, passed)
		}
		if _, _, in := q.ScoreBeside(Haystack(title), Haystack(folder), FitFolder); in && (q.Misses(q.AppendNeeds(nil, Haystack(folder)), title) || q.Misses(nil, folder, "/", title)) {
			t.Fatalf("%v matches %q in the folder %q and is passed over", q, title, folder)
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

func TestAHaystackHasOneRuneForEachCharacter(t *testing.T) {
	for text, want := range map[string]string{
		"":                      "",
		"a b":                   "a b",
		"e\u0301a":              "ea",
		"my नोट":                "my नट",
		"a😀क":                   "a😀क",
		"a क्षेत्र":             "a कत",
		"\U0001F1E9\U0001F1F0ख": "\U0001F1E9ख",
	} {
		if got := string(Haystack(text)); got != want {
			t.Errorf("the haystack of %q is %q, want %q", text, got, want)
		}
	}
}

func TestAHaystackInHeldMemoryAllocatesNothing(t *testing.T) {
	held := make([]rune, 0, 64)
	for _, text := range []string{"Visual Studio Code", "Résumé 日本 नोट"} {
		if n := testbuild.AllocsPerRun(100, func() { AppendHaystack(held, text) }); n != 0 {
			t.Errorf("the haystack of %q costs %v allocations", text, n)
		}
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

// Letters spread over a title find it, as its short forms are typed; spread
// over what goes with it they say nothing.
func TestAWordIsInATitleOrInOnePieceBesideIt(t *testing.T) {
	const title, other = "Pay the rent", "Yesterday Home todo task reminder"
	for query, want := range map[string]struct {
		ok     bool
		place  Place
		marks  string
		unseen []string
	}{
		"rent":      {ok: true},
		"ptr":       {ok: true},
		"train":     {},
		"home":      {ok: true, place: Beside, marks: "Home"},
		"rent home": {ok: true, place: Beside, marks: "Home"},
		"HOME":      {},
		"mind":      {ok: true, place: Beside, marks: "mind", unseen: []string{"reminder"}},
		"rent bike": {},
		"todo task": {ok: true, place: Beside, marks: "todotask", unseen: []string{"todo", "task"}},
	} {
		q := NewFuzzyQuery(query)
		_, place, ok := q.ScoreBeside(Haystack(title), Haystack(other), FitWhole)
		if ok != want.ok || place != want.place {
			t.Errorf("%q matches %v at %d; want %v at %d", query, ok, place, want.ok, want.place)
		}
		if !ok {
			continue
		}
		var marks strings.Builder
		for _, at := range q.AppendBeside(nil, title, other, FitWhole) {
			marks.WriteByte(other[at])
		}
		if marks.String() != want.marks {
			t.Errorf("%q marks %q, want %q", query, marks.String(), want.marks)
		}
		if got := q.AppendUnseen(nil, "todo task reminder", title, "Yesterday Home"); !slices.Equal(got, want.unseen) {
			t.Errorf("%q is unseen in %q, want %q", query, got, want.unseen)
		}
	}
}

func TestAWordIsAPathTypedInShort(t *testing.T) {
	for _, c := range []struct{ query, folder, title, inFolder, inTitle string }{
		{"repmain", "~/documents/reporter", "main.go", "rep", "main"},
		{"reporter/main", "~/documents/reporter", "main.go", "reporter", "main"},
		{"docs/main.go", "~/documents/reporter", "main.go", "docs", "main.go"},
		{"docrepmain", "~/documents/reporter", "main.go", "docrep", "main"},
		{"mgo", "~/documents/reporter", "main.go", "", "mgo"},
		{"docs", "~/documents/reporter", "main.go", "docs", ""},
		{"main docs", "~/documents/reporter", "main.go", "docs", "main"},
		{"rm", "~/r/rust", "me", "r", "m"},
		{"etcfs", "/etc", "fstab", "etc", "fs"},
	} {
		q := NewFuzzyQuery(c.query)
		place := InTitle
		switch {
		case strings.Contains(c.query, " ") || c.inTitle == "":
			place = Beside
		case c.inFolder != "":
			place = Across
		}
		if _, at, ok := q.ScoreBeside(Haystack(c.title), Haystack(c.folder), FitFolder); !ok || at != place {
			t.Errorf("%q finds %s in %s: %v at %d, want it at %d", c.query, c.title, c.folder, ok, at, place)
		}
		if got := letters(c.folder, q.AppendBeside(nil, c.title, c.folder, FitFolder)); got != c.inFolder {
			t.Errorf("%q marks %q in %s, want %q", c.query, got, c.folder, c.inFolder)
		}
		if got := letters(c.title, q.AppendTitle(nil, c.title, c.folder, FitFolder)); got != c.inTitle {
			t.Errorf("%q marks %q in %s, want %q", c.query, got, c.title, c.inTitle)
		}
	}
	for _, c := range []struct{ query, folder, title string }{
		{"aero", "~/documents", "cafeteria.txt"},
		{"aero", "~/code/reporter", "main.go"},
		{"epmain", "~/documents/reporter", "main.go"},
		{"repain", "~/documents/reporter", "main.go"},
		{"repgo", "~/documents/reporter", "main.go"},
		{"mainrep", "~/documents/reporter", "main.go"},
		{"main/reporter", "~/documents/reporter", "main.go"},
		{"rep/ain", "~/documents/reporter", "main.go"},
		{"gone", "~/notes", "meeting report.md"},
		{"rep", "~/documents", ""},
	} {
		q := NewFuzzyQuery(c.query)
		if _, _, ok := q.ScoreBeside(Haystack(c.title), Haystack(c.folder), FitFolder); ok {
			t.Errorf("%q finds %s in %s", c.query, c.title, c.folder)
		}
	}
}

func letters(text string, at []int) string {
	var b strings.Builder
	for _, i := range at {
		b.WriteByte(text[i])
	}
	return b.String()
}
