package clock

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
)

// jumpingClock is a wall clock that can jump against the timers, as a
// suspend and a step of the clock have it do.
type jumpingClock struct {
	awake *fakeclock.Clock
	ahead time.Duration
	*alarms
}

func newJumpingClock() *jumpingClock {
	c := &jumpingClock{awake: fakeclock.New()}
	c.alarms = newAlarms(func() time.Time { return c.awake.Now().Add(c.ahead) }, c.awake.AfterFunc)
	return c
}

func (c *jumpingClock) jump(by time.Duration) {
	c.ahead += by
	c.jumped()
}

func TestAnAlarmRingsAtItsInstantAcrossJumpsOfTheClock(t *testing.T) {
	for name, tc := range map[string]struct {
		jump, awake time.Duration
	}{
		"no jump":               {0, time.Hour},
		"a suspend":             {40 * time.Minute, 20 * time.Minute},
		"a clock set back":      {-30 * time.Minute, 90 * time.Minute},
		"a suspend past it all": {2 * time.Hour, 0},
	} {
		c := newJumpingClock()
		rung := 0
		c.set(c.now().Add(time.Hour), func() { rung++ })
		c.jump(tc.jump)
		if tc.awake > 0 {
			c.awake.Advance(tc.awake - time.Second)
			if rung != 0 {
				t.Errorf("%s: the alarm rang before its instant", name)
			}
			c.awake.Advance(time.Second)
		} else {
			c.awake.Advance(0)
		}
		if rung != 1 {
			t.Errorf("%s: the alarm rang %d times at its instant, want once", name, rung)
		}
		if n := c.awake.Armed(); n != 0 {
			t.Errorf("%s: %d timers left armed, want none", name, n)
		}
	}
}

func TestAnAlarmStoppedBeforeAJumpNeverRings(t *testing.T) {
	c := newJumpingClock()
	stop := c.set(c.now().Add(time.Hour), func() { t.Error("a stopped alarm rang") })
	if !stop() {
		t.Error("stopping an armed alarm reported it was not armed")
	}
	if stop() {
		t.Error("stopping an alarm twice reported it armed again")
	}
	c.jump(2 * time.Hour)
	c.awake.Advance(2 * time.Hour)
}

func TestTheWallClockRearmsItsAlarmsOnAJump(t *testing.T) {
	w, err := NewWall(filepath.Join(t.TempDir(), "localtime"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	c := newJumpingClock()
	w.alarms = c.alarms
	rung := false
	w.At(c.now().Add(time.Hour), func() { rung = true })
	c.ahead = time.Hour
	c.awake.Advance(0)
	if rung {
		t.Fatal("the alarm rang before the jump was told")
	}
	w.serialize(w.jumped)
	c.awake.Advance(0)
	if !rung {
		t.Error("the alarm did not ring after a jump past its instant")
	}
}
