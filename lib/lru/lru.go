// Package lru is the byte-budget least-recently-used cache every lys
// cache of decoded or rendered data shares: shaped text, glyph and
// shadow masks, stylesheet images, icons.
package lru

import (
	"fmt"
	"sync"

	"github.com/stubbedev/memory-go/heapslab"
)

// Cache is a mutex-guarded LRU map with a byte budget. Entries move to
// the front on hit; eviction walks the back when a put pushes the total
// over budget, always keeping the freshly inserted entry. K must not
// retain more than the caller intends; V's cost is computed by callers
// and passed to put. Entries live in chunks of a pool, linked newest to
// oldest, so an insert after eviction reuses the evicted entry's slot
// and the collector tracks a chunk, not each entry.
type Cache[K comparable, V any] struct {
	gets    int
	misses  int
	mu      sync.Mutex
	entries map[K]heapslab.Item[entry[K, V]]
	pool    *heapslab.Pool[entry[K, V]]
	newest  heapslab.Item[entry[K, V]]
	oldest  heapslab.Item[entry[K, V]]
	live    int
	budget  int
	evicted func(K, V)
}

type entry[K comparable, V any] struct {
	key          K
	val          V
	cost         int
	newer, older heapslab.Item[entry[K, V]]
}

const chunk = 64

// New is an empty cache of budget, which holds nothing until its first
// put: a package-level cache costs its importer no code.
func New[K comparable, V any](budget int) *Cache[K, V] {
	return &Cache[K, V]{budget: budget}
}

// NewEvicting is New that hands evicted every value that leaves the
// cache, whether the budget pushes it out, Remove takes it, DropAll
// empties the cache or Put replaces it, under the cache's lock: for a
// caller keeping an index of what the cache holds, or releasing what
// its entries own.
func NewEvicting[K comparable, V any](budget int, evicted func(K, V)) *Cache[K, V] {
	return &Cache[K, V]{budget: budget, evicted: evicted}
}

// Get returns the cached value, marking it most recently used.
func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gets++
	it, ok := c.entries[key]
	if !ok {
		c.misses++
		var zero V
		return zero, false
	}
	c.unlink(it)
	c.pushNewest(it)
	return it.Value().val, true
}

// Fetch is the cached value of key, built by build, which also gives
// its cost, outside the lock on a miss; when two callers race on one
// key, the first value stored is kept and returned to both.
func (c *Cache[K, V]) Fetch(key K, build func() (V, int)) V {
	if v, ok := c.Get(key); ok {
		return v
	}
	v, cost := build()
	kept, _ := c.Add(key, v, cost)
	return kept
}

// Add stores val unless key is cached already, and returns what the
// cache holds for key afterwards, with whether that is val: the first
// of two racing builds is kept.
func (c *Cache[K, V]) Add(key K, val V, cost int) (kept V, added bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if it, ok := c.entries[key]; ok {
		c.unlink(it)
		c.pushNewest(it)
		return it.Value().val, false
	}
	c.putLocked(key, val, cost)
	return val, true
}

// Put inserts an entry, or replaces a cached key's value and hands the
// value it replaces to the evicted hook, and evicts least-recently-used
// entries while the total cost exceeds the budget. The new entry always
// survives: a cache that evicts what it was just asked for is useless.
func (c *Cache[K, V]) Put(key K, val V, cost int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putLocked(key, val, cost)
}

func (c *Cache[K, V]) putLocked(key K, val V, cost int) {
	if it, ok := c.entries[key]; ok {
		c.unlink(it)
		c.pushNewest(it)
		e := it.Value()
		replaced := e.val
		c.live += cost - e.cost
		e.val, e.cost = val, cost
		if c.evicted != nil {
			c.evicted(key, replaced)
		}
	} else {
		if c.entries == nil {
			pool, err := heapslab.NewPool[entry[K, V]](chunk)
			if err != nil {
				panic(fmt.Sprintf("lru: the cache's entry pool: %v", err))
			}
			c.entries, c.pool = make(map[K]heapslab.Item[entry[K, V]]), pool
		}
		it := c.pool.Get()
		*it.Value() = entry[K, V]{key: key, val: val, cost: cost}
		c.entries[key] = it
		c.pushNewest(it)
		c.live += cost
	}
	for c.live > c.budget && c.oldest != c.newest {
		c.dropLocked(c.oldest)
	}
}

func (c *Cache[K, V]) dropLocked(it heapslab.Item[entry[K, V]]) {
	e := it.Value()
	c.unlink(it)
	delete(c.entries, e.key)
	c.live -= e.cost
	if c.evicted != nil {
		c.evicted(e.key, e.val)
	}
	c.pool.Put(it)
}

func (c *Cache[K, V]) unlink(it heapslab.Item[entry[K, V]]) {
	e := it.Value()
	if e.newer.IsNil() {
		c.newest = e.older
	} else {
		e.newer.Value().older = e.older
	}
	if e.older.IsNil() {
		c.oldest = e.newer
	} else {
		e.older.Value().newer = e.newer
	}
	e.newer, e.older = heapslab.Item[entry[K, V]]{}, heapslab.Item[entry[K, V]]{}
}

func (c *Cache[K, V]) pushNewest(it heapslab.Item[entry[K, V]]) {
	e := it.Value()
	e.older = c.newest
	if c.newest.IsNil() {
		c.oldest = it
	} else {
		c.newest.Value().newer = it
	}
	c.newest = it
}

// Remove drops key's entry, handing it to the evicted hook, and
// reports whether there was one.
func (c *Cache[K, V]) Remove(key K) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	it, ok := c.entries[key]
	if !ok {
		return false
	}
	c.dropLocked(it)
	return true
}

// Each calls fn with every entry, newest first, under the cache's
// lock: fn must not call the cache.
func (c *Cache[K, V]) Each(fn func(K, V)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for it := c.newest; !it.IsNil(); {
		e := it.Value()
		fn(e.key, e.val)
		it = e.older
	}
}

// Cost is the total cost of the cached entries.
func (c *Cache[K, V]) Cost() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.live
}

// Len returns the number of cached entries.
func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// DropAll empties the cache, handing every entry to the evicted hook,
// oldest first. Tests use it to pin miss-path costs and to keep caches
// fixture-local.
func (c *Cache[K, V]) DropAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.evicted != nil {
		for it := c.oldest; !it.IsNil(); it = it.Value().newer {
			e := it.Value()
			c.evicted(e.key, e.val)
		}
	}
	if c.pool != nil {
		c.pool.Free()
	}
	c.entries, c.pool = nil, nil
	c.newest, c.oldest = heapslab.Item[entry[K, V]]{}, heapslab.Item[entry[K, V]]{}
	c.live = 0
}

// TakeCounts is the hits and misses of Get since the last call, which
// it starts again from zero: what a test counting a cache's work reads.
func (c *Cache[K, V]) TakeCounts() (hits, misses int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	hits, misses = c.gets-c.misses, c.misses
	c.gets, c.misses = 0, 0
	return hits, misses
}
