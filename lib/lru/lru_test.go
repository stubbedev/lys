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

func TestEvictingHearsEachEntryTheBudgetPushesOut(t *testing.T) {
	var heard []int
	c := NewEvicting(2, func(k, v int) {
		if v != k*10 {
			t.Errorf("evicted %d with %d, want its own value", k, v)
		}
		heard = append(heard, k)
	})
	for k := range 4 {
		c.Put(k, k*10, 1)
	}
	if len(heard) != 2 || heard[0] != 0 || heard[1] != 1 {
		t.Fatalf("heard %v evicted, want the two coldest, 0 then 1", heard)
	}
	c.DropAll()
	if len(heard) != 2 {
		t.Errorf("DropAll handed %v to the eviction hook, want nothing", heard[2:])
	}
}

func TestRemoveDropsOneEntryAndItsCost(t *testing.T) {
	var evicted []int
	c := NewEvicting[int, int](100, func(k, _ int) { evicted = append(evicted, k) })
	if c.Remove(1) {
		t.Error("an empty cache removed an entry")
	}
	c.Put(1, 1, 40)
	c.Put(2, 2, 40)
	c.Put(3, 3, 20)
	if !c.Remove(2) {
		t.Fatal("a cached entry was not removed")
	}
	if c.Remove(2) {
		t.Error("an entry was removed twice")
	}
	if _, ok := c.Get(2); ok {
		t.Error("a removed entry is still served")
	}
	c.Put(4, 4, 40)
	for _, k := range []int{1, 3, 4} {
		if _, ok := c.Get(k); !ok {
			t.Errorf("entry %d was evicted though the removal freed its room", k)
		}
	}
	if len(evicted) != 0 {
		t.Errorf("evicted %v, want none: a removal is no eviction", evicted)
	}
	if !c.Remove(1) || !c.Remove(3) || !c.Remove(4) || c.Len() != 0 {
		t.Errorf("removing every entry left %d", c.Len())
	}
	c.Put(5, 5, 100)
	if _, ok := c.Get(5); !ok || c.Len() != 1 {
		t.Error("an emptied cache does not take a full-budget entry")
	}
}
