package bar

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func launcherAIPolicy(cfg config.MCPConfig, getenv func(string) string, confirmer mcp.Confirmer) *search.AIChatToolPolicy {
	if getenv == nil {
		return &search.AIChatToolPolicy{Settings: mcpSettingsFromConfig(cfg), Confirmer: confirmer}
	}
	settings, base, err := mcp.LoadSettings(getenv)
	if err != nil {
		log.Printf("launcher: MCP settings: %v", err)
		settings = mcpSettingsFromConfig(cfg)
	} else if base == "" {
		settings = mcpSettingsFromConfig(cfg)
	}
	return &search.AIChatToolPolicy{Settings: settings, Confirmer: confirmer}
}

func mcpSettingsFromConfig(c config.MCPConfig) mcp.Settings {
	confirm := slices.Clone(c.Confirm)
	return mcp.Settings{
		Deny: mcp.DenySettings{Groups: slices.Clone(c.Deny.Groups), Tools: slices.Clone(c.Deny.Tools)},
		Mail: mcp.MailSettings{
			Accounts: mcp.ListDeny{Deny: slices.Clone(c.Mail.Accounts.Deny)},
			Folders:  mcp.ListDeny{Deny: slices.Clone(c.Mail.Folders.Deny)},
		},
		Files:   mcp.FilesSettings{Paths: mcp.ListDeny{Deny: slices.Clone(c.Files.Paths.Deny)}},
		Apps:    mcp.ListDeny{Deny: slices.Clone(c.Apps.Deny)},
		Confirm: &confirm,
	}
}
