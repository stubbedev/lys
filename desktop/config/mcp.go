package config

import (
	"errors"
	"fmt"
	"strings"
)

// MCPPath is the path of the mcp section.
const MCPPath = "mcp"

// MCPNounSeparator ends the noun in the name of a tool that is an operation.
const MCPNounSeparator = "_"

// MCPConfig is the mcp section: what the lys-mcp server may expose and
// what it asks before acting.
//
// What an AI assistant may do through MCP: what is kept off it, and the tools
// that ask first.
type MCPConfig struct {
	// Tools kept off it: names, or `noun_*` for all tools of a noun.
	DenyTools []string `cfg:"deny-tools"`
	// Applications kept off it, with their windows and what they play: ids, or
	// `name.*` for all that begin so.
	DenyApps []string `cfg:"deny-apps"`
	// Files and folders kept off it, folders with all in them. No wildcards.
	DenyPaths []string `cfg:"deny-paths"`
	// Mail accounts kept off it, by their ids.
	DenyMailAccounts []string `cfg:"deny-mail-accounts"`
	// Mail folders kept off it, in every account.
	DenyMailFolders []string `cfg:"deny-mail-folders"`
	// Tools that ask in a dialog before they run: names, or `noun_*` for all
	// tools of a noun.
	Confirm []string `cfg:"confirm"`
}

// MCPRule is what a rule of the mcp section is about, which decides how it is
// written.
type MCPRule int

// The kinds of rules.
const (
	MCPTool MCPRule = iota
	MCPApp
	MCPFile
	MCPMailAccount
	MCPMailFolder
)

// Check refuses an entry that no rule of the kind can be.
func (r MCPRule) Check(entry string) error {
	switch {
	case entry == "":
		return errors.New("the entry is empty")
	case strings.TrimSpace(entry) != entry || strings.ContainsAny(entry, "\r\n\t"):
		return fmt.Errorf("%q has surrounding whitespace or a control character", entry)
	case r != MCPFile && r != MCPMailFolder && strings.Contains(entry, " "):
		return fmt.Errorf("%q cannot contain spaces", entry)
	case entry == "*" && r != MCPFile || !strings.Contains(entry, "*"):
		return nil
	case r == MCPFile:
		return fmt.Errorf("the path %q cannot use wildcards", entry)
	}
	ending := ".*"
	if r == MCPTool {
		ending = MCPNounSeparator + "*"
	}
	if prefix, ok := strings.CutSuffix(entry, ending); !ok || prefix == "" || strings.Contains(prefix, "*") {
		return fmt.Errorf("%q is neither a name, a beginning with %s after it, nor *", entry, ending)
	}
	return nil
}

// Check refuses a rule of the section that is written wrong, and so would keep
// nothing off.
func (c MCPConfig) Check() error {
	var problems []error
	for _, list := range []struct {
		key     string
		rule    MCPRule
		entries []string
	}{
		{"deny-tools", MCPTool, c.DenyTools},
		{"deny-apps", MCPApp, c.DenyApps},
		{"deny-paths", MCPFile, c.DenyPaths},
		{"deny-mail-accounts", MCPMailAccount, c.DenyMailAccounts},
		{"deny-mail-folders", MCPMailFolder, c.DenyMailFolders},
		{"confirm", MCPTool, c.Confirm},
	} {
		for _, entry := range list.entries {
			if err := list.rule.Check(entry); err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", joinPath(MCPPath, list.key), err))
			}
		}
	}
	return errors.Join(problems...)
}

// DefaultsMCP returns the schema defaults: nothing denied, and the
// tools confirmed that tell a secret, send something, close a window, suspend
// the machine, lead its traffic elsewhere, let a device in, keep the session
// from locking or speak in the name of the shell.
func DefaultsMCP() MCPConfig {
	return MCPConfig{
		DenyTools: []string{}, DenyApps: []string{}, DenyPaths: []string{}, DenyMailAccounts: []string{}, DenyMailFolders: []string{},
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
