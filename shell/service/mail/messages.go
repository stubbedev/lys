package mail

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

// ErrNoMail is lys-mail neither running nor activatable on the bus.
var ErrNoMail = errors.New("lys-mail is not running")

// mailError names a failure of lys-mail's: ErrMessageGone for a message
// it no longer holds, ErrNoMail when nothing owns its name.
func mailError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, mailapi.ErrNoSuchMessage):
		return fmt.Errorf("%w: %w", ErrMessageGone, err)
	case dbusx.Unowned(err):
		return fmt.Errorf("%w: %w", ErrNoMail, err)
	}
	return err
}

// clientError names a failure of lys-mail-client's: ErrMessageGone for
// a message lys-mail no longer holds, ErrNoClient when no client owns or
// activates the name.
func clientError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, mailapi.ErrNoSuchMessage):
		return fmt.Errorf("%w: %w", ErrMessageGone, err)
	case dbusx.Unowned(err):
		return fmt.Errorf("%w: %w", ErrNoClient, err)
	}
	return err
}

// Search lists at most limit of the messages matching terms, newest
// first.
func (b Bus) Search(ctx context.Context, terms string, limit uint32) ([]mailapi.Summary, error) {
	out, err := b.client.Search(ctx, terms, mailapi.Filter{}, 0, limit)
	return out, mailError(err)
}

// From lists at most limit of the messages addr sent, newest first.
func (b Bus) From(ctx context.Context, addr string, limit uint32) ([]mailapi.Summary, error) {
	out, err := b.client.From(ctx, addr, mailapi.Filter{}, mailapi.Cursor{}, limit)
	return out, mailError(err)
}

// Addresses lists at most limit of the addresses lys-mail holds that
// terms begin, those the user writes to most first.
func (b Bus) Addresses(ctx context.Context, terms string, limit uint32) ([]mailapi.Address, error) {
	out, err := b.client.Addresses(ctx, terms, limit)
	return out, mailError(err)
}

// ByMessageID is the id of the message lys-mail holds of that
// Message-ID: ErrMessageGone when it holds none.
func (b Bus) ByMessageID(ctx context.Context, messageID string) (int64, error) {
	id, err := b.client.ByMessageID(ctx, messageID)
	return id, mailError(err)
}

// Unread lists at most limit of every account's newest unread inbox
// messages, newest first: one call per account.
func (b Bus) Unread(ctx context.Context, limit uint32) ([]mailapi.Summary, error) {
	accounts, err := b.client.Accounts(ctx)
	if err != nil {
		return nil, mailError(err)
	}
	var all []mailapi.Summary
	for _, a := range accounts {
		newest, err := b.client.NewestUnread(ctx, a.ID, mailapi.Inbox, limit)
		if err != nil {
			return nil, mailError(err)
		}
		all = append(all, newest...)
	}
	slices.SortStableFunc(all, func(x, y mailapi.Summary) int {
		return cmp.Or(cmp.Compare(y.Date, x.Date), cmp.Compare(y.ID, x.ID))
	})
	return all[:min(len(all), int(limit))], nil
}

// Envelope is message id's header.
func (b Bus) Envelope(ctx context.Context, id int64) (mailapi.Envelope, error) {
	env, err := b.client.Envelope(ctx, id)
	return env, mailError(err)
}

// Display is message id as lys-mail makes it safe to show, remote
// pictures blocked.
func (b Bus) Display(ctx context.Context, id int64) (mailapi.Shown, error) {
	s, err := b.client.Display(ctx, id)
	return s, mailError(err)
}

// DisplayWithRemote is message id as Display, its remote pictures
// fetched.
func (b Bus) DisplayWithRemote(ctx context.Context, id int64) (mailapi.Shown, error) {
	s, err := b.client.DisplayWithRemote(ctx, id)
	return s, mailError(err)
}

// Attachment is part of message id, decoded.
func (b Bus) Attachment(ctx context.Context, id int64, part string) (*os.File, error) {
	f, err := b.client.Attachment(ctx, id, part)
	return f, mailError(err)
}

// SetRead marks the messages read, or unread.
func (b Bus) SetRead(ctx context.Context, ids []int64, read bool) error {
	return mailError(b.client.MarkRead(ctx, ids, read))
}

// Flag flags the messages, or takes their flag off.
func (b Bus) Flag(ctx context.Context, ids []int64, flagged bool) error {
	return mailError(b.client.Flag(ctx, ids, flagged))
}

// MoveTo moves the messages to their accounts' folders of role, and
// says where each came from, which Restore takes them back to.
func (b Bus) MoveTo(ctx context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	out, err := b.client.MoveTo(ctx, ids, role)
	return out, mailError(err)
}

// Restore moves each message back to the folder it was moved from.
func (b Bus) Restore(ctx context.Context, moved []mailapi.Moved) error {
	byFolder := map[string][]int64{}
	folders := make([]string, 0, len(moved))
	for _, m := range moved {
		if _, ok := byFolder[m.From]; !ok {
			folders = append(folders, m.From)
		}
		byFolder[m.From] = append(byFolder[m.From], m.ID)
	}
	for _, f := range folders {
		if _, err := b.client.Move(ctx, byFolder[f], f); err != nil {
			return mailError(err)
		}
	}
	return nil
}

// Answer starts a reply, reply-all or forward of message id in
// lys-mail-client, raised with token.
func (b Bus) Answer(ctx context.Context, how mailapi.Answer, id int64, token string) error {
	return clientError(b.app.Answer(ctx, how, id, token))
}

// NewMessage is a message to begin in lys-mail-client, with the files at
// Paths attached.
type NewMessage struct {
	To    []string
	Body  string
	Paths []string
}

// Compose opens m in lys-mail-client: each of its files opened here and
// handed over as a descriptor, so the client never opens a path.
func (b Bus) Compose(ctx context.Context, m NewMessage, token string) error {
	files := make([]mailapi.File, 0, len(m.Paths))
	opened := make([]*os.File, 0, len(m.Paths))
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()
	for _, p := range m.Paths {
		f, err := os.Open(p) //nolint:gosec // a file the user picked to send
		if err != nil {
			return fmt.Errorf("send %s by mail: %w", p, err)
		}
		opened = append(opened, f)
		files = append(files, mailapi.File{Name: filepath.Base(p), Data: dbus.UnixFD(intconv.Must[int32](f.Fd()))})
	}
	return clientError(b.app.Compose(ctx, mailapi.NewMessage{To: m.To, Body: m.Body, Files: files}, token))
}

// Attachments lists the attachments message id carries, as Display
// reads them; the message itself is let go unread.
func (b Bus) Attachments(ctx context.Context, id int64) ([]mailapi.Attachment, error) {
	s, err := b.Display(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.Message.Close(); err != nil {
		return nil, fmt.Errorf("message %d: %w", id, err)
	}
	return s.Attachments, nil
}
