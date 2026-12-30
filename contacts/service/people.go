package service

import (
	"context"
	"maps"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/dbusx"
)

// People are a page of people, by name.
func (s *Service) People(ctx context.Context, f contactsapi.Filter, after contactsapi.Cursor, limit int) (contactsapi.Page, error) {
	if limit <= 0 {
		return contactsapi.Page{}, dbusx.ErrInvalidArgs.Errorf("a page of %d people", limit)
	}
	page, err := s.store.People(ctx, f, after, min(limit, contactsapi.MaxPeople))
	return page, refusal(err)
}

// Search are the people whom words fit.
func (s *Service) Search(ctx context.Context, words string, limit int) ([]contactsapi.Summary, error) {
	return s.store.Search(ctx, digest.Query(words), min(limit, contactsapi.MaxFound))
}

// Find is Search that goes on as the store's does where that finds too little.
func (s *Service) Find(ctx context.Context, words string, limit int) (contactsapi.Found, error) {
	return s.store.Find(ctx, digest.Query(words), min(limit, contactsapi.MaxFound))
}

func tooMany(ids []contactsapi.CardID) error {
	return dbusx.ErrInvalidArgs.Errorf("%d people are more than %d at once", len(ids), contactsapi.MaxPeople)
}

// Persons are people with all their cards, in the order of ids.
func (s *Service) Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error) {
	if len(ids) > contactsapi.MaxPeople {
		return nil, tooMany(ids)
	}
	who, err := s.store.Summaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	cards, err := s.store.Persons(ctx, slices.Collect(maps.Keys(who)))
	if err != nil {
		return nil, err
	}
	byPerson := map[contactsapi.CardID][]contactsapi.Card{}
	for _, c := range cards {
		if c.Group {
			continue
		}
		is, err := parsed(c)
		if err != nil {
			return nil, err
		}
		byPerson[c.Person] = append(byPerson[c.Person], contactsapi.Card{
			ID: c.ID, Book: c.Book, ReadOnly: c.ReadOnly, Picture: c.Picture != "", Contact: contactOf(is),
		})
	}
	var out []contactsapi.Person
	for _, id := range ids {
		if one, there := who[id]; there && len(byPerson[one.ID]) > 0 {
			out = append(out, contactsapi.Person{Summary: one, Cards: byPerson[one.ID]})
		}
	}
	return out, nil
}

// ByAddress are the people whose addresses are among some.
func (s *Service) ByAddress(ctx context.Context, addresses []string) ([]contactsapi.Known, error) {
	found, err := s.store.ByAddress(ctx, addresses)
	if err != nil {
		return nil, err
	}
	var out []contactsapi.Known
	for _, a := range addresses {
		if one, there := found[digest.AddressKey(a)]; there {
			out = append(out, contactsapi.Known{Address: a, Summary: one})
		}
	}
	return out, nil
}

// Days are the birthdays and anniversaries of everyone.
func (s *Service) Days(ctx context.Context) ([]contactsapi.Day, error) { return s.store.Days(ctx) }

// Recipients are whom words may mean to write to.
func (s *Service) Recipients(ctx context.Context, words string, limit int) ([]contactsapi.Recipient, error) {
	return s.store.Recipients(ctx, digest.Query(words), min(limit, contactsapi.MaxFound))
}

// Meet has those whom mail is with be ranked by it.
func (s *Service) Meet(ctx context.Context, met []contactsapi.Met) error {
	if len(met) > contactsapi.MaxMet {
		return dbusx.ErrInvalidArgs.Errorf("%d addresses are more than %d at once", len(met), contactsapi.MaxMet)
	}
	return s.store.Meet(ctx, met)
}

// ForgetAddress has an address not be offered any more.
func (s *Service) ForgetAddress(ctx context.Context, address string) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) { return s.setForgotten(ctx, address, true) })
}

func (s *Service) setForgotten(ctx context.Context, address string, forgotten bool) (undo, error) {
	changed, err := s.store.SetForgotten(ctx, address, forgotten)
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, contactsapi.ErrNoSuchPerson.Errorf("no mail is with %s", address)
	}
	return func(ctx context.Context) (undo, error) { return s.setForgotten(ctx, address, !forgotten) }, nil
}
