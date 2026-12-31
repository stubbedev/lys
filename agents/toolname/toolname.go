// Package toolname is the names of the tools that the agents have, as the
// model, the hooks and the user know them.
package toolname

// The tools.
const (
	Read        = "read"
	Search      = "search"
	Edit        = "edit"
	Write       = "write"
	Shell       = "shell"
	Jobs        = "jobs"
	Type        = "type"
	Fetch       = "fetch"
	WebSearch   = "web_search"
	LSP         = "lsp"
	MCPTools    = "mcp_tools"
	MCPCall     = "mcp_call"
	MCPResource = "mcp_resource"
	Memory      = "memory"
	Skill       = "skill"
	Agent       = "agent"
	Agents      = "agents"
	Peers       = "peers"
	Question    = "question"
	Todos       = "todos"
)

// All are the names of the tools, those first that are used the most.
func All() []string {
	return []string{
		Read, Search, Edit, Write, Shell, Jobs, Type, Fetch, WebSearch, LSP, MCPTools, MCPCall, MCPResource,
		Memory, Skill, Agent, Agents, Peers, Question, Todos,
	}
}
