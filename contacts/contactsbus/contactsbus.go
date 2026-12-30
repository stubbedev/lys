// Package contactsbus serves the contacts on the session bus as
// dev.stubbe.lys.Contacts1.
package contactsbus

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Serve answers for s until release, or fails with dbusx.ErrNameTaken where
// another does.
func Serve(conn *dbus.Conn, s *service.Service) (release func(), err error) {
	at := contactsapi.ServiceAddress
	release, err = dbusx.Serve(conn, dbusx.Service{Name: at.Name, Path: at.Path, Interface: at.Interface, Methods: methods{s}, Signals: contactsapi.Signals()})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", at.Name, err)
	}
	return release, nil
}

// Signals tells the bus of what changes. One that could not be sent is told to
// Failed. It implements service.Signals.
type Signals struct {
	Conn   *dbus.Conn
	Failed func(error)
}

// People implements service.Signals.
func (s Signals) People(books []contactsapi.BookID) {
	if err := contactsapi.PeopleChanged.Emit(s.Conn, contactsapi.ServiceAddress.Path, contactsapi.PeopleEvent{Books: books}); err != nil {
		s.Failed(err)
	}
}

// Books implements service.Signals.
func (s Signals) Books(all []contactsapi.Book) {
	if err := contactsapi.BooksChanged.Emit(s.Conn, contactsapi.ServiceAddress.Path, contactsapi.BooksEvent{Books: all}); err != nil {
		s.Failed(err)
	}
}

type methods struct{ s *service.Service }

// on answers what is asked of one thing.
func on[A, T any](a A, do func(context.Context, A) (T, error)) (T, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (T, error) { return do(ctx, a) })
}

// onBoth answers what is asked of two.
func onBoth[A, B, T any](a A, b B, do func(context.Context, A, B) (T, error)) (T, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (T, error) { return do(ctx, a, b) })
}

func (m methods) Undo(t contactsapi.Token) (contactsapi.Token, *dbus.Error) { return on(t, m.s.Undo) }

func (m methods) Books() ([]contactsapi.Book, *dbus.Error) { return dbusx.Answer(m.s.Books) }

func (m methods) AddBook(n contactsapi.NewBook) (contactsapi.AddedBook, *dbus.Error) {
	return on(n, m.s.AddBook)
}

func (m methods) RenameBook(id contactsapi.BookID, name string) (contactsapi.Token, *dbus.Error) {
	return onBoth(id, name, m.s.RenameBook)
}

func (m methods) RemoveBook(id contactsapi.BookID) (contactsapi.Token, *dbus.Error) {
	return on(id, m.s.RemoveBook)
}

func (m methods) SetUsual(id contactsapi.BookID) (contactsapi.Token, *dbus.Error) {
	return on(id, m.s.SetUsual)
}

func (m methods) Sync() *dbus.Error { return dbusx.Obey(m.s.Sync) }

func (m methods) Problems() ([]contactsapi.Problem, *dbus.Error) { return dbusx.Answer(m.s.Problems) }

func (m methods) Settle(id int64) *dbus.Error {
	return dbusx.Obey(func(ctx context.Context) error { return m.s.Settle(ctx, id) })
}

func (m methods) People(f contactsapi.Filter, after contactsapi.Cursor, limit uint32) (contactsapi.Page, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (contactsapi.Page, error) { return m.s.People(ctx, f, after, int(limit)) })
}

func (m methods) Search(words string, limit uint32) ([]contactsapi.Summary, *dbus.Error) {
	return onBoth(words, int(limit), m.s.Search)
}

func (m methods) Find(words string, limit uint32) (contactsapi.Found, *dbus.Error) {
	return onBoth(words, int(limit), m.s.Find)
}

func (m methods) Persons(ids []contactsapi.CardID) ([]contactsapi.Person, *dbus.Error) {
	return on(ids, m.s.Persons)
}

func (m methods) ByAddress(addresses []string) ([]contactsapi.Known, *dbus.Error) {
	return on(addresses, m.s.ByAddress)
}

func (m methods) Picture(id contactsapi.CardID, side uint32) ([]byte, *dbus.Error) {
	return onBoth(id, int(side), m.s.Picture)
}

func (m methods) Days() ([]contactsapi.Day, *dbus.Error) { return dbusx.Answer(m.s.Days) }

func (m methods) AddContact(to contactsapi.BookID, c contactsapi.Contact) (contactsapi.Changed, *dbus.Error) {
	return onBoth(to, c, m.s.AddContact)
}

func (m methods) ChangeContact(id contactsapi.CardID, from, to contactsapi.Contact) (contactsapi.Changed, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (contactsapi.Changed, error) { return m.s.ChangeContact(ctx, id, from, to) })
}

func (m methods) SetPicture(id contactsapi.CardID, picture []byte) (contactsapi.Changed, *dbus.Error) {
	return onBoth(id, picture, m.s.SetPicture)
}

func (m methods) MoveCard(id contactsapi.CardID, to contactsapi.BookID) (contactsapi.Changed, *dbus.Error) {
	return onBoth(id, to, m.s.MoveCard)
}

func (m methods) DeletePeople(ids []contactsapi.CardID) (contactsapi.Token, *dbus.Error) {
	return on(ids, m.s.DeletePeople)
}

func (m methods) DeleteCard(id contactsapi.CardID) (contactsapi.Token, *dbus.Error) {
	return on(id, m.s.DeleteCard)
}

func (m methods) Duplicates(limit uint32) ([]contactsapi.Pair, *dbus.Error) {
	return on(int(limit), m.s.Duplicates)
}

func (m methods) Join(ids []contactsapi.CardID) (contactsapi.Token, *dbus.Error) {
	return on(ids, m.s.Join)
}

func (m methods) Part(id contactsapi.CardID) (contactsapi.Token, *dbus.Error) {
	return on(id, m.s.Part)
}

func (m methods) KeepApart(a, b contactsapi.CardID) (contactsapi.Token, *dbus.Error) {
	return onBoth(a, b, m.s.KeepApart)
}

func (m methods) Groups() ([]contactsapi.Group, *dbus.Error) { return dbusx.Answer(m.s.Groups) }

func (m methods) Memberships(ids []contactsapi.CardID) ([]contactsapi.Membership, *dbus.Error) {
	return on(ids, m.s.Memberships)
}

func (m methods) AddGroup(in contactsapi.BookID, name string, ids []contactsapi.CardID) (contactsapi.AddedGroup, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (contactsapi.AddedGroup, error) { return m.s.AddGroup(ctx, in, name, ids) })
}

func (m methods) RenameGroup(id contactsapi.GroupID, name string) (contactsapi.AddedGroup, *dbus.Error) {
	return onBoth(id, name, m.s.RenameGroup)
}

func (m methods) DeleteGroup(id contactsapi.GroupID) (contactsapi.Token, *dbus.Error) {
	return on(id, m.s.DeleteGroup)
}

func (m methods) SetMembers(id contactsapi.GroupID, in, out []contactsapi.CardID) (contactsapi.Token, *dbus.Error) {
	return dbusx.Answer(func(ctx context.Context) (contactsapi.Token, error) { return m.s.SetMembers(ctx, id, in, out) })
}

func (m methods) Recipients(words string, limit uint32) ([]contactsapi.Recipient, *dbus.Error) {
	return onBoth(words, int(limit), m.s.Recipients)
}

func (m methods) Meet(met []contactsapi.Met) *dbus.Error {
	return dbusx.Obey(func(ctx context.Context) error { return m.s.Meet(ctx, met) })
}

func (m methods) ForgetAddress(address string) (contactsapi.Token, *dbus.Error) {
	return on(address, m.s.ForgetAddress)
}

func (m methods) Import(to contactsapi.BookID, file []byte) (contactsapi.Imported, *dbus.Error) {
	return onBoth(to, file, m.s.Import)
}

func (m methods) Export(ids []contactsapi.CardID) ([]byte, *dbus.Error) { return on(ids, m.s.Export) }

func (m methods) ExportBook(id contactsapi.BookID) ([]byte, *dbus.Error) {
	return on(id, m.s.ExportBook)
}

func (m methods) Read(file []byte) ([]contactsapi.Contact, *dbus.Error) {
	out, err := m.s.Read(file)
	return out, dbusx.Refuse(err)
}
