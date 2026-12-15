// Package contacts is the user's address book for the shell: the people
// of vCard files in a folder and of a CardDAV address book, read-only,
// merged into one list the launcher searches and new-mail notifications
// name senders by.
package contacts

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Contact is one person or organisation: the name shown, the
// organisation, the email addresses and phone numbers in the order
// their card lists them, and File, the vCard file it was read from, ""
// for one from an address book on the network.
type Contact struct {
	Name   string
	Org    string
	Emails []string
	Phones []string
	File   string
}

// Source is somewhere contacts are read from.
type Source interface {
	Contacts(ctx context.Context) ([]Contact, error)
}

// Book merges its sources into one list.
type Book struct {
	sources []Source
	folder  *Folder
}

// NewBook reads folder, nil for none, and the other sources.
func NewBook(folder *Folder, others ...Source) *Book {
	b := &Book{folder: folder, sources: others}
	if folder != nil {
		b.sources = append([]Source{folder}, others...)
	}
	return b
}

// Empty reports a book with nothing to read.
func (b *Book) Empty() bool { return len(b.sources) == 0 }

// Contacts is every source's contacts, by name. A source that fails
// leaves its contacts out, and its error is returned with the rest.
func (b *Book) Contacts(ctx context.Context) ([]Contact, error) {
	var out []Contact
	var errs []error
	for _, s := range b.sources {
		list, err := s.Contacts(ctx)
		if err != nil {
			errs = append(errs, err)
		}
		out = append(out, list...)
	}
	slices.SortStableFunc(out, func(x, y Contact) int {
		return cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out, errors.Join(errs...)
}

// NameOf is the name of the contact holding addr, ignoring case; false
// for none.
func (b *Book) NameOf(ctx context.Context, addr string) (string, bool, error) {
	list, err := b.Contacts(ctx)
	for _, c := range list {
		if slices.ContainsFunc(c.Emails, func(e string) bool { return strings.EqualFold(e, addr) }) {
			return c.Name, true, err
		}
	}
	return "", false, err
}

// Holds reports c still in the book: a contact read from a file still
// in that file. A contact from the network is taken as held.
func (b *Book) Holds(c Contact) (bool, error) {
	if c.File == "" || b.folder == nil {
		return true, nil
	}
	return b.folder.holds(c)
}

// Cached is a source read again only once its last reading, or its
// last failure, is older than TTL, and never twice at once. A failure
// is returned by the reading that failed alone: until the next, the
// contacts last read stand in.
type Cached struct {
	Source Source
	TTL    time.Duration
	Now    func() time.Time

	mu   sync.Mutex
	at   time.Time
	kept []Contact
	read bool
}

// Contacts implements Source.
func (c *Cached) Contacts(ctx context.Context) ([]Contact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.read && c.Now().Sub(c.at) < c.TTL {
		return c.kept, nil
	}
	list, err := c.Source.Contacts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			c.at, c.read = c.Now(), true
		}
		return c.kept, fmt.Errorf("read the contacts again: %w", err)
	}
	c.kept, c.at, c.read = list, c.Now(), true
	return list, nil
}
