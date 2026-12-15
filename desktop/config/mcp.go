package config

// MCPConfig is the mcp section: what the lys-mcp server may expose and
// what it asks before acting.
//
// MCP server access policy: denied groups and tools, per-area denies,
// and the tools that ask the shell before running.
type MCPConfig struct {
	// Denied groups and tools.
	Deny MCPDenyConfig `cfg:"deny"`
	// Denied mail accounts and folders.
	Mail MCPMailConfig `cfg:"mail"`
	// Denied file paths.
	Files MCPFilesConfig `cfg:"files"`
	// Denied desktop applications.
	Apps MCPListDeny `cfg:"apps"`
	// Tool patterns that require confirmation in a shell dialog.
	Confirm []string `cfg:"confirm"`
}

// MCPDenyConfig is part of the mcp section: groups and tools kept off
// the server.
//
// Denied groups and tools.
type MCPDenyConfig struct {
	// Denied group names or `group.*` patterns.
	Groups []string `cfg:"groups"`
	// Denied tool names or `group.*` patterns.
	Tools []string `cfg:"tools"`
}

// MCPListDeny is part of the mcp section: names kept off the server.
//
// Names kept off the server.
type MCPListDeny struct {
	// Denied names or `name.*` patterns.
	Deny []string `cfg:"deny"`
}

// MCPMailConfig is part of the mcp section: mail accounts and folders
// kept invisible to the server.
//
// Mail accounts and folders kept invisible to the server.
type MCPMailConfig struct {
	// Denied account ids or patterns.
	Accounts MCPListDeny `cfg:"accounts"`
	// Denied folder names or patterns.
	Folders MCPListDeny `cfg:"folders"`
}

// MCPFilesConfig is part of the mcp section: file paths kept invisible
// to the server.
//
// File paths kept invisible to the server.
type MCPFilesConfig struct {
	// Denied paths or patterns, with `~/` expanded.
	Paths MCPListDeny `cfg:"paths"`
}

// DefaultsMCP returns the schema defaults: nothing denied, and the
// mutating or secret-reading tools confirmed.
func DefaultsMCP() MCPConfig {
	return MCPConfig{
		Deny: MCPDenyConfig{Groups: []string{}, Tools: []string{}},
		Mail: MCPMailConfig{
			Accounts: MCPListDeny{Deny: []string{}},
			Folders:  MCPListDeny{Deny: []string{}},
		},
		Files: MCPFilesConfig{Paths: MCPListDeny{Deny: []string{}}},
		Apps:  MCPListDeny{Deny: []string{}},
		Confirm: []string{
			"mail.send",
			"mail.delete",
			"power.shutdown",
			"power.reboot",
			"power.logout",
			"power.suspend",
			"secrets.read",
			"secrets.vault_field",
		},
	}
}
