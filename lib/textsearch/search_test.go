package textsearch

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/testbuild"
)

// asked is an index of texts and its words. The ones of others are found by
// nothing but their number.
func asked(t testing.TB, texts ...string) (*sql.DB, *Vocabulary) {
	t.Helper()
	db := indexed(t, texts...)
	if _, err := db.Exec(KeepVocabulary("texts")); err != nil {
		t.Fatal(err)
	}
	v := NewVocabulary(db, "texts")
	t.Cleanup(v.Close)
	return db, v
}

// all are the texts that s finds, in the order it does.
func all(t *testing.T, db *sql.DB, s *Search, limit int) string {
	t.Helper()
	out, err := All(t.Context(), s, limit, func(q Query, limit int) ([]string, error) {
		return sqlitedb.All(t.Context(), db, sqlitedb.Column[string], `SELECT rowid FROM texts WHERE texts MATCH ? ORDER BY rowid LIMIT ?`, q.Match(), limit)
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, " ")
}

func TestASearchGoesOnWhereItFindsTooLittle(t *testing.T) {
	db, v := asked(t,
		" | a recipe for soup", " | Recipes and more", " | the conference", " | reference", " | anna gets a recipe", " | Größe und Übergröße", " | Sommerferien mit Anna", " | ferien", " | model a320 of 1234567", " | recital", " | european", " | recipient of a letter", " | don't fence me in")
	for _, tc := range []struct {
		typed   string
		which   Beginnings
		want    string
		instead string
	}{
		{"recipe", EachBegins, "1 2 5", ""},
		{"Recpie", EachBegins, "1 2 5", "recipe"},
		{"recpie anna", EachBegins, "5", "recipe anna"},
		{`"a recipe" anma`, EachBegins, "5", `"a recipe" anna`},
		{"-soup recpie", EachBegins, "2 5", "-soup recipe"},
		{"recpie, soup", LastBegins, "1", "recipe, soup"},
		{"zoup", EachBegins, "1", "soup"},
		{"uropean", EachBegins, "11", "european"},
		{"anma recpie", EachBegins, "5", "anna recipe"},
		{"Übergörße", EachBegins, "6", "ubergroße"},
		{"fense", EachBegins, "13", "fence"},
		{"ference", EachBegins, "3 4", ""},
		{"feri", EachBegins, "8 7", ""},
		{"feri ann", EachBegins, "7", ""},
		{"ferien", LastBegins, "8 7", ""},
		{"rec", EachBegins, "1 2 5 10 12", ""},
		{"rcp", EachBegins, "", ""},
		{"gro", EachBegins, "6", ""},
		{`"recpie"`, EachBegins, "", ""},
		{"-recpie", EachBegins, "", ""},
		{"a321", EachBegins, "", ""},
		{"1234576", EachBegins, "", ""},
		{"234567", EachBegins, "", ""},
		{"rec-pie", EachBegins, "", ""},
		{"xylophone", EachBegins, "", ""},
		{"xylophone recpie", EachBegins, "", ""},
		{"soup conference", EachBegins, "", ""},
		{"", EachBegins, "", ""},
	} {
		s := v.Search(tc.typed, tc.which)
		if got := all(t, db, s, 9); got != tc.want || s.Reach().Instead != tc.instead {
			t.Errorf("%q finds %q with %q instead, want %q with %q", tc.typed, got, s.Reach().Instead, tc.want, tc.instead)
		}
	}
}

func TestASearchThatFindsEnoughGoesOnToNothing(t *testing.T) {
	db, v := asked(t, " | ferien", " | sommerferien", " | winterferien")
	s := v.Search("ferien", EachBegins)
	if got := all(t, db, s, 1); got != "1" || s.Reach().Holding != nil {
		t.Errorf("it finds %q and goes on to %q", got, s.Reach().Holding)
	}
	if got := all(t, db, s, 2); got != "1 2" {
		t.Errorf("of two it finds %q", got)
	}
}

func TestASearchIsResumedWhereItWas(t *testing.T) {
	db, v := asked(t, " | recipe", " | myrecpies", " | recital")
	s := v.Search("recpie", EachBegins)
	if got := all(t, db, s, 9); got != "1 2" {
		t.Fatalf("it finds %q", got)
	}
	reach := s.Reach()
	if _, err := db.Exec(`INSERT INTO texts (body) VALUES ('recpie'), ('ourrecpies')`); err != nil {
		t.Fatal(err)
	}
	if got := all(t, db, v.Resume("recpie", EachBegins, reach), 9); got != "2 4" {
		t.Errorf("in its last turn it finds %q", got)
	}
	reach.Holding = nil
	s = v.Resume("recpie", EachBegins, reach)
	if got := all(t, db, s, 1); got != "1" || s.Reach().Instead != "recipe" {
		t.Errorf("after what was meant it finds %q for %q", got, s.Reach().Instead)
	}
}

func TestTheMostCommonWordsStandForAPart(t *testing.T) {
	var texts []string
	for i := range mostHolding + 5 {
		for range i + 1 {
			texts = append(texts, fmt.Sprintf(" | x%cferien", 'a'+i))
		}
	}
	db, v := asked(t, texts...)
	s := v.Search("ferien", EachBegins)
	if got, want := len(strings.Fields(all(t, db, s, len(texts)))), len(texts)-15; got != want {
		t.Errorf("it finds %d, want the %d of the most common words", got, want)
	}
	words := s.Reach().Holding[0]
	if len(words) != mostHolding || words[0] != "xyferien" || words[mostHolding-1] != "xfferien" {
		t.Errorf("the words are %q", words)
	}
}

func TestWhatAnyTurnFindsIsMarked(t *testing.T) {
	db, v := asked(t, " | recipe", " | Sommerferien", " | größe")
	for _, tc := range []struct{ typed, text, want string }{
		{"recpie", "Two RECIPES here, a recpie", "Two [RECIPE]S here, a recpie"},
		{"ferien", "In den Sommerférien, die Ferien, Osterferien", "In den Sommer[férien], die [Ferien], Osterferien"},
	} {
		s := v.Search(tc.typed, EachBegins)
		all(t, db, s, 9)
		if s.Reach().Instead != "" {
			s = v.Resume(tc.typed, EachBegins, Reach{Instead: s.Reach().Instead})
		}
		var marked strings.Builder
		at := 0
		for _, one := range s.Query().Find(tc.text) {
			marked.WriteString(tc.text[at:one.From] + "[" + tc.text[one.From:one.To] + "]")
			at = one.To
		}
		if out := marked.String() + tc.text[at:]; out != tc.want {
			t.Errorf("%q marks %q, want %q", tc.typed, out, tc.want)
		}
	}
}

func TestMistakesAreCounted(t *testing.T) {
	for _, tc := range []struct {
		typed, meant string
		most, want   int
	}{
		{"recipe", "recipe", 1, 0},
		{"recpie", "recipe", 1, 1},
		{"recip", "recipe", 1, 1},
		{"recippe", "recipe", 1, 1},
		{"recape", "recipe", 1, 1},
		{"racape", "recipe", 1, 2},
		{"racape", "recipe", 2, 2},
		{"rcpie", "recipe", 2, 2},
		{"rec", "recipe", 2, 3},
		{"recipes", "rec", 2, 3},
		{"størrlese", "størrelse", 2, 1},
		{"größe", "grüße", 1, 1},
		{"конференция", "конфренция", 2, 1},
		{strings.Repeat("a", mostLetters), strings.Repeat("a", mostLetters+2), 2, 2},
		{strings.Repeat("a", mostLetters+1), strings.Repeat("a", mostLetters+1), 2, 3},
		{"abc", strings.Repeat("a", 500), 2, 3},
	} {
		if got := letters(tc.typed).mistakes(tc.meant, tc.most); got != tc.want {
			t.Errorf("%q for %q has %d mistakes, want %d", tc.typed, tc.meant, got, tc.want)
		}
	}
	if n := testbuild.AllocsPerRun(10, func() { letters("recpie").mistakes("recipe", 1) }); n > 1 {
		t.Errorf("counting allocates %v times", n)
	}
}

func TestNewWordsAreReadBehindTheOldOnes(t *testing.T) {
	db, v := asked(t, " | sommerferien")
	v.renewed = 0
	find := func() string { return all(t, db, v.Search("ferien", EachBegins), 9) }
	if got := find(); got != "1" {
		t.Fatalf("it finds %q", got)
	}
	if _, err := db.Exec(`INSERT INTO texts (body) VALUES ('winterferien')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := v.words(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-v.prepare().done
	}
	if got := find(); got != "1 2" {
		t.Errorf("once it read again it finds %q", got)
	}
	v.forget()
	if got := find(); got != "1 2" {
		t.Errorf("once it forgot them it finds %q", got)
	}
}

func TestTheWordsAreReadOnceALetterMoreMayNeedThem(t *testing.T) {
	for typed, want := range map[string]bool{"s": false, "so": false, "som": true, "øre": true, "so an": false, "so ann": true, `"som"`: false, "-som": false, "a32": false} {
		_, v := asked(t, " | sommerferien")
		v.Search(typed, EachBegins)
		if got := v.latest != nil; got != want {
			t.Errorf("%q has the words be read: %v, want %v", typed, got, want)
		}
	}
}

// Without the table that lists them the words cannot be read, so whoever still
// has them did not read them.
func TestTheWordsAreReadAgainOnlyAfterAChange(t *testing.T) {
	for change, again := range map[string]bool{
		"":                                false,
		`CREATE TABLE other (id INTEGER)`: false,
		`INSERT INTO texts (body) VALUES ('winter')`: true,
		`UPDATE texts SET body = 'winter'`:           true,
		`DELETE FROM texts`:                          true,
	} {
		db, v := asked(t, " | sommerferien")
		v.renewed = 0
		<-v.prepare().done
		for _, run := range []string{`DROP TABLE texts` + vocabularySuffix, change} {
			if _, err := db.Exec(run); err != nil {
				t.Fatal(err)
			}
		}
		r := v.prepare()
		<-r.done
		if again != (r.err != nil) || !again && r.words.nearest("sommerferein") != "sommerferien" {
			t.Errorf("after %q: read again with %v, want %v", change, r.err, again)
		}
	}
}

func TestTheWordsOfALetterAreTheSameReadAloneOrOfAll(t *testing.T) {
	_, v := asked(t, " | abe amt bær bo øl ørken zebra")
	all, err := v.words(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string][]string{"ask": {"abe", "amt"}, "by": {"bo", "bær"}, "ødem": {"øl", "ørken"}, "zoo": {"zebra"}, "cd": nil, "ålb": nil} {
		first := []rune(word)[0]
		alone, err := v.read(t.Context(), v.someSQL, string(first), string(first+1))
		if err != nil {
			t.Fatal(err)
		}
		for how, l := range map[string]lexicon{"alone": alone, "of all": all.between(string(first), string(first+1))} {
			var got []string
			for i := range l.starts {
				got = append(got, l.word(i))
			}
			if !slices.Equal(got, want) {
				t.Errorf("read %s those with the letter of %q are %q, want %q", how, word, got, want)
			}
		}
	}
}

func TestAVocabularyIsForgottenWhenNobodySearches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := NewVocabulary(nil, "texts")
		done := make(chan struct{})
		close(done)
		v.latest = &reading{done: done, began: time.Now()}
		v.prepare()
		holds := func() bool {
			synctest.Wait()
			v.mu.Lock()
			defer v.mu.Unlock()
			return v.latest != nil
		}
		time.Sleep(kept - time.Second)
		if !holds() {
			t.Error("the words are forgotten too early")
		}
		time.Sleep(time.Second)
		if holds() {
			t.Error("the words are kept")
		}
		v.Close()
	})
}

func TestWordsThatCannotBeReadFailTheSearch(t *testing.T) {
	db := indexed(t, " | recipe")
	v := NewVocabulary(db, "texts")
	defer v.Close()
	s := v.Search("recpie", EachBegins)
	_, err := All(t.Context(), s, 9, func(Query, int) ([]int, error) { return nil, nil })
	if err == nil || !strings.Contains(err.Error(), "texts") {
		t.Errorf("without a vocabulary: %v", err)
	}
	refused := errors.New("refused")
	if _, err := All(t.Context(), s, 9, func(Query, int) ([]int, error) { return nil, refused }); !errors.Is(err, refused) {
		t.Errorf("a query that fails: %v", err)
	}
}
