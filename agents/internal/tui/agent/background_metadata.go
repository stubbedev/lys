package agent

import (
	"github.com/stubbedev/lys/agents/internal/tui/subagents"
)

type (
	BackgroundJob struct {
		Handle    string              `json:"handle"`
		SessionID string              `json:"session_id"`
		Agent     string              `json:"agent"`
		Status    subagents.RunStatus `json:"status"`
		Worktree  *WorktreeResult     `json:"worktree,omitempty"`
	}
)

type (
	BackgroundJobs struct {
		Jobs []BackgroundJob `json:"jobs"`
	}
)
