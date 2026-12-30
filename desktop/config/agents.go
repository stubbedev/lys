package config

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
}

// DefaultsAgents returns the schema defaults.
func DefaultsAgents() AgentsConfig { return AgentsConfig{Approvals: AgentApprovalsRules} }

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
)

func (AgentApprovals) variants() []string { return names(AgentApprovalsRules, AgentApprovalsEdits) }
