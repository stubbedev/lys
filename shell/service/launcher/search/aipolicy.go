package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

// AIChatToolPolicy applies the launcher's MCP deny and confirm settings to
// the tools a chat exposes, with the chat's remembered permissions and the
// audit log of every decision.
type AIChatToolPolicy struct {
	Settings  mcp.Settings
	Confirmer mcp.Confirmer
	// Chat is the scope a per-chat "Always for this chat" decision is
	// remembered in; nil outside a chat.
	Chat *mcp.ChatPermissions
	// Audit, when set, records every permission decision.
	Audit *mcp.AuditLog

	mu    sync.Mutex
	chats *mcp.ChatScopes
}

// ForChat returns the policy for chatID, sharing the settings, confirmer,
// audit log and per-chat grants with p.
func (p *AIChatToolPolicy) ForChat(chatID string) *AIChatToolPolicy {
	if p == nil {
		return nil
	}
	if chatID == "" || (p.Chat != nil && p.Chat.ChatID() == chatID) {
		return p
	}
	p.mu.Lock()
	if p.chats == nil {
		p.chats = mcp.NewChatScopes()
	}
	scopes := p.chats
	p.mu.Unlock()
	return &AIChatToolPolicy{
		Settings:  p.Settings,
		Confirmer: p.Confirmer,
		Chat:      scopes.For(chatID),
		Audit:     p.Audit,
		chats:     scopes,
	}
}

func (p *AIChatToolPolicy) mcpPolicy() mcp.Policy {
	if p == nil {
		return mcp.Policy{}
	}
	return mcp.Policy{Client: identity.Name, Settings: p.Settings, Chat: p.Chat, Audit: p.Audit}
}

// Authorize allows tool with args, asks for confirmation when the settings
// require it, or refuses it as a tool failure.
func (p *AIChatToolPolicy) Authorize(ctx context.Context, tool string, args json.RawMessage) error {
	_, err := p.Decide(ctx, tool, args)
	return err
}

// Decide is Authorize that also reports the permission decision applied:
// allow once, allow for this chat, or deny.
func (p *AIChatToolPolicy) Decide(ctx context.Context, tool string, args json.RawMessage) (dialogqueueipc.Decision, error) {
	if p == nil {
		return dialogqueueipc.AllowOnce, nil
	}
	policy, masked := p.mcpPolicy(), mcp.RedactArgs(tool, args)
	if !p.Settings.ToolAllowed(tool) {
		policy.AuditDecision(tool, dialogqueueipc.Deny, mcp.OutcomeDenied, masked)
		return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "denied by policy"}
	}
	if p.Settings.NeedsConfirm(tool) {
		if policy.ChatAllowed(tool) {
			policy.AuditDecision(tool, dialogqueueipc.AllowChat, mcp.OutcomeOK, masked)
			return dialogqueueipc.AllowChat, nil
		}
		if p.Confirmer == nil {
			policy.AuditDecision(tool, dialogqueueipc.Deny, mcp.OutcomeDenied, masked)
			return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "confirmation unavailable: no shell dialog"}
		}
		cctx := mcp.WithPolicy(ctx, policy)
		decision, err := p.Confirmer.Confirm(cctx, tool, tool+" "+string(masked))
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				policy.AuditDecision(tool, dialogqueueipc.Deny, mcp.OutcomeTimeout, masked)
				return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeTimeout, Detail: "confirmation timed out: context deadline exceeded"}
			}
			log.Printf("launcher: AI tool confirmation for %s: %v", tool, err)
			policy.AuditDecision(tool, dialogqueueipc.Deny, mcp.OutcomeDenied, masked)
			return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "confirmation unavailable"}
		}
		if err := policy.RecordDecision(tool, decision, masked); err != nil {
			return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "denied by policy"}
		}
		if decision == dialogqueueipc.Deny {
			return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "denied by user"}
		}
		return decision, nil
	}
	policy.AuditDecision(tool, dialogqueueipc.AllowOnce, mcp.OutcomeOK, masked)
	return dialogqueueipc.AllowOnce, nil
}

type aiChatIDKey struct{}

// WithAIChatID tags ctx with the chat a tool session belongs to.
func WithAIChatID(ctx context.Context, chatID string) context.Context {
	if chatID == "" {
		return ctx
	}
	return context.WithValue(ctx, aiChatIDKey{}, chatID)
}

// AIChatIDFromContext returns the chat id WithAIChatID tagged ctx with.
func AIChatIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(aiChatIDKey{}).(string)
	return id
}

func backendFailure(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errAIBackendFailed, fmt.Sprintf(format, args...))
}
