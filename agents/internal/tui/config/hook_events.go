package config

import desktop "github.com/stubbedev/lys/desktop/config"

// Hook event names. This is the one list of events: the hooks package
// re-exports these, and config validation accepts exactly these.
const (
	// HookPreToolUse fires before a tool call runs.
	HookPreToolUse = string(desktop.AgentHookPreToolUse)
	// HookPostToolUse fires after a tool call completes. The payload
	// carries the tool response in addition to the input.
	HookPostToolUse = string(desktop.AgentHookPostToolUse)
)
