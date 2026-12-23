package spell

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// manyWords is a word list of count words, each fifth without flags and
// the others with one of a few hundred sets of them.
func manyWords(count int) string {
	var b strings.Builder
	fmt.Fprintln(&b, count)
	for i := range count {
		fmt.Fprintf(&b, "word%d", i)
		if i%5 != 0 {
			fmt.Fprintf(&b, "/%c%c", 'A'+i%26, 'a'+i/26%26)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func parsed(t *testing.T, aff, dic string) *Dictionary {
	t.Helper()
	d, err := parse([]byte(aff), []byte(dic))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestADictionaryIsAFewObjectsHoweverManyWords(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	dic := manyWords(50_000)
	held := testbuild.Held(func() *Dictionary { return parsed(t, "SET UTF-8\n", dic) })
	if held.Mallocs > 40 || held.Bytes > uint64(2*len(dic)) {
		t.Errorf("a dictionary of %d bytes holds %d B in %d objects, want at most %d in 40", len(dic), held.Bytes, held.Mallocs, 2*len(dic))
	}
}

func TestEveryWordIsFoundWithItsFlags(t *testing.T) {
	const count = 3000
	d := parsed(t, "SET UTF-8\n", manyWords(count))
	for i := range count {
		var want flagSet
		if i%5 != 0 {
			want = flagSet{flag('A' + i%26), flag('a' + i/26%26)}
		}
		got := slices.Collect(d.words.flagsOf(fmt.Sprintf("word%d", i)))
		if len(got) != 1 || !slices.Equal(got[0], want) {
			t.Errorf("word%d has %v, want %v once", i, got, want)
		}
	}
	for _, absent := range []string{"", "word", fmt.Sprintf("word%d", count), "word1/", "Word1"} {
		if got := slices.Collect(d.words.flagsOf(absent)); len(got) != 0 {
			t.Errorf("%q has %v, want nothing", absent, got)
		}
	}
}

func TestAWordListedTwiceHasEachOfItsFlags(t *testing.T) {
	d := parsed(t, "SET UTF-8\n", "4\nlead/A\nlead\nlead/BC\nled/A\n")
	got := slices.Collect(d.words.flagsOf("lead"))
	want := []flagSet{{'A'}, {}, {'B', 'C'}}
	if !slices.EqualFunc(got, want, func(a, b flagSet) bool { return slices.Equal(a, b) }) {
		t.Errorf("lead has %v, want %v", got, want)
	}
}

func TestADictionaryWithoutWordsKnowsNone(t *testing.T) {
	if parsed(t, "SET UTF-8\n", "0\n").Check("word") {
		t.Error("an empty dictionary knows a word")
	}
}

func TestSplitEntry(t *testing.T) {
	for line, want := range map[string][2]string{
		"word":             {"word", ""},
		"word/AB":          {"word", "AB"},
		"word/":            {"word", ""},
		"/word":            {"/word", ""},
		"/word/AB":         {"/word", "AB"},
		`and\/or/AB`:       {"and/or", "AB"},
		`and\/or`:          {"and/or", ""},
		"word/A/B":         {"word", "A/B"},
		"word/A\tpo:noun":  {"word", "A"},
		"two words/A po:x": {"two words", "A"},
		"  ":               {"", ""},
	} {
		if word, flags := splitEntry(line); word != want[0] || flags != want[1] {
			t.Errorf("%q is %q with %q, want %q with %q", line, word, flags, want[0], want[1])
		}
	}
}

func TestADictionaryIsReadFromSeveralGoroutines(t *testing.T) {
	d := parsed(t, "SET UTF-8\nTRY d\n", manyWords(1000))
	var readers sync.WaitGroup
	for range 8 {
		readers.Go(func() {
			if !d.Check("word999") || d.Check("word1000") || len(d.Suggest("wor5", 3)) == 0 {
				t.Error("a reader got another answer")
			}
		})
	}
	readers.Wait()
}
