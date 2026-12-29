package client

import (
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Remembered is what the window keeps across restarts.
type Remembered struct {
	// Session is the one that is shown, "" for none.
	Session       agentsapi.SessionID `json:"session,omitempty"`
	SidebarHidden bool                `json:"sidebar_hidden,omitempty"`
	// SidebarWidth is in pixels at scale 1, 0 for the one the window opens with.
	SidebarWidth int `json:"sidebar_width,omitempty"`
}

// Valid implements remember.File's check.
func (r Remembered) Valid() error {
	if r.SidebarWidth < 0 {
		return fmt.Errorf("the sidebar is %d wide", r.SidebarWidth)
	}
	return nil
}
