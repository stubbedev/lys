package tools

import (
	_ "embed"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

const (
	LSPToolName = toolname.LSP
)

// LSPParams is the union of what the language-server actions take. One
// tool with one schema costs a fraction of eight, and the actions have
// most of their parameters in common anyway: nearly all of them name a
// symbol and a place to look for it.
type (
	LSPParams struct {
		Action    LSPAction         `json:"action"`
		Symbol    string            `json:"symbol,omitempty" description:"Symbol name, for definition, references, call_hierarchy, rename and replace_symbol"`
		Path      string            `json:"path,omitempty" description:"File or directory, relative to the working directory or absolute. symbols and replace_symbol need a file; diagnostics takes a file or covers the whole project when omitted; definition, references, call_hierarchy and rename search under it, defaulting to the working directory"`
		Direction string            `json:"direction,omitempty" enum:"incoming,outgoing" description:"call_hierarchy only: who calls this, or what this calls"`
		NewName   string            `json:"new_name,omitempty" description:"rename only: the new name"`
		Mode      ReplaceSymbolMode `json:"mode,omitempty" description:"replace_symbol only; replace is the default"`
		Name      string            `json:"name,omitempty" description:"restart only: one client to restart; all of them when omitted"`
	}
)

// LSPAction names one of the actions the lsp tool dispatches. The UI labels
// and renders an lsp call by it, so both sides spell it one way.
type (
	LSPAction string
)

// The lsp tool's actions.
const (
	LSPActionSymbols       LSPAction = "symbols"
	LSPActionDefinition    LSPAction = "definition"
	LSPActionReferences    LSPAction = "references"
	LSPActionCallHierarchy LSPAction = "call_hierarchy"
	LSPActionRename        LSPAction = "rename"
	LSPActionReplaceSymbol LSPAction = "replace_symbol"
	LSPActionRestart       LSPAction = "restart"
)
