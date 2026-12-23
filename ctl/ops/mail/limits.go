package mail

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"os"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mail/mailapi"
)

// limited is the mail of the accounts and folders within the limits. A
// message of any other is one that is not there.
type limited struct {
	mail   mailbox
	limits op.Limits
}

func (l limited) folder(account, folder string) error {
	if err := l.limits.Require(op.Account, account); err != nil {
		return err
	}
	return l.limits.Require(op.Folder, folder)
}

func (l limited) messages(ctx context.Context, messages ...int64) error {
	for _, message := range messages {
		if _, err := l.Envelope(ctx, message); err != nil {
			return err
		}
	}
	return nil
}

// within is the messages of the list that are within the limits. A summary
// does not tell its folder, which is asked for.
func (l limited) within(ctx context.Context, list []mailapi.Summary) ([]mailapi.Summary, error) {
	kept := make([]mailapi.Summary, 0, len(list))
	for _, s := range list {
		if !l.limits(op.Account, s.Account) {
			continue
		}
		envelope, err := l.mail.Envelope(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		if l.limits(op.Folder, envelope.Folder) {
			kept = append(kept, s)
		}
	}
	return kept, nil
}

func (l limited) Accounts(ctx context.Context) ([]mailapi.Account, error) {
	all, err := l.mail.Accounts(ctx)
	return slices.DeleteFunc(all, func(a mailapi.Account) bool { return !l.limits(op.Account, a.ID) }), err
}

func (l limited) Folders(ctx context.Context, account string) ([]mailapi.Folder, error) {
	if err := l.limits.Require(op.Account, account); err != nil {
		return nil, err
	}
	all, err := l.mail.Folders(ctx, account)
	return slices.DeleteFunc(all, func(f mailapi.Folder) bool { return !l.limits(op.Folder, f.Name) }), err
}

func (l limited) Identities(ctx context.Context) ([]mailapi.Identity, error) {
	all, err := l.mail.Identities(ctx)
	return slices.DeleteFunc(all, func(i mailapi.Identity) bool { return !l.limits(op.Account, i.Account) }), err
}

func (l limited) Sync(ctx context.Context, account string) error {
	if err := l.limits.Require(op.Account, account); err != nil {
		return err
	}
	return l.mail.Sync(ctx, account)
}

func (l limited) SignIn(ctx context.Context, account string) (string, error) {
	if err := l.limits.Require(op.Account, account); err != nil {
		return "", err
	}
	return l.mail.SignIn(ctx, account)
}

// Inboxes puts the inboxes together itself, so that a page is as long as it
// is asked for and the next one goes on where it ends.
func (l limited) Inboxes(ctx context.Context, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	held, err := foldersOf(ctx, l, "")
	if err != nil {
		return nil, err
	}
	return newest(ctx, l.mail, held, mailapi.RoleInbox, only, after, limit)
}

func (l limited) Page(ctx context.Context, account, folder string, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	if err := l.folder(account, folder); err != nil {
		return nil, err
	}
	return l.mail.Page(ctx, account, folder, only, after, limit)
}

// Search goes on until it has as many messages as it is asked for: a short
// page is the last one.
func (l limited) Search(ctx context.Context, terms string, only mailapi.Filter, before int64, limit uint32) ([]mailapi.Summary, error) {
	var found []mailapi.Summary
	for {
		page, err := l.mail.Search(ctx, terms, only, before, limit)
		if err != nil {
			return nil, err
		}
		kept, err := l.within(ctx, page)
		if err != nil {
			return nil, err
		}
		found = append(found, kept...)
		if len(page) == 0 || len(page) < int(limit) || len(found) >= int(limit) {
			return found[:min(len(found), int(limit))], nil
		}
		before = page[len(page)-1].ID
	}
}

func (l limited) Thread(ctx context.Context, thread int64, limit uint32) ([]mailapi.Summary, error) {
	all, err := l.mail.Thread(ctx, thread, limit)
	if err != nil {
		return nil, err
	}
	return l.within(ctx, all)
}

func (l limited) Envelope(ctx context.Context, message int64) (mailapi.Envelope, error) {
	envelope, err := l.mail.Envelope(ctx, message)
	if err == nil && l.folder(envelope.Account, envelope.Folder) != nil {
		return mailapi.Envelope{}, fmt.Errorf("find message %d: %w", message, mailapi.ErrNoSuchMessage)
	}
	return envelope, err
}

func (l limited) Body(ctx context.Context, message int64) (mailapi.Body, error) {
	if err := l.messages(ctx, message); err != nil {
		return mailapi.Body{}, err
	}
	return l.mail.Body(ctx, message)
}

func (l limited) Source(ctx context.Context, message int64) (*os.File, error) {
	if err := l.messages(ctx, message); err != nil {
		return nil, err
	}
	return l.mail.Source(ctx, message)
}

func (l limited) Display(ctx context.Context, message int64) (mailapi.Shown, error) {
	if err := l.messages(ctx, message); err != nil {
		return mailapi.Shown{}, err
	}
	return l.mail.Display(ctx, message)
}

func (l limited) DisplayWithRemote(ctx context.Context, message int64) (mailapi.Shown, error) {
	if err := l.messages(ctx, message); err != nil {
		return mailapi.Shown{}, err
	}
	return l.mail.DisplayWithRemote(ctx, message)
}

func (l limited) Attachment(ctx context.Context, message int64, part string) (*os.File, error) {
	if err := l.messages(ctx, message); err != nil {
		return nil, err
	}
	return l.mail.Attachment(ctx, message, part)
}

func (l limited) Draft(ctx context.Context, message int64) (mailapi.Resumed, error) {
	if err := l.messages(ctx, message); err != nil {
		return mailapi.Resumed{}, err
	}
	return l.mail.Draft(ctx, message)
}

func (l limited) MarkRead(ctx context.Context, messages []int64, read bool) error {
	if err := l.messages(ctx, messages...); err != nil {
		return err
	}
	return l.mail.MarkRead(ctx, messages, read)
}

func (l limited) Flag(ctx context.Context, messages []int64, flagged bool) error {
	if err := l.messages(ctx, messages...); err != nil {
		return err
	}
	return l.mail.Flag(ctx, messages, flagged)
}

func (l limited) Move(ctx context.Context, messages []int64, folder string) ([]mailapi.Moved, error) {
	if err := l.limits.Require(op.Folder, folder); err != nil {
		return nil, err
	}
	if err := l.messages(ctx, messages...); err != nil {
		return nil, err
	}
	return l.mail.Move(ctx, messages, folder)
}

func (l limited) MoveTo(ctx context.Context, messages []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	if err := l.messages(ctx, messages...); err != nil {
		return nil, err
	}
	return l.mail.MoveTo(ctx, messages, role)
}

func (l limited) Delete(ctx context.Context, messages []int64) error {
	if err := l.messages(ctx, messages...); err != nil {
		return err
	}
	return l.mail.Delete(ctx, messages)
}

func (l limited) Send(ctx context.Context, message mailapi.Draft) ([]string, error) {
	if err := l.written(ctx, message); err != nil {
		return nil, err
	}
	return l.mail.Send(ctx, message)
}

func (l limited) SaveDraft(ctx context.Context, message mailapi.Draft) (mailapi.Saved, error) {
	if err := l.written(ctx, message); err != nil {
		return mailapi.Saved{}, err
	}
	return l.mail.SaveDraft(ctx, message)
}

// written checks the account that a message goes out from and the messages
// that it takes something of or replaces.
func (l limited) written(ctx context.Context, message mailapi.Draft) error {
	if err := l.limits.Require(op.Account, message.Account); err != nil {
		return err
	}
	named := []int64{message.Reply, message.Replaces}
	for _, part := range message.Parts {
		named = append(named, part.Message)
	}
	slices.Sort(named)
	return l.messages(ctx, slices.DeleteFunc(slices.Compact(named), func(id int64) bool { return id == 0 })...)
}

func (l limited) NewMail(ctx context.Context) iter.Seq2[mailapi.NewMailEvent, error] {
	return following(l.mail.NewMail(ctx), func(e mailapi.NewMailEvent) bool { return l.folder(e.Account, e.Folder) == nil })
}

func (l limited) Counts(ctx context.Context) iter.Seq2[mailapi.CountsEvent, error] {
	return following(l.mail.Counts(ctx), func(e mailapi.CountsEvent) bool { return l.folder(e.Account, e.Folder) == nil })
}

func following[T any](events iter.Seq2[T, error], within func(T) bool) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for event, err := range events {
			if err == nil && !within(event) {
				continue
			}
			if !yield(event, err) {
				return
			}
		}
	}
}

// limitedWindow is the mail client, which shows the messages that on holds.
type limitedWindow struct {
	window window
	on     op.Service[mailbox]
}

func (l limitedWindow) holds(ctx context.Context, message int64) error {
	m, err := l.on.Dial(ctx)
	if err != nil {
		return err
	}
	_, err = m.Envelope(ctx, message)
	return err
}

func (l limitedWindow) Open(ctx context.Context, message int64, token string) error {
	if err := l.holds(ctx, message); err != nil {
		return err
	}
	return l.window.Open(ctx, message, token)
}

func (l limitedWindow) Answer(ctx context.Context, how mailapi.Answer, message int64, token string) error {
	if err := l.holds(ctx, message); err != nil {
		return err
	}
	return l.window.Answer(ctx, how, message, token)
}

func (l limitedWindow) Compose(ctx context.Context, m mailapi.NewMessage, token string) error {
	return l.window.Compose(ctx, m, token)
}

// newest is the page of the newest messages of the folders with a role.
func newest(ctx context.Context, m mailbox, folders []Folder, role mailapi.Role, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	var all []mailapi.Summary
	for _, f := range folders {
		if f.Role != role {
			continue
		}
		page, err := m.Page(ctx, f.Account, f.Name, only, after, limit)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
	}
	slices.SortFunc(all, func(a, b mailapi.Summary) int {
		return cmp.Or(cmp.Compare(b.Date, a.Date), cmp.Compare(b.ID, a.ID))
	})
	return all[:min(len(all), int(limit))], nil
}
