package tool

import (
	"context"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/library"
)

// Agents starts sessions that help one, and leads them. Each is held to all
// that its parent is held to, and ends when that is cancelled.
type Agents interface {
	// Start starts one, which waits for its turn while too many work. Its
	// error says why there is none.
	Start(ctx context.Context, start StartAgent) (Agent, error)
	// List are those that the session started, the first one first.
	List(ctx context.Context) ([]Agent, error)
	// Wait is one of them once it has ended, or stands still.
	Wait(ctx context.Context, id agentsapi.SessionID) (Agent, error)
	// Tell gives one that works something more to go by, and has one that
	// ended go on.
	Tell(ctx context.Context, id agentsapi.SessionID, text string) (Agent, error)
	// Cancel ends one with all that it started.
	Cancel(ctx context.Context, id agentsapi.SessionID) (Agent, error)
}

// StartAgent is a subagent to start.
type StartAgent struct {
	Kind library.Agent
	// Title says in a few words what it does, and Prompt is all it is told.
	Title, Prompt string
	// Worktree gives it a worktree of its own.
	Worktree bool
	// Awaited says that the caller waits for it, so that nothing else is to
	// tell of its end.
	Awaited bool
}

// AgentState is what becomes of a subagent.
type AgentState string

// The states of a subagent. AgentInterrupted is one that the service ended
// during.
const (
	AgentQueued      AgentState = "queued"
	AgentRunning     AgentState = "running"
	AgentCompleted   AgentState = AgentState(agentsapi.TodoCompleted)
	AgentCancelled   AgentState = AgentState(agentsapi.StatusCancelled)
	AgentFailed      AgentState = AgentState(agentsapi.StatusFailed)
	AgentInterrupted AgentState = AgentState(agentsapi.StopInterrupted)
)

// Works reports one that has not ended.
func (s AgentState) Works() bool { return s == AgentQueued || s == AgentRunning }

// Agent is a session that helps another.
type Agent struct {
	ID    agentsapi.SessionID
	Kind  string
	Title string
	State AgentState
	// Text is its last answer once it ended, and Why the reason it failed.
	Text, Why string
	// Notes are what else there is to know, as what is in its worktree.
	Notes []string
}

// Report is what the session that started it is told once it ended.
func (a Agent) Report() string {
	parts := []string{fmt.Sprintf("The agent %s (%s) %s.", a.ID, a.Title, a.State)}
	if a.State == AgentCompleted {
		parts[0] = fmt.Sprintf("The agent %s (%s) answers:", a.ID, a.Title)
	}
	for _, more := range append([]string{a.Why, a.Text}, a.Notes...) {
		if more = strings.TrimSpace(more); more != "" {
			parts = append(parts, more)
		}
	}
	return strings.Join(parts, "\n\n")
}
