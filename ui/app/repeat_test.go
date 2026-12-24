package app

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

func advertisedRepeat(rate, delayMs uint32) repeatInfo {
	return func() (uint32, uint32, bool) { return rate, delayMs, true }
}

func unadvertisedRepeat() (rate, delayMs uint32, advertised bool) { return 0, 0, false }

// fakeKeymap answers the per-key repeat flag, counting the keys it was
// asked about.
type fakeKeymap struct {
	repeat map[uint32]bool
	asked  []uint32
}

func (f *fakeKeymap) repeats(code uint32) bool {
	f.asked = append(f.asked, code)
	return f.repeat[code]
}

// everyKeyRepeats is a keymap that repeats every key.
func everyKeyRepeats(uint32) bool { return true }

// newTestRepeater builds a repeater over a keymap that repeats every
// key, for the tests whose keymap is not what they check.
func newTestRepeater(info repeatInfo, sync func(func()) error) *keyRepeater {
	return newKeyRepeater(time.Now, info, everyKeyRepeats, sync)
}

// answeredAtOnce is a compositor that answers a display sync before
// the request returns, with no event queued ahead of the answer.
func answeredAtOnce(fn func()) error {
	fn()
	return nil
}

// makeDue brings the held key's repeat deadline past.
func makeDue(r *keyRepeater) { r.next = r.now().Add(-time.Millisecond) }

// tickRepeat runs one repeat check, failing the test on a sync that
// could not be sent.
func tickRepeat(tb testing.TB, r *keyRepeater) (uint32, wlsession.Mods, bool) {
	tb.Helper()
	code, mods, ok, err := r.tick()
	if err != nil {
		tb.Fatal(err)
	}
	return code, mods, ok
}

// deferredSync is a compositor that answers display syncs only when the
// test lets it, counting the ones sent.
type deferredSync struct {
	pending []func()
	sent    int
}

func (d *deferredSync) sync(fn func()) error {
	d.pending = append(d.pending, fn)
	d.sent++
	return nil
}

func (d *deferredSync) answer() {
	pending := d.pending
	d.pending = nil
	for _, fn := range pending {
		fn()
	}
}

func TestKeyRepeater(t *testing.T) {
	t.Run("no repeat before the initial delay", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
		r.press(evdev.KeyA, wlsession.ModShift)
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("tick fired before the delay elapsed")
		}
	})

	t.Run("one repeat after the delay, then at the rate", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
		r.press(evdev.KeyA, 0)
		makeDue(r)
		code, _, ok := tickRepeat(t, r)
		if !ok || code != 30 {
			t.Errorf("tick = %d, %v, want 30, true", code, ok)
		}
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("second tick fired immediately after the first repeat")
		}
		makeDue(r)
		if _, _, ok = tickRepeat(t, r); !ok {
			t.Error("tick did not fire at the repeat rate")
		}
	})

	t.Run("release stops repeats", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
		r.press(evdev.KeyA, 0)
		r.release(30)
		makeDue(r)
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("tick fired after release")
		}
	})

	t.Run("a different key release does not stop the held key", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
		r.press(evdev.KeyA, 0)
		r.release(31)
		makeDue(r)
		if _, _, ok := tickRepeat(t, r); !ok {
			t.Error("unrelated release cancelled the held key's repeat")
		}
	})

	t.Run("a new press re-arms the delay", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
		r.press(evdev.KeyA, 0)
		makeDue(r)
		r.press(evdev.KeyA, 0)
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("re-press fired immediately instead of re-arming the delay")
		}
	})

	t.Run("a seat that advertises no repeat gets the fallback", func(t *testing.T) {
		r := newTestRepeater(unadvertisedRepeat, answeredAtOnce)
		r.press(evdev.KeyA, 0)
		want := [2]time.Duration{time.Second / fallbackRepeatRate, fallbackRepeatDelayMs * time.Millisecond}
		if got := [2]time.Duration{r.period, r.delay}; got != want {
			t.Errorf("period and delay %v, want the fallback %v", got, want)
		}
		if _, ok := r.nextDeadline(); !ok {
			t.Error("a key held on a seat without repeat_info does not repeat")
		}
	})

	t.Run("an advertised rate of 0 turns repeat off", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(0, 400), answeredAtOnce)
		r.press(evdev.KeyA, 0)
		if _, ok := r.nextDeadline(); ok {
			t.Error("a key held under a repeat rate of 0 schedules a repeat")
		}
		makeDue(r)
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("a key held under a repeat rate of 0 repeated")
		}
	})

	t.Run("each press reads the repeat the compositor gives now", func(t *testing.T) {
		rate, delay, advertised := uint32(0), uint32(0), false
		r := newTestRepeater(func() (uint32, uint32, bool) { return rate, delay, advertised }, answeredAtOnce)
		r.press(evdev.KeyA, 0)
		r.release(30)
		rate, delay, advertised = 50, 300, true
		r.press(evdev.KeyA, 0)
		want := [2]time.Duration{20 * time.Millisecond, 300 * time.Millisecond}
		if got := [2]time.Duration{r.period, r.delay}; got != want {
			t.Errorf("after repeat_info 50/300 the press repeats on %v, want %v", got, want)
		}
		r.release(30)
		rate = 0
		r.press(evdev.KeyA, 0)
		if _, ok := r.nextDeadline(); ok {
			t.Error("a press after the compositor turned repeat off still repeats")
		}
	})

	t.Run("late handling keeps the configured rate", func(t *testing.T) {
		clock := time.Unix(1000, 0)
		r := newKeyRepeater(func() time.Time { return clock }, advertisedRepeat(20, 400), everyKeyRepeats, answeredAtOnce)
		start := clock
		r.press(evdev.KeyA, 0)
		const n = 10
		for i := range n {
			due, _ := r.nextDeadline()
			clock = due.Add(7 * time.Millisecond)
			if _, _, ok := tickRepeat(t, r); !ok {
				t.Fatalf("repeat %d did not fire", i)
			}
		}
		due, _ := r.nextDeadline()
		if want := start.Add(r.delay + n*r.period); !due.Equal(want) {
			t.Errorf("after %d late repeats the next is due %v after the press, want %v", n, due.Sub(start), want.Sub(start))
		}
	})

	t.Run("repeats that fell behind are skipped, not burst", func(t *testing.T) {
		clock := time.Unix(1000, 0)
		r := newKeyRepeater(func() time.Time { return clock }, advertisedRepeat(20, 400), everyKeyRepeats, answeredAtOnce)
		start := clock
		r.press(evdev.KeyA, 0)
		clock = start.Add(r.delay + 3*r.period + r.period/2)
		if _, _, ok := tickRepeat(t, r); !ok {
			t.Fatal("an overdue repeat did not fire")
		}
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("the repeats that fell behind fired in a burst")
		}
		due, _ := r.nextDeadline()
		if want := start.Add(r.delay + 4*r.period); !due.Equal(want) {
			t.Errorf("next repeat due %v after the press, want %v", due.Sub(start), want.Sub(start))
		}
	})

	t.Run("a due repeat waits for the compositor to answer", func(t *testing.T) {
		var c deferredSync
		r := newTestRepeater(advertisedRepeat(20, 400), c.sync)
		r.press(evdev.KeyA, 0)
		makeDue(r)
		for range 3 {
			if _, _, ok := tickRepeat(t, r); ok {
				t.Fatal("a repeat fired before the compositor answered")
			}
		}
		if c.sent != 1 {
			t.Fatalf("%d syncs sent for one due repeat, want 1", c.sent)
		}
		if _, ok := r.nextDeadline(); ok {
			t.Error("a repeat awaiting the compositor's answer still wakes the loop")
		}
		c.answer()
		if code, _, ok := tickRepeat(t, r); !ok || code != 30 {
			t.Errorf("tick = %d, %v after the compositor answered with the key held, want 30, true", code, ok)
		}
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("one answer fired two repeats")
		}
	})

	t.Run("a release the compositor sent before its answer lifts the key", func(t *testing.T) {
		var c deferredSync
		r := newTestRepeater(advertisedRepeat(20, 400), c.sync)
		r.press(evdev.KeyA, 0)
		makeDue(r)
		tickRepeat(t, r)
		r.release(30)
		c.answer()
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("a released key repeated")
		}
		if _, ok := r.nextDeadline(); ok {
			t.Error("a released key still schedules a repeat")
		}
	})

	t.Run("an answer for an earlier hold confirms nothing", func(t *testing.T) {
		var c deferredSync
		r := newTestRepeater(advertisedRepeat(20, 400), c.sync)
		r.press(evdev.KeyA, 0)
		makeDue(r)
		tickRepeat(t, r)
		r.release(30)
		r.press(evdev.KeyA, 0)
		makeDue(r)
		c.answer()
		if _, _, ok := tickRepeat(t, r); ok {
			t.Fatal("the answer to a sync sent for the previous hold fired a repeat of this one")
		}
		if c.sent != 2 {
			t.Fatalf("%d syncs sent, want a second one for the new hold", c.sent)
		}
		c.answer()
		if _, _, ok := tickRepeat(t, r); !ok {
			t.Error("the new hold's own answer fired no repeat")
		}
	})

	t.Run("a sync that cannot be sent fails the tick and is asked again", func(t *testing.T) {
		gone := errors.New("the connection is gone")
		fail := true
		r := newTestRepeater(advertisedRepeat(20, 400), func(fn func()) error {
			if fail {
				return gone
			}
			fn()
			return nil
		})
		r.press(evdev.KeyA, 0)
		makeDue(r)
		if _, _, ok, err := r.tick(); ok || !errors.Is(err, gone) {
			t.Fatalf("tick = %v, %v, want no repeat and the sync's error", ok, err)
		}
		fail = false
		if _, _, ok := tickRepeat(t, r); !ok {
			t.Error("the repeat was not asked again once the sync could be sent")
		}
	})

	t.Run("a key the keymap says never repeats arms no repeat", func(t *testing.T) {
		km := &fakeKeymap{repeat: map[uint32]bool{30: true}}
		var c deferredSync
		r := newKeyRepeater(time.Now, advertisedRepeat(20, 400), km.repeats, c.sync)
		r.press(evdev.KeyM, wlsession.ModShift)
		if got := km.asked; len(got) != 1 || got[0] != 50 {
			t.Fatalf("keymap asked about %v, want the pressed key 50", got)
		}
		if _, ok := r.nextDeadline(); ok {
			t.Error("a key the keymap does not repeat schedules a repeat")
		}
		makeDue(r)
		if _, _, ok := tickRepeat(t, r); ok {
			t.Error("a key the keymap does not repeat repeated")
		}
		if c.sent != 0 {
			t.Errorf("%d syncs sent for a key that does not repeat, want 0", c.sent)
		}
	})

	t.Run("a key the keymap repeats still repeats", func(t *testing.T) {
		km := &fakeKeymap{repeat: map[uint32]bool{30: true}}
		var c deferredSync
		r := newKeyRepeater(time.Now, advertisedRepeat(20, 400), km.repeats, c.sync)
		r.press(evdev.KeyA, 0)
		if got := km.asked; len(got) != 1 || got[0] != 30 {
			t.Fatalf("keymap asked about %v, want the pressed key 30", got)
		}
		makeDue(r)
		tickRepeat(t, r)
		c.answer()
		if code, _, ok := tickRepeat(t, r); !ok || code != 30 {
			t.Errorf("tick = %d, %v for a key the keymap repeats, want 30, true", code, ok)
		}
	})

	t.Run("repeats carry the mods held at press time", func(t *testing.T) {
		r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
		r.press(evdev.KeyA, wlsession.ModCtrl)
		makeDue(r)
		_, mods, ok := tickRepeat(t, r)
		if !ok || mods != wlsession.ModCtrl {
			t.Errorf("repeat mods = %v, %v, want ctrl", mods, ok)
		}
	})
}
