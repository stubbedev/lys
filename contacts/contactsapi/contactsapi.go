// Package contactsapi is dev.stubbe.lys.Contacts1, the people the user knows as
// lys-contacts serves them, and the client every program that shows, names or
// writes to one asks through.
package contactsapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync/standing"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	Program = "lys-contacts"

	Interface = "dev.stubbe.lys.Contacts1"
)

var ServiceAddress = dbusx.Address{Name: Interface, Path: shellbus.ContactsPath, Interface: Interface, Activatable: true}

const errorPrefix = Interface + ".Error."

var (
	ErrNoSuchBook   = dbusx.NewNamedError(errorPrefix+"NoSuchBook", "no such address book")
	ErrNoSuchPerson = dbusx.NewNamedError(errorPrefix+"NoSuchPerson", "no such person")
	ErrNoSuchGroup  = dbusx.NewNamedError(errorPrefix+"NoSuchGroup", "no such group")
	// ErrReadOnly is a change of an address book that only shows what another
	// has.
	ErrReadOnly = dbusx.NewNamedError(errorPrefix+"ReadOnly", "the address book cannot be changed")
	// ErrChanged is an undoing of what has been changed again since.
	ErrChanged = dbusx.NewNamedError(errorPrefix+"Changed", "it has been changed since")
	// ErrNoUndo is a Token that undoes nothing any more.
	ErrNoUndo = dbusx.NewNamedError(errorPrefix+"NoUndo", "nothing to undo")
	// ErrNoContact is a file that holds no contact.
	ErrNoContact = dbusx.NewNamedError(errorPrefix+"NoContact", "no contact in it")
	// ErrNoPicture is a person of whom there is none, or none yet.
	ErrNoPicture = dbusx.NewNamedError(errorPrefix+"NoPicture", "no picture")
	// ErrNoName is a contact with nothing to call it by.
	ErrNoName = dbusx.NewNamedError(errorPrefix+"NoName", "a contact needs a name, an address or an organisation")
)

// Token undoes one change, once.
type Token = standing.Token

// Client asks lys-contacts, which the first call starts.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

func NewClient(conn *dbus.Conn) Client {
	return Client{conn: conn, remote: dbusx.NewRemote(conn, ServiceAddress)}
}

func ask[T any](ctx context.Context, c Client, what, method string, args ...any) (T, error) {
	out, err := dbusx.Ask[T](ctx, c.remote, method, args...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

func (c Client) tell(ctx context.Context, what, method string, args ...any) error {
	if err := c.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// Undo undoes the change of t.
func (c Client) Undo(ctx context.Context, t Token) (Token, error) {
	return ask[Token](ctx, c, "undo a change", "Undo", t)
}

// PeopleEvent says that people, groups or their pictures are others.
type PeopleEvent struct {
	Books []BookID `dbus:"books"`
}

// BooksEvent is every address book, once one is added, removed or stands
// otherwise.
type BooksEvent struct {
	Books []Book `dbus:"books"`
}

var (
	PeopleChanged = dbusx.NewSignal[PeopleEvent](Interface, "PeopleChanged")
	BooksChanged  = dbusx.NewSignal[BooksEvent](Interface, "BooksChanged")
)

// Signals are what lys-contacts emits.
func Signals() []dbusx.SignalDecl { return []dbusx.SignalDecl{PeopleChanged, BooksChanged} }

// Changes ticks after every change of a person or an address book, and once
// lys-contacts was started again, until ctx or stop ends it.
func (c Client) Changes(ctx context.Context) (<-chan struct{}, func() error, error) {
	return dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), "the contacts", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(PeopleChanged, ServiceAddress.Path, func(PeopleEvent, dbus.Sequence) error { tick(); return nil }),
			dbusx.On(BooksChanged, ServiceAddress.Path, func(BooksEvent, dbus.Sequence) error { tick(); return nil }),
			dbusx.OnOwnerChange(ServiceAddress.Name, func(_, owner string, _ dbus.Sequence) error {
				if owner != "" {
					tick()
				}
				return nil
			}),
		}
	})
}
