package agentsapi

import (
	"context"
	"time"
)

// RanCommand is a command that the user ran themselves.
type RanCommand struct {
	Session SessionID `json:"session"`
	Command string    `json:"command"`
	Output  string    `json:"output,omitempty"`
	Exit    int       `json:"exit"`
}

// Ran is a command that the user ran, with the end of what it wrote.
type Ran struct {
	Command string `json:"command"`
	Output  string `json:"output,omitempty"`
	Exit    int    `json:"exit"`
}

const partRan = "ran"

// PartKind implements Part.
func (Ran) PartKind() string { return partRan }

// HistoryOf asks for what the user said, in a session or, with "" for that, in
// all their sessions of a workspace.
type HistoryOf struct {
	Workspace WorkspaceID `json:"workspace"`
	Session   SessionID   `json:"session,omitempty"`
	Limit     int         `json:"limit,omitempty"`
}

// PastPrompt is a prompt or, with Command, a command that the user ran.
type PastPrompt struct {
	Text    string `json:"text"`
	Command bool   `json:"command,omitempty"`
}

// ServerState is what a language server or an MCP server of a session does.
type ServerState string

// The states of a server.
const (
	// ServerOff is one that the user switched off for the session.
	ServerOff ServerState = "off"
	// ServerIdle is one that was not needed yet.
	ServerIdle     ServerState = "idle"
	ServerStarting ServerState = "starting"
	ServerReady    ServerState = "ready"
	ServerFailed   ServerState = "failed"
	// ServerSignsIn is one that waits for the user to sign in with it.
	ServerSignsIn ServerState = "signs-in"
)

// LanguageServer is a language server that a session may use.
type LanguageServer struct {
	Name  string      `json:"name"`
	State ServerState `json:"state"`
	// Problem is why it does not run, or cannot, "" for nothing.
	Problem string `json:"problem,omitempty"`
	// Errors, Warnings, Infos and Hints are how many it finds in the project.
	Errors   int `json:"errors,omitempty"`
	Warnings int `json:"warnings,omitempty"`
	Infos    int `json:"infos,omitempty"`
	Hints    int `json:"hints,omitempty"`
	// Since is when it came to its state, the zero time for one that never
	// had another.
	Since time.Time `json:"since,omitzero"`
}

// FileDiagnostics is how many problems the language servers find in a file.
type FileDiagnostics struct {
	Path     string `json:"path"`
	Errors   int    `json:"errors,omitempty"`
	Warnings int    `json:"warnings,omitempty"`
	Infos    int    `json:"infos,omitempty"`
	Hints    int    `json:"hints,omitempty"`
}

// ContextServer is an MCP server that a session may use.
type ContextServer struct {
	Name  string      `json:"name"`
	State ServerState `json:"state"`
	// Problem is why it does not run, or cannot do something, "" for nothing.
	Problem string `json:"problem,omitempty"`
	// Tools, Prompts and Resources are how many it offers, 0 until it was
	// asked.
	Tools     int `json:"tools,omitempty"`
	Prompts   int `json:"prompts,omitempty"`
	Resources int `json:"resources,omitempty"`
	// Since is when it came to its state, the zero time for one that never
	// had another.
	Since time.Time `json:"since,omitzero"`
	// Remote is one that is reached over HTTP rather than started.
	Remote bool `json:"remote,omitempty"`
}

// NamedServer is a server of a session.
type NamedServer struct {
	Session SessionID `json:"session"`
	Name    string    `json:"name"`
}

// SwitchServer has a session, and the agents it starts, do without the language
// server and the MCP server of a name, or use them again.
type SwitchServer struct {
	Session SessionID `json:"session"`
	Name    string    `json:"name"`
	Off     bool      `json:"off"`
}

// Resource is what an MCP server has to be read.
type Resource struct {
	Server string `json:"server"`
	URI    string `json:"uri"`
	Name   string `json:"name,omitempty"`
	MIME   string `json:"mime,omitempty"`
}

// ResourceRef names a resource.
type ResourceRef struct {
	Session SessionID `json:"session"`
	Server  string    `json:"server"`
	URI     string    `json:"uri"`
}

// ChangedFile is a file with how many lines were added to it and removed.
type ChangedFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// AgentKind is a kind of agent that a session can start.
type AgentKind struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Path is the file that describes it, "" for one that is built in.
	Path string `json:"path,omitempty"`
	// Problem is why it cannot be started, "" when it can.
	Problem string `json:"problem,omitempty"`
}

// ServersChanged is that a server of the session is in another state, offers
// something else or finds other problems.
type ServersChanged struct{}

const eventServersChanged = "servers-changed"

// EventKind implements What.
func (ServersChanged) EventKind() string { return eventServersChanged }

// Inspections tells what a session has at hand, and what it did.
type Inspections interface {
	// RecordCommand keeps a command that the user ran in the conversation, for
	// the model to know of at the next prompt. It begins no turn, and is
	// ErrBusy while one runs.
	RecordCommand(ctx context.Context, req RanCommand) (None, error)
	// PromptHistory is what the user said and ran, the latest first and each
	// once.
	PromptHistory(ctx context.Context, req HistoryOf) ([]PastPrompt, error)
	// LanguageServers are those that the session runs or could.
	LanguageServers(ctx context.Context, id SessionID) ([]LanguageServer, error)
	// RestartLanguageServer has one that ran begin anew.
	RestartLanguageServer(ctx context.Context, req NamedServer) (None, error)
	// FileDiagnostics are the files in which the language servers that run find
	// problems, by their paths, summed over the servers. It starts none.
	FileDiagnostics(ctx context.Context, id SessionID) ([]FileDiagnostics, error)
	// ContextServers are the MCP servers that the session may use.
	ContextServers(ctx context.Context, id SessionID) ([]ContextServer, error)
	// ReconnectServer ends an MCP server if it runs, and starts it. When it
	// wants the user to sign in they are asked with a Form, for which this
	// waits.
	ReconnectServer(ctx context.Context, req NamedServer) (None, error)
	SwitchServer(ctx context.Context, req SwitchServer) (None, error)
	// Resources are those of the MCP servers that run. It starts none.
	Resources(ctx context.Context, id SessionID) ([]Resource, error)
	// ReadResource reads one, unless the user's rules deny it.
	ReadResource(ctx context.Context, req ResourceRef) (File, error)
	// ChangedFiles are the files that the session changed with its tools, and
	// the agents it started in the same place, by their paths. The lines are
	// summed over all the changes.
	ChangedFiles(ctx context.Context, id SessionID) ([]ChangedFile, error)
	// AgentKinds are the kinds of agent, those of the project only while it is
	// trusted.
	AgentKinds(ctx context.Context, id WorkspaceID) ([]AgentKind, error)
}
