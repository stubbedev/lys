package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// ErrPolicyDenied is a per-chat grant or call refused by the global
// settings floor.
var ErrPolicyDenied = errors.New("denied by policy")

// AuditEntry records one permission decision.
type AuditEntry struct {
	Time     time.Time               `json:"time"`
	ChatID   string                  `json:"chat,omitempty"`
	Tool     string                  `json:"tool"`
	Decision dialogqueueipc.Decision `json:"decision"`
	Outcome  Outcome                 `json:"outcome"`
	Args     Masked                  `json:"args"`
}

// AuditLog keeps permission decisions in memory, safe to share between
// a chat's goroutines.
type AuditLog struct {
	mu      sync.Mutex
	entries []AuditEntry
	now     func() time.Time
	logger  Logger
}

func NewAuditLog() *AuditLog { return &AuditLog{now: time.Now} }

// SetLogger makes Record also write each decision to logger. It is safe to
// call before the log is shared with other goroutines.
func (l *AuditLog) SetLogger(logger Logger) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.logger = logger
	l.mu.Unlock()
}

func (l *AuditLog) Record(e AuditEntry) {
	if l == nil {
		return
	}
	l.mu.Lock()
	if e.Time.IsZero() {
		if l.now != nil {
			e.Time = l.now()
		} else {
			e.Time = time.Now()
		}
	}
	l.entries = append(l.entries, e)
	logger := l.logger
	l.mu.Unlock()
	if logger != nil {
		logger.Logf("mcp decision chat=%q tool=%s decision=%s outcome=%s args=%s", e.ChatID, e.Tool, e.Decision, e.Outcome, e.Args)
	}
}

func (l *AuditLog) Entries() []AuditEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.entries)
}

// ChatPermissions holds the tools allowed for one chat by an "Always
// for this chat" decision, each with the folders it may change files in. The
// global settings deny list stays a hard floor above it.
type ChatPermissions struct {
	mu      sync.Mutex
	chatID  string
	allowed map[string][]string
}

func NewChatPermissions(chatID string) *ChatPermissions {
	return &ChatPermissions{chatID: chatID, allowed: map[string][]string{}}
}

func (c *ChatPermissions) ChatID() string {
	if c == nil {
		return ""
	}
	return c.chatID
}

// AllowedForChat reports whether tool was allowed, for a call that changes the
// files at changes in the folders that it was allowed for.
func (c *ChatPermissions) AllowedForChat(tool string, changes ...string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	folders, ok := c.allowed[tool]
	return ok && !slices.ContainsFunc(changes, func(path string) bool {
		return !slices.ContainsFunc(folders, func(folder string) bool { return within(filepath.Dir(path), folder) })
	})
}

// Allow allows tool for the chat from now on, to change files in folders and
// below alone.
func (c *ChatPermissions) Allow(tool string, folders ...string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.allowed[tool] = append(c.allowed[tool], folders...)
	c.mu.Unlock()
}

// ChatScopes keeps one ChatPermissions per chat id, shared across the
// sessions of a running process.
type ChatScopes struct {
	mu    sync.Mutex
	chats map[string]*ChatPermissions
}

func NewChatScopes() *ChatScopes {
	return &ChatScopes{chats: map[string]*ChatPermissions{}}
}

// For returns the permissions of chatID, creating them on first use.
// An empty chat id has no chat scope and returns nil.
func (s *ChatScopes) For(chatID string) *ChatPermissions {
	if s == nil || chatID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chats == nil {
		s.chats = map[string]*ChatPermissions{}
	}
	c := s.chats[chatID]
	if c == nil {
		c = NewChatPermissions(chatID)
		s.chats[chatID] = c
	}
	return c
}

// Drop forgets what was allowed for chatID.
func (s *ChatScopes) Drop(chatID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.chats, chatID)
}

type Policy struct {
	Settings Settings
	Home     string
	// Client is the program whose calls the policy judges, by the name it
	// gave itself; "" when it gave none.
	Client string
	// Chat scopes per-chat grants; nil outside a chat.
	Chat *ChatPermissions
	// Outer are the scopes around Chat: what they allow holds in it, and what
	// is allowed in it does not reach them.
	Outer []*ChatPermissions
	// Audit, when set, records every permission decision.
	Audit *AuditLog
}

// ChatAllowed reports whether tool was allowed for this chat, or one around
// it, where it changes the files at changes, and is not denied by the global
// settings.
func (p Policy) ChatAllowed(tool string, changes ...string) bool {
	return p.Settings.ToolAllowed(tool) && (p.Chat.AllowedForChat(tool, changes...) ||
		slices.ContainsFunc(p.Outer, func(c *ChatPermissions) bool { return c.AllowedForChat(tool, changes...) }))
}

// AuditDecision records one decision.
func (p Policy) AuditDecision(tool string, decision dialogqueueipc.Decision, outcome Outcome, args Masked) {
	if p.Audit == nil {
		return
	}
	p.Audit.Record(AuditEntry{
		ChatID:   p.Chat.ChatID(),
		Tool:     tool,
		Decision: decision,
		Outcome:  outcome,
		Args:     args,
	})
}

// RecordDecision applies a confirmation decision and audits it. AllowChat
// persists the grant for this chat, to change files in folders alone; the global
// deny list is a hard floor that neither AllowOnce nor AllowChat can override.
func (p Policy) RecordDecision(tool string, decision dialogqueueipc.Decision, args Masked, folders ...string) error {
	if !decision.Known() {
		p.AuditDecision(tool, dialogqueueipc.Deny, OutcomeDenied, args)
		return fmt.Errorf("%w: unknown decision %q", ErrPolicyDenied, decision)
	}
	if decision != dialogqueueipc.Deny && !p.Settings.ToolAllowed(tool) {
		p.AuditDecision(tool, dialogqueueipc.Deny, OutcomeDenied, args)
		return fmt.Errorf("%w: %s", ErrPolicyDenied, tool)
	}
	outcome := OutcomeOK
	if decision == dialogqueueipc.Deny {
		outcome = OutcomeDenied
	}
	if decision == dialogqueueipc.AllowChat {
		p.Chat.Allow(tool, folders...)
	}
	p.AuditDecision(tool, decision, outcome, args)
	return nil
}

func (p Policy) AccountAllowed(account string) bool {
	if account == "" {
		return true
	}
	return !matchAny(account, p.Settings.Mail.Accounts.Deny)
}

func (p Policy) FolderAllowed(folder string) bool {
	if folder == "" {
		return true
	}
	return !matchAny(folder, p.Settings.Mail.Folders.Deny)
}

// AppAllowed reports whether no rule denies the app. An app is found by an
// id in any case, so the rules match in any.
func (p Policy) AppAllowed(app string) bool {
	if app == "" {
		return true
	}
	app = strings.ToLower(app)
	return !slices.ContainsFunc(p.Settings.Apps.Deny, func(rule string) bool { return matchPattern(app, strings.ToLower(rule)) })
}

func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") && home != "" {
		return filepath.Join(home, path[2:])
	}
	return path
}

func resolvePhysical(path, home string) string {
	path = expandHome(path, home)
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return filepath.Clean(path)
		}
		path = abs
	}
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	var tail []string
	cur := path
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return path
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for _, t := range slices.Backward(tail) {
				resolved = filepath.Join(resolved, t)
			}
			return resolved
		}
	}
}

func within(path, denied string) bool {
	const separator = string(filepath.Separator)
	return path == denied || strings.HasPrefix(path, strings.TrimSuffix(denied, separator)+separator)
}

// deniedPaths is where the files are that the rules keep off.
func (p Policy) deniedPaths() []string {
	denied := make([]string, len(p.Settings.Files.Paths.Deny))
	for i, rule := range p.Settings.Files.Paths.Deny {
		denied[i] = resolvePhysical(rule, p.Home)
	}
	return denied
}

// Limits is the rules as the operations keep to them.
func (p Policy) Limits() op.Limits {
	denied := p.deniedPaths()
	return func(scope op.Scope, name string) bool {
		switch scope {
		case op.Account:
			return p.AccountAllowed(name)
		case op.Folder:
			return p.FolderAllowed(name)
		case op.App:
			return p.AppAllowed(name)
		case op.LauncherRow:
			return p.RowAllowed(name)
		case op.Path, op.Tree:
			if name == "" {
				return true
			}
			at := resolvePhysical(name, p.Home)
			return !slices.ContainsFunc(denied, func(rule string) bool {
				return within(at, rule) || scope == op.Tree && within(rule, at)
			})
		}
		return false
	}
}

// keepsOff reports whether a rule keeps anything off the operations.
func (p Policy) keepsOff() bool {
	s := p.Settings
	return len(s.Mail.Accounts.Deny)+len(s.Mail.Folders.Deny)+len(s.Files.Paths.Deny)+len(s.Apps.Deny) > 0
}

type policyKey struct{}

func WithPolicy(ctx context.Context, p Policy) context.Context {
	return context.WithValue(ctx, policyKey{}, p)
}

func PolicyOf(ctx context.Context) Policy {
	if p, ok := ctx.Value(policyKey{}).(Policy); ok {
		return p
	}
	return Policy{Settings: DefaultSettings(), Home: os.Getenv("HOME")}
}

// ErrUnknownTool is a call of no tool that a client is offered.
var ErrUnknownTool = errors.New("unknown tool")
