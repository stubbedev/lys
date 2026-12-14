package mail

import (
	"context"

	"github.com/stubbedev/lys/mail/mailapi"
)

// Mailbox is lys-mail and lys-mail-client as Quick Look shows and acts
// on a message: the Bus, what it shows kept by the Shelver, reachable
// while the Service follows lys-mail on the bus.
type Mailbox struct {
	bus     Bus
	shelver Shelver
	svc     *Service
}

// NewMailbox acts through bus, shows through shelver, and is reachable
// while svc reads lys-mail.
func NewMailbox(bus Bus, shelver Shelver, svc *Service) Mailbox {
	return Mailbox{bus: bus, shelver: shelver, svc: svc}
}

// Reachable reports lys-mail on the bus, as the service last read it.
func (m Mailbox) Reachable() bool { return m.svc.Reachable() }

// Show shelves message id as lys-mail shows it.
func (m Mailbox) Show(ctx context.Context, id int64, subject string, p Pictures) (Shown, error) {
	return m.shelver.Show(ctx, id, subject, p)
}

// Attachment shelves attachment a of message id.
func (m Mailbox) Attachment(ctx context.Context, id int64, a mailapi.Attachment) (string, error) {
	return m.shelver.Attachment(ctx, id, a)
}

// Discard takes a shelved file off the shelf.
func (m Mailbox) Discard(path string) error { return m.shelver.Discard(path) }

// Answer starts a reply, reply-all or forward in lys-mail-client.
func (m Mailbox) Answer(ctx context.Context, how mailapi.Answer, id int64, token string) error {
	return m.bus.Answer(ctx, how, id, token)
}

// Open shows message id in lys-mail-client.
func (m Mailbox) Open(ctx context.Context, id int64, token string) error {
	return m.bus.Open(ctx, id, token)
}

// SetRead marks the messages read, or unread.
func (m Mailbox) SetRead(ctx context.Context, ids []int64, read bool) error {
	return m.bus.SetRead(ctx, ids, read)
}

// MoveTo moves the messages to their accounts' folders of role.
func (m Mailbox) MoveTo(ctx context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	return m.bus.MoveTo(ctx, ids, role)
}

// Restore moves the messages back where MoveTo took them from.
func (m Mailbox) Restore(ctx context.Context, moved []mailapi.Moved) error {
	return m.bus.Restore(ctx, moved)
}

// Compose opens a new message in lys-mail-client with the files at
// paths attached.
func (m Mailbox) Compose(ctx context.Context, to, paths []string, token string) error {
	return m.bus.Compose(ctx, to, paths, token)
}

// ByMessageID is the id of the message lys-mail holds of that
// Message-ID.
func (m Mailbox) ByMessageID(ctx context.Context, messageID string) (int64, error) {
	return m.bus.ByMessageID(ctx, messageID)
}
