package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

// TimerToolName is the wire name of the tool that arms a primed timer.
const (
	TimerToolName = toolname.Timer
)

// TimerParams is the tool's input.
type (
	TimerParams struct {
		Seconds int `json:"seconds" description:"How long to wait, in whole seconds, from 1 to 600."`
	}
)
