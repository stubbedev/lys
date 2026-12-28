package service

import (
	"context"

	"github.com/stubbedev/lys/lib/buspeer"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/internal/keyring"
)

// Access is the user's answer to a program reading an item it does not own.
type Access int

// The answers to ConfirmRead.
const (
	Denied Access = iota
	AllowedOnce
	AllowedAlways
)

// ReadRequest is what ConfirmRead shows: the program asking, the item and
// who owns it.
type ReadRequest struct {
	// Program is who asks, "" for a program that could not be identified,
	// which can only be allowed once.
	Program keyring.Owner
	PID     uint32
	// Item and Collection are the item's and its collection's labels.
	Item, Collection string
	Owners           []keyring.Owner
}

// itemRef names one item of one collection.
type itemRef struct {
	collection string
	id         uint32
}

// reader is the caller of a read, which decides what it may read without
// asking.
type reader interface {
	// mayReadLocked reports whether the reader may read item id of the
	// unlocked c without asking.
	mayReadLocked(s *Service, c *collection, id uint32) bool
	// unlocked splits items whose collections were just unlocked into
	// those the reader may now read and those whose reads it must confirm.
	unlocked(items []dbus.ObjectPath) (done, confirm []dbus.ObjectPath)
	// confirmRead reports whether the reader may read ref, asking the user
	// when it must.
	confirmRead(ctx context.Context, s *Service, ref itemRef) bool
	// claimsLocked are the items among read that nobody owned, which the
	// reader owns from now on as their first reader.
	claimsLocked(s *Service, read []itemRef) []itemRef
	// claim makes the reader the owner of each of refs.
	claim(s *Service, refs []itemRef)
}

// reader is the caller behind sender: one whose reads are confirmed when
// the configuration says so, asking the bus who it is only then.
func (s *Service) reader(sender dbus.Sender) reader {
	if !s.cfg.ConfirmForeignReads {
		return anyReader{}
	}
	return confirmedReader{sender: sender, peer: s.peers.Identify(string(sender))}
}

// anyReader reads any unlocked item without asking.
type anyReader struct{}

func (anyReader) mayReadLocked(*Service, *collection, uint32) bool { return true }

func (anyReader) unlocked(items []dbus.ObjectPath) (done, confirm []dbus.ObjectPath) {
	return items, nil
}

func (anyReader) confirmRead(context.Context, *Service, itemRef) bool { return true }

func (anyReader) claimsLocked(*Service, []itemRef) []itemRef { return nil }

func (anyReader) claim(*Service, []itemRef) {}

// confirmedReader reads without asking only what its program owns, what
// nobody owns yet and what the user allowed its connection.
type confirmedReader struct {
	sender dbus.Sender
	peer   buspeer.Peer
}

func (r confirmedReader) mayReadLocked(s *Service, c *collection, id uint32) bool {
	it, err := c.kr.Item(id)
	if err != nil {
		return false
	}
	if len(it.Owners) == 0 || r.peer.Program != "" && it.Owned(keyring.Owner(r.peer.Program)) {
		return true
	}
	_, granted := s.grants[string(r.sender)][itemRef{c.id, id}]
	return granted
}

func (confirmedReader) unlocked(items []dbus.ObjectPath) (done, confirm []dbus.ObjectPath) {
	return nil, items
}

func (r confirmedReader) claimsLocked(s *Service, read []itemRef) []itemRef {
	if r.peer.Program == "" {
		return nil
	}
	var out []itemRef
	for _, ref := range read {
		if it, err := s.colls[ref.collection].kr.Item(ref.id); err == nil && len(it.Owners) == 0 {
			out = append(out, ref)
		}
	}
	return out
}

func (r confirmedReader) claim(s *Service, refs []itemRef) {
	program := keyring.Owner(r.peer.Program)
	for _, ref := range refs {
		if err := s.addOwner(ref, program); err != nil {
			s.cfg.Logf("secrets: make %s the owner of item %s/%d: %v", program, ref.collection, ref.id, err)
			continue
		}
		s.cfg.Logf("secrets: item %s/%d had no owner, so %s, its first reader, owns it now", ref.collection, ref.id, program)
	}
}

func (s *Service) addOwner(ref itemRef, owner keyring.Owner) error {
	s.mu.Lock()
	c, ok := s.colls[ref.collection]
	s.mu.Unlock()
	if !ok {
		return errGone
	}
	return s.change(c, func(kr *keyring.Collection) error { return kr.AddOwner(ref.id, owner) }, nothingToAnnounce)
}

// confirmRead asks the user whether the reader may read ref, unless it may
// already, and remembers a yes: for the connection, or as an owner of the
// item.
func (r confirmedReader) confirmRead(ctx context.Context, s *Service, ref itemRef) bool {
	program, sender := keyring.Owner(r.peer.Program), r.sender
	s.mu.Lock()
	c, ok := s.colls[ref.collection]
	if !ok || c.kr.Locked() {
		s.mu.Unlock()
		return false
	}
	if r.mayReadLocked(s, c, ref.id) {
		s.mu.Unlock()
		return true
	}
	it, err := c.kr.Item(ref.id)
	if err != nil {
		s.mu.Unlock()
		return false
	}
	req := ReadRequest{Program: program, PID: r.peer.PID, Item: it.Label, Collection: c.kr.Label(), Owners: it.Owners}
	s.mu.Unlock()
	answer, err := s.cfg.Prompter.ConfirmRead(ctx, req)
	if err != nil {
		s.logPromptErr("confirm a read of "+string(itemPath(ref.collection, ref.id)), err)
		return false
	}
	switch {
	case answer == AllowedAlways && program != "":
		if err := s.addOwner(ref, program); err != nil {
			s.cfg.Logf("secrets: always allow %s to read item %s/%d: %v", program, ref.collection, ref.id, err)
			return false
		}
		return true
	case answer == AllowedOnce || answer == AllowedAlways:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.grants[string(sender)] == nil {
			s.grants[string(sender)] = map[itemRef]struct{}{}
		}
		s.grants[string(sender)][ref] = struct{}{}
		return true
	}
	return false
}

// dropGrantsLocked forgets every read the user allowed once of collection id.
func (s *Service) dropGrantsLocked(id string) {
	for sender, refs := range s.grants {
		for ref := range refs {
			if ref.collection == id {
				delete(refs, ref)
			}
		}
		if len(refs) == 0 {
			delete(s.grants, sender)
		}
	}
}
