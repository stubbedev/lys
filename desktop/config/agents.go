package config

import "github.com/stubbedev/lys/secrets/client"

// AgentsPath is the path of the agents section.
const AgentsPath = "agents"

// AgentsConfig is the agents section: what a new session of the coding agents
// begins with, which each session can change.
//
// The coding agents.
type AgentsConfig struct {
	// Model that a new session asks, as `provider/model`, of a provider in
	// `launcher.search.ai.providers`. Empty for the one that the launcher asks.
	Model string `cfg:"model"`
	// Model for titles, summaries and other small jobs, as `provider/model`.
	// A small one is faster and costs less. Empty for the model of the
	// session.
	SmallModel string `cfg:"small-model"`
	// How much the model of a new session thinks. A model that is known not
	// to take the effort goes by its own.
	Effort AgentEffort `cfg:"effort"`
	// How much the small model thinks, for titles, summaries and goals and in
	// the agents that have it. A model that is known not to take the effort goes by
	// its own.
	SmallEffort AgentEffort `cfg:"small-effort"`
	// Most tokens of one answer, with what the model thinks before it. Zero
	// for 32000, or as many as the model gives.
	MaxOutput uint32 `cfg:"max-output"`
	// When a new session asks before it acts.
	Approvals AgentApprovals `cfg:"approvals"`
	// When you are told of a session that is not on screen in the window or the
	// terminal you type in.
	Notifications AgentNotifications `cfg:"notifications"`
	// Who searches the web for the agents.
	Search AgentSearchConfig `cfg:"search"`
	// Servers of MCP whose tools the agents have, by their names.
	MCPServers map[string]AgentMCPServer `cfg:"mcp-servers"`
	// Programs that run at moments of a session and may refuse what is about to
	// happen.
	Hooks []AgentHook `cfg:"hooks"`
	// Language servers beside those that lys knows, or in place of the one of
	// the same name.
	LanguageServers map[string]AgentLanguageServer `cfg:"language-servers"`
}

// DefaultsAgents returns the schema defaults.
func DefaultsAgents() AgentsConfig {
	return AgentsConfig{
		Effort: AgentEffortDefault, SmallEffort: AgentEffortDefault,
		Approvals: AgentApprovalsRules, Notifications: AgentNotificationsAlways, Search: AgentSearchConfig{Provider: AgentSearchOff},
		MCPServers: map[string]AgentMCPServer{}, Hooks: []AgentHook{}, LanguageServers: map[string]AgentLanguageServer{},
	}
}

// AgentEffort is part of the agents section's configuration.
//
// How much a model thinks before it answers.
type AgentEffort string

// AgentEffort values.
const (
	// What the model does on its own (default).
	AgentEffortDefault AgentEffort = "default"
	// Not at all.
	AgentEffortNone AgentEffort = "none"
	// As little as it can.
	AgentEffortMinimal AgentEffort = "minimal"
	// Little, for tasks that are clear.
	AgentEffortLow AgentEffort = "low"
	// Some, for most work.
	AgentEffortMedium AgentEffort = "medium"
	// Much, for hard problems.
	AgentEffortHigh AgentEffort = "high"
	// Very much, for long work.
	AgentEffortXHigh AgentEffort = "xhigh"
	// As much as it can.
	AgentEffortMax AgentEffort = "max"
)

func (AgentEffort) variants() []string {
	return names(AgentEffortDefault, AgentEffortNone, AgentEffortMinimal, AgentEffortLow, AgentEffortMedium, AgentEffortHigh, AgentEffortXHigh, AgentEffortMax)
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
	// `mcp` denies stays denied, hooks can still refuse, and a project is
	// still trusted by you alone.
	AgentApprovalsNever AgentApprovals = "never"
)

func (AgentApprovals) variants() []string {
	return names(AgentApprovalsRules, AgentApprovalsEdits, AgentApprovalsNever)
}

// AgentNotifications is part of the agents section's configuration.
//
// When the agents notify you.
type AgentNotifications string

// AgentNotifications values.
const (
	// When a session is done, failed or waits for you (default).
	AgentNotificationsAlways AgentNotifications = "always"
	// Only when a session waits for you.
	AgentNotificationsQuestions AgentNotifications = "questions"
	// Never.
	AgentNotificationsNever AgentNotifications = "never"
)

func (AgentNotifications) variants() []string {
	return names(AgentNotificationsAlways, AgentNotificationsQuestions, AgentNotificationsNever)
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
