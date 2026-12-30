package client

import (
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/shell/panes"
)

// Remembered is what the window keeps across restarts.
type Remembered struct {
	// Session is the one that is shown, "" for none.
	Session agentsapi.SessionID `json:"session,omitempty"`
	panes.Remembered
	// Declined are the projects the user did not want to trust, each by the
	// digest of what it brought then.
	Declined map[agentsapi.WorkspaceID]string `json:"declined,omitempty"`
	// Warned are the projects in which the user was told what it means that a
	// session never asks, and Folded those whose sessions are not listed.
	Warned []agentsapi.WorkspaceID `json:"warned,omitempty"`
	Folded []agentsapi.WorkspaceID `json:"folded,omitempty"`
}

// stillThere are those of projects that there still are.
func (c *Client) stillThere(projects []agentsapi.WorkspaceID) []agentsapi.WorkspaceID {
	return slices.DeleteFunc(slices.Clone(projects), func(id agentsapi.WorkspaceID) bool { return c.projects.Of(id) == nil })
}
