package daemon

import (
	"errors"
	"log/slog"
	"testing"
	"time"
)

func TestScheduleCountsWholePhasesAndSaysWhenARetryIsDue(t *testing.T) {
	t.Parallel()
	start := time.Unix(1000, 0)
	s := schedule{ticking: true, phaseAt: start, retryAt: start.Add(time.Second)}
	phases, retry := s.step(start.Add(5 * FrameInterval / 2))
	if phases != 2 || retry || !s.phaseAt.Equal(start.Add(2*FrameInterval)) || !s.rearm {
		t.Errorf("two and a half phases on: %d phases, retry %v, phase at %v, rearm %v", phases, retry, s.phaseAt, s.rearm)
	}
	if _, retry := s.step(start.Add(time.Second)); !retry {
		t.Error("the retry is not due at its time")
	}
	still := schedule{phaseAt: start}
	if phases, _ := still.step(start.Add(time.Second)); phases != 0 || !still.phaseAt.Equal(start) {
		t.Errorf("a schedule not ticking passed %d phases, its phase at %v", phases, still.phaseAt)
	}
}

func TestScheduleMovesAFadeOnOnlyOnceItsFrameShowsAndTheFloorPassed(t *testing.T) {
	t.Parallel()
	start := time.Unix(1000, 0)
	var s schedule
	if _, ok := s.fadeBy(start, false); ok || !s.fadeAt.Equal(start) || !s.fadeWake.IsZero() {
		t.Fatalf("a frame still flipping moved the fade on, or set its start %v or wake %v", s.fadeAt, s.fadeWake)
	}
	if _, ok := s.fadeBy(start.Add(fadeFrameFloor/2), true); ok || !s.fadeWake.Equal(start.Add(fadeFrameFloor)) {
		t.Fatalf("the fade moved on before its floor, its wake %v", s.fadeWake)
	}
	by, ok := s.fadeBy(start.Add(fadeFrameFloor), true)
	if !ok || by != fadeFrameFloor || !s.fadeWake.Equal(start.Add(2*fadeFrameFloor)) {
		t.Fatalf("the fade moved by %v, %v, its wake %v", by, ok, s.fadeWake)
	}
	s.stopFade()
	if !s.fadeAt.IsZero() || !s.fadeWake.IsZero() || s.waits() {
		t.Errorf("a stopped fade left %v, %v, waits %v", s.fadeAt, s.fadeWake, s.waits())
	}
}

func TestScheduleIsDueAtTheSoonerOfARetryAndAFadeFrame(t *testing.T) {
	t.Parallel()
	start := time.Unix(1000, 0)
	var s schedule
	if !s.due().IsZero() || s.waits() {
		t.Fatal("an empty schedule is due")
	}
	s.retryBy(start.Add(time.Second))
	s.wakeFadeAt(start.Add(time.Millisecond))
	if !s.due().Equal(start.Add(time.Millisecond)) || !s.waits() {
		t.Errorf("due at %v", s.due())
	}
	s.rearm = false
	s.retryBy(start.Add(time.Second))
	if s.rearm {
		t.Error("the same retry has the deadline worked out again")
	}
}

func TestKeyboardTakesOnlyTheLatestKeymapLoad(t *testing.T) {
	t.Parallel()
	quiet := slog.New(slog.DiscardHandler)
	var k keyboard
	stale := k.nextLoad()
	latest := k.nextLoad()
	if k.loaded(&keymapLoad{serial: stale, name: "fr"}, quiet) || k.keymap != "" {
		t.Errorf("a stale load set the keymap %q", k.keymap)
	}
	if k.loaded(&keymapLoad{serial: latest}, quiet) {
		t.Error("a load that read no keymap changed what shows")
	}
	if !k.loaded(&keymapLoad{serial: latest, name: "de"}, quiet) || k.shown(true) != "de" || k.shown(false) != "" {
		t.Errorf("the latest load shows %q with hints, %q without", k.shown(true), k.shown(false))
	}
	if !k.loaded(&keymapLoad{serial: latest, err: errors.New("unreadable")}, quiet) || k.keymap != "" {
		t.Errorf("a failed load left the keymap %q", k.keymap)
	}
}

func TestKeyboardPollsCapsLockFirstAfterAKeyAndEachInterval(t *testing.T) {
	t.Parallel()
	start := time.Unix(1000, 0)
	var k keyboard
	if !k.capsDue(start, false) || k.polling() || k.unwatchCaps() {
		t.Fatal("an unwatched Caps Lock is not due, or polls")
	}
	k.capsRead(start)
	if k.capsDue(start.Add(capsLockPoll/2), false) {
		t.Error("Caps Lock is due before its interval")
	}
	if !k.capsDue(start.Add(capsLockPoll/2), true) || !k.capsDue(start.Add(capsLockPoll), false) {
		t.Error("Caps Lock is not due after a key or its interval")
	}
	if !k.unwatchCaps() || k.polling() {
		t.Error("unwatching Caps Lock left a poll")
	}
}

func TestLogoRequestsAskOnceAndWaitUntilTheLogoArrives(t *testing.T) {
	t.Parallel()
	var l logoRequests
	if ready, ask := l.request(2); ready || !ask {
		t.Fatalf("the first request: ready %v, ask %v", ready, ask)
	}
	if ready, ask := l.request(2); ready || ask {
		t.Fatalf("a request on its way: ready %v, ask %v", ready, ask)
	}
	l.arrived(2, true)
	if ready, ask := l.request(2); !ready || ask {
		t.Fatalf("a failed logo: ready %v, ask %v", ready, ask)
	}
	l.arrived(2, false)
	if ready, ask := l.request(2); ready || !ask {
		t.Fatalf("after the logo arrived: ready %v, ask %v", ready, ask)
	}
}

func TestBootClockLeavesThePromptsWaitOut(t *testing.T) {
	t.Parallel()
	start := time.Unix(1000, 0)
	b := bootClock{started: start}
	if b.known() || b.recordable() {
		t.Fatal("a fresh boot clock knows the previous boot or records")
	}
	b.asked(start.Add(time.Second))
	b.answered(start.Add(11 * time.Second))
	if got := b.elapsed(start.Add(12 * time.Second)); got != 2*time.Second {
		t.Errorf("12s with a 10s prompt elapsed %v", got)
	}
	b.switched = true
	if b.recordable() {
		t.Error("a boot whose root is not writable records")
	}
	b.writable = true
	if !b.recordable() {
		t.Error("a boot through the switch to a writable root does not record")
	}
}

func TestReloadsRunOneLoadAtATime(t *testing.T) {
	t.Parallel()
	var r reloads
	if !r.add(nil) {
		t.Fatal("the first reload starts no load")
	}
	if calls := r.start(); len(calls) != 1 {
		t.Fatalf("the load answers %d calls", len(calls))
	}
	if r.add(nil) {
		t.Error("a reload during a load starts another")
	}
	if !r.finished() {
		t.Error("a reload that came during the load gets no load of its own")
	}
	r.start()
	if r.finished() {
		t.Error("a load with none waiting starts another")
	}
}
