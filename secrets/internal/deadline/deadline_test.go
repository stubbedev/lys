package deadline_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
	"github.com/stubbedev/lys/secrets/internal/deadline"
	"github.com/stubbedev/lys/secrets/internal/deadline/deadlinetest"
)

func TestTheTimerIsArmedOnceADeadline(t *testing.T) {
	timer := deadlinetest.NewTimer()
	d := deadline.New(timer)
	start := timer.Now()
	by := func(at timerfd.Boot) {
		t.Helper()
		if err := d.By(at); err != nil {
			t.Fatal(err)
		}
	}
	require := func(when string, want ...timerfd.Boot) {
		t.Helper()
		if got := timer.Arms(); !slices.Equal(got, want) {
			t.Fatalf("%s: armed for %v, want %v", when, got, want)
		}
	}
	first, moved, sooner := start.Add(time.Hour), start.Add(90*time.Minute), start.Add(time.Minute)
	by(first)
	by(first)
	by(moved)
	require("after the deadline moved on", first)
	by(sooner)
	require("after a sooner one", first, sooner)
	timer.Advance(time.Minute)
	<-timer.C()
	d.Fired()
	by(moved)
	require("after the firing", first, sooner, moved)
}

func TestADeadlineTheTimerRefusesIsNotTakenForSet(t *testing.T) {
	timer := deadlinetest.NewTimer()
	refused := errors.New("no timer")
	timer.Refuse(func(timerfd.Boot) error { return refused })
	d := deadline.New(timer)
	at := timer.Now().Add(time.Hour)
	if err := d.By(at); !errors.Is(err, refused) {
		t.Fatalf("By = %v, want %v", err, refused)
	}
	timer.Refuse(func(timerfd.Boot) error { return nil })
	if err := d.By(at); err != nil || !slices.Equal(timer.Arms(), []timerfd.Boot{at}) {
		t.Errorf("the next By = %v, armed for %v; want it armed for %v", err, timer.Arms(), at)
	}
}
