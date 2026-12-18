package imaptest

import (
	"sync"

	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver"
)

type changes struct {
	mu   sync.Mutex
	next chan struct{}
}

func newChanges() *changes { return &changes{next: make(chan struct{})} }

func (c *changes) after() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.next
}

func (c *changes) changed() {
	c.mu.Lock()
	defer c.mu.Unlock()
	close(c.next)
	c.next = make(chan struct{})
}

type idleSession struct {
	imapserver.SessionIMAP4rev2
	changes *changes
	s       *Server
}

func (s *idleSession) Idle(w *imapserver.UpdateWriter, stop <-chan struct{}) error {
	for {
		next := s.changes.after()
		if err := s.Poll(w, true); err != nil {
			return err
		}
		select {
		case <-next:
		case <-stop:
			return nil
		}
	}
}

func (s *idleSession) Append(mailbox string, r imap.LiteralReader, options *imap.AppendOptions) (*imap.AppendData, error) {
	defer s.changes.changed()
	return s.SessionIMAP4rev2.Append(mailbox, r, options)
}

func (s *idleSession) Expunge(w *imapserver.ExpungeWriter, uids *imap.UIDSet) error {
	defer s.changes.changed()
	return s.SessionIMAP4rev2.Expunge(w, uids)
}

func (s *idleSession) Fetch(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	defer s.changes.changed()
	return s.SessionIMAP4rev2.Fetch(w, numSet, options)
}

func (s *idleSession) Store(w *imapserver.FetchWriter, numSet imap.NumSet, flags *imap.StoreFlags, options *imap.StoreOptions) error {
	if s.s.refuseStores.Load() {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "the mailbox is read-only"}
	}
	defer s.changes.changed()
	return s.SessionIMAP4rev2.Store(w, numSet, flags, options)
}

func (s *idleSession) Copy(numSet imap.NumSet, dest string) (*imap.CopyData, error) {
	defer s.changes.changed()
	return s.SessionIMAP4rev2.Copy(numSet, dest)
}

func (s *idleSession) Move(w *imapserver.MoveWriter, numSet imap.NumSet, dest string) error {
	defer s.changes.changed()
	return s.SessionIMAP4rev2.Move(w, numSet, dest)
}
