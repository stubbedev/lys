package contact

import (
	"context"
	"iter"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// people is what the operations need of the contacts; a contactsapi.Client has
// it.
type people interface {
	Changes(ctx context.Context) (<-chan struct{}, func() error, error)
	Books(ctx context.Context) ([]contactsapi.Book, error)
	Sync(ctx context.Context) error
	AllPeople(ctx context.Context, f contactsapi.Filter) ([]contactsapi.Summary, error)
	Search(ctx context.Context, words string, limit uint32) ([]contactsapi.Summary, error)
	Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error)
	Days(ctx context.Context) ([]contactsapi.Day, error)
	AddContact(ctx context.Context, to contactsapi.BookID, contact contactsapi.Contact) (contactsapi.Changed, error)
	ChangeContact(ctx context.Context, id contactsapi.CardID, from, to contactsapi.Contact) (contactsapi.Changed, error)
	MoveCard(ctx context.Context, id contactsapi.CardID, to contactsapi.BookID) (contactsapi.Changed, error)
	DeletePeople(ctx context.Context, ids []contactsapi.CardID) (contactsapi.Token, error)
	Import(ctx context.Context, to contactsapi.BookID, file []byte) (contactsapi.Imported, error)
	Export(ctx context.Context, ids []contactsapi.CardID) ([]byte, error)
	Undo(ctx context.Context, t contactsapi.Token) (contactsapi.Token, error)
}

func onContacts1(c *dial.Connections) op.Service[people] {
	is := dial.Identity{Name: locale.Key("contact-service"), Provider: contactsapi.Program}
	return dial.Session(c, is, func(conn *dbus.Conn) people { return contactsapi.NewClient(conn) })
}

// limited is the contacts that are within the limits: without the address books
// past them, and without the people who have a card in one of those.
type limited struct {
	people

	limits op.Limits
}

func (l limited) Books(ctx context.Context) ([]contactsapi.Book, error) {
	all, err := l.people.Books(ctx)
	return slices.DeleteFunc(all, func(b contactsapi.Book) bool {
		return b.Account != "" && !l.limits(op.Account, b.Account) || b.Kind == contactsapi.Folder && !l.limits(op.Path, b.Place)
	}), err
}

func (l limited) Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error) {
	left, err := l.Books(ctx)
	if err != nil {
		return nil, err
	}
	all, err := l.people.Persons(ctx, ids)
	return slices.DeleteFunc(all, func(p contactsapi.Person) bool {
		return slices.ContainsFunc(p.Cards, func(c contactsapi.Card) bool {
			return !slices.ContainsFunc(left, func(b contactsapi.Book) bool { return b.ID == c.Book })
		})
	}), err
}

// follow is the contacts, now and whenever they are others, until ctx ends.
func follow(ctx context.Context, p people) iter.Seq2[[]Contact, error] {
	return distinct.Read(ctx, p.Changes, func(ctx context.Context) ([]Contact, error) { return everybody(ctx, p) })
}
