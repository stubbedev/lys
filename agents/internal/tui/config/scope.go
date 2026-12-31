package config

import (
	"fmt"
)

// Scope determines which config file is targeted for read/write operations.
type (
	Scope int
)

const (
	// ScopeGlobal targets the machine-owned global state file
	// ($XDG_DATA_HOME/lys-agent/state.yaml).
	ScopeGlobal Scope = iota
	// ScopeWorkspace targets the workspace state file (.lys/state.yaml).
	ScopeWorkspace
)

// String returns a human-readable label for the scope.
func (s Scope) String() string {
	switch s {
	case ScopeGlobal:
		return "global"
	case ScopeWorkspace:
		return "workspace"
	default:
		return fmt.Sprintf("Scope(%d)", int(s))
	}
}
