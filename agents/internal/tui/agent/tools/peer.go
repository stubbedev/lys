package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

// PeerToolName is the wire name of the tool that lists the agent sessions
// on this machine and messages them.
const (
	PeerToolName = toolname.Peer
)

// PeerParams is the tool's input.
type (
	PeerParams struct {
		Action  string `json:"action" description:"What to do: list the agent sessions on this machine, or send one of them a message."`
		Address string `json:"address,omitempty" description:"The session to message, for action send: its name, pid, inbox socket path, or a unique substring of its name or working directory."`
		Message string `json:"message,omitempty" description:"The message body, for action send."`
	}
)
