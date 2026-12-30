package textsearch

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/sqlitedb"
)

func TestWhatIsTypedIsAQuery(t *testing.T) {
	for _, tc := range []struct{ typed, last, each string }{
		{"", "", ""},
		{" \n ", "", ""},
		{` - -- "" "-" * 🎉 `, "", ""},
		{"one", `("one"*)`, `("one"*)`},
		{"  Åse\tTwo ", `("ase" AND "two"*)`, `("ase"* AND "two"*)`},
		{"NOT a OR col:x*", `("not" AND "a" AND "or" AND "col x"*)`, `("not"* AND "a"* AND "or"* AND "col x"*)`},
		{"ada@x.org me", `("ada x org" AND "me"*)`, `("ada x org"* AND "me"*)`},
		{`"the bank" is`, `("the bank" AND "is"*)`, `("the bank" AND "is"*)`},
		{`is "the bank"`, `("is" AND "the bank")`, `("is"* AND "the bank")`},
		{`is "the ban`, `("is" AND "the ban"*)`, `("is"* AND "the ban"*)`},
		{`„die Bank“ «la banque» »das Haus« “a house” "a “b" c”`, `("die bank" AND "la banque" AND "das haus" AND "a house" AND "a b" AND "c"*)`, `("die bank" AND "la banque" AND "das haus" AND "a house" AND "a b" AND "c"*)`},
		{`5"-pipe`, `("5 pipe"*)`, `("5 pipe"*)`},
		{"well-made -bad", `("well made") NOT ("bad")`, `("well made"*) NOT ("bad")`},
		{`-"very bad" -worse pipe`, `("pipe"*) NOT ("very bad" OR "worse")`, `("pipe"*) NOT ("very bad" OR "worse")`},
		{"-bad", "", ""},
		{"good -", `("good"*)`, `("good"*)`},
		{"a\x00b \xff c", `("a b" AND "c"*)`, `("a b"* AND "c"*)`},
	} {
		for which, want := range map[Beginnings]string{LastBegins: tc.last, EachBegins: tc.each} {
			q := Parse(tc.typed, which)
			if want == "" {
				want = nothing
			}
			if got := q.Match(); got != want {
				t.Errorf("%q is %s, want %s", tc.typed, got, want)
			}
			if q.Empty() != (want == nothing) {
				t.Errorf("%q is empty: %v", tc.typed, q.Empty())
			}
		}
	}
}

func TestWordsMeanNothingElse(t *testing.T) {
	if got, want := Words(`Tabs -not "two spaces`).Match(), `("tabs" AND "not" AND "two" AND "spaces")`; got != want {
		t.Errorf("the words are %s, want %s", got, want)
	}
	if !Words(" -*").Empty() {
		t.Error("no word is a query")
	}
}

// texts are one with a title and a body in each line.
var texts = []string{
	"Bank | the river has a bank of sand",
	"Money | the savings bank is well made",
	"Café | über-große Straße, café au lait",
	"Tools | a bank-robber's e-mail to ada@example.org",
}

func finds(t testing.TB, match string) []int {
	t.Helper()
	got, err := sqlitedb.All(t.Context(), indexed(t, texts...), sqlitedb.Column[int], `SELECT rowid - 1 FROM texts WHERE texts MATCH ? ORDER BY rowid`, match)
	if err != nil {
		t.Fatalf("%s: %v", match, err)
	}
	return got
}

func TestTheIndexFindsWhatWasTyped(t *testing.T) {
	for typed, want := range map[string][]int{
		"bank":            {0, 1, 3},
		"ban":             {0, 1, 3},
		"ban the":         {},
		`"bank of"`:       {0},
		`"savings ban`:    {1},
		`"sav bank"`:      {},
		"bank -river":     {1, 3},
		`bank -"bank of"`: {1, 3},
		"bank -riv":       {0, 1, 3},
		"-bank":           {},
		"GROSSE":          {},
		"große cafe":      {2},
		"UBER-GRO":        {2},
		"ada@example.org": {3},
		"robber s":        {3},
		"":                {},
	} {
		if got := finds(t, Parse(typed, LastBegins).Match()); !slices.Equal(got, want) {
			t.Errorf("%q finds %v, want %v", typed, got, want)
		}
	}
	if got := finds(t, Parse("ban the", EachBegins).Match()); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("beginnings find %v", got)
	}
}

func TestOneColumnHasTheWordsAndNoneWhatIsNotWanted(t *testing.T) {
	for typed, want := range map[string][]int{"bank": {0}, "bank river": {}, "bank -river": {}, "-river": {}} {
		if got := finds(t, Parse(typed, LastBegins).MatchIn("title")); !slices.Equal(got, want) {
			t.Errorf("%q finds %v, want %v", typed, got, want)
		}
	}
}

func TestAWholePageIsAQuery(t *testing.T) {
	page := strings.Repeat(`words "of some" -kind `, 2000)
	if got := finds(t, Parse(page, EachBegins).Match()); len(got) > 0 {
		t.Errorf("it finds %v", got)
	}
}

func marked(q Query, text string) string {
	var b strings.Builder
	at := 0
	for _, s := range q.Find(text) {
		b.WriteString(text[at:s.From] + "[" + text[s.From:s.To] + "]")
		at = s.To
	}
	return b.String() + text[at:]
}

func TestWhatIsFoundIsMarked(t *testing.T) {
	const text = "Über cafe\u0301s: the Café's bank, bankers and a bank-note"
	for typed, want := range map[string]string{
		"cafe":             "Über [cafe\u0301]s: the [Café]'s bank, bankers and a bank-note",
		`"cafe"`:           "Über cafe\u0301s: the [Café]'s bank, bankers and a bank-note",
		"UB an":            "[Üb]er cafe\u0301s: the Café's bank, bankers [an]d a bank-note",
		"ban bank":         "Über cafe\u0301s: the Café's [bank], [bank]ers and a [bank]-note",
		`"bank note"`:      "Über cafe\u0301s: the Café's bank, bankers and a [bank-note]",
		"bank-no":          "Über cafe\u0301s: the Café's bank, bankers and a [bank-no]te",
		`"the cafe s ban`:  "Über cafe\u0301s: [the Café's ban]k, bankers and a bank-note",
		"ank":              text,
		"note-book":        text,
		"-bank":            text,
		"":                 text,
		"cafe -bank":       "Über [cafe\u0301]s: the [Café]'s bank, bankers and a bank-note",
		`"a bank" the " "`: "Über cafe\u0301s: [the] Café's bank, bankers and [a bank]-note",
	} {
		if got := marked(Parse(typed, EachBegins), text); got != want {
			t.Errorf("%q marks %s, want %s", typed, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{`one "two three" -four`, "a\x00b", "„x“ y*", `"`, "-", "e\u0301"} {
		f.Add(s)
	}
	db := indexed(f, texts...)
	f.Fuzz(func(t *testing.T, typed string) {
		for _, which := range []Beginnings{LastBegins, EachBegins} {
			q := Parse(typed, which)
			for _, match := range []string{q.Match(), q.MatchIn("title")} {
				if _, err := sqlitedb.All(t.Context(), db, sqlitedb.Column[int], `SELECT rowid FROM texts WHERE texts MATCH ?`, match); err != nil {
					t.Fatalf("%s is %s: %v", strconv.Quote(typed), match, err)
				}
			}
			end := 0
			for _, s := range q.Find(typed) {
				if s.From < end || s.To <= s.From || s.To > len(typed) {
					t.Fatalf("%s is found in itself at %v", strconv.Quote(typed), s)
				}
				end = s.To
			}
		}
	})
}
