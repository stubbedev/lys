package clipboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/service/clipboard/historybudget"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
)

// Clipboard is the session's clipboard history, kept current: it
// watches the regular selection, remembers what lands on it, and puts
// an entry back when asked. When the client that owns the regular
// selection lets go of it, by exiting or otherwise, the entry its copy
// became takes the selection over, so the clipboard outlives the app
// that copied; a selection the history did not keep, a secret among
// them, stays gone. The primary selection is not remembered.
//
// Entries, Newest, Len, Changes, Read, Open, Forget, ClearUnpinned and
// SetBudget are safe from any goroutine. Copy, CopyForPaste and Claim hop
// onto the loop goroutine themselves, since claiming a selection is
// Wayland work.
type Clipboard struct {
	mu      sync.Mutex
	history *History
	// closed is once Close began: nothing is recorded any more, and what
	// still leaves the history leaves saved, where Close keeps it, with it.
	closed bool
	saved  *Store
	// changes ticks after every change of the entries.
	changes feed.Tick

	pins    *Store
	saver   *saver
	storing sync.Mutex

	dev    selectionDevice
	invoke func(func())

	// reads are the selection reads in flight, in the order their
	// selections arrived. Results are recorded strictly in that order,
	// so a slow owner's payload finishing after a quick one's cannot
	// jump ahead of it in the history. Loop goroutine only.
	reads []*pendingRead
	// serving is what we hold each selection with, absent while we
	// hold none. Loop goroutine only.
	serving map[app.Selection]*serving
	// current is the read of the foreign copy on the regular selection
	// now, nil while the selection is ours, empty, or nothing the
	// history keeps. Loop goroutine only.
	current *pendingRead
	// orphan is the read of the copy whose owner let go of the
	// selection: the history takes the selection over once the read is
	// recorded and the compositor answered a sync, unless another copy
	// arrives first. Loop goroutine only.
	orphan *pendingRead
	// orphanSynced is whether the compositor answered the sync sent
	// when orphan's owner let go. Loop goroutine only.
	orphanSynced bool
}

// pendingRead is one selection read, streaming off the heap into buf.
// Once done, buf holds the whole selection when ok, and nothing
// otherwise. id is written on the loop goroutine and retracted by any,
// both with c.mu held.
type pendingRead struct {
	mime      string
	buf       *offheap.Buffer
	done      bool
	ok        bool
	flushed   bool
	id        uint64
	retracted bool
}

// discard frees whatever the read holds, a transfer still writing into
// it included.
func (r *pendingRead) discard() {
	if err := r.buf.Free(); err != nil {
		log.Printf("clipboard: freeing the %s selection read: %v", r.mime, err)
	}
}

// serving is a restored entry on the clipboard: the claim holds the
// entry until the claim ends, so pasting it still works after the
// history dropped it.
type serving struct {
	claim   selectionClaim
	release func()
	once    sync.Once
}

// end lets go of the entry; once, however the claim ended.
func (s *serving) end() { s.once.Do(s.release) }

// selectionDevice is what the service needs from lys-ui's data-control
// device, narrowed so tests drive it with fakes.
type selectionDevice interface {
	// watch calls fn on every regular-selection change, nil when the
	// selection was cleared.
	watch(fn func(selectionOffer))
	// claim takes sel with src.
	claim(sel app.Selection, src app.SelectionSource) (selectionClaim, error)
	// afterSync runs fn once the compositor answered a sync sent now,
	// every selection change it announced before then dispatched.
	afterSync(fn func()) error
}

// selectionClaim is our hold on one selection.
type selectionClaim interface {
	// OnCancelled calls fn once the claim ends for any reason but
	// Release, at once when it already ended.
	OnCancelled(fn func())
	// Release gives the selection up without calling OnCancelled.
	Release()
}

// selectionOffer is one offered selection, as the service reads it.
type selectionOffer interface {
	Mimes() []string
	Own() bool
	ReadTo(mime string, limit int64, w io.Writer, done func(int64, error)) error
}

// ErrNoDataControl is the Start failure on a compositor without
// either data-control protocol: the session simply has no clipboard
// history, and nothing else depends on it.
var ErrNoDataControl = errors.New("clipboard: compositor lacks ext-data-control-v1 and zwlr_data_control_manager_v1")

// Stores are where the history keeps entries across restarts.
type Stores struct {
	// Pinned holds the pinned entries; nil offers no pinning.
	Pinned *Store
	// History holds the unpinned entries as well; nil keeps them in
	// memory only.
	History *Store
}

// Start begins watching the session's selection into history, after
// restoring what stores hold. Call it once at shell startup rather than
// when the launcher first opens, so the history covers the session
// instead of starting empty at the moment somebody goes looking for it.
// Fails with ErrNoDataControl when the compositor offers no
// data-control protocol.
func Start(a *app.Application, history *History, stores Stores) (*Clipboard, error) {
	dc, err := a.DataControl()
	if errors.Is(err, app.ErrDataControlUnavailable) {
		return nil, ErrNoDataControl
	}
	if err != nil {
		return nil, err
	}
	return start(dataControl{dc}, a.Invoke, history, stores), nil
}

// start wires the service onto a device; invoke runs a function on
// the loop goroutine. The stored entries join the history by their
// index alone: the bytes of one are read when it is previewed, put back or
// pinned.
func start(dev selectionDevice, invoke func(func()), history *History, stores Stores) *Clipboard {
	c := &Clipboard{history: history, dev: dev, invoke: invoke, pins: stores.Pinned, serving: map[app.Selection]*serving{}}
	if stores.Pinned != nil {
		history.restore(stores.Pinned.Records(), pinnedShelf)
	}
	if stores.History != nil {
		history.restore(stores.History.Records(), historyShelf)
		c.startSaver(stores.History)
	}
	dev.watch(c.selectionChanged)
	return c
}

// Entries returns a snapshot of the history, pinned entries first, for
// the caller to release once it has read it. Entries restored from disk
// are listed by their heads, those without one read in first.
func (c *Clipboard) Entries() *Snapshot {
	c.loadUnlisted()
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.history.Entries()
}

// Newest is Entries most recent first, the pinned among the others, and at
// most limit of them.
func (c *Clipboard) Newest(limit int) *Snapshot {
	c.loadUnlisted()
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.history.Newest(limit)
}

// Len is how many entries the history holds.
func (c *Clipboard) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.history.Len()
}

// Changes ticks after every change of the entries, until stop or Close.
func (c *Clipboard) Changes() (ticks <-chan struct{}, stop func()) { return c.changes.Subscribe() }

// Open finds what Read copies out and returns what writes it from where it
// is, to be called once: until then the entry's bytes are held.
func (c *Clipboard) Open(id uint64) (write func(io.Writer) error, err error) {
	_, p, err := c.hold(id, 1)
	if err != nil {
		return nil, fmt.Errorf("clipboard: read entry %d: %w", id, err)
	}
	return func(w io.Writer) error {
		defer p.release()
		_, err := w.Write(p.bytes())
		return err
	}, nil
}

// Read copies out the bytes of the entry with this id, reading them from
// disk if that is where they still are: ErrEntryGone once it left the
// history, or its stored bytes are gone or damaged.
func (c *Clipboard) Read(id uint64) ([]byte, error) {
	c.loadEntry(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.history.Read(id)
}

// Forget drops one entry, pinned or not, reporting whether it was
// there.
func (c *Clipboard) Forget(id uint64) bool { return c.drop(id, (*History).Remove) }

// drop has remove take the entry out of the history, and with it out of
// the store that holds it, reporting whether it went.
func (c *Clipboard) drop(id uint64, remove func(*History, uint64) bool) bool {
	c.mu.Lock()
	on, holds := historyShelf, c.saved
	if c.history.pinned(id) {
		on, holds = pinnedShelf, c.pins
	}
	ok := remove(c.history, id)
	if ok {
		c.changed()
	}
	c.mu.Unlock()
	if ok && holds != nil {
		if err := c.store(holds, on); err != nil {
			log.Printf("clipboard: forgetting entry %d: %v", id, err)
		}
	}
	return ok
}

// ClearUnpinned forgets every entry that is not pinned.
func (c *Clipboard) ClearUnpinned() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.history.ClearUnpinned()
	c.changed()
}

// SetBudget bounds the unpinned entries to budget from now on, dropping
// the oldest past it.
func (c *Clipboard) SetBudget(budget historybudget.Budget) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.changed()
	return c.history.SetBudget(budget.Bytes())
}

// SetPinnedBudget bounds what pins may hold from now on.
func (c *Clipboard) SetPinnedBudget(budget historybudget.Budget) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.history.SetPinnedBudget(budget.Bytes())
}

// Copy puts a remembered entry back on the clipboard, under the mime
// it arrived with (and every text alias, for text), and reports
// whether the entry was still in the history. The entry keeps its
// place: a restore is not a new copy.
func (c *Clipboard) Copy(id uint64) bool {
	return c.restore(id, logUnclaimed, app.SelectionClipboard) == nil
}

// Claim is Copy that returns once the compositor has the entry on the
// clipboard, for a caller that pastes next: ErrEntryGone when it left the history. Not for
// the loop goroutine, which it waits for until ctx ends.
func (c *Clipboard) Claim(ctx context.Context, id uint64) error {
	claimed := make(chan error, 1)
	err := c.restore(id, func(err error) {
		if err == nil {
			err = c.dev.afterSync(func() { claimed <- nil })
		}
		if err != nil {
			claimed <- err
		}
	}, app.SelectionClipboard)
	if err == nil {
		select {
		case err = <-claimed:
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err != nil {
		return fmt.Errorf("clipboard: put entry %d back: %w", id, err)
	}
	return nil
}

// CopyForPaste is Copy onto the primary selection as well, so the
// Shift+Insert a paste is sent as pastes the entry in any window:
// toolkits paste the regular selection on it, terminals the primary
// one.
func (c *Clipboard) CopyForPaste(id uint64) bool {
	return c.restore(id, logUnclaimed, app.SelectionClipboard, app.SelectionPrimary) == nil
}

func logUnclaimed(err error) {
	if err != nil {
		log.Printf("clipboard: %v", err)
	}
}

// restore has the loop claim each of sels with the entry, then tell
// claimed what came of it. It fails when there is no entry to claim with.
func (c *Clipboard) restore(id uint64, claimed func(error), sels ...app.Selection) error {
	mime, p, err := c.hold(id, len(sels))
	if err != nil {
		return err
	}
	c.invoke(func() {
		var errs []error
		for _, sel := range sels {
			errs = append(errs, c.claim(sel, mime, p))
		}
		claimed(errors.Join(errs...))
	})
	return nil
}

// hold holds the entry n times, its bytes read in from disk if that is
// where they still are.
func (c *Clipboard) hold(id uint64, n int) (string, *payload, error) {
	c.loadEntry(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	mime, p, err := c.history.hold(id)
	if err != nil {
		return "", nil, err
	}
	for range n - 1 {
		p.hold()
	}
	return mime, p, nil
}

// claim takes sel with p under mime's offer set, handing one of the
// caller's holds on p to the claim. Each request holds p again while
// its bytes are written off the loop, so neither the history dropping
// the entry nor the claim ending can free them mid-paste. Loop
// goroutine only.
func (c *Clipboard) claim(sel app.Selection, mime string, p *payload) error {
	_, err := c.serve(sel, app.SelectionSource{
		Mimes: offerMimes(mime),
		// The receiver may ask under any mime offered; every alias is
		// an alias for the entry's own type, so the bytes are the same.
		Send: func(_ string, w io.WriteCloser) {
			p.hold()
			go func() {
				_, err := w.Write(p.bytes())
				p.release()
				finishPaste(mime, w, err)
			}()
		},
	}, p.release)
	if err != nil {
		return fmt.Errorf("cannot take the %s selection: %w", sel, err)
	}
	return nil
}

// takeOver claims the regular selection with the entry a copy whose
// owner let go of it became. Loop goroutine only.
func (c *Clipboard) takeOver(id uint64) {
	mime, p, err := c.hold(id, 1)
	if err != nil {
		return
	}
	logUnclaimed(c.claim(app.SelectionClipboard, mime, p))
}

// Put claims the regular selection with content through data-control,
// which needs neither keyboard focus nor an input event, serves it to
// every receiver that asks until another client takes the selection,
// and remembers it like any other copy. Retract, from any goroutine,
// takes the copy back: it gives the selection up if it still holds it,
// and the history forgets the entry unless someone else copied the same.
// Loop goroutine only.
func (c *Clipboard) Put(content transfer.Content) (retract func(), err error) {
	if content.Empty() {
		return nil, errors.New("clipboard: put: the content offers no mime type")
	}
	s, err := c.serve(app.SelectionClipboard, app.SelectionSource{
		Mimes: content.Mimes,
		Send: func(mime string, w io.WriteCloser) {
			go func() { finishPaste(mime, w, content.Write(mime, w)) }()
		},
	}, func() {})
	if err != nil {
		return nil, fmt.Errorf("clipboard: put %v: %w", content.Mimes, err)
	}
	read := c.record(content)
	return func() {
		c.takeBack(read)
		c.invoke(func() { c.giveUp(s) })
	}, nil
}

// giveUp ends s if it still holds the regular selection. Loop goroutine
// only.
func (c *Clipboard) giveUp(s *serving) {
	if c.serving[app.SelectionClipboard] != s {
		return
	}
	delete(c.serving, app.SelectionClipboard)
	s.claim.Release()
	s.end()
}

// takeBack takes the copy read records, nil for one the history does not
// keep, out of the history again, or keeps it from getting there. It does
// not wait for the loop, which may have ended.
func (c *Clipboard) takeBack(read *pendingRead) {
	if read == nil {
		return
	}
	c.mu.Lock()
	id, again := read.id, read.retracted
	read.retracted = true
	c.mu.Unlock()
	if id != 0 && !again {
		c.drop(id, (*History).takeBack)
	}
}

func (c *Clipboard) record(content transfer.Content) *pendingRead {
	if IsSensitive(content.Mimes) {
		return nil
	}
	mime, ok := BestMime(content.Mimes)
	if !ok {
		return nil
	}
	read, _ := c.startRead(mime)
	if read == nil {
		return nil
	}
	err := content.Write(mime, read.buf)
	if err != nil && !errors.Is(err, offheap.ErrBufferFull) {
		log.Printf("clipboard: cannot remember the %s copy: %v", mime, err)
	}
	c.finishRead(read, err == nil)
	return read
}

func finishPaste(mime string, w io.WriteCloser, err error) {
	if err != nil {
		log.Printf("clipboard: cannot paste the %s entry: %v", mime, err)
	}
	if err := w.Close(); err != nil {
		log.Printf("clipboard: cannot finish pasting the %s entry: %v", mime, err)
	}
}

func (c *Clipboard) serve(sel app.Selection, src app.SelectionSource, release func()) (*serving, error) {
	cl, err := c.dev.claim(sel, src)
	if err != nil {
		release()
		return nil, err
	}
	s := &serving{claim: cl, release: release}
	c.serving[sel] = s
	cl.OnCancelled(func() {
		s.end()
		if c.serving[sel] == s {
			delete(c.serving, sel)
		}
	})
	return s, nil
}

// Close gives up the selections it holds and frees the history; the
// clipboard records nothing afterwards. Pastes still being written
// free their entry when they finish; reads still in flight are freed
// now, and their transfers end on the next write. A persisted history
// is saved one last time first, and a copy taken back later still leaves
// it. Loop goroutine, or once the loop ended.
func (c *Clipboard) Close() {
	for sel, s := range c.serving {
		delete(c.serving, sel)
		s.claim.Release()
		s.end()
	}
	c.current, c.orphan = nil, nil
	for _, r := range c.reads {
		r.discard()
	}
	c.reads = nil
	sv := c.stopSaver()
	c.mu.Lock()
	c.closed = true
	if sv != nil {
		c.saved = sv.store
	}
	c.mu.Unlock()
	if sv != nil {
		if err := c.store(sv.store, historyShelf); err != nil {
			log.Printf("clipboard: saving the history on close: %v", err)
		}
	}
	c.changes.Close()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.history.Close()
}

// selectionChanged reads whatever just landed on the clipboard into
// the history, and takes an emptied clipboard over. Loop goroutine.
func (c *Clipboard) selectionChanged(offer selectionOffer) {
	c.orphan = nil
	if offer == nil {
		c.ownerGone()
		return
	}
	c.current = nil
	// Our own restore announced back: reading it would put this
	// process on both ends of the pipe, and it is already in the
	// history, which is how it got here.
	if offer.Own() {
		return
	}
	mimes := offer.Mimes()
	if len(mimes) == 0 || IsSensitive(mimes) {
		return
	}
	mime, ok := BestMime(mimes)
	if !ok {
		return
	}
	read, limit := c.startRead(mime)
	if read == nil {
		return
	}
	c.current = read
	err := offer.ReadTo(mime, int64(limit), read.buf, func(_ int64, err error) {
		// An oversized selection is refused whole, the same verdict the
		// history would give it; anything else is worth a line.
		if err != nil && !errors.Is(err, app.ErrTransferTooLarge) {
			log.Printf("clipboard: cannot read the selection (%s): %v", mime, err)
		}
		c.finishRead(read, err == nil)
	})
	if err != nil {
		log.Printf("clipboard: cannot read the selection (%s): %v", mime, err)
		c.finishRead(read, false)
	}
}

// ownerGone takes the emptied clipboard over with the entry the copy on
// it became, once that is recorded and the compositor answered a sync:
// an owner replacing its copy may let go of the old one before it sets
// the new one, as Chromium does, and the new one, announced before the
// answer, must not be overwritten with the old. A copy the history did
// not keep, and our own selection cleared by someone else, stay gone.
// Loop goroutine.
func (c *Clipboard) ownerGone() {
	r := c.current
	c.current = nil
	if r == nil || (r.flushed && r.id == 0) {
		return
	}
	c.orphan, c.orphanSynced = r, false
	if err := c.dev.afterSync(func() {
		if c.orphan != r {
			return
		}
		c.orphanSynced = true
		c.adoptOrphan()
	}); err != nil {
		c.orphan = nil
		log.Printf("clipboard: cannot take the emptied clipboard over: %v", err)
	}
}

// adoptOrphan takes the selection over with the orphaned copy once its
// read is recorded and the sync answered. Loop goroutine.
func (c *Clipboard) adoptOrphan() {
	r := c.orphan
	if r == nil || !r.flushed || !c.orphanSynced {
		return
	}
	c.orphan = nil
	if r.id != 0 {
		c.takeOver(r.id)
	}
}

func (c *Clipboard) startRead(mime string) (*pendingRead, int) {
	c.mu.Lock()
	limit := c.history.maxEntryBytes
	mem := &c.history.mem
	closed := c.closed
	c.mu.Unlock()
	if limit == 0 || closed {
		return nil, 0
	}
	buf, err := offheap.NewBuffer(mem, limit)
	if err != nil {
		log.Printf("clipboard: cannot read the selection (%s): %v", mime, err)
		return nil, 0
	}
	read := &pendingRead{mime: mime, buf: buf}
	c.reads = append(c.reads, read)
	return read, limit
}

// finishRead marks a read done, freeing a failed one's partial bytes
// at once, and records what the queue can.
func (c *Clipboard) finishRead(r *pendingRead, ok bool) {
	r.done, r.ok = true, ok
	if !ok {
		r.discard()
	}
	c.flushReads()
}

// flushReads records every finished read at the head of the queue,
// stopping at the first one still in flight, and takes the selection
// over with an orphaned one. Reads finishing after Close were freed
// with the queue.
func (c *Clipboard) flushReads() {
	c.recordFinished()
	c.adoptOrphan()
}

// recordFinished is flushReads' bookkeeping under c.mu.
func (c *Clipboard) recordFinished() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	for len(c.reads) > 0 && c.reads[0].done {
		r := c.reads[0]
		if r.ok {
			c.remember(r)
			c.changed()
		}
		r.flushed = true
		c.reads[0] = nil
		c.reads = c.reads[1:]
	}
}

// remember hands a finished read's bytes to the history. c.mu held.
func (c *Clipboard) remember(r *pendingRead) {
	if r.retracted {
		r.discard()
		return
	}
	buf, err := r.buf.Take()
	if err != nil {
		log.Printf("clipboard: cannot take the %s selection read: %v", r.mime, err)
		return
	}
	id, _, err := c.history.pushOwned(r.mime, buf)
	r.id = id
	if err != nil {
		log.Printf("clipboard: cannot remember the selection (%s, %d bytes): %v", r.mime, buf.Len(), err)
	}
}

// dataControl adapts lys-ui's device to selectionDevice.
type dataControl struct{ dc *app.DataControl }

func (d dataControl) watch(fn func(selectionOffer)) {
	d.dc.OnSelection(func(sel app.Selection, offer *app.SelectionOffer) {
		if sel != app.SelectionClipboard {
			return
		}
		if offer == nil {
			fn(nil)
			return
		}
		fn(offer)
	})
}

func (d dataControl) afterSync(fn func()) error { return d.dc.AfterSync(fn) }

func (d dataControl) claim(sel app.Selection, src app.SelectionSource) (selectionClaim, error) {
	cl, err := d.dc.SetSelection(sel, src)
	if err != nil {
		return nil, err
	}
	return cl, nil
}
