package service

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/vcard"
)

// Groups are all groups.
func (s *Service) Groups(ctx context.Context) ([]contactsapi.Group, error) {
	return s.store.Groups(ctx)
}

// Memberships are the groups that people are in, and how many of them.
func (s *Service) Memberships(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Membership, error) {
	if len(ids) > contactsapi.MaxPeople {
		return nil, tooMany(ids)
	}
	return s.store.Memberships(ctx, ids)
}

func groupName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", dbusx.ErrInvalidArgs.Errorf("a group needs a name")
	}
	return name, nil
}

// cardsIn are the first cards that people have in an address book, and whether
// each has one.
func (s *Service) cardsIn(ctx context.Context, in contactsapi.BookID, ids []contactsapi.CardID) (cards []store.Card, all bool, err error) {
	if len(ids) == 0 {
		return nil, true, nil
	}
	every, err := s.persons(ctx, ids)
	if err != nil {
		return nil, false, err
	}
	has := map[contactsapi.CardID]bool{}
	for _, c := range every {
		has[c.Person] = has[c.Person] || c.Book == in
		if c.Book == in && !slices.ContainsFunc(cards, func(k store.Card) bool { return k.Person == c.Person }) {
			cards = append(cards, c)
		}
	}
	for _, there := range has {
		if !there {
			return cards, false, nil
		}
	}
	return cards, true, nil
}

// member is what a group lists a card by. A card of no UID gets one.
func (s *Service) member(d *draft, c store.Card) (string, error) {
	is, err := parsed(c)
	if err != nil {
		return "", err
	}
	if is.UID == "" {
		is.UID = s.cfg.NewID()
		d.set(c, is)
	}
	return is.UID, nil
}

// groups reports whether an address book has groups. One whose account is not
// known yet is taken to.
func (s *Service) groups(b store.Book) bool {
	if b.Kind != contactsapi.Online {
		return true
	}
	server, err := s.server(b.Account)
	return err != nil || server.Groups()
}

// AddGroup makes a group.
func (s *Service) AddGroup(ctx context.Context, in contactsapi.BookID, name string, ids []contactsapi.CardID) (contactsapi.AddedGroup, error) {
	return s.group(ctx, func() (store.GroupKey, undo, error) {
		name, err := groupName(name)
		if err != nil {
			return store.GroupKey{}, nil, err
		}
		b, err := s.target(ctx, in)
		if err != nil {
			return store.GroupKey{}, nil, err
		}
		if !s.groups(b) {
			return store.GroupKey{}, nil, dbusx.ErrRefused.Errorf("%s has no groups: its server knows none", b.Name)
		}
		cards, _, err := s.cardsIn(ctx, b.ID, ids)
		if err != nil {
			return store.GroupKey{}, nil, err
		}
		var d draft
		group := vcard.Card{UID: s.cfg.NewID(), Kind: vcard.Group, FullName: name}
		for _, c := range cards {
			uid, err := s.member(&d, c)
			if err != nil {
				return store.GroupKey{}, nil, err
			}
			group.Members = append(group.Members, uid)
		}
		if err := d.add(b, group); err != nil {
			return store.GroupKey{}, nil, err
		}
		done, back, err := s.commit(ctx, d)
		if err != nil {
			return store.GroupKey{}, nil, err
		}
		return store.GroupKey{Card: contactsapi.CardID(done[0].Item)}, back, nil
	})
}

// group makes a change of a group, which then is what do gives.
func (s *Service) group(ctx context.Context, do func() (store.GroupKey, undo, error)) (contactsapi.AddedGroup, error) {
	var out contactsapi.AddedGroup
	var err error
	out.Undo, err = s.changing(ctx, func() (undo, error) {
		is, back, err := do()
		out.ID = is.ID()
		return back, err
	})
	if err != nil {
		return contactsapi.AddedGroup{}, err
	}
	return out, nil
}

// listing are the cards that make a group, which can be changed: its own, or
// those that say they are of it.
func (s *Service) listing(ctx context.Context, g store.GroupKey) ([]store.Card, error) {
	var cards []store.Card
	var err error
	if g.Card != "" {
		cards, err = s.store.Cards(ctx, []contactsapi.CardID{g.Card})
		cards = slices.DeleteFunc(cards, func(c store.Card) bool { return !c.Group })
	} else {
		cards, err = s.store.OfCategory(ctx, g.Book, g.Category)
	}
	if err != nil {
		return nil, err
	}
	if len(cards) == 0 {
		return nil, contactsapi.ErrNoSuchGroup
	}
	return cards, s.writable(ctx, cards...)
}

// recategorize has cards be of the categories that as makes of theirs.
func recategorize(d *draft, cards []store.Card, as func([]string) []string) error {
	for _, c := range cards {
		is, err := parsed(c)
		if err != nil {
			return err
		}
		is.Categories = as(slices.Clone(is.Categories))
		d.set(c, is)
	}
	return nil
}

func without(category string) func([]string) []string {
	return func(all []string) []string {
		return slices.DeleteFunc(all, func(c string) bool { return c == category })
	}
}

func with(category string) func([]string) []string {
	return func(all []string) []string {
		if slices.Contains(all, category) {
			return all
		}
		return append(all, category)
	}
}

// RenameGroup has a group be called name.
func (s *Service) RenameGroup(ctx context.Context, id contactsapi.GroupID, name string) (contactsapi.AddedGroup, error) {
	return s.group(ctx, func() (store.GroupKey, undo, error) {
		var none store.GroupKey
		g, err := store.ParseGroup(id)
		if err != nil {
			return none, nil, err
		}
		if name, err = groupName(name); err != nil {
			return none, nil, err
		}
		cards, err := s.listing(ctx, g)
		if err != nil {
			return none, nil, err
		}
		var d draft
		if g.Card != "" {
			is, err := parsed(cards[0])
			if err != nil {
				return none, nil, err
			}
			if is.Name.Family == is.FullName {
				is.Name.Family = name
			}
			is.FullName = name
			d.set(cards[0], is)
		} else {
			was := g.Category
			g.Category = name
			if err := recategorize(&d, cards, func(all []string) []string { return with(name)(without(was)(all)) }); err != nil {
				return none, nil, err
			}
		}
		_, back, err := s.commit(ctx, d)
		return g, back, err
	})
}

// DeleteGroup deletes a group, and nobody in it.
func (s *Service) DeleteGroup(ctx context.Context, id contactsapi.GroupID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		g, err := store.ParseGroup(id)
		if err != nil {
			return nil, err
		}
		cards, err := s.listing(ctx, g)
		if err != nil {
			return nil, err
		}
		if g.Card != "" {
			return s.delete(ctx, cards...)
		}
		var d draft
		if err := recategorize(&d, cards, without(g.Category)); err != nil {
			return nil, err
		}
		_, back, err := s.commit(ctx, d)
		return back, err
	})
}

// SetMembers puts people in a group and takes others out of it.
func (s *Service) SetMembers(ctx context.Context, id contactsapi.GroupID, in, out []contactsapi.CardID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		g, err := store.ParseGroup(id)
		if err != nil {
			return nil, err
		}
		listing, err := s.listing(ctx, g)
		if err != nil {
			return nil, err
		}
		book := listing[0].Book
		come, all, err := s.cardsIn(ctx, book, in)
		if err != nil {
			return nil, err
		}
		if !all {
			return nil, dbusx.ErrInvalidArgs.Errorf("somebody has no contact in the address book of the group")
		}
		var goes []store.Card
		if len(out) > 0 {
			if goes, err = s.persons(ctx, out); err != nil {
				return nil, err
			}
			goes = slices.DeleteFunc(goes, func(c store.Card) bool { return c.Book != book })
		}
		var d draft
		if g.Card != "" {
			err = s.enlist(&d, listing[0], come, goes)
		} else if err = recategorize(&d, goes, without(g.Category)); err == nil {
			err = recategorize(&d, come, with(g.Category))
		}
		if err != nil {
			return nil, err
		}
		_, back, err := s.commit(ctx, d)
		return back, err
	})
}

// enlist has the card of a group list come, and goes no more.
func (s *Service) enlist(d *draft, group store.Card, come, goes []store.Card) error {
	is, err := parsed(group)
	if err != nil {
		return err
	}
	lists := func(uid string) func(string) bool {
		return func(m string) bool { return digest.UIDKey(m) == digest.UIDKey(uid) }
	}
	is.Members = slices.DeleteFunc(slices.Clone(is.Members), func(m string) bool {
		return slices.ContainsFunc(goes, func(c store.Card) bool { return c.UID != "" && lists(c.UID)(m) })
	})
	for _, c := range come {
		uid, err := s.member(d, c)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(is.Members, lists(uid)) {
			is.Members = append(is.Members, uid)
		}
	}
	d.set(group, is)
	return nil
}
