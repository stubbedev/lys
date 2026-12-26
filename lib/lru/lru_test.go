package lru

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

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
	if allocs := testbuild.AllocsPerRun(10, func() { fill() }); allocs > n/16 {
		t.Errorf("filling a cache with %d entries allocates %v times, want entries carved from shared chunks", n, allocs)
	}
	c := fill()
	next := n
	if allocs := testbuild.AllocsPerRun(1000, func() {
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
	if !slices.Equal(heard, []int{0, 1}) {
		t.Fatalf("heard %v evicted, want the two coldest, 0 then 1", heard)
	}
}

func TestEvictingHearsEveryEntryDropAllEmpties(t *testing.T) {
	var heard []int
	c := NewEvicting(100, func(k, v int) {
		if v != k*10 {
			t.Errorf("dropped %d with %d, want its own value", k, v)
		}
		heard = append(heard, k)
	})
	c.DropAll()
	if len(heard) != 0 {
		t.Fatalf("dropping an empty cache heard %v", heard)
	}
	for k := range 3 {
		c.Put(k, k*10, 1)
	}
	c.Get(0)
	c.DropAll()
	if want := []int{1, 2, 0}; !slices.Equal(heard, want) {
		t.Errorf("DropAll heard %v, want every entry oldest first, %v", heard, want)
	}
	if c.Len() != 0 || c.Cost() != 0 {
		t.Errorf("DropAll left %d entries costing %d", c.Len(), c.Cost())
	}
	c.Put(3, 30, 1)
	c.DropAll()
	if want := []int{1, 2, 0, 3}; !slices.Equal(heard, want) {
		t.Errorf("a dropped cache refilled and dropped again heard %v, want %v", heard, want)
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
	if c.Cost() != 60 {
		t.Errorf("cost %d after the removal, want 60", c.Cost())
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
	if !slices.Equal(evicted, []int{2}) {
		t.Errorf("the hook heard %v, want the removed entry 2 alone", evicted)
	}
	var newestFirst []int
	c.Each(func(k, _ int) { newestFirst = append(newestFirst, k) })
	if want := []int{4, 3, 1}; !slices.Equal(newestFirst, want) {
		t.Errorf("Each visited %v, want %v", newestFirst, want)
	}
	for _, k := range []int{1, 3, 4} {
		c.Remove(k)
	}
	if c.Len() != 0 || c.Cost() != 0 {
		t.Errorf("removing every entry left %d entries costing %d", c.Len(), c.Cost())
	}
	c.Put(5, 5, 100)
	if _, ok := c.Get(5); !ok || c.Len() != 1 {
		t.Error("an emptied cache does not take a full-budget entry")
	}
}

func TestAddKeepsTheFirstOfTwoValues(t *testing.T) {
	c := New[string, int](100)
	if kept, added := c.Add("k", 1, 10); !added || kept != 1 {
		t.Fatalf("the first add gave %d, %v", kept, added)
	}
	if kept, added := c.Add("k", 2, 10); added || kept != 1 {
		t.Errorf("the second add gave %d, %v, want the first value kept", kept, added)
	}
	if c.Cost() != 10 {
		t.Errorf("cost %d, want the one entry's 10", c.Cost())
	}
}

func TestPutOnACachedKeyHandsTheReplacedValueToTheHook(t *testing.T) {
	type heard struct{ k, v int }
	var evicted []heard
	c := NewEvicting(100, func(k, v int) { evicted = append(evicted, heard{k, v}) })
	c.Put(1, 10, 30)
	c.Put(2, 20, 30)
	c.Put(1, 11, 50)
	if want := []heard{{1, 10}}; !slices.Equal(evicted, want) {
		t.Fatalf("replacing 1 heard %v, want its old value %v", evicted, want)
	}
	if v, ok := c.Get(1); !ok || v != 11 {
		t.Errorf("1 holds %d, %v after the replacement, want 11", v, ok)
	}
	if c.Len() != 2 || c.Cost() != 80 {
		t.Errorf("the cache holds %d entries costing %d, want 2 costing 80", c.Len(), c.Cost())
	}
	c.DropAll()
	if want := []heard{{1, 10}, {2, 20}, {1, 11}}; !slices.Equal(evicted, want) {
		t.Errorf("dropping the cache heard %v, want the current values after the replaced one, %v", evicted, want)
	}
}
