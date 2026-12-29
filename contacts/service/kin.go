package service

import (
	"context"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
)

// say has what the user says of cards be so, and gives what undoes it.
func (s *Service) say(ctx context.Context, links []store.Said) (undo, error) {
	was, err := s.store.Say(ctx, links)
	if err != nil {
		return nil, err
	}
	ids := make([]contactsapi.CardID, 0, 2*len(links))
	for _, l := range links {
		ids = append(ids, l.A, l.B)
	}
	cards, err := s.store.Cards(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		s.tellPeople(c.Book)
	}
	return func(ctx context.Context) (undo, error) { return s.say(ctx, was) }, nil
}

// Join shows people as one: nothing is written to their cards.
func (s *Service) Join(ctx context.Context, ids []contactsapi.CardID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		cards, err := s.persons(ctx, ids)
		if err != nil {
			return nil, err
		}
		person, first := map[contactsapi.CardID]contactsapi.CardID{}, cards[0].Person
		all := make([]contactsapi.CardID, len(cards))
		together := true
		var links []store.Said
		for i, c := range cards {
			all[i], person[c.ID] = c.ID, c.Person
			if c.ID == c.Person && c.ID != first {
				links = append(links, store.Said{A: first, B: c.ID, Together: &together})
			}
		}
		if len(links) == 0 {
			return nil, dbusx.ErrInvalidArgs.Errorf("one person cannot be joined")
		}
		said, err := s.store.SaidOf(ctx, all)
		if err != nil {
			return nil, err
		}
		var forgotten []store.Said
		for _, l := range said {
			a, ofA := person[l.A]
			b, ofB := person[l.B]
			if ofA && ofB && a != b && !*l.Together {
				forgotten = append(forgotten, store.Said{A: l.A, B: l.B})
			}
		}
		return s.say(ctx, append(forgotten, links...))
	})
}

// apart keeps every card of some from every one of others.
func apart(some, others []store.Card) []store.Said {
	together := false
	var out []store.Said
	for _, a := range some {
		for _, b := range others {
			out = append(out, store.Said{A: a.ID, B: b.ID, Together: &together})
		}
	}
	return out
}

// Part shows a card as a person of its own.
func (s *Service) Part(ctx context.Context, id contactsapi.CardID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		cards, err := s.persons(ctx, []contactsapi.CardID{id})
		if err != nil {
			return nil, err
		}
		var one, rest []store.Card
		for _, c := range cards {
			if c.ID == id {
				one = append(one, c)
			} else {
				rest = append(rest, c)
			}
		}
		if len(rest) == 0 {
			return nil, dbusx.ErrInvalidArgs.Errorf("the contact is a person of its own already")
		}
		return s.say(ctx, apart(one, rest))
	})
}

// KeepApart has two people not be one, nor be offered as one.
func (s *Service) KeepApart(ctx context.Context, a, b contactsapi.CardID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		some, err := s.persons(ctx, []contactsapi.CardID{a})
		if err != nil {
			return nil, err
		}
		others, err := s.persons(ctx, []contactsapi.CardID{b})
		if err != nil {
			return nil, err
		}
		if some[0].Person == others[0].Person {
			return nil, dbusx.ErrInvalidArgs.Errorf("they are one person")
		}
		return s.say(ctx, apart(some, others))
	})
}

// Duplicates are pairs of people who may be one.
func (s *Service) Duplicates(ctx context.Context, limit int) ([]contactsapi.Pair, error) {
	return s.store.Pairs(ctx, min(limit, contactsapi.MaxFound))
}
