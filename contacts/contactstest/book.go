package contactstest

import (
	"context"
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
	err  error
}

// NewBook has who of name and address each, in the order they are offered in.
func NewBook(who ...contactsapi.Mailbox) *Book {
	b := &Book{}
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

// ByAddress are the people of addresses.
func (b *Book) ByAddress(_ context.Context, addresses []string) ([]contactsapi.Known, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []contactsapi.Known
	for _, r := range b.held {
		if r.Group == "" && slices.Contains(addresses, r.To[0].Address) {
			out = append(out, contactsapi.Known{Address: r.To[0].Address, Summary: contactsapi.Summary{ID: r.ID, Name: r.Name, Email: r.To[0].Address}})
		}
	}
	return out, b.err
}
