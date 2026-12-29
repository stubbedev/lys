package itemsynctest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Server is a collection that a test changes as another client would.
type Server interface {
	// Contents are the items by a name of the server's own.
	Contents() map[string]itemsync.Content
	// Put writes the item called name.
	Put(name string, c itemsync.Content)
	// Remove deletes the item called name.
	Remove(name string)
}

// Remote is an itemsync.Remote in memory, and its Server.
type Remote struct {
	mu       sync.Mutex
	stamps   bool
	revision int
	epoch    int
	items    map[itemsync.Ref]*entry
	refuses  func(itemsync.Content) error
	nameless bool
}

// entry is an item or the trace of a deleted one.
type entry struct {
	revision int
	content  itemsync.Content
	gone     bool
}

// NewRemote makes an empty collection. One that stamps writes the version
// into each item it is sent.
func NewRemote(stamps bool) *Remote {
	return &Remote{stamps: stamps, items: map[itemsync.Ref]*entry{}}
}

// Unname has the collection drop the UID of each item it is sent, for
// which it has no place.
func (r *Remote) Unname() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nameless = true
}

// Whole implements itemsync.Partial.
func (r *Remote) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.nameless {
		return got, false
	}
	return withUIDOf(kept, got), false
}

// withUIDOf is got with the UID kept has, if any.
func withUIDOf(kept, got itemsync.Content) itemsync.Content {
	uid, ok := ParseFields(kept)[UID]
	if !ok {
		return got
	}
	return ParseFields(got).With(UID, uid).Content()
}

// Refuse has the collection answer what refuses says to each item it is
// sent, nil to take it.
func (r *Remote) Refuse(refuses func(itemsync.Content) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refuses = refuses
}

// ForgetTokens makes every token given so far an unknown one.
func (r *Remote) ForgetTokens() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.epoch++
}

func (e *entry) etag() itemsync.ETag { return itemsync.ETag(strconv.Itoa(e.revision)) }

func (r *Remote) item(ref itemsync.Ref) itemsync.Item {
	e := r.items[ref]
	return itemsync.Item{Ref: ref, ETag: e.etag(), Content: e.content}
}

func (r *Remote) there(ref itemsync.Ref) bool {
	e, ok := r.items[ref]
	return ok && !e.gone
}

func (r *Remote) write(ref itemsync.Ref, c itemsync.Content) itemsync.Item {
	r.revision++
	if r.nameless {
		c = ParseFields(c).without(UID).Content()
	}
	if r.stamps {
		c = ParseFields(c).With(Stamped, strconv.Itoa(r.revision)).Content()
	}
	r.items[ref] = &entry{revision: r.revision, content: c}
	return r.item(ref)
}

func (r *Remote) remove(ref itemsync.Ref) {
	r.revision++
	r.items[ref] = &entry{revision: r.revision, gone: true}
}

// Contents implements Server.
func (r *Remote) Contents() map[string]itemsync.Content {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]itemsync.Content{}
	for ref, e := range r.items {
		if !e.gone {
			out[string(ref)] = e.content
		}
	}
	return out
}

// Put implements Server.
func (r *Remote) Put(name string, c itemsync.Content) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.write(itemsync.Ref(name), c)
}

// Remove implements Server.
func (r *Remote) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remove(itemsync.Ref(name))
}

// Changes implements itemsync.Remote.
func (r *Remote) Changes(_ context.Context, since itemsync.Token) (itemsync.Changes, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	epoch, revision := r.epoch, 0
	if since != "" {
		if _, err := fmt.Sscanf(string(since), "%d:%d", &epoch, &revision); err != nil || epoch != r.epoch {
			return itemsync.Changes{}, itemsync.ErrToken
		}
	}
	out := itemsync.Changes{Next: itemsync.Token(fmt.Sprintf("%d:%d", r.epoch, r.revision))}
	for _, ref := range slices.Sorted(maps.Keys(r.items)) {
		switch e := r.items[ref]; {
		case e.revision <= revision:
		case !e.gone:
			out.Changed = append(out.Changed, itemsync.Change{Ref: ref, ETag: e.etag()})
		case since != "":
			out.Removed = append(out.Removed, ref)
		}
	}
	return out, nil
}

// Fetch implements itemsync.Remote.
func (r *Remote) Fetch(_ context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []itemsync.Item
	for _, ref := range refs {
		if r.there(ref) {
			out = append(out, r.item(ref))
		}
	}
	return out, nil
}

// Find implements itemsync.Remote.
func (r *Remote) Find(_ context.Context, name itemsync.Name) (*itemsync.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ref := itemsync.Ref(name); r.there(ref) {
		item := r.item(ref)
		return &item, nil
	}
	return nil, nil
}

// Create implements itemsync.Remote.
func (r *Remote) Create(_ context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.there(itemsync.Ref(name)) {
		return itemsync.Item{}, itemsync.ErrConflict
	}
	if err := r.refusal(c); err != nil {
		return itemsync.Item{}, err
	}
	return r.write(itemsync.Ref(name), c), nil
}

// refusal is why the collection does not take c, nil when it does.
func (r *Remote) refusal(c itemsync.Content) error {
	if r.refuses != nil {
		if err := r.refuses(c); err != nil {
			return err
		}
	}
	return nil
}

// at checks that s is the version an item is at.
func (r *Remote) at(s itemsync.Stamp) error {
	if !r.there(s.Ref) {
		return itemsync.ErrGone
	}
	if r.items[s.Ref].etag() != s.ETag {
		return itemsync.ErrConflict
	}
	return nil
}

// Replace implements itemsync.Remote.
func (r *Remote) Replace(_ context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.at(at); err != nil {
		return itemsync.Item{}, err
	}
	if err := r.refusal(c); err != nil {
		return itemsync.Item{}, err
	}
	return r.write(at.Ref, c), nil
}

// Delete implements itemsync.Remote.
func (r *Remote) Delete(_ context.Context, at itemsync.Stamp) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.at(at); err != nil {
		return err
	}
	r.remove(at.Ref)
	return nil
}
