package mailbus

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/memfd"
	"github.com/stubbedev/lys/lib/textsearch"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
)

func pageLimit(limit uint32) *dbus.Error {
	if limit < 1 || limit > store.MaxPage {
		return dbusx.InvalidArgs(fmt.Sprintf("a limit of %d is not within 1 to %d", limit, store.MaxPage))
	}
	return nil
}

func cursor(c mailapi.Cursor) (*store.Cursor, *dbus.Error) {
	switch {
	case c.ID < 0:
		return nil, dbusx.InvalidArgs(fmt.Sprintf("a cursor at message %d", c.ID))
	case c.First():
		return nil, nil
	default:
		at := store.Cursor{Date: time.Unix(c.Date, 0).UTC(), ID: store.MessageID(c.ID)}
		return &at, nil
	}
}

func instant(unix int64) time.Time {
	if unix == 0 {
		return time.Time{}
	}
	return time.Unix(unix, 0).UTC()
}

func filter(f mailapi.Filter) (store.Filter, *dbus.Error) {
	if err := f.Valid(); err != nil {
		return store.Filter{}, dbusx.InvalidArgs(fmt.Sprintf("a filter %+v: %v", f, err))
	}
	return store.Filter{Read: f.Read, Flagged: f.Flagged, Attachments: f.Attachments, Since: instant(f.Since), Before: instant(f.Before)}, nil
}

func (m methods) Page(id, folder string, which mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	e, derr := m.s.find(id)
	if derr != nil {
		return nil, derr
	}
	if derr := pageLimit(limit); derr != nil {
		return nil, derr
	}
	at, derr := cursor(after)
	if derr != nil {
		return nil, derr
	}
	only, derr := filter(which)
	if derr != nil {
		return nil, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	f, derr := m.folder(ctx, e, folder)
	if derr != nil {
		return nil, derr
	}
	list, err := m.s.store.Page(ctx, f.ID, only, at, int(limit))
	if err != nil {
		return nil, failed(fmt.Errorf("account %s: %w", id, err))
	}
	return summaries(list), nil
}

func (m methods) Inboxes(which mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	if derr := pageLimit(limit); derr != nil {
		return nil, derr
	}
	at, derr := cursor(after)
	if derr != nil {
		return nil, derr
	}
	only, derr := filter(which)
	if derr != nil {
		return nil, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	running := m.s.entries()
	folders := make([]store.FolderID, 0, len(running))
	for _, e := range running {
		f, err := m.s.store.FolderByName(ctx, e.engine.AccountID(), mailapi.Inbox)
		switch {
		case errors.Is(err, store.ErrNotFound):
			continue
		case err != nil:
			return nil, failed(fmt.Errorf("account %s: %w", e.account.ID, err))
		}
		folders = append(folders, f.ID)
	}
	list, err := m.s.store.Merged(ctx, folders, only, at, int(limit))
	if err != nil {
		return nil, failed(fmt.Errorf("every inbox: %w", err))
	}
	return summaries(list), nil
}

func (m methods) Thread(thread int64, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	if derr := pageLimit(limit); derr != nil {
		return nil, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	list, err := m.s.store.Thread(ctx, store.ThreadID(thread), int(limit))
	if err != nil {
		return nil, failed(err)
	}
	return summaries(list), nil
}

func sealed(name string, data []byte) (*os.File, error) {
	fd, err := memfd.Sealed(name, data)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

type refine func(ctx context.Context, f fetched, shown body.Display) (body.Display, error)

func blocked(_ context.Context, _ fetched, shown body.Display) (body.Display, error) {
	return shown, nil
}

func (m methods) withRemote(ctx context.Context, f fetched, shown body.Display) (body.Display, error) {
	return shown.WithRemote(m.fetchRemote(ctx, f.what, shown.Remote))
}

// fetchRemote is the pictures that come of addresses, for what is shown; the
// log has why others did not.
func (m methods) fetchRemote(ctx context.Context, what string, addresses []string) []body.Resource {
	if len(addresses) == 0 {
		return nil
	}
	pictures, err := m.s.remote.Fetch(ctx, addresses)
	if err != nil {
		m.s.log.Printf("lys-mail: %s: its remote content: %v", what, err)
	}
	return pictures
}

func (m methods) RemotePictures(id int64, addresses []string) (*os.File, *dbus.Error) {
	if err := body.CheckRemote(addresses); err != nil {
		return nil, dbusx.InvalidArgs(err.Error())
	}
	ctx, cancel := callContext()
	defer cancel()
	what := fmt.Sprintf("message %d", id)
	pictures, err := body.RemotePictures(addresses, m.fetchRemote(ctx, what, addresses))
	if err != nil {
		return nil, failed(fmt.Errorf("%s: its remote pictures: %w", what, err))
	}
	file, err := sealed(fmt.Sprintf("lys-mail pictures of message %d", id), pictures)
	if err != nil {
		return nil, failed(fmt.Errorf("%s: its remote pictures: %w", what, err))
	}
	return file, nil
}

func (m methods) Display(id int64) (*os.File, []string, []mailapi.Attachment, *dbus.Error) {
	return m.display(id, blocked)
}

func (m methods) DisplayWithRemote(id int64) (*os.File, []string, []mailapi.Attachment, *dbus.Error) {
	return m.display(id, m.withRemote)
}

func (m methods) display(id int64, then refine) (*os.File, []string, []mailapi.Attachment, *dbus.Error) {
	ctx, cancel := callContext()
	defer cancel()
	f, derr := m.raw(ctx, id)
	if derr != nil {
		return nil, nil, nil, derr
	}
	shown, err := m.s.parser.Display(ctx, f.raw)
	if err == nil {
		shown, err = then(ctx, f, shown)
	}
	if err != nil {
		return nil, nil, nil, f.failed(err)
	}
	if len(shown.Skipped) > 0 {
		m.s.log.Printf("lys-mail: %s: its header skips %d lines that are no field: %q", f.what, len(shown.Skipped), shown.Skipped)
	}
	file, err := sealed(fmt.Sprintf("lys-mail message %d", id), shown.Message)
	if err != nil {
		return nil, nil, nil, f.failed(err)
	}
	return file, shown.Remote, attachments(shown.Attachments), nil
}

func (m methods) Source(id int64) (*os.File, *dbus.Error) {
	ctx, cancel := callContext()
	defer cancel()
	f, derr := m.raw(ctx, id)
	if derr != nil {
		return nil, derr
	}
	file, err := sealed(fmt.Sprintf("lys-mail message %d source", id), f.raw)
	if err != nil {
		return nil, f.failed(err)
	}
	return file, nil
}

func (m methods) Attachment(id int64, part string) (*os.File, *dbus.Error) {
	if !body.ValidPart(part) {
		return nil, dbusx.InvalidArgs(fmt.Sprintf("message %d: part %q is no part's name", id, part))
	}
	ctx, cancel := callContext()
	defer cancel()
	f, derr := m.raw(ctx, id)
	if derr != nil {
		return nil, derr
	}
	data, err := m.s.parser.Part(ctx, f.raw, part)
	if errors.Is(err, body.ErrNoPart) {
		return nil, dbusx.InvalidArgs(fmt.Sprintf("%s: %v", f.what, err))
	}
	if err != nil {
		return nil, f.failed(err)
	}
	file, err := sealed(fmt.Sprintf("lys-mail message %d part %s", id, part), data)
	if err != nil {
		return nil, f.failed(err)
	}
	return file, nil
}

func (m methods) Flag(ids []int64, flagged bool) *dbus.Error {
	return m.each(ids, func(ctx context.Context, e Engine, locs []store.Location) error {
		return e.SetFlagged(ctx, locs, flagged)
	})
}

func (m methods) move(ids []int64, to imapsync.Destination) ([]mailapi.Moved, *dbus.Error) {
	var out []mailapi.Moved
	derr := m.each(ids, func(ctx context.Context, e Engine, locs []store.Location) error {
		moved, err := e.Move(ctx, locs, to)
		for _, mv := range moved {
			out = append(out, mailapi.Moved{ID: int64(mv.ID), From: mv.From})
		}
		return err
	})
	if derr != nil {
		return nil, derr
	}
	if out == nil {
		out = []mailapi.Moved{}
	}
	return out, nil
}

func (m methods) Move(ids []int64, folder string) ([]mailapi.Moved, *dbus.Error) {
	if folder == "" {
		return nil, dbusx.InvalidArgs("a move to no folder")
	}
	return m.move(ids, imapsync.ToFolder(folder))
}

func (m methods) MoveTo(ids []int64, role string) ([]mailapi.Moved, *dbus.Error) {
	r, err := mailapi.ParseRole(role)
	if err != nil || r == mailapi.RoleNone {
		return nil, dbusx.InvalidArgs(fmt.Sprintf("a move to the folder of role %q: want inbox, archive, trash, sent, drafts or junk", role))
	}
	return m.move(ids, imapsync.ToRole(r))
}

func (m methods) Search(terms string, which mailapi.Filter, before int64, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	return searched(terms, which, limit, func(ctx context.Context, only store.Filter, limit int) ([]mailapi.Summary, error) {
		list, err := m.s.store.Search(ctx, terms, only, store.MessageID(before), limit)
		return summaries(list), err
	})
}

func (m methods) Find(terms string, which mailapi.Filter, at mailapi.Place, limit uint32) (mailapi.Found, *dbus.Error) {
	return searched(terms, which, limit, func(ctx context.Context, only store.Filter, limit int) (mailapi.Found, error) {
		found, err := m.s.store.Find(ctx, terms, only, store.Place{Before: store.MessageID(at.Before), Reach: textsearch.Reach{Instead: at.Instead, Holding: at.Holding}}, limit)
		reach := found.Next.Reach
		return mailapi.Found{
			Messages: summaries(found.Messages), Parts: uint32(found.Parts), //nolint:gosec // no more than limit
			Next: mailapi.Place{Before: int64(found.Next.Before), Instead: reach.Instead, Holding: reach.Holding},
		}, err
	})
}

// searched answers a search for terms with what do finds.
func searched[T any](terms string, which mailapi.Filter, limit uint32, do func(ctx context.Context, only store.Filter, limit int) (T, error)) (out T, derr *dbus.Error) {
	if derr := pageLimit(limit); derr != nil {
		return out, derr
	}
	if strings.TrimSpace(terms) == "" {
		return out, dbusx.InvalidArgs("an empty search")
	}
	only, derr := filter(which)
	if derr != nil {
		return out, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	found, err := do(ctx, only, int(limit))
	if err != nil {
		return out, failed(err)
	}
	return found, nil
}

func (m methods) From(addr string, which mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	if derr := pageLimit(limit); derr != nil {
		return nil, derr
	}
	at, derr := cursor(after)
	if derr != nil {
		return nil, derr
	}
	only, derr := filter(which)
	if derr != nil {
		return nil, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	list, err := m.s.store.From(ctx, addr, only, at, int(limit))
	if err != nil {
		return nil, failed(err)
	}
	return summaries(list), nil
}

func noMessageID(s string) *dbus.Error {
	return dbusx.InvalidArgs(fmt.Sprintf("%q is no Message-ID", s))
}

func (m methods) ByMessageID(messageID string) (int64, *dbus.Error) {
	id, ok := header.MessageID(messageID)
	if !ok {
		return 0, noMessageID(messageID)
	}
	ctx, cancel := callContext()
	defer cancel()
	found, err := m.s.store.ByMessageID(ctx, id)
	if err != nil {
		return 0, failed(err)
	}
	return int64(found), nil
}

func (m methods) Linked(account, messageID string) (int64, *dbus.Error) {
	id, ok := header.MessageID(messageID)
	if !ok {
		return 0, noMessageID(messageID)
	}
	e, derr := m.s.find(account)
	if derr != nil {
		return 0, derr
	}
	ctx, cancel := callContext()
	defer cancel()
	copies, err := m.s.store.Copies(ctx, e.engine.AccountID(), id)
	switch {
	case err != nil:
		return 0, failed(err)
	case len(copies) == 0:
		return 0, failed(fmt.Errorf("account %s: message <%s>: %w", account, id, store.ErrNotFound))
	}
	return int64(copies[0].ID), nil
}
