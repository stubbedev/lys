package itemsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
)

const (
	// batch is how many items one transaction writes and one Fetch reads.
	batch = 100
	// maxRounds is how often a change that meets another on the server is
	// sent again at once.
	maxRounds = 3
)

// Events are told what a sync did. They are called after it was stored,
// from the goroutine that did it.
type Events interface {
	// Changed names the items that hold something else than before, or
	// that are gone.
	Changed(ids []ID)
	// Conflicted tells how changes of both sides were kept.
	Conflicted(conflicts []Conflict)
	// Synced is told the outcome of each sync Run does, nil for success.
	Synced(err error)
}

// Config is what an Engine is made of.
type Config struct {
	Remote Remote
	Store  Store
	Rules  Rules
	Events Events
	// NewID makes a text that no other call makes. It becomes part of
	// addresses on the server, so letters and digits suit it.
	NewID func() string
	Now   func() time.Time
	// After is a channel that gets a value once d passed; time.After is
	// one.
	After func(d time.Duration) <-chan time.Time
	// Retry is how long to wait after a failure.
	Retry backoff.Exponential
}

// Engine keeps one collection the same as the one on the server. Its
// methods may be called from any goroutine.
type Engine struct {
	cfg     Config
	sense   sense
	syncing chan struct{}
	kicked  chan struct{}
	// marked are the items whose mark is to be taken off. A sync alone uses
	// them.
	marked map[Ref]bool
}

// New makes an engine.
func New(cfg Config) (*Engine, error) {
	if err := cfg.Retry.Check(); err != nil {
		return nil, fmt.Errorf("sync: %w", err)
	}
	return &Engine{cfg: cfg, sense: senseOf(cfg.Rules, cfg.Remote), syncing: make(chan struct{}, 1), kicked: make(chan struct{}, 1), marked: map[Ref]bool{}}, nil
}

// fresh implements the type fresh.
func (e *Engine) fresh() (ID, Name) {
	id := e.cfg.NewID()
	return ID(id), Name(id)
}

// Kick has Run sync now.
func (e *Engine) Kick() {
	select {
	case e.kicked <- struct{}{}:
	default:
	}
}

// Run syncs every poll, when Kick asks for it and when a change is due,
// until ctx ends. After a sync that failed it waits as Retry says.
func (e *Engine) Run(ctx context.Context, poll time.Duration) error {
	failures := 0
	for {
		wait, err := poll, e.Sync(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			failures = 0
			wait, err = e.untilDue(ctx, poll)
		}
		if err != nil {
			failures++
			wait = e.delay(err, failures)
		}
		e.cfg.Events.Synced(err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-e.kicked:
		case <-e.cfg.After(wait):
		}
	}
}

// delay is how long to wait after the failure err, one of failures in a
// row.
func (e *Engine) delay(err error, failures int) time.Duration {
	wait := e.cfg.Retry.Delay(failures)
	if asked, ok := errors.AsType[RetryAfter](err); ok {
		wait = max(wait, asked.RetryAfter())
	}
	return wait
}

// untilDue is how long there is nothing to send, poll at most.
func (e *Engine) untilDue(ctx context.Context, poll time.Duration) (time.Duration, error) {
	edits, err := e.Edits(ctx)
	if err != nil {
		return 0, err
	}
	wait, now := poll, e.cfg.Now()
	for _, r := range edits {
		if r.Edit.State == Queued {
			wait = min(wait, r.Edit.dueIn(now))
		}
	}
	return wait, nil
}

// Sync reads what changed on the server and sends what changed here. A
// change that the server refuses is kept as Refused and is no error.
func (e *Engine) Sync(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case e.syncing <- struct{}{}:
	}
	defer func() { <-e.syncing }()
	if err := e.settle(ctx); err != nil {
		return err
	}
	if err := e.pull(ctx); err != nil {
		return fmt.Errorf("read what changed on the server: %w", err)
	}
	if err := e.push(ctx); err != nil {
		return err
	}
	return e.unmark(ctx)
}

// Edits are the records with a change that the server has not confirmed,
// those it refused among them.
func (e *Engine) Edits(ctx context.Context) ([]Record, error) {
	var out []Record
	err := e.cfg.Store.Update(ctx, func(tx Tx) error {
		var err error
		out, err = tx.Edits(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the changes to send: %w", err)
	}
	return out, nil
}

// outcome is what happened to the records of one transaction.
type outcome struct {
	keep      []Record
	drop      []ID
	changed   []ID
	conflicts []Conflict
}

// add notes that before became after. A nil before is an item that is
// new here.
func (o *outcome) add(before *Record, after result) {
	if after.conflict != nil {
		o.conflicts = append(o.conflicts, *after.conflict)
	}
	stays := false
	for _, r := range after.keep {
		stays = stays || before != nil && before.ID == r.ID
		if before == nil || before.ID != r.ID || !equal(before.Shown(), r.Shown()) {
			o.changed = append(o.changed, r.ID)
		}
	}
	o.keep = append(o.keep, after.keep...)
	if before != nil && !stays {
		o.drop = append(o.drop, before.ID)
		if before.Shown() != nil {
			o.changed = append(o.changed, before.ID)
		}
	}
}

// apply has do decide on records in one transaction, stores what it
// decides, and tells the Events.
func (e *Engine) apply(ctx context.Context, do func(Tx, *outcome) error) (outcome, error) {
	var out outcome
	err := e.cfg.Store.Update(ctx, func(tx Tx) error {
		if err := do(tx, &out); err != nil {
			return err
		}
		if len(out.drop) > 0 {
			if err := tx.Drop(ctx, out.drop); err != nil {
				return err
			}
		}
		if len(out.keep) > 0 {
			return tx.Write(ctx, out.keep)
		}
		return nil
	})
	if err != nil {
		return outcome{}, err
	}
	if len(out.changed) > 0 {
		e.cfg.Events.Changed(out.changed)
	}
	if len(out.conflicts) > 0 {
		e.cfg.Events.Conflicted(out.conflicts)
	}
	return out, nil
}

// one has do decide on the record of id, as apply does. There is no call
// for a record that is not there.
func (e *Engine) one(ctx context.Context, id ID, do func(Record) result) (outcome, error) {
	return e.apply(ctx, func(tx Tx, out *outcome) error {
		found, err := tx.ByID(ctx, []ID{id})
		if err != nil {
			return err
		}
		for _, r := range found {
			after := do(r)
			if r.Ref == "" && len(after.keep) > 0 && after.keep[0].Ref != "" {
				if after, err = e.adopt(ctx, tx, out, after); err != nil {
					return err
				}
			}
			out.add(&r, after)
		}
		return nil
	})
}

// adopt makes way for the item that after found on the server, should
// there be a record of it already.
func (e *Engine) adopt(ctx context.Context, tx Tx, out *outcome, after result) (result, error) {
	r := after.keep[0]
	twins, err := tx.ByRef(ctx, []Ref{r.Ref})
	for _, twin := range twins {
		own, replaces := adopted(r, twin, e.sense, e.fresh)
		if replaces {
			out.add(&twin, result{})
		}
		after.keep = append(own.keep, after.keep[1:]...)
	}
	return after, err
}

// settle finds out about the items whose making was not answered, before
// the server lists them as a stranger's.
func (e *Engine) settle(ctx context.Context) error {
	edits, err := e.Edits(ctx)
	if err != nil {
		return err
	}
	for _, r := range edits {
		if !r.unsettled() {
			continue
		}
		item, err := e.cfg.Remote.Find(ctx, r.Name)
		if err != nil {
			return fmt.Errorf("look for an item sent before: %w", err)
		}
		if item != nil {
			e.note(item.Ref, item.Marked)
		}
		if _, err := e.one(ctx, r.ID, func(r Record) result {
			if item == nil {
				return keep(r.unsent())
			}
			return stored(r, *item, e.sense, e.fresh)
		}); err != nil {
			return err
		}
	}
	return nil
}

// pull brings what changed on the server here. The token of a listing of
// the whole collection is kept once what it did not list is removed, so
// that one that is cut short is made again.
func (e *Engine) pull(ctx context.Context) error {
	var since Token
	if err := e.cfg.Store.Update(ctx, func(tx Tx) error {
		var err error
		since, err = tx.Token(ctx)
		return err
	}); err != nil {
		return err
	}
	kept, all := since, since == ""
	listed := map[Ref]bool{}
	for {
		ch, err := e.cfg.Remote.Changes(ctx, since)
		if errors.Is(err, ErrToken) && since != "" {
			since, all = "", true
			clear(listed)
			continue
		}
		if err != nil {
			return err
		}
		if ch.More && ch.Next == since {
			return errors.New("the server tells the same part of what changed again")
		}
		all = all || ch.Complete
		if all {
			for _, c := range ch.Changed {
				listed[c.Ref] = true
			}
		}
		if err := e.receive(ctx, ch, all); err != nil {
			return err
		}
		if ch.Next == since && !all {
			return nil
		}
		since = ch.Next
		if ch.More && all {
			continue
		}
		if all {
			if err := e.removeUnlisted(ctx, listed); err != nil {
				return err
			}
		}
		if since != kept {
			if err := e.cfg.Store.Update(ctx, func(tx Tx) error { return tx.SetToken(ctx, since) }); err != nil {
				return err
			}
			kept = since
		}
		if !ch.More {
			return nil
		}
	}
}

// removeUnlisted removes the items that a listing of the whole collection
// did not have.
func (e *Engine) removeUnlisted(ctx context.Context, listed map[Ref]bool) error {
	var missing []Ref
	if err := e.cfg.Store.Update(ctx, func(tx Tx) error {
		stamps, err := tx.Stamps(ctx)
		for ref := range stamps {
			if !listed[ref] {
				missing = append(missing, ref)
			}
		}
		return err
	}); err != nil {
		return err
	}
	slices.Sort(missing)
	return e.remove(ctx, missing)
}

// receive stores the items ch tells of that are at another version here.
func (e *Engine) receive(ctx context.Context, ch Changes, all bool) error {
	if len(ch.Changed) == 0 {
		return e.remove(ctx, ch.Removed)
	}
	known := map[Ref]ETag{}
	if err := e.cfg.Store.Update(ctx, func(tx Tx) error {
		var err error
		known, err = versions(ctx, tx, ch.Changed, all)
		return err
	}); err != nil {
		return err
	}
	var news []Change
	told := map[Ref]bool{}
	for _, c := range slices.Backward(ch.Changed) {
		if etag, ok := known[c.Ref]; !told[c.Ref] && (!ok || etag != c.ETag) {
			news = append(news, c)
		}
		told[c.Ref] = true
	}
	slices.Reverse(news)
	for some := range slices.Chunk(news, batch) {
		items, err := e.read(ctx, some)
		if err != nil {
			return err
		}
		if err := e.store(ctx, items); err != nil {
			return err
		}
	}
	for _, c := range ch.Changed {
		e.note(c.Ref, c.Marked)
	}
	return e.remove(ctx, ch.Removed)
}

// versions are the versions here of the items changed names, or of all
// items when that is what it lists.
func versions(ctx context.Context, tx Tx, changed []Change, all bool) (map[Ref]ETag, error) {
	if all {
		return tx.Stamps(ctx)
	}
	out := make(map[Ref]ETag, len(changed))
	for some := range slices.Chunk(changed, batch) {
		refs := make([]Ref, len(some))
		for i, c := range some {
			refs[i] = c.Ref
		}
		records, err := tx.ByRef(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			out[r.Ref] = r.Base.ETag
		}
	}
	return out, nil
}

// read gives the items changed names, asking for those that did not come
// with their content.
func (e *Engine) read(ctx context.Context, changed []Change) ([]Item, error) {
	items := make([]Item, 0, len(changed))
	var ask []Ref
	for _, c := range changed {
		if c.Content == nil {
			ask = append(ask, c.Ref)
			continue
		}
		items = append(items, Item{Ref: c.Ref, ETag: c.ETag, Content: *c.Content})
	}
	if len(ask) == 0 {
		return items, nil
	}
	fetched, err := e.cfg.Remote.Fetch(ctx, ask)
	return append(items, fetched...), err
}

// store brings together the items here with those the server holds.
func (e *Engine) store(ctx context.Context, items []Item) error {
	refs := make([]Ref, len(items))
	for i, item := range items {
		refs[i] = item.Ref
	}
	_, err := e.apply(ctx, func(tx Tx, out *outcome) error {
		records, err := tx.ByRef(ctx, refs)
		if err != nil {
			return err
		}
		held := make(map[Ref]Record, len(records))
		for _, r := range records {
			held[r.Ref] = r
		}
		for _, item := range items {
			if r, ok := held[item.Ref]; ok {
				out.add(&r, meet(r, item, e.sense, e.fresh))
				continue
			}
			id, name := e.fresh()
			out.add(nil, keep(&Record{ID: id, Name: name, Ref: item.Ref, Base: &item.Revision}))
		}
		return nil
	})
	return err
}

// remove takes the items at refs as gone from the server.
func (e *Engine) remove(ctx context.Context, refs []Ref) error {
	for some := range slices.Chunk(refs, batch) {
		if _, err := e.apply(ctx, func(tx Tx, out *outcome) error {
			records, err := tx.ByRef(ctx, some)
			for _, r := range records {
				out.add(&r, gone(r, e.fresh))
			}
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// push sends the changes that are due, the longest due first.
func (e *Engine) push(ctx context.Context) error {
	edits, err := e.Edits(ctx)
	if err != nil {
		return err
	}
	queue := make([]ID, 0, len(edits))
	for _, r := range edits {
		if r.Edit.State == Queued {
			queue = append(queue, r.ID)
		}
	}
	for len(queue) > 0 {
		copies, err := e.send(ctx, queue[0])
		if err != nil {
			return fmt.Errorf("send a change: %w", err)
		}
		queue = append(queue[1:], copies...)
	}
	return nil
}

// errContested is a change that met another one each time it was sent.
var errContested = errors.New("the item keeps changing on the server")

// send sends the change to the item id, if it is due. It returns the
// items that were added because what the server holds excludes it.
func (e *Engine) send(ctx context.Context, id ID) (copies []ID, err error) {
	for range maxRounds {
		r, err := e.begin(ctx, id)
		if r == nil || err != nil {
			return copies, err
		}
		item, err := e.request(ctx, *r)
		var after func(Record) result
		switch {
		case err == nil && item == nil:
			after = func(r Record) result { return gone(r, e.fresh) }
		case err == nil:
			e.note(item.Ref, item.Marked)
			after = func(r Record) result { return stored(r, *item, e.sense, e.fresh) }
		case errors.Is(err, ErrRefused):
			after = func(r Record) result { return keep(r.refused(err)) }
		case errors.Is(err, ErrConflict), errors.Is(err, ErrGone):
			item, err := e.look(ctx, *r)
			if err != nil {
				return copies, e.postpone(ctx, id, err)
			}
			after = func(r Record) result {
				if item == nil {
					return gone(r, e.fresh)
				}
				return meet(r, *item, e.sense, e.fresh)
			}
			out, err := e.one(ctx, id, after)
			if err != nil {
				return copies, err
			}
			copies = append(copies, out.copies()...)
			continue
		default:
			return copies, e.postpone(ctx, id, err)
		}
		out, err := e.one(ctx, id, after)
		return append(copies, out.copies()...), err
	}
	return copies, e.postpone(ctx, id, errContested)
}

// copies are the items o added.
func (o outcome) copies() []ID {
	var out []ID
	for _, c := range o.conflicts {
		if c.Kind == Copied {
			out = append(out, c.Copy)
		}
	}
	return out
}

// begin notes that the change to the item id is on its way. It is nil
// when there is none to send now.
func (e *Engine) begin(ctx context.Context, id ID) (*Record, error) {
	var sending *Record
	_, err := e.one(ctx, id, func(r Record) result {
		if r.Edit != nil && r.Edit.State == Queued && r.Edit.dueIn(e.cfg.Now()) == 0 && !r.unsettled() {
			r = r.sending()
			sending = &r
		}
		return keep(&r)
	})
	if err != nil {
		return nil, err
	}
	return sending, nil
}

// request sends what r says is on its way, and returns what the server
// then holds, nil for a deletion.
func (e *Engine) request(ctx context.Context, r Record) (*Item, error) {
	content := r.Edit.Sent.Content
	var item Item
	var err error
	switch {
	case r.Base == nil:
		item, err = e.cfg.Remote.Create(ctx, r.Name, *content)
	case content == nil:
		return nil, e.cfg.Remote.Delete(ctx, r.stamp())
	default:
		item, err = e.cfg.Remote.Replace(ctx, r.stamp(), *content)
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// look reads the item of r, nil when the server has none.
func (e *Engine) look(ctx context.Context, r Record) (*Item, error) {
	if r.Base == nil {
		return e.cfg.Remote.Find(ctx, r.Name)
	}
	items, err := e.cfg.Remote.Fetch(ctx, []Ref{r.Ref})
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// postpone notes that sending the change to the item id failed, and
// returns why.
func (e *Engine) postpone(ctx context.Context, id ID, why error) error {
	_, err := e.one(ctx, id, func(r Record) result {
		if r.Edit != nil {
			r = r.postponed(why, e.cfg.Now().Add(e.delay(why, r.Edit.Attempts+1)))
		}
		return keep(&r)
	})
	return errors.Join(why, err)
}
