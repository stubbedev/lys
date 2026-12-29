package store

import (
	"fmt"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
)

// GroupKey is what a group is: a card that lists its members, or a category of an
// address book.
type GroupKey struct {
	Card     contactsapi.CardID
	Book     contactsapi.BookID
	Category string
}

const (
	cardGroup     = "group/"
	categoryGroup = "category/"
)

// ID is what clients call the group by.
func (g GroupKey) ID() contactsapi.GroupID {
	if g.Card != "" {
		return contactsapi.GroupID(cardGroup + string(g.Card))
	}
	return contactsapi.GroupID(categoryGroup + string(g.Book) + "/" + g.Category)
}

// ParseGroup is the group that id names.
func ParseGroup(id contactsapi.GroupID) (GroupKey, error) {
	if card, ok := strings.CutPrefix(string(id), cardGroup); ok && card != "" {
		return GroupKey{Card: contactsapi.CardID(card)}, nil
	}
	if rest, ok := strings.CutPrefix(string(id), categoryGroup); ok {
		if book, name, ok := strings.Cut(rest, "/"); ok && book != "" && name != "" {
			return GroupKey{Book: contactsapi.BookID(book), Category: name}, nil
		}
	}
	return GroupKey{}, fmt.Errorf("%w: %q", ErrNoGroup, id)
}
