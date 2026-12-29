package service

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
)

// server is where the address books of an account are.
func (s *Service) server(id string) (Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return nil, dbusx.ErrUnavailable.Errorf("the account %q is not known yet", id)
	}
	return a.Server, nil
}

// SetAccounts has the user's accounts be accounts: their address books come, and
// those of an account that is gone go.
func (s *Service) SetAccounts(ctx context.Context, accounts []Account) error {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	next := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		next[a.ID] = a
	}
	s.mu.Lock()
	s.accounts = next
	s.mu.Unlock()
	s.followed.Stop()
	all, err := s.store.Books(ctx)
	if err != nil {
		return err
	}
	for _, b := range all {
		if _, there := next[b.Account]; b.Kind == contactsapi.Online && !there {
			if err := s.forget(ctx, b); err != nil {
				return err
			}
		}
	}
	for _, a := range next {
		s.followed.Follow(s.life, a.ID, func(ctx context.Context) error { return s.list(ctx, a) }, func() { s.tellAccount(a.ID) })
		s.tellAccount(a.ID)
	}
	s.keeper.KickAccounts()
	return nil
}

// forget is done with an address book that is gone where it is kept.
func (s *Service) forget(ctx context.Context, b store.Book) error {
	s.keeper.Shut(b.ID)
	if err := s.store.Forget(ctx, b.ID); err != nil {
		return err
	}
	s.tellBooks()
	s.tellPeople(b.ID)
	return nil
}

// tellAccount says how the address books of an account stand.
func (s *Service) tellAccount(id string) {
	s.telling.Lock()
	defer s.telling.Unlock()
	list, ok := s.followed.Standing(id)
	if !ok {
		return
	}
	all, err := s.store.Books(s.life)
	if err != nil {
		s.log(err)
		return
	}
	var books []keeper.Standing
	for _, b := range all {
		if at, ok := s.keeper.Standing(b.ID); ok && b.Account == id {
			books = append(books, at)
		}
	}
	s.cfg.Stands(id, keeper.Together([]keeper.Standing{list}, books))
}

// SyncAccount has an account be looked at now, as after it signed in or got a
// password.
func (s *Service) SyncAccount(id string) {
	s.followed.Look(id)
	s.keeper.KickAccount(id)
}

// list has the address books of an account be those its server lists. One with
// changes that were not sent stays until they were.
func (s *Service) list(ctx context.Context, a Account) error {
	listed, err := a.Server.Collections(ctx)
	if err != nil {
		return err
	}
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	all, err := s.store.Books(ctx)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(b store.Book) bool { return b.Kind != contactsapi.Online || b.Account != a.ID })
	for _, col := range listed {
		at := slices.IndexFunc(all, func(b store.Book) bool { return b.Place == col.Place })
		if at < 0 {
			b := store.Book{ID: contactsapi.BookID(s.cfg.NewID()), Kind: contactsapi.Online, Account: a.ID, Place: col.Place, Name: col.Name, ReadOnly: col.ReadOnly}
			if err := s.add(ctx, b); err != nil {
				return err
			}
			continue
		}
		is := all[at]
		is.ReadOnly = col.ReadOnly
		if col.Name != "" {
			is.Name = col.Name
		}
		if is != all[at] {
			if err := s.store.SetBook(ctx, is); err != nil {
				return err
			}
			s.tellBooks()
		}
	}
	for _, b := range all {
		if slices.ContainsFunc(listed, func(col Collection) bool { return col.Place == b.Place }) {
			continue
		}
		if at, ok := s.keeper.Standing(b.ID); ok && at.Waiting > 0 {
			continue
		}
		if err := s.forget(ctx, b); err != nil {
			return err
		}
	}
	return nil
}
