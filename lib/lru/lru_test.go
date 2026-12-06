package lru

import "testing"

func TestLRUEvictionKeepsHotEntries(t *testing.T) {
	// The eviction discipline, pinned on a small cache: entries keep
	// their heat across hits, the budget pressure evicts the coldest
	// first, and the entry that triggered the put always survives.
	c := New[int, int](100)
	c.Put(1, 1, 30)
	c.Put(2, 2, 30)
	c.Put(3, 3, 30)
	for range 5 {
		if _, ok := c.Get(1); !ok { // entry 1 goes hot
			t.Fatal("live entry vanished without eviction pressure")
		}
	}
	c.Put(4, 4, 30) // 60 live + 30: the coldest entry (2) must go
	if _, ok := c.Get(2); ok {
		t.Error("the coldest entry survived eviction")
	}
	for _, k := range []int{1, 3, 4} {
		if _, ok := c.Get(k); !ok {
			t.Errorf("entry %d was evicted though it fit and stayed warm", k)
		}
	}
	c.Put(5, 5, 1000) // alone bigger than the budget: it must survive
	if _, ok := c.Get(5); !ok {
		t.Error("the freshly inserted entry was evicted")
	}
	if c.Len() != 1 {
		t.Errorf("cache holds %d entries, want only the oversized one", c.Len())
	}
}

func TestLRUEntriesShareChunksAndEvictedSlotsAreReused(t *testing.T) {
	const n = 4096
	v := new(int)
	fill := func() *Cache[int, *int] {
		c := New[int, *int](n)
		for i := range n {
			c.Put(i, v, 1)
		}
		return c
	}
	if allocs := testing.AllocsPerRun(10, func() { fill() }); allocs > n/16 {
		t.Errorf("filling a cache with %d entries allocates %v times, want entries carved from shared chunks", n, allocs)
	}
	c := fill()
	next := n
	if allocs := testing.AllocsPerRun(1000, func() {
		c.Put(next, v, 1)
		next++
	}); allocs != 0 {
		t.Errorf("a put that evicts allocates %v times, want the evicted slot reused", allocs)
	}
	if c.Len() != n {
		t.Errorf("cache holds %d entries after churn, want %d", c.Len(), n)
	}
	if _, ok := c.Get(next - 1); !ok {
		t.Error("the newest entry is missing after churn")
	}
	if _, ok := c.Get(next - n - 1); ok {
		t.Error("an entry older than the budget survived churn")
	}
}
