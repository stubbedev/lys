// Package toolname holds the wire names of the built-in agent tools and
// the naming scheme for MCP tools. It is a leaf so the config (which
// validates allowlists), the tools (which register under these names) and
// the UI (which routes rendering by them) all spell a name one way.
package toolname

import (
	"slices"
	"strings"

	tools "github.com/stubbedev/lys/agents/toolname"
)

// Built-in tools an agent's allowlist may name.
const (
	Agent       = tools.Agent
	Shell       = tools.Shell
	Edit        = tools.Edit
	LSP         = "lsp"
	Fetch       = tools.Fetch
	Research    = "research"
	Memory      = tools.Memory
	Peer        = "peer"
	Question    = tools.Question
	WebSearch   = tools.WebSearch
	SendMessage = "send_message"
	View        = "view"
	Verify      = "verify"
	Write       = tools.Write
	MCPResource = tools.MCPResource
)

// Plumbing tools lys installs on its own terms. They are never
// named in an allowlist.
const (
	SkillSearch   = "skill_search"
	ToolSearch    = "tool_search"
	ExtensionJobs = "extension_jobs"
	Timer         = "timer"
	Wait          = "wait"
)

// plumbing is every name in the plumbing const block, in the order they
// were added.
var (
	plumbing = []string{SkillSearch, ToolSearch, ExtensionJobs, Timer, Wait}
)

const (
	LegacyDiagnostics = "lsp_diagnostics"
)

// allowlistable is every name in the first const block, in the order
// config has always listed them.
var (
	allowlistable = []string{
		Agent, Shell, Edit, LSP, Fetch, Research, Memory, Peer, Question,
		WebSearch, SendMessage, View, Verify, Write, MCPResource,
	}
)

// Builtins are the names of the built-in tools.
func Builtins() []string { return slices.Concat(allowlistable, plumbing) }

// IsBuiltin reports whether name belongs to a built-in tool, plumbing
// included. A built-in can share the MCP prefix (mcp_resource), so this is
// what separates the two.
func IsBuiltin(name string) bool {
	return slices.Contains(allowlistable, name) ||
		slices.Contains(plumbing, name) || name == LegacyDiagnostics
}

const (
	mcpPrefix       = "mcp_"
	mcpSearchSuffix = "_tool_search"
)

// MCPSearch returns the wire name of the search stub standing in for a
// server whose tools are deferred.
func MCPSearch(server string) string { return mcpPrefix + server + mcpSearchSuffix }

// IsMCPSearch reports whether name is a deferred server's search stub.
// server is the recorded server when known; empty falls back to the
// suffix alone, for calls stored before the server was recorded.
func IsMCPSearch(name, server string) bool {
	if server != "" {
		return name == MCPSearch(server)
	}
	return !IsBuiltin(name) && strings.HasPrefix(name, mcpPrefix) && strings.HasSuffix(name, mcpSearchSuffix)
}

// SplitMCP splits an MCP tool's wire name into its server and tool. The
// encoding is ambiguous when a server name holds an underscore, so server
// is the recorded server when known and decides the split exactly. Empty
// falls back to splitting at the first underscore, for calls stored before
// the server was recorded. Built-in names never split.
func SplitMCP(name, server string) (string, string, bool) {
	if IsBuiltin(name) {
		return "", "", false
	}
	if server != "" {
		tool, ok := strings.CutPrefix(name, mcpPrefix+server+"_")
		return server, tool, ok && tool != ""
	}
	rest, ok := strings.CutPrefix(name, mcpPrefix)
	if !ok {
		return "", "", false
	}
	srv, tool, ok := strings.Cut(rest, "_")
	return srv, tool, ok && srv != "" && tool != ""
}
