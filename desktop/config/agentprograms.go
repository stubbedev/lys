package config

import "github.com/stubbedev/lys/lib/jsontype"

// The parts of the agents section that name programs.
const (
	AgentHooksPath           = AgentsPath + ".hooks"
	AgentMCPServersPath      = AgentsPath + ".mcp-servers"
	AgentLanguageServersPath = AgentsPath + ".language-servers"
)

// AgentHook is part of the agents section's configuration.
//
// A program that runs at a moment of a session, and may refuse what is about
// to happen.
type AgentHook struct {
	// When it runs.
	Event AgentHookEvent `cfg:"event,required"`
	// The program and its arguments, no line for a shell.
	Command []string `cfg:"command,required,program"`
	// A regular expression for the whole name of the tool, or of the kind of
	// agent for `SubagentStop`. Empty for each.
	Matcher string `cfg:"matcher"`
	// What it is called. Empty for the name of its program.
	Name string `cfg:"name"`
	// How many seconds it may take, 600 at most.
	TimeoutSeconds uint16 `cfg:"timeout-seconds"`
}

func (AgentHook) configValue() {}

func (h *AgentHook) setDefaults() { h.TimeoutSeconds = 30 }

// AgentHookEvent is part of the agents section's configuration.
//
// A moment of a session.
type AgentHookEvent string

// AgentHookEvent values.
const (
	// Before a call is approved. Refusing denies it.
	AgentHookPreToolUse AgentHookEvent = "PreToolUse"
	// After a call. Refusing tells the model the reason.
	AgentHookPostToolUse AgentHookEvent = "PostToolUse"
	// Before the model is told a prompt. Refusing ends the turn.
	AgentHookUserPromptSubmit AgentHookEvent = "UserPromptSubmit"
	// Before the first prompt of a session.
	AgentHookSessionStart AgentHookEvent = "SessionStart"
	// When the model has given its last answer to a prompt. Refusing has it go
	// on.
	AgentHookStop AgentHookEvent = "Stop"
	// When an agent that a session started is done. Refusing has it go on.
	AgentHookSubagentStop AgentHookEvent = "SubagentStop"
	// Before the conversation is summed up. Refusing prevents a summary that
	// you asked for.
	AgentHookPreCompact AgentHookEvent = "PreCompact"
	// After the conversation is summed up.
	AgentHookPostCompact AgentHookEvent = "PostCompact"
)

// AgentHookEvents are all moments.
func AgentHookEvents() []AgentHookEvent {
	return []AgentHookEvent{
		AgentHookPreToolUse, AgentHookPostToolUse, AgentHookUserPromptSubmit, AgentHookSessionStart,
		AgentHookStop, AgentHookSubagentStop, AgentHookPreCompact, AgentHookPostCompact,
	}
}

func (AgentHookEvent) variants() []string { return names(AgentHookEvents()...) }

// AgentMCPServer is part of the agents section's configuration.
//
// A server of MCP whose tools the agents have: a program that is started, or
// one on the web. `${NAME}` in it is a variable of the environment, and
// `${NAME:-text}` one with a default.
type AgentMCPServer struct {
	// Whether the agents have it. Off also leaves out the server of this name
	// that a project brings.
	Enabled bool `cfg:"enabled"`
	// The program and its arguments, of a server that is started.
	Command []string `cfg:"command,program"`
	// Variables that the program gets beside the common ones.
	Env map[string]string `cfg:"env,program,secret"`
	// The address of a server on the web.
	URL string `cfg:"url,program"`
	// How a server on the web is spoken with.
	Transport AgentMCPTransport `cfg:"transport"`
	// Headers that a server on the web is sent.
	Headers map[string]string `cfg:"headers,secret"`
	// For a server on the web that lets no program register itself.
	OAuth AgentMCPOAuth `cfg:"oauth"`
	// The only tools of it that are offered. Empty for all.
	OnlyTools []string `cfg:"only-tools"`
	// Tools of it that are not offered.
	WithoutTools []string `cfg:"without-tools"`
	// How many seconds it may take to begin.
	TimeoutSeconds uint16 `cfg:"timeout-seconds"`
}

func (AgentMCPServer) configValue() {}

func (s *AgentMCPServer) setDefaults() {
	s.Enabled, s.Transport, s.TimeoutSeconds = true, AgentMCPHTTP, 30
}

// AgentMCPTransport is part of the agents section's configuration.
//
// How a server of MCP on the web is spoken with.
type AgentMCPTransport string

// AgentMCPTransport values.
const (
	// As the protocol has it today (default).
	AgentMCPHTTP AgentMCPTransport = "http"
	// As older servers do, with events sent by the server.
	AgentMCPSSE AgentMCPTransport = "sse"
)

func (AgentMCPTransport) variants() []string { return names(AgentMCPHTTP, AgentMCPSSE) }

// AgentMCPOAuth is part of the agents section's configuration.
//
// The program that you registered with whoever signs in for a server.
type AgentMCPOAuth struct {
	// The id of the program.
	ClientID string `cfg:"client-id"`
	// Its secret. Write it as `${NAME}`.
	ClientSecret string `cfg:"client-secret,secret"`
	// Who it is registered with, where the server does not say.
	Issuer string `cfg:"issuer"`
	// The port on this machine that it was registered with. Zero for any.
	CallbackPort uint16 `cfg:"callback-port"`
}

func (AgentMCPOAuth) configValue() {}

// AgentLanguageServer is part of the agents section's configuration.
//
// A language server. Of one that lys knows, what is left out stays as it is
// known.
type AgentLanguageServer struct {
	// The program and its arguments.
	Command []string `cfg:"command,program"`
	// The id of the language, by the ending or the whole name of a file.
	Languages map[string]string `cfg:"languages"`
	// Files at the top of a project of it.
	Roots []string `cfg:"roots"`
	// What it is sent as it starts, its `initializationOptions`.
	Options AgentServerValues `cfg:"options,program"`
	// Its settings, by their sections.
	Settings AgentServerValues `cfg:"settings,program"`
}

func (AgentLanguageServer) configValue() {}

// AgentServerValues is part of the agents section's configuration.
//
// Values that a language server names itself.
type AgentServerValues map[string]any

// UnmarshalConfig implements Unmarshaler.
func (o *AgentServerValues) UnmarshalConfig(v any) error {
	if _, _, ok := tableEntries(v); !ok {
		return invalidType(v, "a map")
	}
	*o = plainCopy(toPlain(v))
	return nil
}

// MarshalConfig implements Marshaler.
func (o AgentServerValues) MarshalConfig() any { return map[string]any(o) }

func (AgentServerValues) configSchema(*schemaGen) Schema {
	return Schema{Type: jsontype.Object}
}
