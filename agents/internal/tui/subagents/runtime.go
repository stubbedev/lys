package subagents

import (
	"time"
)

// RunningEntry holds the live state of a single running sub-agent.
type (
	RunningEntry struct {
		ChildSessionID  string
		ParentSessionID string
		Name            string
		Color           string
		Model           string
		Status          RunStatus
		StartedAt       time.Time
	}
)

// RunStatus is where a sub-agent run stands.
type (
	RunStatus string
)

// Live and terminal statuses for sub-agent runs.
const (
	StatusRunning   RunStatus = "running"
	StatusRetrying  RunStatus = "retrying"
	StatusCompleted RunStatus = "completed"
	StatusCancelled RunStatus = "cancelled"
	StatusFailed    RunStatus = "failed"
	// StatusInterrupted is a run whose process or turn ended before it
	// finished. Nothing is running for it, but it is not over: its child
	// session holds work that can be continued, so it keeps its row and its
	// handle and can be resumed.
	StatusInterrupted RunStatus = "interrupted"
)

// IsTerminal reports whether a run in status s has ended.
func (s RunStatus) IsTerminal() bool {
	switch s {
	case StatusCompleted, StatusCancelled, StatusFailed, StatusInterrupted:
		return true
	default:
		return false
	}
}

// IsResumable reports whether a run in status s stopped without finishing and
// can be continued in its own child session.
func (s RunStatus) IsResumable() bool {
	switch s {
	case StatusCancelled, StatusFailed, StatusInterrupted:
		return true
	default:
		return false
	}
}

// IsLive reports whether a run in status s still has work in flight. A live
// run keeps its row busy; every other status has settled, so its row is a
// record to resume or dismiss, never a row that cannot be got rid of.
func (s RunStatus) IsLive() bool {
	switch s {
	case StatusRunning, StatusRetrying:
		return true
	default:
		return false
	}
}

// Label is the word the tasks strip shows for a status, empty when the row
// describes itself with what the run is doing instead.
func (s RunStatus) Label() string {
	switch s {
	case StatusRetrying, StatusInterrupted, StatusCancelled, StatusFailed:
		return string(s)
	default:
		return ""
	}
}

// RunStatuses lists every status in the order the strip reports them, so a
// surface that counts or renders them per status cannot leave one out when
// a new one is added.
func RunStatuses() []RunStatus {
	return []RunStatus{
		StatusRunning,
		StatusRetrying,
		StatusInterrupted,
		StatusCancelled,
		StatusFailed,
		StatusCompleted,
	}
}

// RuntimeEvent is published whenever the set of running sub-agents changes.
// Finished is non-nil when the event reflects a sub-agent that just finished,
// carrying its final entry (including terminal Status) so the UI can react.
type (
	RuntimeEvent struct {
		ParentSessionID string
		Entries         []RunningEntry
		Finished        *RunningEntry
	}
)
