package client

import (
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/shell/panes"
)

// Remembered is what the window keeps across restarts.
type Remembered struct {
	// Session is the one that is shown, "" for none.
	Session agentsapi.SessionID `json:"session,omitempty"`
	panes.Remembered
}
