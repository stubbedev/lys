package lazy

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

var (
	made  atomic.Int32
	table = Value[map[string]int]{Make: func() map[string]int {
		made.Add(1)
		return map[string]int{"one": 1}
	}}
	digits = Regexp{Pattern: `^\d+$`}
	broken = Regexp{Pattern: `(`}
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestAValueIsMadeOnceForEveryReader(t *testing.T) {
	if n := made.Load(); n != 0 {
		t.Fatalf("made %d times before anyone read it", n)
	}
	var readers sync.WaitGroup
	for range 8 {
		readers.Go(func() {
			if got := table.Get()["one"]; got != 1 {
				t.Errorf("read %d, want 1", got)
			}
		})
	}
	readers.Wait()
	if n := made.Load(); n != 1 {
		t.Errorf("made %d times for eight readers, want 1", n)
	}
	testbuild.SkipAllocBudget(t)
	if n := testbuild.AllocsPerRun(100, func() { table.Get() }); n != 0 {
		t.Errorf("reading it again allocates %v objects", n)
	}
}

func TestAPatternIsCompiledOnce(t *testing.T) {
	first := digits.Get()
	if !first.MatchString("42") || first.MatchString("4 2") {
		t.Error("the pattern matches something else")
	}
	if digits.Get() != first {
		t.Error("two readers got two patterns")
	}
}

func TestAPatternThatDoesNotCompilePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a broken pattern was compiled")
		}
	}()
	broken.Get()
}
