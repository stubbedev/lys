// Package mcp tells of the MCP servers of a workspace.
package mcp

import (
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/internal/tui/config"
)

// State represents the current state of an MCP client
type (
	State int
)

const (
	StateDisabled State = iota
	StateStarting
	StateConnected
	StateError
	StateNeedsAuth
)

func (s State) String() string {
	switch s {
	case StateDisabled:
		return "disabled"
	case StateStarting:
		return "starting"
	case StateConnected:
		return "connected"
	case StateError:
		return "error"
	case StateNeedsAuth:
		return "needs auth"
	default:
		return "unknown"
	}
}

// EventType represents the type of MCP event
type (
	EventType uint
)

const (
	EventStateChanged EventType = iota
	EventToolsListChanged
	EventPromptsListChanged
	EventResourcesListChanged
	// EventChannelMessage is published when a channel server pushes a
	// notifications/claude/channel event. ChannelMessage carries the rendered,
	// escaped <channel> element ready for injection into the session.
	EventChannelMessage
)

// Event represents an event in the MCP system
type (
	Event struct {
		Type   EventType
		Name   string
		State  State
		Error  error
		Counts Counts
	}
)

// Counts number of available tools, prompts, etc.
type (
	Counts struct {
		Tools     int
		Prompts   int
		Resources int
	}
)

// String renders the non-zero capability counts, e.g. "2 tools · 3
// prompts"; empty when the server has none.
func (c Counts) String() string {
	var parts []string
	if c.Tools > 0 {
		parts = append(parts, fmt.Sprintf("%d tools", c.Tools))
	}
	if c.Prompts > 0 {
		parts = append(parts, fmt.Sprintf("%d prompts", c.Prompts))
	}
	if c.Resources > 0 {
		parts = append(parts, fmt.Sprintf("%d resources", c.Resources))
	}
	return strings.Join(parts, " · ")
}

// ClientInfo holds information about an MCP client's state.
type (
	ClientInfo struct {
		Name        string
		State       State
		Error       error
		Counts      Counts
		ConnectedAt time.Time

		// Config is the configuration the server last successfully connected
		// with. Reconcile compares it against the live config to decide whether
		// a connected server needs a restart. It is recorded by updateState on
		// StateConnected and cleared on StateDisabled, so it never has to be
		// synced by hand.
		Config config.MCPConfig
	}
)

// StatusText returns the human-readable status of the client: the one
// line a server listing shows next to the server name.
func (i ClientInfo) StatusText() string {
	switch i.State {
	case StateStarting:
		return "starting…"
	case StateConnected:
		return "connected"
	case StateError:
		if i.Error != nil {
			return "error: " + i.Error.Error()
		}
		return "error"
	case StateNeedsAuth:
		return "needs authentication"
	case StateDisabled:
		return "disabled"
	default:
		return i.State.String()
	}
}
