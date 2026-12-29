package service

import (
	"context"
	"maps"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/vcard"
)

// step is what a change makes of one item.
type step = keeper.Step[contactsapi.BookID]

// place is an item of an address book.
type place struct {
	book contactsapi.BookID
	item itemsync.ID
}

// edited is an item and what becomes of its cards, by their place in it, nil for
// one that goes.
type edited struct {
	place
	before itemsync.Content
	cards  map[int]*vcard.Card
}

// draft is a change that is being made of cards, several of which may be in one
// item.
type draft struct {
	items []edited
	added []step
}

func (d *draft) at(c store.Card) *edited {
	is := place{c.Book, c.Item}
	at := slices.IndexFunc(d.items, func(e edited) bool { return e.place == is })
	if at < 0 {
		at = len(d.items)
		d.items = append(d.items, edited{is, c.Content, map[int]*vcard.Card{}})
	}
	return &d.items[at]
}

// set has a card be to.
func (d *draft) set(c store.Card, to vcard.Card) { d.at(c).cards[c.Nth] = &to }

func (d *draft) drop(c store.Card) { d.at(c).cards[c.Nth] = nil }

// add puts a card in an address book.
func (d *draft) add(to store.Book, c vcard.Card) error {
	if to.Kind != contactsapi.Folder {
		c = c.Modern()
	}
	data, err := vcard.Encode(c)
	if err != nil {
		return err
	}
	d.added = append(d.added, step{In: to.ID, After: &itemsync.Content{Type: mediatype.VCard, Data: string(data)}})
	return nil
}

// after is what the item then holds, nil for nothing.
func (e edited) after() (*itemsync.Content, error) {
	data := []byte(e.before.Data)
	left := -1
	for _, nth := range slices.Backward(slices.Sorted(maps.Keys(e.cards))) {
		file, err := vcard.ReadFile(data)
		if err != nil {
			return nil, err
		}
		if to := e.cards[nth]; to == nil {
			data, left = file.Without(nth), len(file.Cards)-1
		} else if data, err = file.With(nth, *to); err != nil {
			return nil, err
		}
	}
	if left == 0 {
		return nil, nil
	}
	return &itemsync.Content{Type: e.before.Type, Data: string(data)}, nil
}

// steps are those of the draft: what it adds first, in order.
func (d *draft) steps() ([]step, error) {
	out := slices.Clone(d.added)
	for _, e := range d.items {
		after, err := e.after()
		if err != nil {
			return nil, err
		}
		if after == nil || *after != e.before {
			out = append(out, step{In: e.book, Item: e.item, Before: &e.before, After: after})
		}
	}
	return out, nil
}

// commit makes a change, and gives it as it was made, the items it made named,
// with what undoes it.
func (s *Service) commit(ctx context.Context, d draft) ([]step, undo, error) {
	steps, err := d.steps()
	if err != nil {
		return nil, nil, err
	}
	return s.write(ctx, steps)
}

func (s *Service) write(ctx context.Context, steps []step) ([]step, undo, error) {
	done, err := s.keeper.Write(ctx, steps)
	if err != nil {
		return nil, nil, err
	}
	return done, func(ctx context.Context) (undo, error) { return s.revert(ctx, done) }, nil
}

func (s *Service) revert(ctx context.Context, steps []step) (undo, error) {
	if err := s.unchanged(ctx, steps); err != nil {
		return nil, err
	}
	back := make([]step, len(steps))
	for i, st := range steps {
		back[i] = st.Back()
	}
	_, forth, err := s.write(ctx, back)
	return forth, err
}

// unchanged refuses to undo steps whose items hold something else since that
// undoing them would lose.
func (s *Service) unchanged(ctx context.Context, steps []step) error {
	byBook := map[contactsapi.BookID][]itemsync.ID{}
	for _, st := range steps {
		byBook[st.In] = append(byBook[st.In], st.Item)
	}
	held := map[place]itemsync.Content{}
	for id, items := range byBook {
		if _, kept := s.keeper.Standing(id); !kept {
			return contactsapi.ErrNoSuchBook.Errorf("no such address book: %q", id)
		}
		some, err := s.store.Contents(ctx, id, items)
		if err != nil {
			return err
		}
		for item, c := range some {
			held[place{id, item}] = c
		}
	}
	for _, st := range steps {
		var now *itemsync.Content
		if c, there := held[place{st.In, st.Item}]; there {
			now = &c
		}
		if !st.Revertible(vcard.Rules{}, now) {
			return contactsapi.ErrChanged
		}
	}
	return nil
}

// parsed is the card of c as it reads.
func parsed(c store.Card) (vcard.Card, error) {
	file, err := vcard.ReadFile([]byte(c.Content.Data))
	if err != nil {
		return vcard.Card{}, err
	}
	if c.Nth >= len(file.Cards) {
		return vcard.Card{}, contactsapi.ErrNoSuchPerson
	}
	return file.Cards[c.Nth], nil
}

// card is a card that can be changed.
func (s *Service) card(ctx context.Context, id contactsapi.CardID) (store.Card, vcard.Card, error) {
	found, err := s.store.Cards(ctx, []contactsapi.CardID{id})
	if err != nil {
		return store.Card{}, vcard.Card{}, err
	}
	if len(found) == 0 || found[0].Group {
		return store.Card{}, vcard.Card{}, contactsapi.ErrNoSuchPerson
	}
	if err := s.writable(ctx, found...); err != nil {
		return store.Card{}, vcard.Card{}, err
	}
	is, err := parsed(found[0])
	return found[0], is, err
}

// writable refuses cards of an address book that cannot be changed.
func (s *Service) writable(ctx context.Context, cards ...store.Card) error {
	at := slices.IndexFunc(cards, func(c store.Card) bool { return c.ReadOnly })
	if at < 0 {
		return nil
	}
	b, _, err := s.book(ctx, cards[at].Book)
	if err != nil {
		return err
	}
	return readOnly(b.Name)
}

// changed makes a change of one card, which then is named by the ID that name
// gives.
func (s *Service) changed(ctx context.Context, do func() (contactsapi.CardID, undo, error)) (contactsapi.Changed, error) {
	var out contactsapi.Changed
	var err error
	out.Undo, err = s.changing(ctx, func() (undo, error) {
		id, back, err := do()
		out.Card = id
		return back, err
	})
	if err != nil {
		return contactsapi.Changed{}, err
	}
	return out, nil
}

// replace has a card be to.
func (s *Service) replace(ctx context.Context, c store.Card, to vcard.Card) (contactsapi.CardID, undo, error) {
	var d draft
	d.set(c, to)
	_, back, err := s.commit(ctx, d)
	return c.ID, back, err
}

// AddContact makes a card.
func (s *Service) AddContact(ctx context.Context, to contactsapi.BookID, contact contactsapi.Contact) (contactsapi.Changed, error) {
	return s.changed(ctx, func() (contactsapi.CardID, undo, error) {
		in, err := s.target(ctx, to)
		if err != nil {
			return "", nil, err
		}
		c, err := applied(vcard.Card{UID: s.cfg.NewID()}, contactsapi.Contact{}, contact)
		if err != nil {
			return "", nil, err
		}
		return s.addCard(ctx, in, c)
	})
}

func (s *Service) addCard(ctx context.Context, in store.Book, c vcard.Card) (contactsapi.CardID, undo, error) {
	var d draft
	if err := d.add(in, c); err != nil {
		return "", nil, err
	}
	done, back, err := s.commit(ctx, d)
	if err != nil {
		return "", nil, err
	}
	return contactsapi.CardID(done[0].Item), back, nil
}

// ChangeContact changes a card by what to has other than from. What else changed
// in it since stays, and a change of the same is refused.
func (s *Service) ChangeContact(ctx context.Context, id contactsapi.CardID, from, to contactsapi.Contact) (contactsapi.Changed, error) {
	return s.changed(ctx, func() (contactsapi.CardID, undo, error) {
		c, is, err := s.card(ctx, id)
		if err != nil {
			return "", nil, err
		}
		next, err := applied(is, from, to)
		if err != nil {
			return "", nil, err
		}
		if stale(is, from, to) {
			return "", nil, contactsapi.ErrChanged
		}
		return s.replace(ctx, c, next)
	})
}

// MoveCard puts a card in another address book, where it stays joined with whom
// it was.
func (s *Service) MoveCard(ctx context.Context, id contactsapi.CardID, to contactsapi.BookID) (contactsapi.Changed, error) {
	return s.changed(ctx, func() (contactsapi.CardID, undo, error) {
		c, is, err := s.card(ctx, id)
		if err != nil {
			return "", nil, err
		}
		in, err := s.target(ctx, to)
		if err != nil {
			return "", nil, err
		}
		if in.ID == c.Book {
			return "", nil, dbusx.ErrInvalidArgs.Errorf("the contact is in %s already", in.Name)
		}
		there, err := s.store.ByUID(ctx, in.ID, []string{c.UID})
		if err != nil {
			return "", nil, err
		}
		if is.UID == "" || len(there) > 0 {
			is.UID = s.cfg.NewID()
		}
		var d draft
		if err := d.add(in, is); err != nil {
			return "", nil, err
		}
		d.drop(c)
		done, back, err := s.commit(ctx, d)
		if err != nil {
			return "", nil, err
		}
		moved := contactsapi.CardID(done[0].Item)
		said, err := s.store.SaidOf(ctx, []contactsapi.CardID{id})
		if err != nil || len(said) == 0 {
			return moved, back, err
		}
		for i, l := range said {
			other := l.A
			if other == id {
				other = l.B
			}
			said[i].A, said[i].B = moved, other
		}
		linked, err := s.say(ctx, said)
		return moved, both(back, linked), err
	})
}

// DeletePeople deletes people with all their cards.
func (s *Service) DeletePeople(ctx context.Context, ids []contactsapi.CardID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		cards, err := s.persons(ctx, ids)
		if err != nil {
			return nil, err
		}
		return s.delete(ctx, cards...)
	})
}

// DeleteCard deletes one card.
func (s *Service) DeleteCard(ctx context.Context, id contactsapi.CardID) (contactsapi.Token, error) {
	return s.changing(ctx, func() (undo, error) {
		c, _, err := s.card(ctx, id)
		if err != nil {
			return nil, err
		}
		return s.delete(ctx, c)
	})
}

func (s *Service) delete(ctx context.Context, cards ...store.Card) (undo, error) {
	if err := s.writable(ctx, cards...); err != nil {
		return nil, err
	}
	var d draft
	for _, c := range cards {
		d.drop(c)
	}
	_, back, err := s.commit(ctx, d)
	return back, err
}

// persons are all cards of the people of ids, of whom there is at least one.
func (s *Service) persons(ctx context.Context, ids []contactsapi.CardID) ([]store.Card, error) {
	if len(ids) > contactsapi.MaxPeople {
		return nil, dbusx.ErrInvalidArgs.Errorf("%d people are more than %d at once", len(ids), contactsapi.MaxPeople)
	}
	cards, err := s.store.Persons(ctx, ids)
	if err != nil {
		return nil, err
	}
	cards = slices.DeleteFunc(cards, func(c store.Card) bool { return c.Group })
	if len(cards) == 0 {
		return nil, contactsapi.ErrNoSuchPerson
	}
	return cards, nil
}
