package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/stubbedev/lys/mcp"
)

// AIChatToolPolicy applies the launcher's MCP deny and confirm settings to
// the tools an external chat backend exposes.
type AIChatToolPolicy struct {
	Settings  mcp.Settings
	Confirmer mcp.Confirmer
}

// Authorize allows tool with args, asks for confirmation when the settings
// require it, or refuses it as a tool failure.
func (p *AIChatToolPolicy) Authorize(ctx context.Context, tool string, args json.RawMessage) error {
	if p == nil {
		return nil
	}
	if !p.Settings.ToolAllowed(tool) {
		return &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "denied by policy"}
	}
	if !p.Settings.NeedsConfirm(tool) {
		return nil
	}
	if p.Confirmer == nil {
		return &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "confirmation unavailable: no shell dialog"}
	}
	ok, err := p.Confirmer.Confirm(ctx, tool, tool+" "+mcp.RedactArgs(tool, args))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &mcp.ToolFailure{Outcome: mcp.OutcomeTimeout, Detail: "confirmation timed out: context deadline exceeded"}
		}
		log.Printf("launcher: AI tool confirmation for %s: %v", tool, err)
		return &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "confirmation unavailable"}
	}
	if !ok {
		return &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "denied by user"}
	}
	return nil
}

func backendFailure(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errAIBackendFailed, fmt.Sprintf(format, args...))
}
