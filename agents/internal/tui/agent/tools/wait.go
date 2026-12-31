package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

// WaitToolName is the wire name of the tool that waits for background
// work - jobs, timers and background agents - to finish.
const (
	WaitToolName = toolname.Wait
)

// WaitParams is the tool's input.
type (
	WaitParams struct {
		// WaitFor names the ids to wait on, of any kind. Empty means every
		// piece of work the session still has outstanding.
		WaitFor []string `json:"wait_for,omitempty"`
		// TimeoutSeconds bounds the wait; nil means DefaultWaitTimeoutSeconds.
		TimeoutSeconds *int `json:"timeout_seconds,omitempty"`
	}
)
