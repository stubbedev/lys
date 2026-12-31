package bridge

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/agent"
	"github.com/stubbedev/lys/agents/internal/tui/pubsub"
	"github.com/stubbedev/lys/agents/internal/tui/subagents"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

func (w *Workspace) entryOf(s agentsapi.Session) subagents.RunningEntry {
	out := subagents.RunningEntry{
		ChildSessionID: string(s.ID), ParentSessionID: string(s.Parent), Name: s.Kind, Model: s.Model.Model, StartedAt: s.Created,
		Status: subagents.StatusCompleted,
	}
	v, _ := w.view(string(s.ID))
	switch {
	case v.Turn != nil && v.Turn.Phase == agentsapi.PhaseRetrying:
		out.Status = subagents.StatusRetrying
	case w.works(s.ID):
		out.Status = subagents.StatusRunning
	case s.Failed != nil:
		out.Status = subagents.StatusFailed
	case len(v.Outcomes) > 0 && v.Outcomes[len(v.Outcomes)-1].Cancelled:
		out.Status = subagents.StatusCancelled
	}
	return out
}

// startedBy are the sessions that parent started, the first one first.
func (w *Workspace) startedBy(parent agentsapi.SessionID) []agentsapi.Session {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []agentsapi.Session
	for _, s := range w.sessions {
		if s.Parent == parent && parent != "" {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b agentsapi.Session) int { return cmp.Or(a.Created.Compare(b.Created), cmp.Compare(a.ID, b.ID)) })
	return out
}

func (w *Workspace) running(parent agentsapi.SessionID) []agentsapi.Session {
	return slices.DeleteFunc(w.startedBy(parent), func(s agentsapi.Session) bool { return !w.works(s.ID) })
}

// tellAgents tells which sessions the parent of s has at work, and of s when it
// has ended.
func (w *Workspace) tellAgents(s agentsapi.Session, ended bool) {
	w.mu.Lock()
	shows := s.Parent == w.viewed
	w.mu.Unlock()
	if !shows {
		return
	}
	change := subagents.RuntimeEvent{ParentSessionID: string(s.Parent)}
	for _, one := range w.running(s.Parent) {
		change.Entries = append(change.Entries, w.entryOf(one))
	}
	if ended {
		entry := w.entryOf(s)
		change.Finished = &entry
	} else {
		w.followSession(s.ID)
	}
	w.tell(event(pubsub.UpdatedEvent, change))
}

// ActiveSubagents implements workspace.Workspace.
func (w *Workspace) ActiveSubagents() []workspace.SubagentInfo {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []workspace.SubagentInfo
	for _, k := range w.kinds {
		if k.Problem == "" {
			out = append(out, workspace.SubagentInfo{Name: k.Name, Description: k.Description})
		}
	}
	return out
}

// RunningSubagents implements workspace.Workspace.
func (w *Workspace) RunningSubagents(parent string) []workspace.RunningSubagentInfo {
	var out []workspace.RunningSubagentInfo
	for _, s := range w.running(agentsapi.SessionID(parent)) {
		e := w.entryOf(s)
		out = append(out, workspace.RunningSubagentInfo{
			ChildSessionID: e.ChildSessionID, ParentSessionID: e.ParentSessionID, Name: e.Name, Model: e.Model, Status: e.Status, StartedAt: e.StartedAt,
			PromptTokens: s.Usage.Context() - s.Usage.Output, CompletionTokens: s.Usage.Output,
		})
	}
	return out
}

// RunningJobs implements workspace.Workspace.
func (w *Workspace) RunningJobs(id string) []workspace.RunningJobInfo {
	v, _ := w.view(id)
	var out []workspace.RunningJobInfo
	for _, j := range v.Jobs {
		if j.Ended.IsZero() {
			out = append(out, workspace.RunningJobInfo{ID: string(j.ID), Command: j.Command, State: agent.JobRunning, StartedAt: j.Started, Elapsed: time.Since(j.Started)})
		}
	}
	return out
}

// SteerAgent implements workspace.Workspace.
func (w *Workspace) SteerAgent(ctx context.Context, id, text string) error {
	_, err := w.service.Prompt(ctx, agentsapi.Prompt{Session: agentsapi.SessionID(id), Text: text})
	return err
}

// goOn is what an agent that ended is told to have it go on.
const goOn = "Go on from where you stopped."

// ResumeAgent implements workspace.Workspace.
func (w *Workspace) ResumeAgent(ctx context.Context, id string) error {
	return w.SteerAgent(ctx, id, goOn)
}
