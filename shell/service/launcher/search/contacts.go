package search

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
)

// ContactBook is lys-contacts as the launcher asks it (contactsapi.Client).
type ContactBook interface {
	Search(ctx context.Context, words string, limit uint32) ([]contactsapi.Summary, error)
	Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error)
	Recipients(ctx context.Context, words string, limit uint32) ([]contactsapi.Recipient, error)
}

// People is what the rows of people draw on.
type People struct {
	Book    ContactBook
	Windows PersonWindows
	// Settle is how long a query stands still before lys-contacts is asked,
	// and After waits that long or until ctx ends, reporting whether it passed.
	Settle time.Duration
	After  func(ctx context.Context, d time.Duration) bool
}

// PersonWindows shows a person in Contacts.
type PersonWindows interface {
	ShowPerson(ctx context.Context, id contactsapi.CardID) error
}

// Contacts is the root's section of people: those lys-contacts finds, and after
// them those mail was with that have no card.
type Contacts struct {
	People
	// mail is lys-mail and lys-mail-client; nil offers neither writing
	// to a person nor their mail.
	mail *Mail
	env  Env
}

// NewContacts is the Contacts section of p; env opens the attachments of the
// messages of m.
func NewContacts(p People, m *Mail, env Env) Contacts { return Contacts{People: p, mail: m, env: env} }

// Spec implements Provider.
func (Contacts) Spec() Spec { return Spec{Section: SectionContacts, MinQuery: 2} }

// Query implements Querier.
func (p Contacts) Query(ctx context.Context, query string, publish func([]Entry)) {
	if !p.After(ctx, p.Settle) {
		return
	}
	words := strings.TrimSpace(query)
	carded, err := call(ctx, func(ctx context.Context) ([]contactsapi.Person, error) {
		found, err := p.Book.Search(ctx, words, peopleRows)
		if err != nil || len(found) == 0 {
			return nil, err
		}
		ids := make([]contactsapi.CardID, len(found))
		for i, one := range found {
			ids[i] = one.ID
		}
		return p.Book.Persons(ctx, ids)
	})
	if err != nil {
		logContacts(ctx, err)
		return
	}
	written, err := call(ctx, func(ctx context.Context) ([]contactsapi.Recipient, error) {
		return p.Book.Recipients(ctx, words, recipientRows)
	})
	if err != nil {
		logContacts(ctx, err)
	}
	entries := make([]Entry, 0, len(carded)+len(written))
	for _, one := range carded {
		entries = append(entries, personEntry(personOf(one)))
	}
	for _, r := range written {
		if r.ID == "" && r.Group == "" {
			entries = append(entries, personEntry(person{name: r.Name, emails: []string{r.To[0].Address}}))
		}
	}
	publish(entries)
}

// logContacts logs a failure of lys-contacts': not that it is away, nor a call
// the session overtook.
func logContacts(ctx context.Context, err error) {
	if !errors.Is(err, dbusx.ErrNotRunning) && ctx.Err() == nil {
		log.Printf("launcher: contacts: %v", err)
	}
}

// person is somebody a row is of: id is "" for one without a card.
type person struct {
	id             contactsapi.CardID
	name, org      string
	emails, phones []string
}

// personOf is who all the cards of p say p is.
func personOf(p contactsapi.Person) person {
	one := person{id: p.ID, name: p.Name, org: p.Organization}
	add := func(to []string, fields []contactsapi.Field) []string {
		for _, f := range fields {
			if !slices.ContainsFunc(to, func(have string) bool { return strings.EqualFold(have, f.Value) }) {
				to = append(to, f.Value)
			}
		}
		return to
	}
	for _, card := range p.Cards {
		one.emails = add(one.emails, card.Contact.Emails)
		one.phones = add(one.phones, card.Contact.Phones)
	}
	return one
}

// personEntry is c's row: the name over the first address, phone or
// organisation, with every one in the pane, and its first phone number in
// Large Type.
func personEntry(c person) Entry {
	key := "contact:" + string(c.id)
	if c.id == "" {
		key += c.emails[0]
	}
	who := launcher.PreviewPerson{Contact: c.id}
	subtitle := c.org
	if len(c.phones) > 0 {
		subtitle = c.phones[0]
	}
	if len(c.emails) > 0 {
		subtitle = c.emails[0]
		who.Mailbox = contactsapi.Mailbox{Name: c.name, Address: c.emails[0]}
	}
	e := Entry{
		ID: key, Learn: key, Title: cmp.Or(c.name, subtitle), Subtitle: subtitle,
		Icon: iconPerson, Data: c, Preview: launcher.Preview{Facts: personFacts(c), Person: &who},
	}
	if len(c.phones) > 0 {
		e.LargeType = c.phones[0]
	}
	return e
}

// personFacts are c's addresses, phone numbers and organisation.
func personFacts(c person) []launcher.PreviewFact {
	facts := make([]launcher.PreviewFact, 0, len(c.emails)+len(c.phones)+1)
	for _, addr := range c.emails {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-contact-email"), Value: addr})
	}
	for _, phone := range c.phones {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-contact-phone"), Value: phone})
	}
	if c.org != "" {
		facts = append(facts, launcher.PreviewFact{Label: shelllocale.T("launcher-contact-organization"), Value: c.org})
	}
	return facts
}

// Actions implements Provider: with mail, writing to each address and
// the person's mail; then opening one with a card in Contacts, and copying each
// address and phone number and the link to them. Each checks the person is still in the book first.
func (p Contacts) Actions(e Entry) []Action {
	c, ok := e.Data.(person)
	if !ok {
		return nil
	}
	actions := make([]Action, 0, 2*len(c.emails)+len(c.phones)+3)
	if p.mail != nil && len(c.emails) > 0 {
		for _, addr := range c.emails {
			title := eachTitle(c.emails, addr, "launcher-mail-compose", "launcher-contact-compose-to", "address")
			actions = append(actions, composeAction(*p.mail, title, mail.NewMessage{To: []string{recipient(c, addr)}}))
		}
		actions = append(actions, p.mailFrom(c))
	}
	if c.id != "" {
		actions = append(actions, Action{Title: personcard.OpenWords(), Icon: symbolic.User, Run: func(ctx context.Context) Outcome {
			if err := p.Windows.ShowPerson(ctx, c.id); err != nil {
				return failed(c.name, err)
			}
			return Close{}
		}})
	}
	for _, addr := range c.emails {
		actions = append(actions, copyAction(eachTitle(c.emails, addr, "launcher-action-copy-address", "launcher-contact-copy", "value"), addr))
	}
	for _, phone := range c.phones {
		actions = append(actions, copyAction(eachTitle(c.phones, phone, "launcher-action-copy-phone", "launcher-contact-copy", "value"), phone))
	}
	if c.id != "" {
		actions = append(actions, linkAction(link.Address{Kind: link.Contact, ID: string(c.id)}))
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
func recipient(c person, addr string) string {
	name := c.name
	if strings.EqualFold(name, addr) {
		name = ""
	}
	return mailto.Format([]mailapi.Address{{Name: name, Addr: addr}})
}

// held is a, run only while there still is a card of c: a person gone says so
// and leaves the panel open. One without a card always is there.
func (p Contacts) held(c person, a Action) Action {
	if c.id == "" {
		return a
	}
	run := a.Run
	a.Run = func(ctx context.Context) Outcome {
		found, err := call(ctx, func(ctx context.Context) ([]contactsapi.Person, error) {
			return p.Book.Persons(ctx, []contactsapi.CardID{c.id})
		})
		if err != nil {
			return failed(a.Title, err)
		}
		if len(found) == 0 {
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
func (p Contacts) mailFrom(c person) Action {
	return Action{Title: shelllocale.T("launcher-action-show-mail-from"), Icon: symbolic.Mail, Run: func(context.Context) Outcome {
		return Push{Level: &Level{
			Title: shelllocale.T("launcher-contact-mail-title", i18n.Str("name", c.name)), Placeholder: shelllocale.T("launcher-placeholder-filter"),
			Providers: []Provider{senderMail{messages: &messages{m: *p.mail, env: p.env}, from: c.emails}},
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
