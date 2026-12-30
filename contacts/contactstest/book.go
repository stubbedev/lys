package contactstest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/contacts/contactsapi"
)

// Book is a few contacts for the tests of a window that names people and offers
// whom to write to.
type Book struct {
	mu   sync.Mutex
	held []contactsapi.Recipient
	// sorts are what some are listed by, by their names.
	sorts map[string]string
	err   error
}

// NewBook has who of name and address each, in the order they are offered in.
func NewBook(who ...contactsapi.Mailbox) *Book {
	b := &Book{sorts: map[string]string{}}
	for _, m := range who {
		b.held = append(b.held, contactsapi.Recipient{Name: m.Name, ID: contactsapi.CardID(m.Address), To: []contactsapi.Mailbox{m}})
	}
	return b
}

// Hold has the book be of held, or fail with err.
func (b *Book) Hold(held []contactsapi.Recipient, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held, b.err = held, err
}

// List has whoever is called name be listed by sort.
func (b *Book) List(name, sort string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sorts[name] = sort
}

// Recipients are those whose name or address words begin.
func (b *Book) Recipients(_ context.Context, words string, limit uint32) ([]contactsapi.Recipient, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []contactsapi.Recipient
	for _, r := range b.held {
		begins := func(s string) bool { return strings.HasPrefix(strings.ToLower(s), strings.ToLower(words)) }
		if len(out) < int(limit) && (begins(r.Name) || begins(r.To[0].Address)) {
			out = append(out, r)
		}
	}
	return out, b.err
}

// Picture implements faces.Pictures: nobody has one.
func (b *Book) Picture(context.Context, contactsapi.CardID, uint32) ([]byte, error) {
	return nil, contactsapi.ErrNoPicture
}

// ByAddress are the people of addresses.
func (b *Book) ByAddress(_ context.Context, addresses []string) ([]contactsapi.Known, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []contactsapi.Known
	for _, r := range b.held {
		if r.Group == "" && slices.Contains(addresses, r.To[0].Address) {
			out = append(out, contactsapi.Known{Address: r.To[0].Address, Summary: b.summary(r)})
		}
	}
	return out, b.err
}

// Persons are the people of ids.
func (b *Book) Persons(_ context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []contactsapi.Person
	for _, id := range ids {
		if at := slices.IndexFunc(b.held, func(r contactsapi.Recipient) bool { return r.Group == "" && r.ID == id }); at >= 0 {
			out = append(out, contactsapi.Person{Summary: b.summary(b.held[at])})
		}
	}
	return out, b.err
}

func (b *Book) summary(of contactsapi.Recipient) contactsapi.Summary {
	return contactsapi.Summary{ID: of.ID, Name: of.Name, Sort: b.sorts[of.Name], Email: of.To[0].Address}
}

// Desk is a Contacts window, without one, that notes what it is asked to show.
type Desk struct {
	mu    sync.Mutex
	asked []string
	err   error
}

// Fail has the window not answer but with err.
func (d *Desk) Fail(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.err = err
}

// Asked is what the window was asked to show so far.
func (d *Desk) Asked() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.asked)
}

func (d *Desk) note(what string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, what)
	return d.err
}

// Open implements personcard.Window.
func (d *Desk) Open(_ context.Context, id contactsapi.CardID, _ string) error {
	return d.note(fmt.Sprintf("open %s", id))
}

// New implements personcard.Window.
func (d *Desk) New(_ context.Context, who contactsapi.Mailbox, _ string) error {
	return d.note(fmt.Sprintf("new %s %s", who.Name, who.Address))
}
