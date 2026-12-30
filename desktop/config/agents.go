package config

import "github.com/stubbedev/lys/secrets/client"

// AgentsConfig is the agents section: what a new session of the coding agents
// begins with, which each session can change.
//
// The coding agents.
type AgentsConfig struct {
	// Model that a new session asks, as `provider/model`, of a provider in
	// `launcher.search.ai.providers`. Empty for the one that the launcher asks.
	Model string `cfg:"model"`
	// Model for the titles and summaries of sessions and for the agents that
	// look things up for them, as `provider/model`. A small one is faster and
	// costs less. Empty for the model of the session.
	SmallModel string `cfg:"small-model"`
	// When a new session asks before it acts.
	Approvals AgentApprovals `cfg:"approvals"`
	// Who searches the web for the agents.
	Search AgentSearchConfig `cfg:"search"`
}

// DefaultsAgents returns the schema defaults.
func DefaultsAgents() AgentsConfig {
	return AgentsConfig{Approvals: AgentApprovalsRules, Search: AgentSearchConfig{Provider: AgentSearchOff}}
}

// AgentApprovals is part of the agents section's configuration.
//
// When a new session of the agents asks.
type AgentApprovals string

// AgentApprovals values.
const (
	// Before commands, and before changes that the rules of `mcp.confirm` name
	// (default).
	AgentApprovalsRules AgentApprovals = "rules"
	// Before commands alone, never before it changes files in the project.
	AgentApprovalsEdits AgentApprovals = "edits"
	// Never: it runs any command and changes any file that you can. What
	// `mcp.deny` names stays denied, hooks can still refuse, and a project is
	// still trusted by you alone.
	AgentApprovalsNever AgentApprovals = "never"
)

func (AgentApprovals) variants() []string {
	return names(AgentApprovalsRules, AgentApprovalsEdits, AgentApprovalsNever)
}

// AgentSearchConfig is part of the agents section's configuration.
//
// Who searches the web for the agents.
type AgentSearchConfig struct {
	// Provider that searches. Unless a session never asks, you are asked before
	// what an agent looks for is sent to it. Its API key is kept in the Secret Service.
	Provider AgentSearchProvider `cfg:"provider"`
	// Address of your own SearXNG, for `searxng`. It has to answer with JSON:
	// `search.formats` in its settings.
	URL ServiceURL `cfg:"url"`
}

// AgentSearchProvider is part of the agents section's configuration.
//
// Who searches the web for the agents.
type AgentSearchProvider string

// AgentSearchProvider values.
const (
	// The agents cannot search the web (default).
	AgentSearchOff AgentSearchProvider = "off"
	// Brave Search, with an API key.
	AgentSearchBrave AgentSearchProvider = "brave"
	// Tavily, with an API key.
	AgentSearchTavily AgentSearchProvider = "tavily"
	// A SearXNG of your own, at `url`.
	AgentSearchSearXNG AgentSearchProvider = "searxng"
)

func (AgentSearchProvider) variants() []string {
	return names(AgentSearchOff, AgentSearchBrave, AgentSearchTavily, AgentSearchSearXNG)
}

// NeedsKey reports whether the provider answers only with an API key.
func (p AgentSearchProvider) NeedsKey() bool { return p == AgentSearchBrave || p == AgentSearchTavily }

// NeedsURL reports whether the user names where the provider is.
func (p AgentSearchProvider) NeedsURL() bool { return p == AgentSearchSearXNG }

// AgentSearchKeySchema is the Secret Service schema the API keys of the search
// providers are kept under.
const AgentSearchKeySchema = "dev.stubbe.lys.Agents.Search"

// AgentSearchKeyAttributes are the Secret Service attributes the API key of a
// search provider is kept under. The key itself is never stored in the config.
func AgentSearchKeyAttributes(p AgentSearchProvider) map[string]string {
	return map[string]string{client.SchemaAttribute: AgentSearchKeySchema, "provider": string(p)}
}

// AgentSearchKeyLabel is the label Settings stores a search provider's key
// under.
func AgentSearchKeyLabel(p AgentSearchProvider) string { return "lys-agents search: " + string(p) }
