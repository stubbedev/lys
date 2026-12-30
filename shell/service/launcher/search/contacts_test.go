package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// fakeBook is lys-contacts, whose cards can go and which finds who a word
// begins.
type fakeBook struct {
	shown  []contactsapi.CardID
	away   error
	mu     sync.Mutex
	cards  []contactsapi.Person
	others []contactsapi.Recipient
	asked  []string
	err    error
}

func fits(words string, in ...string) bool {
	return slices.ContainsFunc(in, func(s string) bool { return strings.HasPrefix(strings.ToLower(s), strings.ToLower(words)) })
}

func (b *fakeBook) Search(_ context.Context, words string, _ uint32) ([]contactsapi.Summary, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []contactsapi.Summary
	for _, p := range b.cards {
		if one := personOf(p); fits(words, slices.Concat([]string{one.name}, one.emails, one.phones)...) {
			out = append(out, p.Summary)
		}
	}
	return out, b.err
}

func (b *fakeBook) ShowPerson(_ context.Context, id contactsapi.CardID) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.shown = append(b.shown, id)
	return b.away
}

func (b *fakeBook) Persons(_ context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []contactsapi.Person
	for _, p := range b.cards {
		if slices.Contains(ids, p.ID) {
			out = append(out, p)
		}
	}
	return out, b.err
}

func (b *fakeBook) Recipients(_ context.Context, words string, limit uint32) ([]contactsapi.Recipient, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asked = append(b.asked, fmt.Sprintf("%q %d", words, limit))
	var out []contactsapi.Recipient
	for _, p := range b.cards {
		for _, m := range personOf(p).emails {
			if fits(words, p.Name, m) {
				out = append(out, contactsapi.Recipient{Name: p.Name, ID: p.ID, To: []contactsapi.Mailbox{{Name: p.Name, Address: m}}})
			}
		}
	}
	for _, r := range b.others {
		if fits(words, r.Name, r.To[0].Address) {
			out = append(out, r)
		}
	}
	return out, b.err
}

func card(id contactsapi.CardID, name, org string, emails, phones []string) contactsapi.Person {
	fields := func(values []string) []contactsapi.Field {
		out := make([]contactsapi.Field, len(values))
		for i, v := range values {
			out[i].Value = v
		}
		return out
	}
	return contactsapi.Person{
		ID: id, Name: name, Organization: org,
		Cards: []contactsapi.Card{{ID: id, Contact: contactsapi.Contact{Emails: fields(emails), Phones: fields(phones)}}},
	}
}

var (
	cardGrace = card("grace", "Grace Hopper", "Navy", []string{"grace@navy.example"}, []string{"+1 555 0100"})
	cardAda   = card("ada", "Ada Lovelace", "", []string{"ada@example.net", "ada@engine.example"}, nil)
	greta     = contactsapi.Recipient{To: []contactsapi.Mailbox{{Address: "greta@example.org"}}}
)

func newFakeBook() *fakeBook { return &fakeBook{cards: []contactsapi.Person{cardAda, cardGrace}} }

func contactsOf(b *fakeBook, m *Mail) Contacts {
	return NewContacts(People{Book: b, Windows: b, After: Wait}, m, Env{})
}

func TestTheContactsSectionListsWhoTheQueryFindsFromTwoLetters(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, contactsOf(newFakeBook(), nil))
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
	e.SetQuery("babbage", 3)
	until(t, s)
}

func TestAnAddressOnSeveralCardsOfAPersonIsNamedOnce(t *testing.T) {
	both := card("grace", "Grace Hopper", "", []string{"grace@navy.example", "g@example.org"}, []string{"1"})
	both.Cards = append(both.Cards, card("other", "", "", []string{"Grace@Navy.example"}, []string{"1", "2"}).Cards...)
	if got := personOf(both); !slices.Equal(got.emails, []string{"grace@navy.example", "g@example.org"}) || !slices.Equal(got.phones, []string{"1", "2"}) {
		t.Errorf("%+v", got)
	}
}

func TestWhoMailWasWithFollowsTheCards(t *testing.T) {
	b := newFakeBook()
	b.others = []contactsapi.Recipient{greta, {Name: "Grammar", Group: "group/1", ID: "1", To: []contactsapi.Mailbox{{Address: "a@example.org"}}}}
	s := &sink{}
	e := start(t, s, nil, contactsOf(b, nil))
	e.SetQuery("gr", 1)
	until(t, s, "#"+SectionContacts.Title(), "Grace Hopper", "greta@example.org")
	if row := s.last().Rows[2].Entry; row.Subtitle != "greta@example.org" {
		t.Fatalf("somebody without a card %+v", row)
	}
	b.mu.Lock()
	b.err = errors.New("address book down")
	b.mu.Unlock()
	e.SetQuery("gra", 2)
	until(t, s)
}

func TestWithoutMailAContactCanBeOpenedAndCopied(t *testing.T) {
	b := newFakeBook()
	actions := contactsOf(b, nil).Actions(personEntry(personOf(cardGrace)))
	got := make([]string, len(actions))
	for i, a := range actions {
		got[i] = a.Title
	}
	if want := []string{personcard.OpenWords(), shelllocale.T("launcher-action-copy-address"), shelllocale.T("launcher-action-copy-phone"), shelllocale.T("launcher-action-copy-link")}; !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	closes(t, actions[0].Run(t.Context()))
	if !slices.Equal(b.shown, []contactsapi.CardID{cardGrace.ID}) {
		t.Fatalf("showed %q", b.shown)
	}
	b.away = errors.New("no window")
	if o, ok := actions[0].Run(t.Context()).(Failed); !ok || !errors.Is(o.Err, b.away) {
		t.Fatalf("a window that is away: %#v", o)
	}
	if o := actions[2].Run(context.Background()); o != (Copy{Text: "+1 555 0100"}) {
		t.Fatalf("Copy Phone: %#v", o)
	}
}

func TestAContactIsWrittenToByNameAndEachOfSeveralAddressesIsNamed(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	p := contactsOf(newFakeBook(), &m)
	grace := p.Actions(personEntry(personOf(cardGrace)))
	got := make([]string, len(grace))
	for i, a := range grace {
		got[i] = a.Title
	}
	want := []string{shelllocale.T("launcher-mail-compose"), shelllocale.T("launcher-action-show-mail-from"), personcard.OpenWords(), shelllocale.T("launcher-action-copy-address"), shelllocale.T("launcher-action-copy-phone"), shelllocale.T("launcher-action-copy-link")}
	if !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	runEnding(t, grace[0].Run(context.Background()))
	if calls := f.noted(); !slices.Equal(calls, []string{`compose ["Grace Hopper <grace@navy.example>"] [] tok`}) {
		t.Fatalf("calls %q", calls)
	}
	ada := p.Actions(personEntry(personOf(cardAda)))
	second := actionTitled(t, ada, shelllocale.T("launcher-contact-compose-to", i18n.Str("address", "ada@engine.example")))
	actionTitled(t, ada, shelllocale.T("launcher-contact-copy", i18n.Str("value", "ada@example.net")))
	runEnding(t, second.Run(context.Background()))
	if calls := f.noted(); calls[len(calls)-1] != `compose ["Ada Lovelace <ada@engine.example>"] [] tok` {
		t.Fatalf("calls %q", calls)
	}
	person := p.Actions(personEntry(person{emails: []string{"greta@example.org"}}))
	if slices.Contains(actionTitles(person), personcard.OpenWords()) {
		t.Error("somebody without a card can be opened")
	}
	runEnding(t, person[0].Run(context.Background()))
	if calls := f.noted(); calls[len(calls)-1] != `compose ["greta@example.org"] [] tok` {
		t.Fatalf("an address without a name: %q", calls)
	}
}

func TestAContactGoneFromTheBookSaysSoAndDoesNothing(t *testing.T) {
	f := newFakeMail(t)
	m := mailOf(f, new([]string))
	b := newFakeBook()
	p := contactsOf(b, &m)
	actions := p.Actions(personEntry(personOf(cardGrace)))
	b.mu.Lock()
	b.cards = []contactsapi.Person{cardAda}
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
	p := contactsOf(newFakeBook(), &m)
	push, ok := actionTitled(t, p.Actions(personEntry(personOf(cardGrace))), shelllocale.T("launcher-action-show-mail-from")).Run(context.Background()).(Push)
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
		addr := personOf(cardAda).emails[i%2]
		f.messages[100+i] = mailapi.Summary{ID: 100 + i, Date: 1000 + i, FromAddr: addr, Subject: strconv.FormatInt(i, 10), Flags: []mailapi.Flag{}}
	}
	f.messages[500] = mailapi.Summary{ID: 500, Date: 9000, FromAddr: "alan@example.net", Subject: "Re: ada@example.net", Flags: []mailapi.Flag{}}
	m := mailOf(f, new([]string))
	p := contactsOf(newFakeBook(), &m)
	push, ok := actionTitled(t, p.Actions(personEntry(personOf(cardAda))), shelllocale.T("launcher-action-show-mail-from")).Run(context.Background()).(Push)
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
	d := Deps{Getenv: func(string) string { return "" }, Contacts: &People{Book: newFakeBook(), After: Wait}}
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
