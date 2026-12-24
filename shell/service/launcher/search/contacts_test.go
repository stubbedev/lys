package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/contacts"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// fakeBook is an address book whose cards can leave it.
type fakeBook struct {
	mu    sync.Mutex
	cards []contacts.Contact
	err   error
}

func (b *fakeBook) Contacts(context.Context) ([]contacts.Contact, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.cards), b.err
}

func (b *fakeBook) Holds(c contacts.Contact) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return false, b.err
	}
	if c.File == "" {
		return true, nil
	}
	return slices.ContainsFunc(b.cards, func(k contacts.Contact) bool { return k.Name == c.Name }), nil
}

var (
	cardGrace = contacts.Contact{Name: "Grace Hopper", Org: "Navy", Emails: []string{"grace@navy.example"}, Phones: []string{"+1 555 0100"}, File: "/book/grace.vcf"}
	cardAda   = contacts.Contact{Name: "Ada Lovelace", Emails: []string{"ada@example.net", "ada@engine.example"}}
)

func newFakeBook() *fakeBook { return &fakeBook{cards: []contacts.Contact{cardAda, cardGrace}} }

func TestTheContactsSectionListsTheCardsTheQueryFindsFromTwoLetters(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewContacts(newFakeBook(), nil, Env{})...)
	e.SetQuery("g", 1)
	until(t, s)
	e.SetQuery("gra", 2)
	until(t, s, "#"+SectionContacts.Title(), "Grace Hopper")
	row := s.last().Rows[1].Entry
	if row.Subtitle != "grace@navy.example" {
		t.Fatalf("subtitle %q, want the first address", row.Subtitle)
	}
	want := []launcher.PreviewFact{
		{Label: shelllocale.T("launcher-contact-email"), Value: "grace@navy.example"},
		{Label: shelllocale.T("launcher-contact-phone"), Value: "+1 555 0100"},
		{Label: shelllocale.T("launcher-contact-organization"), Value: "Navy"},
	}
	if !slices.Equal(row.Preview.Facts, want) {
		t.Fatalf("facts %+v, want %+v", row.Preview.Facts, want)
	}
	e.SetQuery("555 0100", 3)
	until(t, s, "#"+SectionContacts.Title(), "Grace Hopper")
	e.SetQuery("babbage", 4)
	until(t, s)
}

func TestABookThatFailsInPartListsWhatItRead(t *testing.T) {
	b := newFakeBook()
	b.err = errors.New("address book down")
	s := &sink{}
	e := start(t, s, nil, NewContacts(b, nil, Env{})...)
	e.SetQuery("ada", 1)
	until(t, s, "#"+SectionContacts.Title(), "Ada Lovelace")
}

// lys-mail's people join the section unless a card holds their address.
func TestThePeopleLysMailKnowsJoinTheCardsOnce(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	s := &sink{}
	e := start(t, s, nil, NewContacts(newFakeBook(), &m, Env{})...)
	e.SetQuery("gr", 1)
	until(t, s, "#"+SectionContacts.Title(), "Grace Hopper", "greta@example.org")
	greta := s.last().Rows[2].Entry
	if greta.Subtitle != "greta@example.org" {
		t.Fatalf("lys-mail's person %+v", greta)
	}
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	e.SetQuery("gra", 2)
	until(t, s, "#"+SectionContacts.Title(), "Grace Hopper")
}

func TestWithoutMailAContactOffersOnlyCopying(t *testing.T) {
	p := NewContacts(newFakeBook(), nil, Env{})
	if len(p) != 1 {
		t.Fatalf("%d providers without mail, want the cards alone", len(p))
	}
	actions := p[0].Actions(contactEntry(cardGrace))
	got := make([]string, len(actions))
	for i, a := range actions {
		got[i] = a.Title
	}
	if want := []string{shelllocale.T("launcher-action-copy-address"), shelllocale.T("launcher-action-copy-phone")}; !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	if o := actions[1].Run(context.Background()); o != (Copy{Text: "+1 555 0100"}) {
		t.Fatalf("Copy Phone: %#v", o)
	}
}

func TestAContactIsWrittenToByNameAndEachOfSeveralAddressesIsNamed(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	p := NewContacts(newFakeBook(), &m, Env{})[0]
	grace := p.Actions(contactEntry(cardGrace))
	got := make([]string, len(grace))
	for i, a := range grace {
		got[i] = a.Title
	}
	want := []string{shelllocale.T("launcher-mail-compose"), shelllocale.T("launcher-action-show-mail-from"), shelllocale.T("launcher-action-copy-address"), shelllocale.T("launcher-action-copy-phone")}
	if !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	runEnding(t, grace[0].Run(context.Background()))
	if calls := f.noted(); !slices.Equal(calls, []string{`compose ["Grace Hopper <grace@navy.example>"] [] tok`}) {
		t.Fatalf("calls %q", calls)
	}
	ada := p.Actions(contactEntry(cardAda))
	second := actionTitled(t, ada, shelllocale.T("launcher-contact-compose-to", i18n.Str("address", "ada@engine.example")))
	actionTitled(t, ada, shelllocale.T("launcher-contact-copy", i18n.Str("value", "ada@example.net")))
	runEnding(t, second.Run(context.Background()))
	if calls := f.noted(); calls[len(calls)-1] != `compose ["Ada Lovelace <ada@engine.example>"] [] tok` {
		t.Fatalf("calls %q", calls)
	}
	person := p.Actions(contactEntry(contacts.Contact{Name: "greta@example.org", Emails: []string{"greta@example.org"}}))
	runEnding(t, person[0].Run(context.Background()))
	if calls := f.noted(); calls[len(calls)-1] != `compose ["greta@example.org"] [] tok` {
		t.Fatalf("an address without a name: %q", calls)
	}
}

func TestAContactGoneFromTheBookSaysSoAndDoesNothing(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	b := newFakeBook()
	p := NewContacts(b, &m, Env{})[0]
	actions := p.Actions(contactEntry(cardGrace))
	b.mu.Lock()
	b.cards = []contacts.Contact{cardAda}
	b.mu.Unlock()
	for _, a := range actions {
		failed, ok := a.Run(context.Background()).(Failed)
		if !ok || failed.Summary != shelllocale.T("launcher-contact-gone") {
			t.Fatalf("%s on a contact gone: %#v", a.Title, failed)
		}
	}
	if calls := f.noted(); len(calls) != 0 {
		t.Fatalf("calls %q for a contact gone", calls)
	}
	b.mu.Lock()
	b.err = errors.New("unreadable")
	b.mu.Unlock()
	if _, ok := actions[0].Run(context.Background()).(Failed); !ok {
		t.Fatal("a book that cannot be read let the action run")
	}
}

func TestShowMailFromListsTheMessagesTheContactSentNewestFirst(t *testing.T) {
	f := newFakeMail(t)
	f.messages[9] = mailapi.Summary{ID: 9, Date: 300, FromAddr: "grace@navy.example", Subject: "Debugging", Flags: []mailapi.Flag{}}
	f.messages[10] = mailapi.Summary{ID: 10, Date: 400, FromAddr: "alan@example.net", Subject: "Re: grace@navy.example", Flags: []mailapi.Flag{}}
	m := mailOf(f, new([]string))
	p := NewContacts(newFakeBook(), &m, Env{})[0]
	push, ok := actionTitled(t, p.Actions(contactEntry(cardGrace)), shelllocale.T("launcher-action-show-mail-from")).Run(context.Background()).(Push)
	if !ok || push.Level.Title != shelllocale.T("launcher-contact-mail-title", i18n.Str("name", "Grace Hopper")) {
		t.Fatalf("Show Mail From: %#v", push)
	}
	level := push.Level.Providers[0]
	var rows []Entry
	level.(Loader).Load(context.Background(), func(e []Entry) { rows = e })
	got := make([]string, len(rows))
	for i, r := range rows {
		got[i] = r.Title
	}
	if !slices.Equal(got, []string{"Debugging", "Compilers"}) {
		t.Fatalf("messages %q, want what Grace sent, newest first", got)
	}
	actionTitled(t, level.Actions(rows[0]), shelllocale.T("mail-open"))
}

// A contact with more messages than a level shows, from two addresses,
// lists the newest of both together, exactly as many as it shows, each
// asked of lys-mail by its sender rather than searched for.
func TestShowMailFromListsAsManyAsItShowsFromEveryAddressOfTheContact(t *testing.T) {
	f := newFakeMail(t)
	for i := range int64(2 * mailRows) {
		addr := cardAda.Emails[i%2]
		f.messages[100+i] = mailapi.Summary{ID: 100 + i, Date: 1000 + i, FromAddr: addr, Subject: strconv.FormatInt(i, 10), Flags: []mailapi.Flag{}}
	}
	f.messages[500] = mailapi.Summary{ID: 500, Date: 9000, FromAddr: "alan@example.net", Subject: "Re: ada@example.net", Flags: []mailapi.Flag{}}
	m := mailOf(f, new([]string))
	p := NewContacts(newFakeBook(), &m, Env{})[0]
	push, ok := actionTitled(t, p.Actions(contactEntry(cardAda)), shelllocale.T("launcher-action-show-mail-from")).Run(context.Background()).(Push)
	if !ok {
		t.Fatalf("Show Mail From: %#v", push)
	}
	var rows []Entry
	push.Level.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { rows = e })
	got := make([]string, len(rows))
	for i, r := range rows {
		got[i] = r.Title
	}
	want := make([]string, mailRows)
	for i := range want {
		want[i] = strconv.Itoa(2*mailRows - 1 - i)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("messages %q, want the newest %d Ada sent from both addresses", got, mailRows)
	}
	if calls, want := f.noted(), []string{fmt.Sprintf("from ada@example.net %d", mailRows), fmt.Sprintf("from ada@engine.example %d", mailRows)}; !slices.Equal(calls, want) {
		t.Fatalf("asked lys-mail %q, want %q", calls, want)
	}
	if len(f.searched) != 0 {
		t.Fatalf("searched lys-mail for %q", f.searched)
	}
}

func TestTheRootSearchesContactsOnlyWithABookAndTheProvider(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchContacts}
	has := func(d Deps) bool {
		root := NewRoot(cfg, config.DefaultsPower(), d, t.TempDir())
		return slices.ContainsFunc(root.Providers, func(p Provider) bool { _, ok := p.(Contacts); return ok })
	}
	d := Deps{Getenv: func(string) string { return "" }, Contacts: newFakeBook()}
	if !has(d) {
		t.Fatal("no contacts with a book and the provider")
	}
	if has(Deps{Getenv: d.Getenv}) {
		t.Fatal("contacts without a book")
	}
	cfg.Providers = nil
	if has(d) {
		t.Fatal("contacts without the provider")
	}
}
