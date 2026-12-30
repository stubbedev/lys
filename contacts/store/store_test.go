package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/textsearch"
)

func opened(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "contacts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, id := range []contactsapi.BookID{"home", "work"} {
		if err := s.AddBook(t.Context(), Book{ID: id, Kind: contactsapi.Local, Name: string(id)}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// vcf is a file of cards, each of them of lines split at "|".
func vcf(cards ...string) string {
	var b strings.Builder
	for _, c := range cards {
		b.WriteString("BEGIN:VCARD\nVERSION:3.0\n" + strings.ReplaceAll(c, "|", "\n") + "\nEND:VCARD\n")
	}
	return b.String()
}

func write(t *testing.T, s *Store, in contactsapi.BookID, items map[itemsync.ID]string) {
	t.Helper()
	store, err := s.Items(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(t.Context(), func(tx itemsync.Tx) error {
		var records []itemsync.Record
		var gone []itemsync.ID
		for id, text := range items {
			if text == "" {
				gone = append(gone, id)
				continue
			}
			records = append(records, itemsync.Record{ID: id, Name: itemsync.Name(id), Edit: &itemsync.Edit{Content: &itemsync.Content{Type: mediatype.VCard, Data: text}}})
		}
		slices.SortFunc(records, func(a, b itemsync.Record) int { return strings.Compare(string(a.ID), string(b.ID)) })
		if err := tx.Write(t.Context(), records); err != nil {
			return err
		}
		return tx.Drop(t.Context(), gone)
	}); err != nil {
		t.Fatal(err)
	}
}

func names(people []contactsapi.Summary) string {
	var out []string
	for _, p := range people {
		out = append(out, p.Name)
	}
	return strings.Join(out, ", ")
}

func listed(t *testing.T, s *Store, f contactsapi.Filter) string {
	t.Helper()
	var all []contactsapi.Summary
	for at := (contactsapi.Cursor{}); ; {
		page, err := s.People(t.Context(), f, at, 2)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.People...)
		if at = page.Next; at == (contactsapi.Cursor{}) {
			return names(all)
		}
	}
}

const ada = "UID:1|FN:Ada Lovelace|EMAIL:ada@x.test"

func TestPeopleAreListedByNameWithoutTheirSecondCards(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{"a": vcf(ada), "b": vcf("FN:Émile", "FN:Zoe"), "c": vcf("FN:bo")})
	write(t, s, "work", map[itemsync.ID]string{"d": vcf(ada + "|TEL:12345678"), "e": vcf("FN:Carl")})
	for want, f := range map[string]contactsapi.Filter{
		"Ada Lovelace, bo, Carl, Émile, Zoe": {}, "Ada Lovelace, Carl": {Book: "work"}, "Ada Lovelace, bo, Émile, Zoe": {Book: "home"},
	} {
		if got := listed(t, s, f); got != want {
			t.Errorf("%+v: %s, want %s", f, got, want)
		}
	}
	cards, err := s.Persons(t.Context(), []contactsapi.CardID{"d"})
	if err != nil || len(cards) != 2 || cards[0].ID != "a" || cards[1].ID != "d" || cards[1].Person != "a" {
		t.Errorf("one person has %+v, %v", cards, err)
	}
	write(t, s, "home", map[itemsync.ID]string{"a": "", "b": vcf("FN:Zoe")})
	if got, want := listed(t, s, contactsapi.Filter{}), "Ada Lovelace, bo, Carl, Zoe"; got != want {
		t.Errorf("without some: %s, want %s", got, want)
	}
	if err := s.Remove(t.Context(), "work"); err != nil {
		t.Fatal(err)
	}
	if got, want := listed(t, s, contactsapi.Filter{}), "bo, Zoe"; got != want {
		t.Errorf("without a book: %s, want %s", got, want)
	}
	if err := s.Restore(t.Context(), "work"); err != nil {
		t.Fatal(err)
	}
	if got, want := listed(t, s, contactsapi.Filter{}), "Ada Lovelace, bo, Carl, Zoe"; got != want {
		t.Errorf("with it again: %s, want %s", got, want)
	}
	if err := s.Forget(t.Context(), "work"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Items(t.Context(), "work"); !errors.Is(err, ErrNoBook) {
		t.Errorf("a book that is gone: %v", err)
	}
}

func TestWhatTheUserSaysOfTwoCardsCounts(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{"a": vcf(ada), "b": vcf("FN:Bo")})
	write(t, s, "work", map[itemsync.ID]string{"c": vcf(ada)})
	yes, no := true, false
	say := func(together *bool, a, b contactsapi.CardID, want string) []Said {
		t.Helper()
		was, err := s.Say(t.Context(), []Said{{A: a, B: b, Together: together}})
		if err != nil {
			t.Fatal(err)
		}
		if got := listed(t, s, contactsapi.Filter{}); got != want {
			t.Errorf("people: %s, want %s", got, want)
		}
		return was
	}
	was := say(&no, "c", "a", "Ada Lovelace, Ada Lovelace, Bo")
	if was[0].Together != nil {
		t.Errorf("before that was said %+v", was[0])
	}
	say(was[0].Together, was[0].A, was[0].B, "Ada Lovelace, Bo")
	say(&yes, "b", "c", "Ada Lovelace")
	write(t, s, "home", map[itemsync.ID]string{"b": ""})
	if err := s.Tidy(t.Context()); err != nil {
		t.Fatal(err)
	}
	write(t, s, "home", map[itemsync.ID]string{"b": vcf("FN:Bo")})
	if got, want := listed(t, s, contactsapi.Filter{}), "Ada Lovelace, Bo"; got != want {
		t.Errorf("one that is there anew: %s, want %s", got, want)
	}
}

func TestPeopleWhoMayBeOneAreOffered(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{
		"a": vcf("FN:Ada Lovelace|EMAIL:ada@x.test"), "b": vcf("FN:Ada Lovelace|TEL:12345678"), "c": vcf("FN:Countess|TEL:+45 12345678"), "d": vcf("FN:Bo"),
	})
	for i := range 8 {
		write(t, s, "work", map[itemsync.ID]string{itemsync.ID("w" + strconv.Itoa(i)): vcf("FN:Clerk " + strconv.Itoa(i) + "|TEL:99999999")})
	}
	pairs := func() string {
		t.Helper()
		all, err := s.Pairs(t.Context(), 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range all {
			out = append(out, fmt.Sprintf("%s=%s by %s", p.A.ID, p.B.ID, p.Why))
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	if got, want := pairs(), "a=b by same-name, b=c by same-phone"; got != want {
		t.Errorf("offered: %s, want %s", got, want)
	}
	apart := false
	if _, err := s.Say(t.Context(), []Said{{A: "b", B: "a", Together: &apart}}); err != nil {
		t.Fatal(err)
	}
	if got, want := pairs(), "b=c by same-phone"; got != want {
		t.Errorf("once two are apart: %s, want %s", got, want)
	}
}

func TestSearchFindsAnyFieldTheNamesFirst(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{
		"a": vcf("FN:Søren Kierkegård|EMAIL:sk@x.test|TEL:+45 12 34 56 78"), "b": vcf("FN:Bo Berg|NOTE:knows Søren"), "c": vcf("FN:Sara Kjær|EMAIL:sara@x.test"),
	})
	if err := s.Meet(t.Context(), []contactsapi.Met{{Mailbox: contactsapi.Mailbox{Address: "SARA@x.test"}, Sent: 5}}); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]string{
		"soren": "Søren Kierkegård, Bo Berg", "sk": "Sara Kjær, Søren Kierkegård", "s": "Sara Kjær, Søren Kierkegård, Bo Berg", "kier sør": "Søren Kierkegård",
		"3456": "Søren Kierkegård", "12 34 56": "Søren Kierkegård", "x.test": "Sara Kjær, Søren Kierkegård", "zz": "", "": "", `"*(`: "",
		"soren -bo": "Søren Kierkegård", "soren -sk": "Bo Berg", `"soren kier"`: "", `"soren kierkegard"`: "Søren Kierkegård",
	} {
		got, err := s.Search(t.Context(), digest.Query(typed), 10)
		if err != nil || names(got) != want {
			t.Errorf("%q: %s, %v, want %s", typed, names(got), err, want)
		}
	}
}

func TestRecipientsAreRankedByMail(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{
		"a": vcf("UID:u1|FN:Ada|EMAIL:ada@home.test|EMAIL:ada@work.test"), "b": vcf("UID:u2|FN:Adam"),
		"g": vcf("FN:Adepts|X-ADDRESSBOOKSERVER-KIND:group|X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:U1|X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:u2"),
	})
	met := func(name, address string, sent, received int64) contactsapi.Met {
		return contactsapi.Met{Mailbox: contactsapi.Mailbox{Name: name, Address: address}, Sent: sent, Received: received}
	}
	for range 2 {
		err := s.Meet(t.Context(), []contactsapi.Met{
			met("Adele Bar", "Adele@y.test", 3, 0), met("", "news@y.test", 0, 9), met("ada", "ada@work.test", 4, 0), met("x", "no address", 1, 1),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	find := func(words string) string {
		t.Helper()
		all, err := s.Recipients(t.Context(), digest.Query(words), 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range all {
			var to []string
			for _, m := range r.To {
				to = append(to, m.Address)
			}
			out = append(out, r.Name+"<"+strings.Join(to, ";")+">")
		}
		return strings.Join(out, ", ")
	}
	for words, want := range map[string]string{
		"":         "Ada<ada@work.test>, Adele Bar<adele@y.test>, <news@y.test>",
		"ad":       "Adepts<ada@home.test>, Ada<ada@work.test>, Adele Bar<adele@y.test>, Ada<ada@home.test>",
		"ada@home": "Ada<ada@home.test>, Ada<ada@work.test>",
		"bar":      "Adele Bar<adele@y.test>",
		"y.test":   "Adele Bar<adele@y.test>, <news@y.test>",
	} {
		if got := find(words); got != want {
			t.Errorf("%q: %s, want %s", words, got, want)
		}
	}
	if done, err := s.SetForgotten(t.Context(), "adele@y.test", true); err != nil || !done {
		t.Fatal(done, err)
	}
	if done, err := s.SetForgotten(t.Context(), "nobody@y.test", true); err != nil || done {
		t.Errorf("somebody unknown was forgotten: %v", err)
	}
	again := func(sent, received int64, want string) {
		t.Helper()
		if err := s.Meet(t.Context(), []contactsapi.Met{met("", "adele@y.test", sent, received)}); err != nil {
			t.Fatal(err)
		}
		if got := find("bar"); got != want {
			t.Errorf("forgotten, and then %d and %d mails: %q, want %q", sent, received, got, want)
		}
	}
	again(3, 5, "")
	again(4, 5, "Adele Bar<adele@y.test>")
}

func TestGroupsAreCardsAndCategories(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{
		"a": vcf("UID:u1|FN:Ada|CATEGORIES:Choir,Chess"), "b": vcf("UID:u2|FN:Bo|CATEGORIES:Choir"),
		"g": vcf("FN:Friends|X-ADDRESSBOOKSERVER-KIND:group|X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:u2|X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:gone"),
	})
	write(t, s, "work", map[itemsync.ID]string{"c": vcf("UID:u2|FN:Carl")})
	groups, err := s.Groups(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, g := range groups {
		got = append(got, fmt.Sprintf("%s %s:%d %s", g.Book, g.Name, g.People, listed(t, s, contactsapi.Filter{Group: g.ID})))
	}
	if want := []string{"home Friends:1 Bo", "home Chess:1 Ada", "home Choir:2 Ada, Bo"}; !slices.Equal(got, want) {
		t.Errorf("groups: %q, want %q", got, want)
	}
	for _, id := range []contactsapi.GroupID{"", "group/", "category/home", "other/x"} {
		if _, err := s.People(t.Context(), contactsapi.Filter{Group: id + "?"}, contactsapi.Cursor{}, 5); id != "group/" && !errors.Is(err, ErrNoGroup) {
			t.Errorf("the group %q: %v", id, err)
		}
	}
}

func TestDaysAreOfPeople(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{"a": vcf(ada + "|BDAY:1815-12-10"), "b": vcf("FN:Bo|BDAY:--0229")})
	write(t, s, "work", map[itemsync.ID]string{"c": vcf(ada + "|BDAY:18151210|X-ANNIVERSARY:1835-07-08"), "d": vcf("FN:Carl|BDAY;VALUE=text:in spring")})
	days, err := s.Days(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []contactsapi.Day{
		{Person: "b", Name: "Bo", Occasion: contactsapi.Birthday, Month: 2, Day: 29},
		{Person: "a", Name: "Ada Lovelace", Occasion: contactsapi.Anniversary, Year: 1835, Month: 7, Day: 8},
		{Person: "a", Name: "Ada Lovelace", Occasion: contactsapi.Birthday, Year: 1815, Month: 12, Day: 10},
	}
	if !slices.Equal(days, want) {
		t.Errorf("days: %+v, want %+v", days, want)
	}
}

func TestPeopleAreKnownByTheirAddresses(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{"a": vcf(ada), "b": vcf("FN:Bo")})
	got, err := s.ByAddress(t.Context(), []string{"ADA@x.test", "nobody@x.test", "Bo"})
	if err != nil || len(got) != 1 || got["ada@x.test"].Name != "Ada Lovelace" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestAPictureIsKeptForAsLongAsItsCard(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{"a": vcf("FN:Ada|PHOTO;ENCODING=b;TYPE=PNG:AAAA")})
	page, err := s.People(t.Context(), contactsapi.Filter{}, contactsapi.Cursor{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	key := page.People[0].Picture
	for _, k := range []string{key, "gone"} {
		if err := s.SetPicture(t.Context(), k, 32, []byte("png")); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Tidy(t.Context()); err != nil {
		t.Fatal(err)
	}
	if data, there, err := s.Picture(t.Context(), key, 32); err != nil || !there || string(data) != "png" {
		t.Errorf("it is %q, %v, %v", data, there, err)
	}
	for _, none := range []struct {
		key  string
		side int
	}{{key, 64}, {"gone", 32}} {
		if _, there, err := s.Picture(t.Context(), none.key, none.side); err != nil || there {
			t.Errorf("there is one of %v, %v", none, err)
		}
	}
}

func TestOneBookIsTheUsualOne(t *testing.T) {
	s := opened(t)
	usual := func() string {
		t.Helper()
		all, err := s.Books(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, b := range all {
			if b.Usual {
				out = append(out, string(b.ID))
			}
		}
		return strings.Join(out, " ")
	}
	for _, id := range []contactsapi.BookID{"home", "work", ""} {
		if err := s.SetUsual(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		if got := usual(); got != string(id) {
			t.Errorf("the usual one is %q, want %q", got, id)
		}
	}
	if err := s.SetUsual(t.Context(), "gone"); !errors.Is(err, ErrNoBook) {
		t.Errorf("one there is none of: %v", err)
	}
	if err := s.SetBook(t.Context(), Book{ID: "gone"}); !errors.Is(err, ErrNoBook) {
		t.Errorf("a change of one there is none of: %v", err)
	}
}

func TestCardsThatAreNobodysYetAreNotTheSamePersons(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{"1": vcf(ada), "2": vcf("FN:Grace Hopper")})
	write(t, s, "work", map[itemsync.ID]string{"3": vcf(ada)})
	same := func() []int64 {
		t.Helper()
		ids, err := sqlitedb.All(t.Context(), s.db.Write, sqlitedb.Column[int64], samePersonSQL, `[1]`)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	if got := same(); len(got) != 2 {
		t.Errorf("a person of two cards has %v", got)
	}
	if _, err := s.db.Write.ExecContext(t.Context(), `UPDATE cards SET person = 0`); err != nil {
		t.Fatal(err)
	}
	if got := same(); len(got) != 0 {
		t.Errorf("a card that was just written is looked at with all others that were, %v", got)
	}
}

func TestEveryQueryUsesItsIndex(t *testing.T) {
	if testbuild.Race {
		t.Skip("filling the address books takes long under the race detector, and the plans share nothing between goroutines")
	}
	s := opened(t)
	for batch := range 4 {
		items := map[itemsync.ID]string{}
		for i := range 500 {
			n := strconv.Itoa(batch*500 + i)
			items[itemsync.ID(n)] = vcf("UID:u" + n + "|FN:Person " + n + "|EMAIL:p" + n + "@x.test|TEL:123456" + n + "|CATEGORIES:c" + strconv.Itoa(i%20) + "|BDAY:1990-01-02")
		}
		items["g"+itemsync.ID(strconv.Itoa(batch))] = vcf("FN:G|X-ADDRESSBOOKSERVER-KIND:group|X-ADDRESSBOOKSERVER-MEMBER:u1")
		write(t, s, []contactsapi.BookID{"work", "home"}[batch%2], items)
	}
	const sorts = "USE TEMP B-TREE FOR ORDER BY"
	for _, tt := range []struct {
		name, query string
		args        []any
		want        []string
		bounded     bool
	}{
		{"everyone", peopleSQL, []any{"p", 1, 5}, []string{"p USING INDEX cards_people"}, false},
		{"of a book", peopleInSQL, []any{"work", "p", 1, 5}, []string{"c USING INDEX cards_in_book (book=? AND is_group=? AND sort>?)", "o USING COVERING INDEX cards_by_person"}, false},
		{"members", membersOfSQL, []any{"g1"}, []string{"g USING INDEX cards_by_key", "m USING PRIMARY KEY (card=?)", "c USING INDEX cards_by_uid"}, true},
		{"of a category", categoryOfSQL, []any{"work", "c1"}, []string{"k USING PRIMARY KEY (book=? AND name=?)"}, true},
		{"a page of a group", groupPageSQL, []any{"[1]", "", 0, 5}, []string{"p USING INTEGER PRIMARY KEY"}, true},
		{"groups", groupsSQL, nil, []string{"g USING INDEX cards_in_book (book=? AND is_group=?)", "c USING INDEX cards_by_uid"}, true},
		{"categories", categoriesSQL, nil, []string{"k USING PRIMARY KEY (book=?)"}, true},
		{"groups of people", inGroupsSQL, []any{`["1"]`}, []string{"k USING INDEX cards_by_key", "c USING INDEX cards_by_person", "g USING INDEX cards_in_book (book=? AND is_group=?)", "m USING PRIMARY KEY (card=? AND uid=?)"}, true},
		{"categories of people", inCategoriesSQL, []any{`["1"]`}, []string{"k USING INDEX cards_by_key", "c USING COVERING INDEX cards_by_person", "t USING COVERING INDEX categories_by_card"}, true},
		{"search", searchSQL, []any{inNames(textsearch.Parse("p", textsearch.EachBegins)), `"p"*`, 5}, []string{"card_words VIRTUAL TABLE INDEX", "c USING INTEGER PRIMARY KEY"}, true},
		{"people", personsSQL, []any{`["1"]`}, []string{"k USING INDEX cards_by_key", "c USING INDEX cards_by_person"}, true},
		{"cards", cardsSQL, []any{`["1"]`}, []string{"c USING INDEX cards_by_key"}, true},
		{"cards of items", cardsInItemSQL, []any{"work", `["1"]`}, []string{"i USING INDEX items_by_name", "c USING INDEX cards_by_item"}, true},
		{"cards of a book", cardsPageSQL, []any{"work", 0, "", 0, 5}, []string{"c USING INDEX cards_in_book"}, false},
		{"by UID", byUIDSQL, []any{"work", `["u1"]`}, []string{"c USING INDEX cards_by_uid"}, true},
		{"cards of a category", cardsOfCategorySQL, []any{"work", "c1"}, []string{"k USING PRIMARY KEY (book=? AND name=?)"}, true},
		{"items", contentsSQL, []any{"work", `["1"]`}, []string{"items USING INDEX items_by_name"}, false},
		{"said of a card", saidSQL, []any{`["1"]`, `["1"]`}, []string{"links USING PRIMARY KEY (a=?)", "links USING INDEX links_by_b"}, true},
		{"who", summariesSQL, []any{`["1"]`}, []string{"k USING INDEX cards_by_key"}, false},
		{"by address", byAddressSQL, []any{`["p1@x.test"]`}, []string{"t USING PRIMARY KEY (kind=? AND value=?)"}, true},
		{"days", daysSQL, nil, []string{"d", "o USING COVERING INDEX cards_by_person", "e USING COVERING INDEX days_by_card"}, true},
		{"pairs", pairsSQL, []any{5}, []string{"t USING PRIMARY KEY (kind=? AND value=?)", "l USING PRIMARY KEY (a=? AND b=?)"}, true},
		{"the same person", samePersonSQL, []any{"[1]"}, []string{"c USING INTEGER PRIMARY KEY", "o USING COVERING INDEX cards_by_person"}, true},
		{"the same name", sameNameSQL, []any{"[1]"}, []string{"t USING COVERING INDEX traits_by_card", "o USING PRIMARY KEY (kind=? AND value=?)"}, true},
		{"linked", linkedSQL, []any{"[1]", "[1]"}, []string{"l USING PRIMARY KEY (a=?)", "l USING INDEX links_by_b"}, true},
		{"relatives", relativesSQL, []any{"[1]"}, []string{"c USING INTEGER PRIMARY KEY"}, false},
		{"traits", traitsOfSQL, []any{"[1]"}, []string{"c USING COVERING INDEX traits_by_card"}, false},
		{"links", linksOfSQL, []any{"[1]"}, []string{"l USING PRIMARY KEY (a=?)"}, true},
		{"cards by key", keyToCardSQL, []any{`["1"]`}, []string{"cards USING COVERING INDEX cards_by_key"}, false},
		{"links of nobody", linksTidySQL, nil, []string{"cards USING COVERING INDEX cards_by_key"}, false},
		{"pictures of nobody", picturesTidySQL, nil, []string{"c USING COVERING INDEX cards_by_picture"}, false},
		{"rank", rankSQL, []any{"[1]"}, []string{"cards USING INTEGER PRIMARY KEY", "t USING COVERING INDEX traits_by_card", "m USING INDEX met_by_address"}, false},
		{"cards of a book to drop", cardsOfBookSQL, []any{1}, []string{"cards USING COVERING INDEX"}, true},
		{"cards of items to drop", cardsOfItemsSQL, []any{1, `["1"]`}, []string{"i USING COVERING INDEX items_by_name", "c USING COVERING INDEX cards_by_item"}, false},
		{"cards left", cardsLeftSQL, []any{1, `["1"]`}, []string{"cards USING INDEX cards_by_item"}, false},
		{"with an address", withAddressSQL, []any{`["p1@x.test"]`}, []string{"traits USING PRIMARY KEY (kind=? AND value=?)"}, false},
		{"met", metFindSQL, []any{"p", "p", "q", 5}, []string{"k USING COVERING INDEX met_keys_by_rank (prefix=?)", "t USING PRIMARY KEY (kind=? AND value=?)"}, false},
		{"met most", metTopSQL, []any{5}, []string{"m USING INDEX met_by_rank"}, false},
		{"recipients", cardsFindSQL, []any{`"p"*`, "p", "q", 5}, []string{"w VIRTUAL TABLE INDEX", "o USING COVERING INDEX cards_by_person", "t USING COVERING INDEX traits_by_card", "m USING INDEX met_by_address"}, true},
		{"recipients most", cardsTopSQL, []any{5}, []string{"m USING INDEX met_by_rank", "t USING PRIMARY KEY (kind=? AND value=?)"}, false},
		{"group names", groupsFindSQL, []any{`"p"*`, 5}, []string{"w VIRTUAL TABLE INDEX"}, true},
		{"mail of a group", groupMailSQL, []any{"[1]"}, []string{"p USING INTEGER PRIMARY KEY"}, true},
		{"a book", bookRowSQL, []any{"work"}, []string{"books USING COVERING INDEX books_by_key"}, false},
		{"a picture", pictureSQL, []any{"a", 1}, []string{"pictures USING INDEX sqlite_autoindex_pictures_1"}, false},
	} {
		plan := sqlitedbtest.Plan(t, s.db.Write, tt.query, tt.args...)
		for _, w := range tt.want {
			if !strings.Contains(plan, w) {
				t.Errorf("%s:\n%s\nwant %s", tt.name, plan, w)
			}
		}
		if !tt.bounded && strings.Contains(plan, sorts) {
			t.Errorf("%s sorts what is not bounded:\n%s", tt.name, plan)
		}
	}
}

func TestAPersonIsFoundOnceByAMistypedWordOrAPart(t *testing.T) {
	s := opened(t)
	write(t, s, "home", map[itemsync.ID]string{
		"a": vcf("FN:Anna Lindqvist|EMAIL:anna@x.test"), "c": vcf("FN:Bo Sommerlind"), "d": vcf("FN:Eva Holt|NOTE:lindqvist"),
	})
	write(t, s, "work", map[itemsync.ID]string{"b": vcf("FN:Anna Lindqvist|EMAIL:anna@x.test|NOTE:sommerlindholm")})
	for typed, want := range map[string]struct {
		people, instead string
		limit           int
	}{
		"lindqvsit": {"Anna Lindqvist, Eva Holt", "lindqvist", 10}, "lindqvist": {"Anna Lindqvist, Eva Holt", "", 10}, "lind": {"Anna Lindqvist, Eva Holt, Bo Sommerlind", "", 10},
		"lindq": {"Anna Lindqvist", "", 1}, "zebra": {"", "", 10}, "anna lindqvsit": {"Anna Lindqvist", "anna lindqvist", 10},
	} {
		found, err := s.Find(t.Context(), digest.Query(typed), want.limit)
		if err != nil || names(found.People) != want.people || found.Instead != want.instead {
			t.Errorf("%q: %s with %q instead, %v, want %+v", typed, names(found.People), found.Instead, err, want)
		}
	}
}
