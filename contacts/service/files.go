package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/vcard"
)

func cardsOf(file []byte) ([]vcard.Card, error) {
	if len(file) > contactsapi.MaxFile {
		return nil, dbusx.ErrInvalidArgs.Errorf("the file is larger than %d MiB", contactsapi.MaxFile>>20)
	}
	if !vcard.Is(file) {
		return nil, contactsapi.ErrNoContact
	}
	cards, err := vcard.Read(file)
	if err != nil {
		return nil, dbusx.ErrInvalidArgs.Errorf("%v", err)
	}
	cards = slices.DeleteFunc(cards, func(c vcard.Card) bool { return c.Err != nil })
	if len(cards) == 0 {
		return nil, contactsapi.ErrNoContact
	}
	return cards, nil
}

// Read are the contacts of a file.
func (*Service) Read(file []byte) ([]contactsapi.Contact, error) {
	cards, err := cardsOf(file)
	if err != nil {
		return nil, err
	}
	return each(slices.DeleteFunc(cards, func(c vcard.Card) bool { return c.Kind == vcard.Group }), contactOf), nil
}

// batch is how many cards are looked up at once.
const batch = 500

// named has each of cards have a UID of its own. One that a file has none for is
// named by what it says, so that the file can be imported again.
func named(cards []vcard.Card) error {
	seen := map[string]bool{}
	for i, c := range cards {
		if key := digest.UIDKey(c.UID); key == "" || seen[key] {
			data, err := vcard.Encode(c)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			cards[i].UID = hex.EncodeToString(sum[:16])
		}
		seen[digest.UIDKey(cards[i].UID)] = true
	}
	return nil
}

// Import adds the cards of a file to an address book.
func (s *Service) Import(ctx context.Context, to contactsapi.BookID, file []byte) (contactsapi.Imported, error) {
	cards, err := cardsOf(file)
	if err != nil {
		return contactsapi.Imported{}, err
	}
	if err := named(cards); err != nil {
		return contactsapi.Imported{}, refusal(err)
	}
	out := contactsapi.Imported{Contacts: int64(len(cards))}
	out.Undo, err = s.changing(ctx, func() (undo, error) {
		in, err := s.target(ctx, to)
		if err != nil {
			return nil, err
		}
		var d draft
		for some := range slices.Chunk(cards, batch) {
			uids := each(some, func(c vcard.Card) string { return digest.UIDKey(c.UID) })
			there, err := s.store.ByUID(ctx, in.ID, uids)
			if err != nil {
				return nil, err
			}
			for i, c := range some {
				if at := slices.IndexFunc(there, func(k store.Card) bool { return k.UID == uids[i] }); at >= 0 {
					d.set(there[at], c)
				} else if err := d.add(in, c); err != nil {
					return nil, err
				}
			}
		}
		_, back, err := s.commit(ctx, d)
		return back, err
	})
	if err != nil {
		return contactsapi.Imported{}, err
	}
	return out, nil
}

// Export are the cards of people as a file, every one there is for no ids.
func (s *Service) Export(ctx context.Context, ids []contactsapi.CardID) ([]byte, error) {
	if len(ids) > 0 {
		cards, err := s.persons(ctx, ids)
		if err != nil {
			return nil, err
		}
		return fileOf(cards)
	}
	all, err := s.store.Books(ctx)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, b := range all {
		some, err := s.exported(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, some...)
	}
	return out, nil
}

// ExportBook is an address book as a file.
func (s *Service) ExportBook(ctx context.Context, id contactsapi.BookID) ([]byte, error) {
	if _, _, err := s.book(ctx, id); err != nil {
		return nil, err
	}
	return s.exported(ctx, id)
}

func (s *Service) exported(ctx context.Context, id contactsapi.BookID) ([]byte, error) {
	var out []byte
	err := s.store.InBook(ctx, id, func(cards []store.Card) error {
		some, err := fileOf(cards)
		out = append(out, some...)
		return err
	})
	return out, err
}

func fileOf(cards []store.Card) ([]byte, error) {
	out := make([]vcard.Card, len(cards))
	for i, c := range cards {
		var err error
		if out[i], err = parsed(c); err != nil {
			return nil, err
		}
	}
	return vcard.Encode(out...)
}
