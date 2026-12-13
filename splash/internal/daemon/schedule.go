package daemon

import "time"

// schedule is when the frame loop wakes next. The timer is armed for the
// next change of the picture, counted from phaseAt, the start of the phase
// showing, or for retryAt, the first retry of a failing screen. fadeAt is the
// time up to which a fade's progress is applied, zero with none running;
// fadeWake is when its next frame is due while the screens wait for nothing,
// zero when a flip wakes the loop for it. ticking says the animation is
// running and rearm that the deadline has to be worked out again.
type schedule struct {
	timer    Timer
	phaseAt  time.Time
	retryAt  time.Time
	fadeAt   time.Time
	fadeWake time.Time
	ticking  bool
	rearm    bool
}

// replan has the deadline worked out again before the loop next waits.
func (s *schedule) replan() {
	s.rearm = true
}

// animate starts or stops the animation, its first phase starting at the
// clock's time.
func (s *schedule) animate(animating bool, clock Clock) {
	if animating == s.ticking {
		return
	}
	s.ticking, s.rearm = animating, true
	if animating {
		s.phaseAt = clock.Now()
	}
}

// waits says the animation, a retry or a fade's frame is due some time.
func (s *schedule) waits() bool {
	return s.ticking || !s.retryAt.IsZero() || !s.fadeWake.IsZero()
}

// disarm stops the timer, once, when nothing is due.
func (s *schedule) disarm() {
	if s.rearm {
		s.rearm = false
		s.timer.Stop()
	}
}

// arm is the timer's channel, the timer set to until's wait first when the
// deadline has to be worked out again.
func (s *schedule) arm(until func() time.Duration) <-chan time.Time {
	if s.rearm {
		s.rearm = false
		s.timer.Reset(until())
	}
	return s.timer.C()
}

// due is the sooner of a failing screen's retry and a fade's next frame,
// zero with neither.
func (s *schedule) due() time.Time {
	next := s.retryAt
	if !s.fadeWake.IsZero() {
		next = earliest(next, s.fadeWake)
	}
	return next
}

// phaseDue is when the phase n phases on from the one showing starts.
func (s *schedule) phaseDue(n int) time.Time {
	return s.phaseAt.Add(time.Duration(n) * FrameInterval)
}

// step moves the phase showing on to now and counts the phases it passed;
// retry says a failing screen's retry is due.
func (s *schedule) step(now time.Time) (phases int, retry bool) {
	s.rearm = true
	retry = !s.retryAt.IsZero() && !now.Before(s.retryAt)
	if !s.ticking {
		return 0, retry
	}
	n := now.Sub(s.phaseAt) / FrameInterval
	s.phaseAt = s.phaseAt.Add(n * FrameInterval)
	return int(n), retry
}

// retryBy sets the first retry of a failing screen, zero with none.
func (s *schedule) retryBy(next time.Time) {
	if !next.Equal(s.retryAt) {
		s.retryAt, s.rearm = next, true
	}
}

// stopFade forgets a fade that ended or shows on no screen.
func (s *schedule) stopFade() {
	s.fadeAt = time.Time{}
	s.wakeFadeAt(time.Time{})
}

// fadeBy is how far a running fade moves on at now: by the time since its
// last frame, once that frame is on every screen, shown, and at least
// fadeFrameFloor ago. The timer wakes the loop fadeFrameFloor after a frame,
// for screens that show a frame at once; a frame still flipping waits for
// its flip instead.
func (s *schedule) fadeBy(now time.Time, shown bool) (time.Duration, bool) {
	if s.fadeAt.IsZero() {
		s.fadeAt = now
	}
	if !shown {
		s.wakeFadeAt(time.Time{})
		return 0, false
	}
	if due := s.fadeAt.Add(fadeFrameFloor); now.Before(due) {
		s.wakeFadeAt(due)
		return 0, false
	}
	by := now.Sub(s.fadeAt)
	s.fadeAt = now
	s.wakeFadeAt(now.Add(fadeFrameFloor))
	return by, true
}

func (s *schedule) wakeFadeAt(t time.Time) {
	if !t.Equal(s.fadeWake) {
		s.fadeWake, s.rearm = t, true
	}
}

// earliest is the sooner of a and b, a being zero when there is none.
func earliest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}
