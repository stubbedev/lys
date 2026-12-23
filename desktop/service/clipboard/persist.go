package clipboard

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/offheap"
)

// ErrNoPinStore is a pin with nowhere to keep it: the session has no
// data directory.
var ErrNoPinStore = errors.New("clipboard: pinned entries have no store")

// CanPin reports whether entries can be pinned at all.
func (c *Clipboard) CanPin() bool { return c.pins != nil }

// Pin keeps an entry for good: listed first, never evicted, and written
// to the pinned store before Pin returns. Refused past the pinned
// budget, with ErrPinnedFull.
func (c *Clipboard) Pin(id uint64) error {
	if c.pins == nil {
		return ErrNoPinStore
	}
	c.loadEntry(id)
	c.mu.Lock()
	err := c.history.Pin(id)
	c.mu.Unlock()
	if err != nil {
		return fmt.Errorf("clipboard: pin entry %d: %w", id, err)
	}
	if err := c.store(c.pins, pinnedShelf); err != nil {
		c.mu.Lock()
		err = errors.Join(err, c.history.Unpin(id))
		c.mu.Unlock()
		return fmt.Errorf("clipboard: pin entry %d: %w", id, err)
	}
	c.changed()
	return nil
}

// Unpin returns an entry to the rest of the history and removes it
// from the pinned store; the budget may then evict it like any other. Its
// bytes are read first, for that store is the only one with them.
func (c *Clipboard) Unpin(id uint64) error {
	if c.pins == nil {
		return ErrNoPinStore
	}
	c.loadEntry(id)
	c.mu.Lock()
	if len(c.history.unloaded(withID(id))) > 0 {
		c.mu.Unlock()
		return fmt.Errorf("clipboard: unpin entry %d: %w", id, errNotInMemory)
	}
	pinned := c.history.pinned(id)
	err := c.history.Unpin(id)
	c.mu.Unlock()
	if err != nil {
		return fmt.Errorf("clipboard: unpin entry %d: %w", id, err)
	}
	if !pinned {
		return nil
	}
	c.changed()
	if err := c.store(c.pins, pinnedShelf); err != nil {
		return fmt.Errorf("clipboard: unpin entry %d: %w", id, err)
	}
	return nil
}

func withID(id uint64) func(*stored) bool {
	return func(e *stored) bool { return e.id == id }
}

// loadEntry reads the bytes of the entry with this id, as load does.
func (c *Clipboard) loadEntry(id uint64) { c.load(withID(id)) }

// loadUnlisted reads the entries a listing could not show without their
// bytes, and stores the heads that gave, so the next session need not.
func (c *Clipboard) loadUnlisted() {
	learned := c.load(func(e *stored) bool { return !e.listable() })
	if learned[historyShelf] {
		c.changed()
	}
	if learned[pinnedShelf] {
		if err := c.store(c.pins, pinnedShelf); err != nil {
			log.Printf("clipboard: storing what the pinned entries are listed by: %v", err)
		}
	}
}

// load reads the bytes of the entries wanted that were restored from
// disk, and reports the shelves of those whose heads they told. An entry whose stored bytes are gone or damaged is forgotten,
// said in the log; any other read failure leaves it for the next try.
func (c *Clipboard) load(wanted func(*stored) bool) (learned [len(shelves)]bool) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return learned
	}
	todo := c.history.unloaded(wanted)
	pins := c.pins
	var saved *Store
	if c.saver != nil {
		saved = c.saver.store
	}
	c.mu.Unlock()
	mem := &c.history.mem
	for _, d := range todo {
		store := saved
		if d.on == pinnedShelf {
			store = pins
		}
		if store == nil {
			continue
		}
		buf, err := offheap.NewBuffer(mem, d.rec.Size)
		if err == nil {
			err = store.Read(d.rec, buf)
		}
		if err != nil {
			if buf != nil {
				err = errors.Join(err, buf.Free())
			}
			log.Printf("clipboard: restoring entry %d: %v", d.id, err)
			if errors.Is(err, ErrCorrupt) || errors.Is(err, os.ErrNotExist) {
				c.Forget(d.id)
			}
			continue
		}
		data, err := buf.Take()
		if err != nil {
			log.Printf("clipboard: restoring entry %d: %v", d.id, err)
			continue
		}
		c.mu.Lock()
		filled, told := c.history.fill(d.id, data)
		c.mu.Unlock()
		if !filled {
			if err := offheap.Free(mem, data); err != nil {
				log.Printf("clipboard: freeing restored entry %d: %v", d.id, err)
			}
			continue
		}
		if told {
			learned[d.on] = true
		}
	}
	return learned
}

// store writes the entries on one shelf to s as they stand. One store
// runs at a time, so a later state never lands under an earlier one.
func (c *Clipboard) store(s *Store, on shelf) error {
	c.storing.Lock()
	defer c.storing.Unlock()
	c.mu.Lock()
	held := c.history.held(on)
	c.mu.Unlock()
	defer func() {
		for _, e := range held {
			if e.p != nil {
				e.p.release()
			}
		}
	}()
	items := make([]storeItem, len(held))
	for i := range held {
		e := &held[i]
		if !e.summed {
			e.digest, e.head = DigestOf(e.p.bytes()), headOf(e.mime, e.p.bytes())
		}
		items[i].rec = Record{Digest: e.digest, Mime: e.mime, Size: e.size, Head: e.head}
		if e.p != nil {
			items[i].data = e.p.bytes()
		}
	}
	err := s.Sync(items)
	c.mu.Lock()
	for _, e := range held {
		if !e.summed {
			c.history.setSummed(e.id, e.digest, e.head)
		}
	}
	c.mu.Unlock()
	return err
}

// saver keeps the unpinned entries on disk, writing the history as it
// stands whenever it changed: changes while a write runs fold into the
// next, so nothing queues up behind a slow disk.
type saver struct {
	store *Store
	stop  func()
	done  chan struct{}
}

// SetPersist starts keeping the unpinned entries in store, or, with
// nil, stops and removes what was kept: the entries restored from it
// and not listed since go with it, the rest stay in memory.
func (c *Clipboard) SetPersist(store *Store) error {
	c.mu.Lock()
	running := c.saver != nil
	c.mu.Unlock()
	switch {
	case store != nil && !running:
		c.startSaver(store)
		c.changed()
		return nil
	case store == nil && running:
		c.load(func(e *stored) bool { return e.seen && !e.pinned })
		c.mu.Lock()
		c.history.dropUnloaded()
		c.mu.Unlock()
		if sv := c.stopSaver(); sv != nil {
			c.changed()
			return sv.store.Sync(nil)
		}
	}
	return nil
}

func (c *Clipboard) startSaver(store *Store) {
	ticks, stop := c.changes.Subscribe()
	sv := &saver{store: store, stop: stop, done: make(chan struct{})}
	c.mu.Lock()
	c.saver = sv
	c.mu.Unlock()
	go func() {
		defer close(sv.done)
		for range ticks {
			if err := c.store(sv.store, historyShelf); err != nil {
				log.Printf("clipboard: saving the history: %v", err)
			}
		}
	}()
}

// stopSaver ends the saver, if one runs, and hands it back for its
// store to be saved to one last time or emptied.
func (c *Clipboard) stopSaver() *saver {
	c.mu.Lock()
	sv := c.saver
	c.saver = nil
	c.mu.Unlock()
	if sv != nil {
		sv.stop()
		<-sv.done
	}
	return sv
}

// changed tells the saver, if one runs, and everyone following Changes; a
// tick still pending covers this change too.
func (c *Clipboard) changed() { feed.Notify(&c.changes) }

// The stores' directories under the shell's data directory.
const (
	pinnedDir  = "clipboard-pinned"
	historyDir = "clipboard-history"
)

// OpenPinnedStore opens the pinned entries' store under dataDir, the
// shell's data directory.
func OpenPinnedStore(dataDir string) (*Store, error) {
	return OpenStore(filepath.Join(dataDir, pinnedDir))
}

// OpenHistoryStore opens the persisted history's store under dataDir.
func OpenHistoryStore(dataDir string) (*Store, error) {
	return OpenStore(filepath.Join(dataDir, historyDir))
}

// Persisting reports whether the unpinned entries are kept on disk.
func (c *Clipboard) Persisting() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saver != nil
}
