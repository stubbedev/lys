package search

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/service/contacts"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
)

// ContactBook is the address book as the launcher reads it
// (contacts.Book).
type ContactBook interface {
	Contacts(ctx context.Context) ([]contacts.Contact, error)
	Holds(c contacts.Contact) (bool, error)
}

// people are the Contacts section's rows and their actions: the address
// book's people and, with mail, those lys-mail knows that no card
// holds.
type people struct {
	book ContactBook
	// mail is lys-mail and lys-mail-client; nil offers neither writing
	// to a person nor their mail.
	mail *Mail
	env  Env

	// loaded closes once the book was first read, carded then holding
	// every address a card lists, lower-cased.
	loaded chan struct{}
	once   sync.Once
	mu     sync.Mutex
	carded map[string]bool
}

// NewContacts is the root's Contacts section: the people of book and,
// with m, those lys-mail knows; env opens their messages' attachments.
func NewContacts(book ContactBook, m *Mail, env Env) []Provider {
	p := &people{book: book, mail: m, env: env, loaded: make(chan struct{})}
	if m == nil {
		return []Provider{Contacts{p}}
	}
	return []Provider{Contacts{p}, MailPeople{p}}
}

// Contacts is the address book's people.
type Contacts struct{ *people }

// Spec implements Provider.
func (Contacts) Spec() Spec { return Spec{Section: SectionContacts, MinQuery: 2} }

// Load implements Loader: every card of the book. A source that cannot
// be read leaves its cards out, and is logged.
func (p Contacts) Load(ctx context.Context, publish func([]Entry)) {
	list, err := p.book.Contacts(ctx)
	if err != nil && ctx.Err() == nil {
		log.Printf("launcher: contacts: %v", err)
	}
	carded := make(map[string]bool, len(list))
	entries := make([]Entry, len(list))
	for i, c := range list {
		for _, addr := range c.Emails {
			carded[strings.ToLower(addr)] = true
		}
		entries[i] = contactEntry(c)
	}
	p.mu.Lock()
	p.carded = carded
	p.mu.Unlock()
	p.once.Do(func() { close(p.loaded) })
	publish(entries)
}

// MailPeople is the people lys-mail knows that no card holds: once the
// query stands still and the book was read, the addresses lys-mail
// holds that the query begins, those written to most first, after the
// cards the query finds.
type MailPeople struct{ *people }

// Spec implements Provider.
func (MailPeople) Spec() Spec {
	return Spec{Section: SectionContacts, MinQuery: 2, Weight: -queriedScore}
}

// Query implements Querier.
func (p MailPeople) Query(ctx context.Context, query string, publish func([]Entry)) {
	m := p.mail
	if !m.After(ctx, m.Settle) {
		return
	}
	found, err := call(ctx, func(ctx context.Context) ([]mailapi.Address, error) {
		return m.Store.Addresses(ctx, strings.TrimSpace(query), recipientRows)
	})
	if err != nil {
		logMail(ctx, err)
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-p.loaded:
	}
	p.mu.Lock()
	carded := p.carded
	p.mu.Unlock()
	entries := make([]Entry, 0, len(found))
	for _, a := range found {
		if !carded[strings.ToLower(a.Addr)] {
			entries = append(entries, contactEntry(contacts.Contact{Name: cmp.Or(a.Name, a.Addr), Emails: []string{a.Addr}}))
		}
	}
	publish(entries)
}

// contactRow is a person row's data.
type contactRow struct{ c contacts.Contact }

// contactEntry is c's row: the name over the first address, phone or
// organisation, found by any of them, with every one in the pane, and
// its first phone number in Large Type.
func contactEntry(c contacts.Contact) Entry {
	key := "contact:" + c.File + "\x00" + c.Name + "\x00" + strings.Join(c.Emails, "\x00")
	subtitle := c.Org
	if len(c.Phones) > 0 {
		subtitle = c.Phones[0]
	}
	if len(c.Emails) > 0 {
		subtitle = c.Emails[0]
	}
	e := Entry{
		ID: key, Learn: key, Title: c.Name, Subtitle: subtitle,
		Keywords: strings.Join(slices.Concat([]string{c.Org}, c.Emails, c.Phones), " "),
		Icon:     iconPerson, Data: contactRow{c: c},
		Preview: launcher.Preview{Facts: contactFacts(c)},
	}
	if len(c.Phones) > 0 {
		e.LargeType = c.Phones[0]
	}
	return e
}

// contactFacts are c's addresses, phone numbers and organisation.
func contactFacts(c contacts.Contact) []launcher.PreviewFact {
	facts := make([]launcher.PreviewFact, 0, len(c.Emails)+len(c.Phones)+1)
	for _, addr := range c.Emails {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-contact-email"), Value: addr})
	}
	for _, phone := range c.Phones {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-contact-phone"), Value: phone})
	}
	if c.Org != "" {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-contact-organization"), Value: c.Org})
	}
	return facts
}

// Actions implements Provider: with mail, writing to each address and
// the person's mail; then copying each address and phone number. Each
// checks the person is still in the book first.
func (p *people) Actions(e Entry) []Action {
	d, ok := e.Data.(contactRow)
	if !ok {
		return nil
	}
	c := d.c
	actions := make([]Action, 0, 2*len(c.Emails)+len(c.Phones)+1)
	if p.mail != nil && len(c.Emails) > 0 {
		for _, addr := range c.Emails {
			title := eachTitle(c.Emails, addr, "launcher-mail-compose", "launcher-contact-compose-to", "address")
			actions = append(actions, composeAction(*p.mail, title, mail.NewMessage{To: []string{recipient(c, addr)}}))
		}
		actions = append(actions, p.mailFrom(c))
	}
	for _, addr := range c.Emails {
		actions = append(actions, copyAction(eachTitle(c.Emails, addr, "launcher-action-copy-address", "launcher-contact-copy", "value"), addr))
	}
	for _, phone := range c.Phones {
		actions = append(actions, copyAction(eachTitle(c.Phones, phone, "launcher-action-copy-phone", "launcher-contact-copy", "value"), phone))
	}
	for i := range actions {
		actions[i] = p.held(c, actions[i])
	}
	return actions
}

// eachTitle is the title of an action on v, one of values: the action's
// own while it is the only one, naming v among several.
func eachTitle(values []string, v, one, several, arg string) string {
	if len(values) == 1 {
		return shelllocale.T(one)
	}
	return shelllocale.T(several, i18n.Str(arg, v))
}

// recipient is addr as lys-mail-client takes it, under c's name unless
// the name is the address.
func recipient(c contacts.Contact, addr string) string {
	name := c.Name
	if strings.EqualFold(name, addr) {
		name = ""
	}
	return mailto.Format([]mailapi.Address{{Name: name, Addr: addr}})
}

// held is a, run only while c is still in the book: a person gone says
// so and leaves the panel open.
func (p *people) held(c contacts.Contact, a Action) Action {
	run := a.Run
	a.Run = func(ctx context.Context) Outcome {
		ok, err := p.book.Holds(c)
		if err != nil {
			return failed(a.Title, err)
		}
		if !ok {
			return Failed{Summary: shelllocale.T("launcher-contact-gone"), Err: errContactGone}
		}
		return run(ctx)
	}
	return a
}

// errContactGone is a person no longer in the book.
var errContactGone = errors.New("the contact is no longer in the address book")

// mailFrom is Show Mail From…: a level of the messages lys-mail holds
// from c's addresses, newest first, each with a message's actions.
func (p *people) mailFrom(c contacts.Contact) Action {
	return Action{Title: shelllocale.T("launcher-action-show-mail-from"), Icon: symbolic.Mail, Run: func(context.Context) Outcome {
		return Push{Level: &Level{
			Title: shelllocale.T("launcher-contact-mail-title", i18n.Str("name", c.Name)), Placeholder: shelllocale.T("launcher-placeholder-filter"),
			Providers: []Provider{senderMail{messages: &messages{m: *p.mail, env: p.env}, from: c.Emails}},
		}}
	}}
}

// senderMail is the messages lys-mail holds from the addresses from.
type senderMail struct {
	*messages
	from []string
}

func (senderMail) Spec() Spec { return Spec{Section: SectionNone} }

// Load implements Loader: the newest messages each address sent, as
// lys-mail lists them by sender, together newest first and at most
// mailRows of them. An address whose listing fails leaves its messages
// out, and is logged.
func (s senderMail) Load(ctx context.Context, publish func([]Entry)) {
	var found []mailapi.Summary
	for _, addr := range s.from {
		list, err := call(ctx, func(ctx context.Context) ([]mailapi.Summary, error) { return s.m.Store.From(ctx, addr, mailRows) })
		if err != nil {
			logMail(ctx, err)
			continue
		}
		found = append(found, list...)
	}
	slices.SortStableFunc(found, func(x, y mailapi.Summary) int {
		return cmp.Or(cmp.Compare(y.Date, x.Date), cmp.Compare(y.ID, x.ID))
	})
	found = slices.CompactFunc(found, func(x, y mailapi.Summary) bool { return x.ID == y.ID })
	s.publish(ctx, found[:min(len(found), mailRows)], nil, publish)
}
