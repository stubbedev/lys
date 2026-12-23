package imapsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

var (
	rawSection    = &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: body.MaxMessage + 1}}
	headerOnly    = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true, Partial: &imap.SectionPartial{Size: header.MaxHeader}}
	prefetchSizes = &imap.FetchOptions{UID: true, RFC822Size: true}
	prefetchRaws  = &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{rawSection}}
)

func (e *Engine) cached(folder string) rawcache.Folder {
	return rawcache.Folder{Account: e.cfg.Account.ID, Name: folder}
}

func (e *Engine) cacheKey(f store.Folder, uid store.UID) rawcache.Key {
	return rawcache.Key{Folder: e.cached(f.Name), Validity: f.State.UIDValidity, UID: uid}
}

func (e *Engine) removeUIDs(ctx context.Context, folder store.FolderID, name string, uids []store.UID) error {
	if err := e.cfg.Store.RemoveUIDs(ctx, folder, uids); err != nil {
		return err
	}
	return e.cfg.Cache.Remove(e.cached(name), uids)
}

func (e *Engine) keep(key rawcache.Key, raw []byte) {
	if err := e.cfg.Cache.Put(key, raw); err != nil {
		e.cfg.Log.Printf("lys-mail: account %s: %v; the message is fetched again next time", e.cfg.Account.ID, err)
	}
}

func (e *Engine) folderOf(ctx context.Context, loc store.Location, what string) (store.Folder, error) {
	if loc.Account != e.id {
		return store.Folder{}, &Error{Account: e.cfg.Account.ID, Folder: loc.Name, Op: fmt.Sprintf("%s %d", what, loc.ID), Err: ErrForeign}
	}
	f, err := e.cfg.Store.Folder(ctx, loc.Folder)
	if err != nil {
		return store.Folder{}, e.fail(loc.Name, fmt.Sprintf("%s %d", what, loc.ID), err)
	}
	return f, nil
}

func (e *Engine) fetch(ctx context.Context, loc store.Location, f store.Folder, section *imap.FetchItemBodySection, what string) ([]byte, error) {
	var raw []byte
	err := e.do(ctx, what, func(_ context.Context, c *conn) error {
		sel, err := c.examine(f.Name)
		if err != nil {
			return err
		}
		op := fmt.Sprintf("fetch uid %d", loc.UID)
		if sel.UIDValidity != f.State.UIDValidity {
			return e.fail(f.Name, op, fmt.Errorf("%w: the folder's UIDVALIDITY is %d, not the %d it was read under", store.ErrNotFound, sel.UIDValidity, f.State.UIDValidity))
		}
		bufs, err := c.c.Fetch(imap.UIDSetNum(imap.UID(loc.UID)), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
		if err != nil {
			return e.fail(f.Name, op, err)
		}
		if len(bufs) == 0 {
			return e.fail(f.Name, op, store.ErrNotFound)
		}
		raw = bufs[0].FindBodySection(section)
		return nil
	})
	return raw, err
}

func (e *Engine) Raw(ctx context.Context, loc store.Location) ([]byte, error) {
	f, err := e.folderOf(ctx, loc, "read message")
	if err != nil {
		return nil, err
	}
	key := e.cacheKey(f, loc.UID)
	raw, ok, err := e.cfg.Cache.Get(key)
	if err != nil {
		return nil, e.fail(f.Name, fmt.Sprintf("read message %d", loc.ID), err)
	}
	if ok {
		return raw, nil
	}
	raw, err = e.fetch(ctx, loc, f, rawSection, "read a message")
	if err != nil {
		return nil, err
	}
	if len(raw) > body.MaxMessage {
		return nil, e.fail(f.Name, fmt.Sprintf("fetch uid %d", loc.UID), body.ErrTooLarge)
	}
	e.keep(key, raw)
	return raw, nil
}

func (e *Engine) Header(ctx context.Context, loc store.Location) ([]byte, error) {
	f, err := e.folderOf(ctx, loc, "read the header of message")
	if err != nil {
		return nil, err
	}
	return e.fetch(ctx, loc, f, headerOnly, "read a message's header")
}

func (c *conn) prefetch(ctx context.Context, folder store.FolderID) error {
	e := c.e
	budget := e.cfg.Prefetch
	if budget.Messages == 0 || budget.Bytes == 0 {
		return nil
	}
	f, err := e.cfg.Store.Folder(ctx, folder)
	if err != nil {
		return e.fail("", "read the folder to prefetch", err)
	}
	unread, err := e.cfg.Store.Page(ctx, folder, store.Filter{Read: mailapi.ReadUnread}, nil, budget.Messages)
	if err != nil {
		return e.fail(f.Name, "list the messages to prefetch", err)
	}
	if len(unread) == 0 {
		return nil
	}
	ids := make([]store.MessageID, len(unread))
	for i, m := range unread {
		ids[i] = m.ID
	}
	locs, err := e.cfg.Store.Locate(ctx, ids)
	if err != nil {
		return e.fail(f.Name, "list the messages to prefetch", err)
	}
	var missing imap.UIDSet
	for _, l := range locs {
		if !e.cfg.Cache.Has(e.cacheKey(f, l.UID)) {
			missing.AddNum(imap.UID(l.UID))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sizes, err := c.c.Fetch(missing, prefetchSizes).Collect()
	if err != nil {
		return e.fail(f.Name, "measure the messages to prefetch", err)
	}
	slices.SortFunc(sizes, func(a, b *imapclient.FetchMessageBuffer) int { return cmp.Compare(b.UID, a.UID) })
	var picked imap.UIDSet
	left := budget.Bytes
	for _, s := range sizes {
		if s.RFC822Size > body.MaxMessage || s.RFC822Size > left {
			continue
		}
		left -= s.RFC822Size
		picked.AddNum(s.UID)
	}
	if len(picked) == 0 {
		return nil
	}
	if err := c.cacheEach(f, picked); err != nil {
		return e.fail(f.Name, "prefetch messages "+picked.String(), err)
	}
	return nil
}

func (c *conn) cacheEach(f store.Folder, uids imap.UIDSet) error {
	cmd := c.c.Fetch(uids, prefetchRaws)
	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		r, err := msg.Collect()
		if err != nil {
			return errors.Join(err, cmd.Close())
		}
		if raw := r.FindBodySection(rawSection); raw != nil && len(raw) <= body.MaxMessage {
			c.e.keep(c.e.cacheKey(f, store.UID(r.UID)), raw)
		}
	}
	return cmd.Close()
}
