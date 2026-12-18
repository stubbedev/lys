package imapsync

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

const (
	fetchChunk   = 100
	MaxUnseen    = 5000
	snippetRunes = 200
	excerptBytes = body.MaxExcerptInput - header.MaxHeader/4
)

var (
	headerSection = &imap.FetchItemBodySection{
		Specifier:    imap.PartSpecifierHeader,
		HeaderFields: []string{"References", "Content-Type", "Content-Transfer-Encoding"},
		Peek:         true,
	}
	textSection = &imap.FetchItemBodySection{
		Specifier: imap.PartSpecifierText,
		Peek:      true,
		Partial:   &imap.SectionPartial{Size: excerptBytes},
	}
	messageOptions = &imap.FetchOptions{
		UID: true, Flags: true, Envelope: true, InternalDate: true, RFC822Size: true,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
		BodySection:   []*imap.FetchItemBodySection{headerSection, textSection},
	}
)

var imapFlags = []struct {
	imap  imap.Flag
	store store.Flags
}{
	{imap.FlagSeen, store.FlagSeen},
	{imap.FlagAnswered, store.FlagAnswered},
	{imap.FlagFlagged, store.FlagFlagged},
	{imap.FlagDraft, store.FlagDraft},
	{imap.FlagDeleted, store.FlagDeleted},
}

func flagsOf(list []imap.Flag) store.Flags {
	var f store.Flags
	for _, fl := range list {
		for _, m := range imapFlags {
			if strings.EqualFold(string(fl), string(m.imap)) {
				f |= m.store
			}
		}
	}
	return f
}

func (c *conn) selectFolder(name string) (*imap.SelectData, error) {
	return c.enter(name, imap.SelectOptions{})
}

func (c *conn) examine(name string) (*imap.SelectData, error) {
	return c.enter(name, imap.SelectOptions{ReadOnly: true})
}

func (c *conn) resumes(f store.Folder) bool {
	return c.qresync && f.State.UIDValidity != 0 && f.State.HighestModSeq > 0
}

func (c *conn) resume(f store.Folder) (*imap.SelectData, error) {
	if !c.resumes(f) {
		return c.selectFolder(f.Name)
	}
	return c.enter(f.Name, imap.SelectOptions{QResync: &imap.SelectQResync{UIDValidity: f.State.UIDValidity, ModSeq: f.State.HighestModSeq}})
}

func (c *conn) enter(name string, opts imap.SelectOptions) (*imap.SelectData, error) {
	c.mailbox = ""
	opts.CondStore = c.caps().Has(imap.CapCondStore)
	data, err := c.c.Select(name, &opts).Wait()
	if err != nil {
		return nil, c.e.fail(name, "select", err)
	}
	c.mailbox = name
	return data, nil
}

func (c *conn) sync(ctx context.Context, id store.FolderID) error {
	f, added, err := c.pull(ctx, id)
	if err != nil {
		return err
	}
	if len(added) > 0 {
		c.e.cfg.Events.NewMail(c.e.cfg.Account.ID, f.Name, added)
	}
	return nil
}

func (c *conn) pull(ctx context.Context, id store.FolderID) (store.Folder, []store.Summary, error) {
	e := c.e
	f, err := e.cfg.Store.Folder(ctx, id)
	if err != nil {
		return store.Folder{}, nil, e.fail("", "read the folder", err)
	}
	sel, err := c.resume(f)
	if err != nil {
		return store.Folder{}, nil, err
	}
	initial := f.State.UIDValidity != sel.UIDValidity
	if initial && f.State.UIDValidity != 0 {
		e.cfg.Log.Printf("lys-mail: account %s: folder %q: UIDVALIDITY changed from %d to %d; fetching it again", e.cfg.Account.ID, f.Name, f.State.UIDValidity, sel.UIDValidity)
		if err := e.cfg.Store.ResetFolder(ctx, f.ID, store.FolderState{}); err != nil {
			return store.Folder{}, nil, e.fail(f.Name, "forget the folder's old messages", err)
		}
		if err := e.cfg.Cache.DropFolder(e.cached(f.Name)); err != nil {
			return store.Folder{}, nil, e.fail(f.Name, "forget the folder's old messages", err)
		}
	}
	var added []store.Summary
	if initial {
		err = c.initialFetch(ctx, f, sel)
	} else {
		added, err = c.incremental(ctx, f, sel)
	}
	if err != nil {
		return store.Folder{}, nil, err
	}
	state := store.FolderState{UIDValidity: sel.UIDValidity, UIDNext: store.UID(sel.UIDNext)}
	if c.caps().Has(imap.CapCondStore) {
		state.HighestModSeq = sel.HighestModSeq
	}
	if state.UIDNext == 0 {
		if span, ok, err := e.cfg.Store.UIDBounds(ctx, f.ID); err != nil {
			return store.Folder{}, nil, e.fail(f.Name, "read the highest uid", err)
		} else if ok {
			state.UIDNext = span.High + 1
		}
	}
	if err := e.cfg.Store.SetFolderState(ctx, f.ID, state); err != nil {
		return store.Folder{}, nil, e.fail(f.Name, "store the folder state", err)
	}
	after, err := e.cfg.Store.Folder(ctx, f.ID)
	if err != nil {
		return store.Folder{}, nil, e.fail(f.Name, "read the folder", err)
	}
	if initial || after.Unread != f.Unread {
		e.cfg.Events.Counts(e.cfg.Account.ID, f.Name, after.Unread)
	}
	return after, added, nil
}

func newestFirst(uids []imap.UID, limit int) []imap.UID {
	slices.SortFunc(uids, func(a, b imap.UID) int { return cmp.Compare(b, a) })
	return uids[:min(len(uids), limit)]
}

func (c *conn) searchUIDs(f store.Folder, criteria *imap.SearchCriteria) ([]imap.UID, error) {
	data, err := c.c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, c.e.fail(f.Name, "search", err)
	}
	return data.AllUIDs(), nil
}

func (c *conn) fetchUIDs(ctx context.Context, f store.Folder, uids []imap.UID) ([]store.Summary, error) {
	var added []store.Summary
	for chunk := range slices.Chunk(uids, fetchChunk) {
		got, err := c.fetchMessages(ctx, f, imap.UIDSetNum(chunk...))
		if err != nil {
			return nil, err
		}
		added = append(added, got...)
	}
	return added, nil
}

func (c *conn) initialFetch(ctx context.Context, f store.Folder, sel *imap.SelectData) error {
	e := c.e
	n := sel.NumMessages
	window := min(n, intconv.Clamp[uint32](e.cfg.Account.InitialFetch))
	for top := n; top > n-window; {
		bottom := max(n-window+1, top-min(top, fetchChunk)+1)
		var set imap.SeqSet
		set.AddRange(bottom, top)
		if _, err := c.fetchMessages(ctx, f, set); err != nil {
			return err
		}
		top = bottom - 1
	}
	unseen, err := c.searchUIDs(f, &imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagSeen}})
	if err != nil {
		return err
	}
	span, ok, err := e.cfg.Store.UIDBounds(ctx, f.ID)
	if err != nil {
		return e.fail(f.Name, "read the lowest uid", err)
	}
	if ok {
		unseen = slices.DeleteFunc(unseen, func(u imap.UID) bool { return store.UID(u) >= span.Low })
	}
	_, err = c.fetchUIDs(ctx, f, newestFirst(unseen, MaxUnseen))
	return err
}

func (c *conn) incremental(ctx context.Context, f store.Folder, sel *imap.SelectData) ([]store.Summary, error) {
	e := c.e
	span, ok, err := e.cfg.Store.UIDBounds(ctx, f.ID)
	if err != nil {
		return nil, e.fail(f.Name, "read the uid range", err)
	}
	next := f.State.UIDNext
	if ok && span.High+1 > next {
		next = span.High + 1
	}
	next = max(next, 1)
	var added []store.Summary
	if sel.UIDNext == 0 || store.UID(sel.UIDNext) > next {
		var since imap.UIDSet
		since.AddRange(imap.UID(next), 0)
		fresh, err := c.searchUIDs(f, &imap.SearchCriteria{UID: []imap.UIDSet{since}})
		if err != nil {
			return nil, err
		}
		fresh = slices.DeleteFunc(fresh, func(u imap.UID) bool { return store.UID(u) < next })
		pick := newestFirst(slices.Clone(fresh), e.cfg.Account.InitialFetch)
		if len(fresh) > len(pick) {
			unseen, err := c.searchUIDs(f, &imap.SearchCriteria{UID: []imap.UIDSet{since}, NotFlag: []imap.Flag{imap.FlagSeen}})
			if err != nil {
				return nil, err
			}
			picked := make(map[imap.UID]bool, len(pick))
			for _, u := range pick {
				picked[u] = true
			}
			for _, u := range newestFirst(unseen, MaxUnseen) {
				if store.UID(u) >= next && !picked[u] {
					pick = append(pick, u)
				}
			}
		}
		got, err := c.fetchUIDs(ctx, f, pick)
		if err != nil {
			return nil, err
		}
		for _, m := range got {
			if !m.Flags.Seen() {
				added = append(added, m)
			}
		}
	}
	if !ok {
		return added, nil
	}
	if err := c.reconcile(ctx, f, sel, span); err != nil {
		return nil, err
	}
	return added, nil
}

func (c *conn) reconcile(ctx context.Context, f store.Folder, sel *imap.SelectData, span store.UIDSpan) error {
	e := c.e
	local, err := e.cfg.Store.FlagsByUID(ctx, f.ID)
	if err != nil {
		return e.fail(f.Name, "read the stored flags", err)
	}
	var seen []imapFlagsOf
	var expunged func(uid imap.UID) bool
	if c.resumes(f) {
		for _, ch := range sel.Changed {
			seen = append(seen, imapFlagsOf{uid: ch.UID, flags: ch.Flags})
		}
		expunged = sel.Vanished.Contains
	} else {
		if seen, err = c.changedFlags(f, sel, span); err != nil {
			return err
		}
		var uids imap.UIDSet
		uids.AddRange(imap.UID(span.Low), imap.UID(span.High))
		present, err := c.searchUIDs(f, &imap.SearchCriteria{UID: []imap.UIDSet{uids}})
		if err != nil {
			return err
		}
		slices.Sort(present)
		expunged = func(uid imap.UID) bool {
			_, found := slices.BinarySearch(present, uid)
			return !found
		}
	}
	var changed []store.FlagUpdate
	for _, s := range seen {
		i, found := slices.BinarySearchFunc(local, store.UID(s.uid), func(u store.FlagUpdate, uid store.UID) int { return cmp.Compare(u.UID, uid) })
		if !found {
			continue
		}
		if flags := flagsOf(s.flags); flags != local[i].Flags {
			changed = append(changed, store.FlagUpdate{UID: local[i].UID, Flags: flags})
		}
	}
	if len(changed) > 0 {
		if err := e.cfg.Store.SetFlags(ctx, f.ID, changed); err != nil {
			return e.fail(f.Name, "store the flags", err)
		}
	}
	var gone []store.UID
	for _, l := range local {
		if span.Holds(l.UID) && expunged(imap.UID(l.UID)) {
			gone = append(gone, l.UID)
		}
	}
	if len(gone) > 0 {
		if err := e.removeUIDs(ctx, f.ID, f.Name, gone); err != nil {
			return e.fail(f.Name, "remove the messages the server expunged", err)
		}
	}
	return nil
}

func carriesFiles(bs imap.BodyStructure) bool {
	found := false
	bs.Walk(func(_ []int, part imap.BodyStructure) bool {
		p, ok := part.(*imap.BodyStructureSinglePart)
		found = found || ok && isFile(p)
		return !found
	})
	return found
}

func isFile(p *imap.BodyStructureSinglePart) bool {
	if d := p.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
		return true
	}
	return !strings.EqualFold(p.Type, "text") && p.ID == ""
}

type imapFlagsOf struct {
	uid   imap.UID
	flags []imap.Flag
}

func (c *conn) changedFlags(f store.Folder, sel *imap.SelectData, span store.UIDSpan) ([]imapFlagsOf, error) {
	condstore := c.caps().Has(imap.CapCondStore) && f.State.HighestModSeq > 0 && sel.HighestModSeq > 0
	if condstore && sel.HighestModSeq == f.State.HighestModSeq {
		return nil, nil
	}
	opts := &imap.FetchOptions{UID: true, Flags: true}
	if condstore {
		opts.ChangedSince = f.State.HighestModSeq
	}
	var uids imap.UIDSet
	uids.AddRange(imap.UID(span.Low), imap.UID(span.High))
	bufs, err := c.c.Fetch(uids, opts).Collect()
	if err != nil {
		return nil, c.e.fail(f.Name, "fetch the flags", err)
	}
	out := make([]imapFlagsOf, len(bufs))
	for i, b := range bufs {
		out[i] = imapFlagsOf{uid: b.UID, flags: b.Flags}
	}
	return out, nil
}

func excerptInput(head, text []byte) []byte {
	raw := make([]byte, 0, len(head)+len(text)+4)
	raw = append(raw, head...)
	switch {
	case len(head) == 0:
		raw = append(raw, "\r\n"...)
	case !bytes.HasSuffix(head, []byte("\r\n\r\n")) && !bytes.HasSuffix(head, []byte("\n\n")):
		if !bytes.HasSuffix(head, []byte("\n")) {
			raw = append(raw, "\r\n"...)
		}
		raw = append(raw, "\r\n"...)
	}
	return append(raw, text...)
}

func (c *conn) fetchMessages(ctx context.Context, f store.Folder, set imap.NumSet) ([]store.Summary, error) {
	e := c.e
	bufs, err := c.c.Fetch(set, messageOptions).Collect()
	if err != nil {
		return nil, e.fail(f.Name, "fetch messages "+set.String(), err)
	}
	if len(bufs) == 0 {
		return nil, nil
	}
	slices.SortFunc(bufs, func(a, b *imapclient.FetchMessageBuffer) int { return cmp.Compare(b.UID, a.UID) })
	raws := make([][]byte, len(bufs))
	for i, b := range bufs {
		head := b.FindBodySection(headerSection)
		if len(head) > header.MaxHeader {
			head = head[:header.MaxHeader]
		}
		raws[i] = excerptInput(head, b.FindBodySection(textSection))
	}
	excerpts, err := e.cfg.Excerpts.Excerpts(ctx, raws)
	if err != nil {
		e.cfg.Log.Printf("lys-mail: %v; storing messages %s without their text", e.fail(f.Name, "excerpt messages "+set.String(), err), set)
		excerpts = make([]string, len(bufs))
	}
	msgs := make([]store.NewMessage, len(bufs))
	for i, b := range bufs {
		if b.BodyStructure == nil {
			return nil, e.fail(f.Name, "fetch messages "+set.String(), fmt.Errorf("the server sent uid %d without its body structure", b.UID))
		}
		msgs[i] = store.NewMessage{
			UID:         store.UID(b.UID),
			Flags:       flagsOf(b.Flags),
			Size:        b.RFC822Size,
			Envelope:    envelope.FromIMAP(b.Envelope, b.InternalDate, b.FindBodySection(headerSection)),
			Snippet:     envelope.Text(excerpts[i], snippetRunes),
			Text:        excerpts[i],
			Attachments: carriesFiles(b.BodyStructure),
		}
	}
	ids, err := e.cfg.Store.AddMessages(ctx, f.ID, msgs)
	if err != nil {
		return nil, e.fail(f.Name, "store messages "+set.String(), err)
	}
	out := make([]store.Summary, len(msgs))
	for i, m := range msgs {
		out[i] = store.Summary{ID: ids[i], Date: m.Envelope.Date, From: m.Envelope.From, Subject: m.Envelope.Subject, Snippet: m.Snippet, Flags: m.Flags, Attachments: m.Attachments}
	}
	return out, nil
}
