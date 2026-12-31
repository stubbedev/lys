// Package subagents implements parsing and validation of subagent definition
// files.
package subagents

import (
	"github.com/stubbedev/lys/agents/internal/tui/discovery"
)

// SubagentState represents the latest discovery status of a subagent file.
type (
	SubagentState = discovery.State
)

// Event is published when subagent discovery completes.
type (
	Event struct {
		States []*SubagentState
	}
)
