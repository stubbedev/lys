package imapsync

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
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

type mailbox struct {
	validity uint32
	next     imap.UID
	messages uint32
}

func mailboxOf(sel *imap.SelectData) mailbox {
	return mailbox{validity: sel.UIDValidity, next: sel.UIDNext, messages: sel.NumMessages}
}

func (m mailbox) holdsWhat(last mailbox) bool { return m.next != 0 && m == last }

type pulled struct {
	busy sync.Mutex
	last mailbox
}

func (e *Engine) pulledFolder(id store.FolderID) *pulled {
	e.pulling.Lock()
	defer e.pulling.Unlock()
	p := e.pulls[id]
	if p == nil {
		p = &pulled{}
		e.pulls[id] = p
	}
	return p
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
	p := e.pulledFolder(id)
	p.busy.Lock()
	defer p.busy.Unlock()
	f, err := e.cfg.Store.Folder(ctx, id)
	if err != nil {
		return store.Folder{}, nil, e.fail("", "read the folder", err)
	}
	sel, err := c.resume(f)
	if err != nil {
		return store.Folder{}, nil, err
	}
	if f.State.UIDValidity != sel.UIDValidity {
		if f, err = c.restart(ctx, f, sel.UIDValidity); err != nil {
			return store.Folder{}, nil, err
		}
	}
	initial := !f.State.Fetched()
	var added []store.Summary
	var reconciled mailbox
	if initial {
		err = c.initialFetch(ctx, f, sel)
	} else {
		added, err = c.incremental(ctx, f, sel, p.last)
		reconciled = mailboxOf(sel)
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
		} else {
			state.UIDNext = 1
		}
	}
	if state != f.State {
		if err := e.cfg.Store.SetFolderState(ctx, f.ID, state); err != nil {
			return store.Folder{}, nil, e.fail(f.Name, "store the folder state", err)
		}
	}
	p.last = reconciled
	after, err := e.cfg.Store.Folder(ctx, f.ID)
	if err != nil {
		return store.Folder{}, nil, e.fail(f.Name, "read the folder", err)
	}
	if initial || after.Unread != f.Unread {
		e.cfg.Events.Counts(e.cfg.Account.ID, f.Name, after.Unread)
	}
	return after, added, nil
}

func (c *conn) restart(ctx context.Context, f store.Folder, validity uint32) (store.Folder, error) {
	e := c.e
	if f.State.UIDValidity != 0 {
		e.cfg.Log.Printf("lys-mail: account %s: folder %q: UIDVALIDITY changed from %d to %d; fetching it again", e.cfg.Account.ID, f.Name, f.State.UIDValidity, validity)
	}
	state := store.FolderState{UIDValidity: validity}
	if err := e.cfg.Store.ResetFolder(ctx, f.ID, state); err != nil {
		return store.Folder{}, e.fail(f.Name, "forget the folder's old messages", err)
	}
	if err := e.cfg.Cache.DropFolder(e.cached(f.Name)); err != nil {
		return store.Folder{}, e.fail(f.Name, "forget the folder's old messages", err)
	}
	f.State = state
	return f, nil
}

func newestFirst(uids []imap.UID, limit int) []imap.UID {
	slices.SortFunc(uids, func(a, b imap.UID) int { return cmp.Compare(b, a) })
	return uids[:min(len(uids), limit)]
}

func (c *conn) search(f store.Folder, criteria *imap.SearchCriteria) (*imap.SearchData, error) {
	data, err := c.c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, c.e.fail(f.Name, "search", err)
	}
	return data, nil
}

func (c *conn) searchUIDs(f store.Folder, criteria *imap.SearchCriteria) ([]imap.UID, error) {
	data, err := c.search(f, criteria)
	if err != nil {
		return nil, err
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
	left, ok, err := e.cfg.Store.UIDBounds(ctx, f.ID)
	if err != nil {
		return e.fail(f.Name, "read the uid range a fetch cut short left", err)
	}
	if ok {
		if err := c.reconcile(ctx, f, sel, left, mailbox{}); err != nil {
			return err
		}
	}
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
	if n == window {
		return nil
	}
	var older imap.SeqSet
	older.AddRange(1, n-window)
	unseen, err := c.searchUIDs(f, &imap.SearchCriteria{SeqNum: []imap.SeqSet{older}, NotFlag: []imap.Flag{imap.FlagSeen}})
	if err != nil {
		return err
	}
	_, err = c.fetchUIDs(ctx, f, newestFirst(unseen, MaxUnseen))
	return err
}

func (c *conn) incremental(ctx context.Context, f store.Folder, sel *imap.SelectData, last mailbox) ([]store.Summary, error) {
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
	if err := c.reconcile(ctx, f, sel, span, last); err != nil {
		return nil, err
	}
	return added, nil
}

func (c *conn) reconcile(ctx context.Context, f store.Folder, sel *imap.SelectData, span store.UIDSpan, last mailbox) error {
	e := c.e
	var changed []store.FlagUpdate
	var absent []store.UIDSpan
	var err error
	if c.resumes(f) {
		changed = make([]store.FlagUpdate, len(sel.Changed))
		for i, ch := range sel.Changed {
			changed[i] = store.FlagUpdate{UID: store.UID(ch.UID), Flags: flagsOf(ch.Flags)}
		}
		absent = within(sel.Vanished, span)
	} else {
		if changed, err = c.changedFlags(f, sel, span); err != nil {
			return err
		}
		if !mailboxOf(sel).holdsWhat(last) {
			if absent, err = c.absent(f, span); err != nil {
				return err
			}
		}
	}
	if err := e.cfg.Store.SetFlags(ctx, f.ID, changed); err != nil {
		return e.fail(f.Name, "store the flags", err)
	}
	gone, err := e.cfg.Store.UIDsWithin(ctx, f.ID, absent)
	if err != nil {
		return e.fail(f.Name, "find the messages the server expunged", err)
	}
	if len(gone) > 0 {
		if err := e.removeUIDs(ctx, f.ID, f.Name, gone); err != nil {
			return e.fail(f.Name, "remove the messages the server expunged", err)
		}
	}
	return nil
}

func within(uids imap.UIDSet, span store.UIDSpan) []store.UIDSpan {
	out := make([]store.UIDSpan, 0, len(uids))
	for _, r := range uids {
		s := store.UIDSpan{Low: max(store.UID(r.Start), span.Low), High: min(store.UID(r.Stop), span.High)}
		if s.Low <= s.High {
			out = append(out, s)
		}
	}
	return out
}

func gaps(present []store.UIDSpan, span store.UIDSpan) []store.UIDSpan {
	out := make([]store.UIDSpan, 0, len(present)+1)
	next := span.Low
	for _, p := range present {
		if p.Low > next {
			out = append(out, store.UIDSpan{Low: next, High: p.Low - 1})
		}
		if p.High == span.High {
			return out
		}
		next = p.High + 1
	}
	return append(out, store.UIDSpan{Low: next, High: span.High})
}

func (c *conn) absent(f store.Folder, span store.UIDSpan) ([]store.UIDSpan, error) {
	var uids imap.UIDSet
	uids.AddRange(imap.UID(span.Low), imap.UID(span.High))
	data, err := c.search(f, &imap.SearchCriteria{UID: []imap.UIDSet{uids}})
	if err != nil {
		return nil, err
	}
	present, ok := data.All.(imap.UIDSet)
	if !ok && data.All != nil {
		return nil, c.e.fail(f.Name, "search", fmt.Errorf("the server answered with %s, not a set of uids", data.All))
	}
	return gaps(within(present, span), span), nil
}

// carriesFiles reports whether a message has a file to its reader: what is
// attached, or not a text without a name or a picture its text may show.
func carriesFiles(bs imap.BodyStructure) bool {
	switch p := bs.(type) {
	case *imap.BodyStructureSinglePart:
		return isFile(p)
	case *imap.BodyStructureMultiPart:
		versions := strings.EqualFold(p.MediaType(), mediatype.Alternative)
		return slices.ContainsFunc(p.Children, func(child imap.BodyStructure) bool {
			return (!versions || !isText(child)) && carriesFiles(child)
		})
	}
	return false
}

// isText reports a text its sender does not attach.
func isText(bs imap.BodyStructure) bool {
	p, ok := bs.(*imap.BodyStructureSinglePart)
	return ok && strings.EqualFold(p.Type, "text") && !isAttached(p)
}

func isAttached(p *imap.BodyStructureSinglePart) bool {
	d := p.Disposition()
	return d != nil && strings.EqualFold(d.Value, "attachment")
}

func isFile(p *imap.BodyStructureSinglePart) bool {
	switch {
	case body.IsSignature(p.MediaType()):
		return false
	case isAttached(p):
		return true
	case isText(p):
		return p.Filename() != ""
	}
	return p.ID == ""
}

func (c *conn) fetchFlags(name string, uids imap.UIDSet, opts *imap.FetchOptions, what string) ([]store.FlagUpdate, error) {
	bufs, err := c.c.Fetch(uids, opts).Collect()
	if err != nil {
		return nil, c.e.fail(name, what, err)
	}
	out := make([]store.FlagUpdate, len(bufs))
	for i, b := range bufs {
		out[i] = store.FlagUpdate{UID: store.UID(b.UID), Flags: flagsOf(b.Flags)}
	}
	return out, nil
}

func (c *conn) changedFlags(f store.Folder, sel *imap.SelectData, span store.UIDSpan) ([]store.FlagUpdate, error) {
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
	return c.fetchFlags(f.Name, uids, opts, "fetch the flags")
}

var headEnd = []byte("\r\n\r\n")

func excerptInput(head, text []byte) body.Message {
	switch {
	case bytes.HasSuffix(head, headEnd), bytes.HasSuffix(head, []byte("\n\n")):
		return body.Message{head, text}
	case len(head) == 0, bytes.HasSuffix(head, []byte("\n")):
		return body.Message{head, headEnd[:2], text}
	default:
		return body.Message{head, headEnd, text}
	}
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
	raws := make([]body.Message, len(bufs))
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
			Snippet:     body.Snippet(excerpts[i]),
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
