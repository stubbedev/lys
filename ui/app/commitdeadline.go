package app

import (
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/wlr"
)

// followCommitDeadline asks the compositor when it latches the window's
// commits before each vblank (lys_commit_deadline_v1), so the pacer
// starts frames from that lead instead of learning it from misses. A
// compositor without the protocol leaves the pacer learning.
func (w *hostWindow) followCommitDeadline() {
	m := w.sess.CommitDeadlines()
	if m == nil {
		return
	}
	d, err := m.GetDeadline(w.host.HostSurface())
	if err != nil {
		debug.Log("frame", "follow the surface's commit deadline: %v", err)
		return
	}
	d.AddLeadHandler(w)
	w.deadline = d
}

// HandleLysCommitDeadlineV1Lead implements wlr.LysCommitDeadlineV1LeadHandler.
func (w *hostWindow) HandleLysCommitDeadlineV1Lead(ev wlr.LysCommitDeadlineV1LeadEvent) {
	w.pace.SetLead(time.Duration(ev.LeadNsec))
}

func (w *hostWindow) stopCommitDeadline() {
	if w.deadline == nil {
		return
	}
	if err := w.deadline.Destroy(); err != nil {
		debug.Log("frame", "stop following the surface's commit deadline: %v", err)
	}
	w.deadline = nil
}
