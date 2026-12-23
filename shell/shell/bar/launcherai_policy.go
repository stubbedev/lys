package bar

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

type auditLogger struct{}

func (auditLogger) Logf(format string, args ...any) { log.Printf(format, args...) }

func launcherAIPolicy(cfg config.MCPConfig, getenv func(string) string, confirmer mcp.Confirmer) *search.AIChatToolPolicy {
	policy := &search.AIChatToolPolicy{Confirmer: confirmer, Audit: mcp.NewAuditLog()}
	policy.Audit.SetLogger(auditLogger{})
	if getenv == nil {
		policy.Settings = mcpSettingsFromConfig(cfg)
		return policy
	}
	settings, base := mcp.LoadSettings(getenv)
	if settings.Unread != nil {
		log.Printf("launcher: MCP settings: %v", settings.Unread)
	}
	if unread := settings.Unread; unread != nil || base == "" {
		settings = mcpSettingsFromConfig(cfg)
		settings.Unread = unread
	}
	policy.Settings = settings
	return policy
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
