package compositor

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/seat"
)

func TestARepeatRateOfZeroDoesNotRepeat(t *testing.T) {
	for _, rate := range []int32{0, -1} {
		if _, repeats := newRepeatRate(rate); repeats {
			t.Errorf("rate %d repeats", rate)
		}
	}
	if _, repeats := newRepeatRate(1); !repeats {
		t.Error("rate 1 does not repeat")
	}
}

func TestARepeatingRateFiresOneOverItsRate(t *testing.T) {
	for rate, want := range map[int32]time.Duration{
		1:   time.Second,
		50:  20 * time.Millisecond,
		250: 4 * time.Millisecond,
	} {
		got, _ := newRepeatRate(rate)
		if got.interval() != want {
			t.Errorf("rate %d repeats every %v, want %v", rate, got.interval(), want)
		}
	}
	for _, rate := range []int32{int32(time.Second) + 1, int32(time.Second) * 2} {
		got, _ := newRepeatRate(rate)
		if got.interval() <= 0 {
			t.Errorf("rate %d repeats every %v, want a positive interval", rate, got.interval())
		}
	}
}

func TestABindHeldAtARepeatRateOfZeroDoesNotRepeat(t *testing.T) {
	r := setup(t)
	var fired int
	r.on(func() {
		c := r.comp
		c.seatConfig.RepeatRate = 0
		if err := c.repeatKey(30, func() { fired++ }); err != nil {
			t.Errorf("arming a repeat at rate 0: %v", err)
		}
		if c.repeat.held != nil {
			t.Errorf("a repeat is held at rate 0")
		}
		if err := c.repeatFired(); err != nil {
			t.Errorf("a repeat fires at rate 0: %v", err)
		}
		if fired != 0 {
			t.Errorf("a bind at rate 0 repeated %d times", fired)
		}
	})
}

func TestAHeldRepeatStopsWhenTheRateDropsToZero(t *testing.T) {
	r := setup(t)
	var fired int
	var held bool
	r.on(func() {
		c := r.comp
		if err := c.repeatKey(30, func() { fired++ }); err != nil {
			t.Fatalf("arming the repeat at rate %d: %v", c.seatConfig.RepeatRate, err)
		}
		if c.repeat.held == nil {
			t.Fatalf("no repeat is held at rate %d", c.seatConfig.RepeatRate)
		}
		c.seatConfig.RepeatRate = 0
		if err := c.repeatFired(); err != nil {
			t.Errorf("the held repeat fires at rate 0: %v", err)
		}
		held = c.repeat.held != nil
		if fired != 0 {
			t.Errorf("the held bind repeated %d times at rate 0", fired)
		}
		if err := c.repeatFired(); err != nil {
			t.Errorf("the held repeat fires again at rate 0: %v", err)
		}
	})
	if held {
		t.Error("a repeat is still held after the rate dropped to 0")
	}
	if fired != 0 {
		t.Errorf("the held bind repeated %d times at rate 0", fired)
	}
}

func TestAHeldRepeatFiresWhileTheRateRepeats(t *testing.T) {
	r := setup(t)
	var fired int
	r.on(func() {
		c := r.comp
		c.seatConfig.RepeatRate = 1
		if err := c.repeatKey(30, func() { fired++ }); err != nil {
			t.Fatalf("arming the repeat at rate 1: %v", err)
		}
		for range 2 {
			if err := c.repeatFired(); err != nil {
				t.Errorf("the held repeat fires at rate 1: %v", err)
			}
		}
		if c.repeat.held == nil {
			t.Error("the repeat is no longer held while the rate repeats")
		}
		if fired != 2 {
			t.Errorf("the held bind repeated %d times, want 2", fired)
		}
	})
}

func TestAVirtualKeyboardThatLeavesStopsOnlyItsOwnRepeat(t *testing.T) {
	const own, other = 105, 106
	for name, tc := range map[string]struct {
		repeats  uint32
		physical []uint32
		stops    bool
	}{
		"its own key":                         {repeats: own, stops: true},
		"another key":                         {repeats: other},
		"its key, held on a keyboard as well": {repeats: own, physical: []uint32{own}},
	} {
		t.Run(name, func(t *testing.T) {
			r := setup(t)
			r.on(func() {
				c := r.comp
				c.held = tc.physical
				if err := c.repeatKey(tc.repeats, func() {}); err != nil {
					t.Fatalf("arming the repeat: %v", err)
				}
				v := &virtualKeyboard{c: c, kb: seat.NewVirtualKeyboard(), taken: []uint32{own}}
				if err := v.gone(); err != nil {
					t.Errorf("the virtual keyboard leaves: %v", err)
				}
				if stopped := c.repeat.held == nil; stopped != tc.stops {
					t.Errorf("the repeat stopped: %v, want %v", stopped, tc.stops)
				}
			})
		})
	}
}
