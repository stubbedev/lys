package presentpace

import (
	"testing"
	"time"
)

const refresh = time.Second / 60

func TestAShownCommitRunsItsWaitersAndTeachesThePacer(t *testing.T) {
	base := time.Unix(1000, 0)
	s := NewSurface(func() time.Time { return base })
	var heard []bool
	s.OnShown(func(waiters []func(), shown bool) {
		for _, fn := range waiters {
			fn()
		}
		heard = append(heard, shown)
	})
	ran := 0
	for range 8 {
		f := s.Pacer.Begin(base)
		s.Pacer.Committed(&f, base)
	}
	s.Commit(nil).Presented(base, refresh, true)
	now := base.Add(time.Millisecond)
	start, wait := s.Pacer.Wake(now)
	if !wait {
		t.Fatal("a presentation did not reach the pacer")
	}
	c := s.Commit([]func(){func() { ran++ }})
	f := s.Pacer.Begin(start)
	s.Pacer.Committed(&f, start)
	c.Plan(f)
	c.Presented(base.Add(refresh), refresh, true)
	if ran != 1 || len(heard) != 1 || !heard[0] {
		t.Fatalf("ran %d, heard %v; want the waiter run once as shown", ran, heard)
	}
	if st := s.Pacer.Stats(); st.Paced != 1 || st.Missed != 0 {
		t.Errorf("%+v, want the planned frame counted on time", st)
	}
	if again := s.Commit(nil); again != c || again.Waiters != nil {
		t.Errorf("the answered record was not reused clean: %p %v", again, again.Waiters)
	}
}

func TestADiscardedCommitHandsItsWaitersBackUnshown(t *testing.T) {
	s := NewSurface(time.Now)
	var heard []bool
	s.OnShown(func(_ []func(), shown bool) { heard = append(heard, shown) })
	s.Commit([]func(){func() {}}).Discarded()
	s.Commit(nil).Discarded()
	if len(heard) != 1 || heard[0] {
		t.Errorf("heard %v, want one unshown answer for the commit with waiters", heard)
	}
}

func TestATimeOffTheLocalClockLeavesThePacerUntaught(t *testing.T) {
	s := NewSurface(time.Now)
	s.Commit(nil).Presented(time.Unix(1000, 0), refresh, false)
	if _, wait := s.Pacer.Wake(time.Unix(1000, 0).Add(time.Millisecond)); wait {
		t.Error("a presentation off the local clock paced the next frame")
	}
}
