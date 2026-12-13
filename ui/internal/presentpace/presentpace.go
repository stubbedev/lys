// Package presentpace paces one wl_surface's commits: every commit asks
// for wp_presentation feedback, whose times and refresh feed a
// framepace.Pacer, and the compositor's lys_commit_deadline_v1 lead, where
// it offers one, spares the pacer learning when the compositor latches.
// Windows, layer surfaces, popovers and tooltips pace through it alike.
package presentpace

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"

	"github.com/stubbedev/lys/ui/internal/framepace"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

// ErrNoPresentation is a feedback request on a compositor without
// wp_presentation.
var ErrNoPresentation = errors.New("presentpace: compositor has no wp_presentation")

// Surface is one surface's pacing. NewSurface makes one, which paces
// with no lead and runs no callbacks when a commit is shown.
type Surface struct {
	// Pacer places the surface's frames.
	Pacer    framepace.Pacer
	now      func() time.Time
	shown    func(waiters []func(), shown bool)
	free     []*Commit
	deadline *wlr.LysCommitDeadlineV1
}

// Commit is one commit's presentation feedback: the frame's plan for the
// pacer and the callbacks waiting for the commit to be shown.
type Commit struct {
	s       *Surface
	fb      *wlr.WpPresentationFeedback
	sess    *wlsession.Session
	frame   framepace.Frame
	Waiters []func()
}

// NewSurface is the pacing of a surface whose frames are planned on the
// clock now reads: a presentation's time teaches the pacer how far that
// clock was when the compositor's answer was heard.
func NewSurface(now func() time.Time) Surface {
	if now == nil {
		panic("presentpace: NewSurface: nil time source")
	}
	return Surface{now: now}
}

// OnShown sets what runs with a commit's waiters once it was presented
// (true) or discarded (false); a commit without waiters runs nothing.
func (s *Surface) OnShown(fn func(waiters []func(), shown bool)) { s.shown = fn }

// Follow asks the compositor for surf's commit deadline, which the pacer
// takes as its lead. A compositor without lys_commit_deadline_manager_v1
// leaves the pacer learning.
func (s *Surface) Follow(sess *wlsession.Session, surf *wl.Surface) {
	m := sess.CommitDeadlines()
	if m == nil {
		return
	}
	d, err := m.GetDeadline(surf)
	if err != nil {
		debug.Log("frame", "follow the surface's commit deadline: %v", err)
		return
	}
	d.AddLeadHandler(s)
	s.deadline = d
}

// HandleLysCommitDeadlineV1Lead implements wlr.LysCommitDeadlineV1LeadHandler.
func (s *Surface) HandleLysCommitDeadlineV1Lead(ev wlr.LysCommitDeadlineV1LeadEvent) {
	s.Pacer.SetLead(time.Duration(ev.LeadNsec))
}

// Close stops following the commit deadline.
func (s *Surface) Close() {
	if s.deadline == nil {
		return
	}
	if err := s.deadline.Destroy(); err != nil {
		debug.Log("frame", "stop following the surface's commit deadline: %v", err)
	}
	s.deadline = nil
}

// Commit hands out a feedback record for the next commit, carrying
// waiters; records are reused once answered or released.
func (s *Surface) Commit(waiters []func()) *Commit {
	var c *Commit
	if n := len(s.free); n > 0 {
		c = s.free[n-1]
		s.free[n-1] = nil
		s.free = s.free[:n-1]
	} else {
		c = &Commit{s: s}
	}
	c.Waiters = waiters
	return c
}

// Release gives back a record whose feedback was never requested.
func (s *Surface) Release(c *Commit) {
	*c = Commit{s: s}
	s.free = append(s.free, c)
}

// Request asks sess's wp_presentation for the feedback of surf's next
// commit, or fails with ErrNoPresentation.
func (c *Commit) Request(sess *wlsession.Session, surf *wl.Surface) error {
	pr := sess.Presentation()
	if pr == nil {
		return ErrNoPresentation
	}
	fb, err := pr.Feedback(surf)
	if err != nil {
		return err
	}
	c.fb, c.sess = fb, sess
	fb.AddPresentedHandler(c)
	fb.AddDiscardedHandler(c)
	return nil
}

// Plan records the frame the commit carries, after Pacer.Committed.
func (c *Commit) Plan(f framepace.Frame) { c.frame = f }

// Presented takes the commit shown at at on an output refreshing every
// refresh; ok is false when at is not on the local clock.
func (c *Commit) Presented(at time.Time, refresh time.Duration, ok bool) {
	s := c.s
	if ok {
		s.Pacer.Presented(c.frame, at, refresh)
		s.Pacer.Heard(at, s.now())
	}
	s.answer(c, true)
}

// Discarded takes the commit replaced before it was shown.
func (c *Commit) Discarded() { c.s.answer(c, false) }

func (s *Surface) answer(c *Commit, shown bool) {
	waiters := c.Waiters
	s.Release(c)
	if len(waiters) > 0 && s.shown != nil {
		s.shown(waiters, shown)
	}
}

// HandleWpPresentationFeedbackPresented implements
// wlr.WpPresentationFeedbackPresentedHandler.
func (c *Commit) HandleWpPresentationFeedbackPresented(ev wlr.WpPresentationFeedbackPresentedEvent) {
	c.fb.Unregister()
	at, ok := c.sess.PresentationTime(ev.TvSecHi, ev.TvSecLo, ev.TvNsec)
	c.Presented(at, time.Duration(ev.Refresh), ok)
}

// HandleWpPresentationFeedbackDiscarded implements
// wlr.WpPresentationFeedbackDiscardedHandler.
func (c *Commit) HandleWpPresentationFeedbackDiscarded(wlr.WpPresentationFeedbackDiscardedEvent) {
	c.fb.Unregister()
	c.Discarded()
}
