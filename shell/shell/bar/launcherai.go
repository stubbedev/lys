package bar

import (
	"context"
	"encoding/json"
	"log"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func newLauncherAIChats(env xdg.Env, now func() time.Time) search.AIChatStore {
	path, ok := search.AIChatsPath(env)
	if !ok {
		log.Print("launcher: no data directory: AI chats last until the shell exits")
		return nil
	}
	return search.NewAIChatStore(path, now)
}

func harnessExecutable() string {
	path, err := exec.LookPath("harness")
	if err != nil {
		return ""
	}
	return path
}

type auditLogger struct{}

func (auditLogger) Logf(format string, args ...any) { log.Printf(format, args...) }

// launcherAIRegistry is the tools that lys-mcp has, which run on the shell's
// own connections. They are made when a chat first needs them.
func launcherAIRegistry(sh launcherShell, getenv func(string) string) func() *mcp.Registry {
	return sync.OnceValue(func() *mcp.Registry {
		var confirmer mcp.Confirmer
		if sh.session != nil {
			confirmer = mcp.NewDBusConfirmer(sh.session)
		}
		return mcp.NewRegistry(mcp.NounGroups(ops.Nouns(dial.On(sh.session, sh.system)), getenv), mcp.DefaultSettings(), confirmer, auditLogger{})
	})
}

// launcherAITools is the tools of the registry under the rules there are when
// a chat calls one. What the user allows for a chat holds for as long as the
// launcher is open.
type launcherAITools struct {
	registry func() *mcp.Registry
	settings func() mcp.Settings
	home     string
	chats    *mcp.ChatScopes
	audit    *mcp.AuditLog
}

func newLauncherAITools(registry func() *mcp.Registry, settings func() mcp.Settings, home string) launcherAITools {
	audit := mcp.NewAuditLog()
	audit.SetLogger(auditLogger{})
	return launcherAITools{registry: registry, settings: settings, home: home, chats: mcp.NewChatScopes(), audit: audit}
}

// ruled is the registry and a context for the chat of ctx, both under the
// rules there are now.
func (t launcherAITools) ruled(ctx context.Context) (context.Context, *mcp.Registry) {
	settings, registry := t.settings(), t.registry()
	registry.SetSettings(settings)
	return mcp.WithPolicy(ctx, mcp.Policy{
		Settings: settings, Home: t.home, Client: identity.Name,
		Chat: t.chats.For(search.AIChatIDFromContext(ctx)), Audit: t.audit,
	}), registry
}

// Groups implements search.AITools.
func (t launcherAITools) Groups(ctx context.Context) []search.AIToolGroup {
	_, registry := t.ruled(ctx)
	allowed := registry.Groups()
	groups := make([]search.AIToolGroup, len(allowed))
	for i, group := range allowed {
		groups[i] = search.AIToolGroup{Name: group.Name, Summary: group.Summary, Tools: make([]search.AITool, len(group.Tools))}
		for j, tool := range group.Tools {
			groups[i].Tools[j] = search.AITool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema, Public: tool.Public}
		}
	}
	return groups
}

// Call implements search.AITools.
func (t launcherAITools) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	ctx, registry := t.ruled(ctx)
	result, outcome, err := registry.Call(ctx, name, args)
	if err != nil {
		return "", &mcp.ToolFailure{Outcome: outcome, Err: err}
	}
	return result.Plain()
}

// Judge implements search.AIToolJudge.
func (t launcherAITools) Judge(ctx context.Context, call search.AIChatToolCall) (dialogqueueipc.Decision, error) {
	ctx, registry := t.ruled(ctx)
	decision, failure := registry.Judge(ctx, mcp.Foreign{Tool: call.Name, Args: call.Arguments, Public: call.Public, Effect: op.Write})
	if failure != nil {
		return decision, failure
	}
	return decision, nil
}

// launcherAISettings is the saved rules, and those of the shell's own config
// where none are saved or they cannot be read.
func launcherAISettings(cfg config.MCPConfig, getenv func(string) string) mcp.Settings {
	settings, base := mcp.LoadSettings(getenv)
	if base != "" && settings.Unread == nil {
		return settings
	}
	confirm := slices.Clone(cfg.Confirm)
	return mcp.Settings{
		Deny: mcp.DenySettings{Groups: slices.Clone(cfg.Deny.Groups), Tools: slices.Clone(cfg.Deny.Tools)},
		Mail: mcp.MailSettings{
			Accounts: mcp.ListDeny{Deny: slices.Clone(cfg.Mail.Accounts.Deny)},
			Folders:  mcp.ListDeny{Deny: slices.Clone(cfg.Mail.Folders.Deny)},
		},
		Files:   mcp.FilesSettings{Paths: mcp.ListDeny{Deny: slices.Clone(cfg.Files.Paths.Deny)}},
		Apps:    mcp.ListDeny{Deny: slices.Clone(cfg.Apps.Deny)},
		Confirm: &confirm,
		Unread:  settings.Unread,
	}
}
