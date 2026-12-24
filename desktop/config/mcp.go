package config

import (
	"fmt"
	"strings"
)

// MCPNounSeparator ends the noun in the name of a tool that is an operation.
const MCPNounSeparator = "_"

// MCPConfig is the mcp section: what the lys-mcp server may expose and
// what it asks before acting.
//
// MCP server access policy: denied groups and tools, per-area denies,
// and the tools that ask the shell before running. The Settings MCP page
// edits these values as runtime overrides; a running lys-mcp server
// reloads them and emits tools/list_changed.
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
	// Denied tool names, or `noun_*` or `group.*` for all of a group.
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

// Validate checks every pattern in the section: groups, tools, mail
// accounts and folders, apps, file paths and confirmation patterns.
func (c MCPConfig) Validate() error {
	checks := []struct {
		kind string
		vals []string
	}{
		{"group", c.Deny.Groups},
		{"tool", c.Deny.Tools},
		{"account", c.Mail.Accounts.Deny},
		{"folder", c.Mail.Folders.Deny},
		{"path", c.Files.Paths.Deny},
		{"app", c.Apps.Deny},
		{"confirm", c.Confirm},
	}
	for _, check := range checks {
		for _, entry := range check.vals {
			if err := ValidateMCPPattern(check.kind, entry); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateMCPPattern checks one deny or confirm entry against the
// pattern syntax lys-mcp reads: an exact name, a name.* prefix, or *, and for
// tools a noun_* prefix.
// File paths take no wildcards and are matched after ~/ expansion.
func ValidateMCPPattern(kind, entry string) error {
	if entry == "" {
		return fmt.Errorf("mcp %s entry is empty", kind)
	}
	if strings.TrimSpace(entry) != entry || strings.ContainsAny(entry, "\r\n\t") {
		return fmt.Errorf("mcp %s pattern %q has surrounding whitespace or a control character", kind, entry)
	}
	if kind == "path" {
		if strings.Contains(entry, "*") {
			return fmt.Errorf("mcp path %q cannot use wildcards", entry)
		}
		return nil
	}
	if kind != "folder" && strings.Contains(entry, " ") {
		return fmt.Errorf("mcp %s pattern %q cannot contain spaces", kind, entry)
	}
	if strings.Contains(entry, "*") {
		valid := entry == "*"
		prefix, ok := strings.CutSuffix(entry, ".*")
		if !ok && (kind == "tool" || kind == "confirm") {
			prefix, ok = strings.CutSuffix(entry, MCPNounSeparator+"*")
		}
		if ok {
			valid = prefix != "" && !strings.Contains(prefix, "*") && (kind == "folder" || !strings.Contains(prefix, " "))
		}
		if !valid {
			return fmt.Errorf("mcp %s pattern %q must be a name, name.*, *, or for tools name_*", kind, entry)
		}
	}
	return nil
}

// DefaultsMCP returns the schema defaults: nothing denied, and the
// tools confirmed that tell a secret, send something, close a window, suspend
// the machine, lead its traffic elsewhere, let a device in, keep the session
// from locking or speak in the name of the shell.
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
			"mail_send",
			"mail_delete",
			"network_proxy",
			"session_suspend",
			"secret_get",
			"vault_get",
			"window_close",
			"bluetooth_discoverable",
			"bluetooth_trust",
			"idle_duration",
			"idle_on",
			"idle_toggle",
			"widget_toast",
		},
	}
}
