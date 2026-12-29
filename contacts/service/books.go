package service

import (
	"context"
	"errors"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/itemsync/vdir"
)

// Books are all address books.
func (s *Service) Books(ctx context.Context) ([]contactsapi.Book, error) {
	all, err := s.store.Books(ctx)
	if err != nil {
		return nil, err
	}
	usual := usualOf(all)
	out := make([]contactsapi.Book, len(all))
	for i, b := range all {
		out[i] = contactsapi.Book{ID: b.ID, Kind: b.Kind, Name: b.Name, Account: b.Account, ReadOnly: b.ReadOnly, Usual: b.ID == usual}
		if b.Kind == contactsapi.Folder {
			out[i].Place = b.Place
		}
		if at, ok := s.keeper.Standing(b.ID); ok {
			out[i].State, out[i].Error, out[i].Waiting = at.State, at.Failure, at.Waiting
		}
	}
	return out, nil
}

// usualOf is the address book new contacts go to: that chosen, or else the first
// that can be changed.
func usualOf(all []store.Book) contactsapi.BookID {
	at := slices.IndexFunc(all, func(b store.Book) bool { return b.Usual && !b.ReadOnly })
	if at < 0 {
		at = slices.IndexFunc(all, func(b store.Book) bool { return !b.ReadOnly })
	}
	if at < 0 {
		return ""
	}
	return all[at].ID
}

// book is the address book of an ID.
func (s *Service) book(ctx context.Context, id contactsapi.BookID) (store.Book, []store.Book, error) {
	all, err := s.store.Books(ctx)
	if err != nil {
		return store.Book{}, nil, err
	}
	at := slices.IndexFunc(all, func(b store.Book) bool { return b.ID == id })
	if at < 0 {
		return store.Book{}, nil, contactsapi.ErrNoSuchBook.Errorf("no such address book: %q", id)
	}
	return all[at], all, nil
}

// target is the address book that something new goes to: that of an ID, or the
// usual one for "".
func (s *Service) target(ctx context.Context, id contactsapi.BookID) (store.Book, error) {
	if id == "" {
		all, err := s.store.Books(ctx)
		if err != nil {
			return store.Book{}, err
		}
		id = usualOf(all)
	}
	b, _, err := s.book(ctx, id)
	if err == nil && b.ReadOnly {
		err = readOnly(b.Name)
	}
	return b, err
}

func readOnly(name string) error {
	return contactsapi.ErrReadOnly.Errorf("%s cannot be changed", name)
}

// AddBook adds an address book and syncs it.
func (s *Service) AddBook(ctx context.Context, n contactsapi.NewBook) (contactsapi.AddedBook, error) {
	var out contactsapi.AddedBook
	var err error
	out.Undo, err = s.changing(ctx, func() (undo, error) {
		b, err := s.newBook(ctx, n)
		if err != nil {
			return nil, err
		}
		out.ID = b.ID
		return func(ctx context.Context) (undo, error) { return s.remove(ctx, b) }, s.add(ctx, b)
	})
	return out, err
}

func (s *Service) newBook(ctx context.Context, n contactsapi.NewBook) (store.Book, error) {
	b := store.Book{ID: contactsapi.BookID(s.cfg.NewID()), Kind: n.Kind, Name: n.Name}
	switch n.Kind {
	case contactsapi.Local:
	case contactsapi.Folder:
		all, err := s.store.Books(ctx)
		if err != nil {
			return store.Book{}, err
		}
		if slices.ContainsFunc(all, func(k store.Book) bool { return k.Kind == contactsapi.Folder && k.Place == n.Place }) {
			return store.Book{}, dbusx.ErrInvalidArgs.Errorf("the address book at %s is there already", n.Place)
		}
		f := vdir.New(n.Place, files())
		if _, err := f.Changes(ctx, ""); err != nil {
			return store.Book{}, dbusx.ErrInvalidArgs.Errorf("%v", err)
		}
		b.Place = n.Place
		if b.Name == "" {
			if b.Name, _, err = f.Said(); err != nil {
				return store.Book{}, err
			}
		}
	default:
		return store.Book{}, dbusx.ErrInvalidArgs.Errorf("an address book of the kind %q cannot be added", n.Kind)
	}
	return b, checkName(b.Name)
}

func checkName(name string) error {
	if name == "" {
		return dbusx.ErrInvalidArgs.Errorf("an address book needs a name")
	}
	return nil
}

// add keeps and syncs an address book.
func (s *Service) add(ctx context.Context, b store.Book) error {
	if err := s.store.AddBook(ctx, b); err != nil {
		return err
	}
	if err := s.open(ctx, b); err != nil {
		return errors.Join(err, s.store.Forget(ctx, b.ID))
	}
	s.tellBooks()
	return nil
}

// remove hides an address book. It is deleted when the service starts again,
// which nothing can be undone after.
func (s *Service) remove(ctx context.Context, b store.Book) (undo, error) {
	s.keeper.Shut(b.ID)
	if err := s.store.Remove(ctx, b.ID); err != nil {
		return nil, errors.Join(err, s.open(ctx, b))
	}
	s.tellBooks()
	s.tellPeople(b.ID)
	return func(ctx context.Context) (undo, error) { return s.restore(ctx, b) }, nil
}

func (s *Service) restore(ctx context.Context, b store.Book) (undo, error) {
	if err := s.store.Restore(ctx, b.ID); err != nil {
		return nil, err
	}
	if err := s.open(ctx, b); err != nil {
		return nil, err
	}
	s.tellBooks()
	s.tellPeople(b.ID)
	return func(ctx context.Context) (undo, error) { return s.remove(ctx, b) }, nil
}

// RemoveBook takes an address book away. There is always one of lys' own, and
// those of an account stay with it.
func (s *Service) RemoveBook(ctx context.Context, id contactsapi.BookID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		b, all, err := s.book(ctx, id)
		if err != nil {
			return nil, err
		}
		if b.Kind == contactsapi.Online {
			return nil, dbusx.ErrRefused.Errorf("%s is of an account, and stays for as long as that does", b.Name)
		}
		if b.Kind == contactsapi.Local && !slices.ContainsFunc(all, func(k store.Book) bool { return k.Kind == contactsapi.Local && k.ID != id }) {
			return nil, dbusx.ErrRefused.Errorf("%s is the only address book kept on this computer alone, and one stays", b.Name)
		}
		return s.remove(ctx, b)
	})
}

// RenameBook has an address book be called name.
func (s *Service) RenameBook(ctx context.Context, id contactsapi.BookID, name string) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) { return s.rename(ctx, id, name) })
}

func (s *Service) rename(ctx context.Context, id contactsapi.BookID, name string) (undo, error) {
	b, _, err := s.book(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	was := b.Name
	b.Name = name
	if b.Kind == contactsapi.Online {
		server, err := s.server(b.Account)
		if err != nil {
			return nil, err
		}
		if err := server.Rename(ctx, b.Place, name); err != nil {
			return nil, err
		}
	}
	if err := s.store.SetBook(ctx, b); err != nil {
		return nil, err
	}
	s.tellBooks()
	return func(ctx context.Context) (undo, error) { return s.rename(ctx, id, was) }, nil
}

// SetUsual has new contacts go to an address book.
func (s *Service) SetUsual(ctx context.Context, id contactsapi.BookID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		b, all, err := s.book(ctx, id)
		if err != nil {
			return nil, err
		}
		if b.ReadOnly {
			return nil, readOnly(b.Name)
		}
		return s.setUsual(ctx, usualOf(all), id)
	})
}

func (s *Service) setUsual(ctx context.Context, from, to contactsapi.BookID) (undo, error) {
	if err := s.store.SetUsual(ctx, to); err != nil {
		return nil, err
	}
	s.tellBooks()
	return func(ctx context.Context) (undo, error) { return s.setUsual(ctx, to, from) }, nil
}

// Sync looks at every address book now and sends what waits.
func (s *Service) Sync(ctx context.Context) error {
	s.followed.LookAll()
	return s.keeper.Retry(ctx, s.tellBooks)
}

// maxProblems is how many problems are listed.
const maxProblems = 200

// Problems are the changes that did not go as they were made.
func (s *Service) Problems(ctx context.Context) ([]contactsapi.Problem, error) {
	kept, err := s.store.Problems().Last(ctx, maxProblems)
	if err != nil {
		return nil, err
	}
	var out []contactsapi.Problem
	for _, p := range kept {
		in := contactsapi.BookID(p.Collection)
		if _, shown := s.keeper.Standing(in); shown {
			out = append(out, contactsapi.Problem{
				ID: p.ID, Kind: p.Kind, Book: in, Card: contactsapi.CardID(p.Item), Copy: contactsapi.CardID(p.Copy), Name: p.Title, Text: p.Said, At: p.At.Unix(),
			})
		}
	}
	return out, nil
}

// Settle is done with a problem.
func (s *Service) Settle(ctx context.Context, id int64) error {
	defer s.tellBooks()
	p, err := s.store.Problems().Get(ctx, id)
	if errors.Is(err, sqlstore.ErrSettled) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Kind == contactsapi.Refused {
		if err := s.keeper.Discard(ctx, contactsapi.BookID(p.Collection), p.Item); err != nil {
			return refusal(err)
		}
	}
	return s.store.Problems().Settle(ctx, id)
}
