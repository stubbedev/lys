package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ErrPolicyDenied is a per-chat grant or call refused by the global
// settings floor.
var ErrPolicyDenied = errors.New("denied by policy")

// Decision is the outcome of a confirmation or a per-chat permission
// check: allow this call once, allow the tool for this chat, or deny it.
type Decision string

const (
	DecisionAllowOnce Decision = "allow-once"
	DecisionAllowChat Decision = "allow-chat"
	DecisionDeny      Decision = "deny"
)

// AuditEntry records one permission decision. Args is always redacted:
// secrets and message bodies never reach the audit log.
type AuditEntry struct {
	Time     time.Time `json:"time"`
	ChatID   string    `json:"chat,omitempty"`
	Tool     string    `json:"tool"`
	Decision Decision  `json:"decision"`
	Outcome  Outcome   `json:"outcome"`
	Args     string    `json:"args"`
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
// for this chat" decision. The global settings deny list stays a hard
// floor above it.
type ChatPermissions struct {
	mu      sync.Mutex
	chatID  string
	allowed map[string]bool
}

func NewChatPermissions(chatID string) *ChatPermissions {
	return &ChatPermissions{chatID: chatID, allowed: map[string]bool{}}
}

func (c *ChatPermissions) ChatID() string {
	if c == nil {
		return ""
	}
	return c.chatID
}

func (c *ChatPermissions) AllowedForChat(tool string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.allowed[tool]
}

func (c *ChatPermissions) remember(tool string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.allowed[tool] = true
	c.mu.Unlock()
}

func (c *ChatPermissions) Forget(tool string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.allowed, tool)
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

type Policy struct {
	Settings Settings
	Home     string
	// Chat scopes per-chat grants; nil outside a chat.
	Chat *ChatPermissions
	// Audit, when set, records every permission decision.
	Audit *AuditLog
}

// ChatAllowed reports whether tool was allowed for this chat and is not
// denied by the global settings.
func (p Policy) ChatAllowed(tool string) bool {
	return p.Settings.ToolAllowed(tool) && p.Chat != nil && p.Chat.AllowedForChat(tool)
}

// GrantForChat remembers tool as allowed for this chat. A tool the
// global settings deny is refused and never stored.
func (p Policy) GrantForChat(tool string) error {
	if !p.Settings.ToolAllowed(tool) {
		return fmt.Errorf("%w: %s", ErrPolicyDenied, tool)
	}
	p.Chat.remember(tool)
	return nil
}

// AuditDecision records one decision with its arguments redacted.
func (p Policy) AuditDecision(tool string, decision Decision, outcome Outcome, args json.RawMessage) {
	if p.Audit == nil {
		return
	}
	p.Audit.Record(AuditEntry{
		ChatID:   p.Chat.ChatID(),
		Tool:     tool,
		Decision: decision,
		Outcome:  outcome,
		Args:     RedactArgs(tool, args),
	})
}

// RecordDecision applies a confirmation decision and audits it. AllowChat
// persists the grant for this chat; the global deny list is a hard floor
// that neither AllowOnce nor AllowChat can override.
func (p Policy) RecordDecision(tool string, decision Decision, args json.RawMessage) error {
	if decision != DecisionAllowOnce && decision != DecisionAllowChat && decision != DecisionDeny {
		p.AuditDecision(tool, DecisionDeny, OutcomeDenied, args)
		return fmt.Errorf("%w: unknown decision %q", ErrPolicyDenied, decision)
	}
	if decision != DecisionDeny && !p.Settings.ToolAllowed(tool) {
		p.AuditDecision(tool, DecisionDeny, OutcomeDenied, args)
		return fmt.Errorf("%w: %s", ErrPolicyDenied, tool)
	}
	outcome := OutcomeOK
	if decision == DecisionDeny {
		outcome = OutcomeDenied
	}
	if decision == DecisionAllowChat {
		p.Chat.remember(tool)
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
	if path == denied {
		return true
	}
	return strings.HasPrefix(path, denied+string(filepath.Separator))
}

func (p Policy) pathDenied(path string) bool {
	physical := resolvePhysical(path, p.Home)
	for _, rule := range p.Settings.Files.Paths.Deny {
		denied := resolvePhysical(rule, p.Home)
		if within(physical, denied) {
			return true
		}
	}
	return false
}

func (p Policy) PathAllowed(path string) bool {
	return path == "" || !p.pathDenied(path)
}

func (p Policy) ResolvePath(path string) string {
	path = expandHome(path, p.Home)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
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

type UnknownError struct {
	Kind  string
	Value string
}

func (e *UnknownError) Error() string { return "unknown " + e.Kind + ": " + e.Value }

func Unknown(kind, value string) error { return &UnknownError{Kind: kind, Value: value} }

var ErrUnknownTool = errors.New("unknown tool")
