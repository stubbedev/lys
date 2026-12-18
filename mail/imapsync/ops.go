package imapsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
)

var (
	ErrNoRole       = errors.New("the account has no such folder")
	ErrNotPermanent = errors.New("the server cannot expunge single messages (no UIDPLUS)")
	ErrForeign      = errors.New("the message belongs to another account")
)

type group struct {
	folder store.FolderID
	name   string
	locs   []store.Location
}

func (e *Engine) groups(locs []store.Location) ([]group, error) {
	sorted := slices.SortedFunc(slices.Values(locs), func(a, b store.Location) int {
		return cmp.Or(cmp.Compare(a.Folder, b.Folder), cmp.Compare(a.UID, b.UID))
	})
	var out []group
	for _, l := range sorted {
		if l.Account != e.id {
			return nil, &Error{Account: e.cfg.Account.ID, Folder: l.Name, Op: fmt.Sprintf("act on message %d", l.ID), Err: ErrForeign}
		}
		if len(out) == 0 || out[len(out)-1].folder != l.Folder {
			out = append(out, group{folder: l.Folder, name: l.Name})
		}
		out[len(out)-1].locs = append(out[len(out)-1].locs, l)
	}
	return out, nil
}

func (g group) uids() imap.UIDSet {
	var set imap.UIDSet
	for _, l := range g.locs {
		set.AddNum(imap.UID(l.UID))
	}
	return set
}

func (g group) storeUIDs() []store.UID {
	out := make([]store.UID, len(g.locs))
	for i, l := range g.locs {
		out[i] = l.UID
	}
	return out
}

func (e *Engine) counts(ctx context.Context, folder store.FolderID) error {
	f, err := e.cfg.Store.Folder(ctx, folder)
	if err != nil {
		return e.fail("", "read the folder", err)
	}
	e.cfg.Events.Counts(e.cfg.Account.ID, f.Name, f.Unread)
	return nil
}

type flagChange struct {
	flag store.Flags
	set  bool
	what string
}

func (e *Engine) SetSeen(ctx context.Context, locs []store.Location, seen bool) error {
	what := "mark unread"
	if seen {
		what = "mark read"
	}
	return e.setFlag(ctx, locs, flagChange{flag: store.FlagSeen, set: seen, what: what})
}

func (e *Engine) SetFlagged(ctx context.Context, locs []store.Location, flagged bool) error {
	what := "unflag"
	if flagged {
		what = "flag"
	}
	return e.setFlag(ctx, locs, flagChange{flag: store.FlagFlagged, set: flagged, what: what})
}

func (e *Engine) setFlag(ctx context.Context, locs []store.Location, ch flagChange) error {
	groups, err := e.groups(locs)
	if err != nil {
		return err
	}
	ids := make([]store.MessageID, len(locs))
	for i, l := range locs {
		ids[i] = l.ID
	}
	if err := e.cfg.Store.ChangeFlags(ctx, ids, ch.flag, ch.set); err != nil {
		return e.fail("", ch.what, err)
	}
	for _, g := range groups {
		if err := e.counts(ctx, g.folder); err != nil {
			return err
		}
	}
	signal(e.dirty)
	return nil
}

func (c *conn) push(ctx context.Context) error {
	e := c.e
	pending, err := e.cfg.Store.Pending(ctx, e.id)
	if err != nil {
		return e.fail("", "read the flag changes the server has yet to hear", err)
	}
	for len(pending) > 0 {
		n := 1
		for n < len(pending) && pending[n].Folder == pending[0].Folder {
			n++
		}
		if err := c.pushFolder(ctx, pending[:n]); err != nil {
			return err
		}
		pending = pending[n:]
	}
	return nil
}

func (c *conn) pushFolder(ctx context.Context, pending []store.Pending) error {
	e := c.e
	name, folder := pending[0].Name, pending[0].Folder
	const what = "send the flags changed here"
	refused := func(err error) error {
		e.cfg.Log.Printf("lys-mail: %v; the server keeps its flags", err)
		if err := e.cfg.Store.Pushed(ctx, pending); err != nil {
			return e.fail(name, what, err)
		}
		return nil
	}
	if _, err := c.selectFolder(name); err != nil {
		if _, ok := errors.AsType[*imap.Error](err); ok {
			return refused(err)
		}
		return err
	}
	for _, m := range imapFlags {
		var add, del imap.UIDSet
		for _, p := range pending {
			switch {
			case p.Changed&m.store == 0:
			case p.Flags&m.store != 0:
				add.AddNum(imap.UID(p.UID))
			default:
				del.AddNum(imap.UID(p.UID))
			}
		}
		for _, change := range []struct {
			uids imap.UIDSet
			op   imap.StoreFlagsOp
		}{{add, imap.StoreFlagsAdd}, {del, imap.StoreFlagsDel}} {
			if len(change.uids) == 0 {
				continue
			}
			err := c.c.Store(change.uids, &imap.StoreFlags{Op: change.op, Silent: true, Flags: []imap.Flag{m.imap}}, nil).Close()
			if _, ok := errors.AsType[*imap.Error](err); ok {
				if err := refused(e.fail(name, what, err)); err != nil {
					return err
				}
				return c.retake(ctx, folder, name, pending)
			}
			if err != nil {
				return e.fail(name, what, err)
			}
		}
	}
	if err := e.cfg.Store.Pushed(ctx, pending); err != nil {
		return e.fail(name, what, err)
	}
	return nil
}

func (c *conn) retake(ctx context.Context, folder store.FolderID, name string, pending []store.Pending) error {
	e := c.e
	var uids imap.UIDSet
	for _, p := range pending {
		uids.AddNum(imap.UID(p.UID))
	}
	bufs, err := c.c.Fetch(uids, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		return e.fail(name, "fetch the flags the server kept", err)
	}
	updates := make([]store.FlagUpdate, len(bufs))
	for i, b := range bufs {
		updates[i] = store.FlagUpdate{UID: store.UID(b.UID), Flags: flagsOf(b.Flags)}
	}
	if err := e.cfg.Store.SetFlags(ctx, folder, updates); err != nil {
		return e.fail(name, "store the flags the server kept", err)
	}
	return e.counts(ctx, folder)
}

func (e *Engine) folderWithRole(ctx context.Context, role mailapi.Role) (store.Folder, bool, error) {
	folders, err := e.cfg.Store.Folders(ctx, e.id)
	if err != nil {
		return store.Folder{}, false, e.fail("", "list the folders", err)
	}
	for _, f := range folders {
		if f.Role == role {
			return f, true, nil
		}
	}
	return store.Folder{}, false, nil
}

func (e *Engine) move(ctx context.Context, c *conn, g group, to store.Folder, what string) error {
	if _, err := c.selectFolder(g.name); err != nil {
		return err
	}
	if _, err := c.c.Move(g.uids(), to.Name).Wait(); err != nil {
		return e.fail(g.name, fmt.Sprintf("%s to %q", what, to.Name), err)
	}
	if err := e.removeUIDs(ctx, g.folder, g.name, g.storeUIDs()); err != nil {
		return e.fail(g.name, what, err)
	}
	return e.counts(ctx, g.folder)
}

func (e *Engine) Archive(ctx context.Context, locs []store.Location) error {
	groups, err := e.groups(locs)
	if err != nil {
		return err
	}
	archive, ok, err := e.folderWithRole(ctx, mailapi.RoleArchive)
	if err != nil {
		return err
	}
	if !ok {
		return &Error{Account: e.cfg.Account.ID, Op: "archive", Err: fmt.Errorf("%w: archive (set one with archive: in the account)", ErrNoRole)}
	}
	return e.do(ctx, "archive", func(ctx context.Context, c *conn) error {
		for _, g := range groups {
			if g.folder == archive.ID {
				continue
			}
			if err := e.move(ctx, c, g, archive, "archive"); err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) Delete(ctx context.Context, locs []store.Location) error {
	groups, err := e.groups(locs)
	if err != nil {
		return err
	}
	trash, hasTrash, err := e.folderWithRole(ctx, mailapi.RoleTrash)
	if err != nil {
		return err
	}
	return e.do(ctx, "delete", func(ctx context.Context, c *conn) error {
		for _, g := range groups {
			if hasTrash && g.folder != trash.ID {
				if err := e.move(ctx, c, g, trash, "move to the trash"); err != nil {
					return err
				}
				continue
			}
			if err := e.expunge(ctx, c, g); err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) expunge(ctx context.Context, c *conn, g group) error {
	caps := c.caps()
	if !caps.Has(imap.CapUIDPlus) && !caps.Has(imap.CapIMAP4rev2) {
		return e.fail(g.name, "delete", ErrNotPermanent)
	}
	if _, err := c.selectFolder(g.name); err != nil {
		return err
	}
	if err := c.c.Store(g.uids(), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		return e.fail(g.name, "delete", err)
	}
	if err := c.c.UIDExpunge(g.uids()).Close(); err != nil {
		return e.fail(g.name, "delete", err)
	}
	if err := e.removeUIDs(ctx, g.folder, g.name, g.storeUIDs()); err != nil {
		return e.fail(g.name, "delete", err)
	}
	return e.counts(ctx, g.folder)
}

type Destination struct {
	role mailapi.Role
	name string
}

func ToRole(r mailapi.Role) Destination { return Destination{role: r} }

func ToFolder(name string) Destination { return Destination{name: name} }

func (d Destination) String() string {
	if d.name != "" {
		return fmt.Sprintf("folder %q", d.name)
	}
	return fmt.Sprintf("the %s folder", d.role)
}

type Moved struct {
	ID   store.MessageID
	From string
}

func (e *Engine) destination(ctx context.Context, to Destination) (store.Folder, error) {
	if to.name != "" {
		f, err := e.cfg.Store.FolderByName(ctx, e.id, to.name)
		if errors.Is(err, store.ErrNotFound) {
			return store.Folder{}, &Error{Account: e.cfg.Account.ID, Folder: to.name, Op: "move", Err: ErrNoFolder}
		}
		if err != nil {
			return store.Folder{}, e.fail(to.name, "move", err)
		}
		return f, nil
	}
	f, ok, err := e.folderWithRole(ctx, to.role)
	if err != nil {
		return store.Folder{}, err
	}
	if !ok {
		return store.Folder{}, &Error{Account: e.cfg.Account.ID, Op: "move", Err: fmt.Errorf("%w: %s", ErrNoRole, to.role)}
	}
	return f, nil
}

func uidList(set imap.NumSet) []store.UID {
	uids, ok := set.(imap.UIDSet)
	if !ok {
		return nil
	}
	var out []store.UID
	for _, r := range uids {
		for u := r.Start; u <= r.Stop && u != 0; u++ {
			out = append(out, store.UID(u))
		}
	}
	return out
}

func (e *Engine) Move(ctx context.Context, locs []store.Location, to Destination) ([]Moved, error) {
	groups, err := e.groups(locs)
	if err != nil {
		return nil, err
	}
	dest, err := e.destination(ctx, to)
	if err != nil {
		return nil, err
	}
	var moved []Moved
	err = e.do(ctx, "move to "+to.String(), func(ctx context.Context, c *conn) error {
		var landed []store.UID
		var from []string
		for _, g := range groups {
			if g.folder == dest.ID {
				continue
			}
			if _, err := c.selectFolder(g.name); err != nil {
				return err
			}
			data, err := c.c.Move(g.uids(), dest.Name).Wait()
			if err != nil {
				return e.fail(g.name, fmt.Sprintf("move to %q", dest.Name), err)
			}
			if err := e.removeUIDs(ctx, g.folder, g.name, g.storeUIDs()); err != nil {
				return e.fail(g.name, "move", err)
			}
			if err := e.counts(ctx, g.folder); err != nil {
				return err
			}
			if data == nil {
				continue
			}
			for _, u := range uidList(data.DestUIDs) {
				landed, from = append(landed, u), append(from, g.name)
			}
		}
		f, added, err := c.pull(ctx, dest.ID)
		if err != nil {
			return err
		}
		ids, err := e.cfg.Store.IDsByUID(ctx, dest.ID, landed)
		if err != nil {
			return e.fail(dest.Name, "find the messages moved", err)
		}
		mine := make(map[store.MessageID]bool, len(ids))
		for i, u := range landed {
			if id, ok := ids[u]; ok {
				moved = append(moved, Moved{ID: id, From: from[i]})
				mine[id] = true
			}
		}
		added = slices.DeleteFunc(added, func(m store.Summary) bool { return mine[m.ID] })
		if len(added) > 0 {
			e.cfg.Events.NewMail(e.cfg.Account.ID, f.Name, added)
		}
		return nil
	})
	return moved, err
}
