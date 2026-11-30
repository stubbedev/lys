package waittest

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

type fatalRecorder struct {
	testing.TB
	failure string
}

func (r *fatalRecorder) Helper() {}

func (r *fatalRecorder) Fatalf(format string, args ...any) {
	r.failure = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func failureOf(t *testing.T, wait func(testing.TB)) string {
	t.Helper()
	orig, origSlow := limit, slowLimit
	limit, slowLimit = 10*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { limit, slowLimit = orig, origSlow })
	r := &fatalRecorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait(r)
	}()
	<-done
	return r.failure
}

func TestForReturnsWhatArrives(t *testing.T) {
	ch := make(chan int, 1)
	ch <- 7
	if got := For(t, ch, "the value"); got != 7 {
		t.Errorf("For = %d, want what was sent", got)
	}
}

func TestForAnswersAClosedSignal(t *testing.T) {
	done := make(chan struct{})
	close(done)
	For(t, done, "the closed signal")
}

func TestForFailsNamingWhatNeverArrived(t *testing.T) {
	got := failureOf(t, func(tb testing.TB) { For(tb, make(chan int), "the reply") })
	if want := "waited 10ms for the reply"; got != want {
		t.Errorf("failure %q, want %q", got, want)
	}
}

func TestUntilReturnsOnceTheConditionHolds(t *testing.T) {
	polls := 0
	Until(t, func() bool { polls++; return polls == 3 }, "the third poll")
	if polls != 3 {
		t.Errorf("Until polled %d times, want to stop at the third", polls)
	}
}

func TestUntilFailsNamingWhatNeverHeld(t *testing.T) {
	got := failureOf(t, func(tb testing.TB) { Until(tb, func() bool { return false }, "the condition") })
	if want := "waited 10ms for the condition"; got != want {
		t.Errorf("failure %q, want %q", got, want)
	}
}

func TestUntilShowingReturnsOnceTheConditionHoldsWithoutAskingTheState(t *testing.T) {
	polls := 0
	UntilShowing(t, func() bool { polls++; return polls == 3 }, "the third poll", func() string {
		t.Error("the state was asked for a wait that ended")
		return ""
	})
	if polls != 3 {
		t.Errorf("UntilShowing polled %d times, want to stop at the third", polls)
	}
}

func TestUntilShowingFailsWithTheStateAndEveryGoroutine(t *testing.T) {
	parked := make(chan struct{})
	t.Cleanup(func() { close(parked) })
	go parkedWitness(parked)
	got := failureOf(t, func(tb testing.TB) {
		UntilShowing(tb, func() bool { return false }, "the row", func() string { return "rows [a b], selected 1" })
	})
	want := "waited 10ms for the row; saw:\nrows [a b], selected 1\ngoroutines:\ngoroutine "
	if !strings.HasPrefix(got, want) {
		t.Errorf("failure %q, want it to start %q", got, want)
	}
	if !strings.Contains(got, "waittest.parkedWitness") {
		t.Errorf("failure %q lacks the stack of a goroutine other than the waiting one", got)
	}
}

func parkedWitness(parked <-chan struct{}) { <-parked }

func TestForSlowWaitsForTheSlowLimit(t *testing.T) {
	got := failureOf(t, func(tb testing.TB) { ForSlow(tb, make(chan int), "the GPU worker") })
	if want := "waited 20ms for the GPU worker"; got != want {
		t.Errorf("failure %q, want %q", got, want)
	}
}

func TestUntilSlowWaitsForTheSlowLimit(t *testing.T) {
	got := failureOf(t, func(tb testing.TB) { UntilSlow(tb, func() bool { return false }, "the font scan") })
	if want := "waited 20ms for the font scan"; got != want {
		t.Errorf("failure %q, want %q", got, want)
	}
}

func TestReceiveReportsASentValue(t *testing.T) {
	ch := make(chan int, 1)
	ch <- 7
	if got, ok := Receive(t, ch, "the value"); got != 7 || !ok {
		t.Errorf("Receive = %d, %v, want what was sent and true", got, ok)
	}
}

func TestReceiveReportsAClosedChannel(t *testing.T) {
	ch := make(chan int)
	close(ch)
	if got, ok := Receive(t, ch, "the close"); got != 0 || ok {
		t.Errorf("Receive = %d, %v, want the zero value and false", got, ok)
	}
}

func TestReceiveFailsNamingWhatNeverArrived(t *testing.T) {
	got := failureOf(t, func(tb testing.TB) { Receive(tb, make(chan int), "the event") })
	if want := "waited 10ms for the event"; got != want {
		t.Errorf("failure %q, want %q", got, want)
	}
}

func TestUntilWaitingAllocatesNothingOnceWarm(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	polls := 0
	third := func() bool { polls++; return polls%3 == 0 }
	wait := func() { Until(t, third, "the third poll") }
	if n := testbuild.AllocatedAfter(wait, wait).Mallocs; n != 0 {
		t.Errorf("a wait over three polls allocated %d times, want none", n)
	}
	if polls != 6 {
		t.Errorf("the two waits polled %d times, want three each", polls)
	}
}

func sendAfterAPoll(start <-chan struct{}, out chan<- int) {
	for range start {
		time.Sleep(pollInterval)
		out <- 7
	}
}

func TestForWaitingAllocatesNothingOnceWarm(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	start, out := make(chan struct{}), make(chan int)
	defer close(start)
	go sendAfterAPoll(start, out)
	got := 0
	wait := func() {
		start <- struct{}{}
		got += For(t, out, "the value sent a poll later")
	}
	if n := testbuild.AllocatedAfter(wait, wait).Mallocs; n != 0 {
		t.Errorf("a wait for a value sent a poll later allocated %d times, want none", n)
	}
	if got != 14 {
		t.Errorf("the two waits received %d in all, want 7 each", got)
	}
}
