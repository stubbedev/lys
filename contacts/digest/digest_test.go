package digest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/vcard"
)

func card(t *testing.T, lines ...string) vcard.Card {
	t.Helper()
	cards, err := vcard.Read([]byte("BEGIN:VCARD\nVERSION:3.0\n" + strings.Join(lines, "\n") + "\nEND:VCARD\n"))
	if err != nil || len(cards) != 1 {
		t.Fatal(cards, err)
	}
	return cards[0]
}

func TestWhatACardIsFoundBy(t *testing.T) {
	d := Of(card(t, "UID:urn:uuid:AB-1", "FN:Émilie van Østergård", "NICKNAME:Emmy", "ORG:Acme;Sales", "EMAIL:E@Example.org", "EMAIL;TYPE=PREF:em@acme.test",
		"TEL:+45 12 34 56 78", "ADR:;;1 Main St;Århus;;8000;Denmark", "NOTE:met in Oslo", "BDAY:1990-02-29", "CATEGORIES:Choir"))
	if d.Sort != "emilie van ostergard" || d.Email != "em@acme.test" || d.Phone != "+45 12 34 56 78" || d.Group || !slices.Equal(d.Categories, []string{"Choir"}) {
		t.Errorf("in short: %+v", d)
	}
	want := []Trait{
		{contactsapi.SameName, "emilie ostergard van"}, {contactsapi.SameEmail, "e@example.org"}, {contactsapi.SameEmail, "em@acme.test"}, {contactsapi.SamePhone, "12345678"},
	}
	if !slices.Equal(d.Traits, want) {
		t.Errorf("it shares %v, want %v", d.Traits, want)
	}
	for _, w := range []string{"emmy", "evo", "eo", "emilie"} {
		if !slices.Contains(strings.Fields(d.Names), w) {
			t.Errorf("its names %q have no %q", d.Names, w)
		}
	}
	for _, w := range []string{"acme", "sales", "4512345678", "5678", "arhus", "oslo", "choir", "e@example.org"} {
		if !slices.Contains(strings.Fields(d.Rest), w) {
			t.Errorf("its rest %q has no %q", d.Rest, w)
		}
	}
}

func TestATitleIsNotWhatANameIsListedBy(t *testing.T) {
	for _, tt := range []struct{ name, parts, want string }{
		{"Dr. Nora Castellanos", "Castellanos;Nora;;Dr.;", "nora castellanos"},
		{"Prof. Dr. Nora Castellanos", "Castellanos;Nora;;Prof. Dr.;", "nora castellanos"},
		{"Prof. Dr. Nora Castellanos", "Castellanos;Nora;;Prof.,Dr.;", "nora castellanos"},
		{"Dr.-Ing. Nora Castellanos", "Castellanos;Nora;;Dr.-Ing.;", "nora castellanos"},
		{"", "Castellanos;Nora;;Dr.;", "nora castellanos"},
		{"Nora Castellanos", "Castellanos;Nora;;Dr.;", "nora castellanos"},
		{"Dr. Nora Castellanos", "", "dr. nora castellanos"},
		{"Dr. Nora Castellanos", "Castellanos;Dr. Nora;;;", "dr. nora castellanos"},
		{"Dr.", ";;;Dr.;", "dr."},
		{"Castellanos, Dr. Nora", "Castellanos;Nora;;Dr.;", "castellanos, dr. nora"},
	} {
		if d := Of(card(t, "FN:"+tt.name, "N:"+tt.parts)); d.Sort != tt.want {
			t.Errorf("%q of parts %q is listed by %q, want %q", tt.name, tt.parts, d.Sort, tt.want)
		}
	}
}

func TestACardWithoutANameIsCalledByWhatElseItSays(t *testing.T) {
	for want, lines := range map[string][]string{
		"a@b.test": {"FN:", "EMAIL:a@b.test"}, "Acme": {"FN:", "ORG:Acme"}, "+45 1": {"FN:", "TEL:+45 1"},
	} {
		if d := Of(card(t, lines...)); d.Name != want || len(d.Traits) > 1 {
			t.Errorf("%v is %q with %v, want %q", lines, d.Name, d.Traits, want)
		}
	}
}

func TestKeysCompareWhatIsWrittenInOtherWays(t *testing.T) {
	for _, tt := range []struct{ got, want string }{
		{PhoneKey("+45 12 34 56 78"), PhoneKey("0045-12345678")},
		{PhoneKey("(030) 1234567"), PhoneKey("+49 30 1234567")},
		{PhoneKey("112"), ""},
		{PhoneKey("+1 555 0100 200;ext=5"), PhoneKey("5550100200")},
		{AddressKey(" Ada@Example.ORG "), "ada@example.org"},
		{AddressKey("ada"), ""},
		{AddressKey("@x"), ""},
		{UIDKey("urn:uuid:AB"), "ab"},
		{UIDKey("AB"), "ab"},
		{Query("+45 12-34"), "451234"},
		{Query("Åse 2"), "ase 2"},
		{Query("  "), ""},
	} {
		if tt.got != tt.want {
			t.Errorf("%q, want %q", tt.got, tt.want)
		}
	}
}

func TestPeopleAreJoinedOnlyWithCertainty(t *testing.T) {
	name := func(n string) Trait { return Trait{contactsapi.SameName, n} }
	mail := func(a string) Trait { return Trait{contactsapi.SameEmail, a} }
	of := func(id, book int64, traits ...Trait) Relative {
		return Relative{ID: id, Key: contactsapi.CardID(strconv.FormatInt(id, 10)), Book: book, Traits: traits}
	}
	ada := func(id, book int64) Relative { return of(id, book, name("ada"), mail("a@x")) }
	for title, tt := range map[string]struct {
		cards []Relative
		links []Link
		want  string
	}{
		"a name and an address in two books": {[]Relative{ada(1, 1), ada(2, 2)}, nil, "[[1 2]]"},
		"both in one book":                   {[]Relative{ada(1, 1), ada(2, 1)}, nil, "[[1] [2]]"},
		"the name alone":                     {[]Relative{of(1, 1, name("ada")), of(2, 2, name("ada"))}, nil, "[[1] [2]]"},
		"the address alone":                  {[]Relative{of(1, 1, name("ada"), mail("a@x")), of(2, 2, name("bo"), mail("a@x"))}, nil, "[[1] [2]]"},
		"what the user joined":               {[]Relative{of(1, 1), of(2, 1), of(3, 2)}, []Link{{"1", "3", true}}, "[[1 3] [2]]"},
		"what the user parted":               {[]Relative{ada(1, 1), ada(2, 2)}, []Link{{"1", "2", false}}, "[[1] [2]]"},
		"parted, and joined by a third":      {[]Relative{ada(1, 1), ada(2, 2), ada(3, 3)}, []Link{{"1", "2", false}}, "[[1 3] [2]]"},
		"a link to a card that is gone":      {[]Relative{of(1, 1)}, []Link{{"1", "9", true}}, "[[1]]"},
	} {
		var got [][]int64
		for _, p := range People(tt.cards, tt.links) {
			var ids []int64
			for _, r := range p {
				ids = append(ids, r.ID)
			}
			got = append(got, ids)
		}
		if fmt.Sprint(got) != tt.want {
			t.Errorf("%s: %v, want %s", title, got, tt.want)
		}
	}
}
