package search

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

const (
	aiToolTimeout    = 2 * time.Minute
	aiToolOutputMax  = 8 << 10
	aiToolErrorMax   = 1 << 10
	aiToolStatusRun  = "running"
	aiToolStatusOK   = "succeeded"
	aiToolStatusFail = "failed"
)

// AITool is a tool offered to an AI provider.
type AITool struct {
	Name        string
	Description string
	InputSchema map[string]any
	// Public is what a transcript may repeat of its calls.
	Public mcp.Public
}

// AITools is the tools that the model of a chat may call, under the rules of
// the user. The chat is the one that the context is tagged with.
type AITools interface {
	Tools(ctx context.Context) []AITool
	Call(ctx context.Context, name string, args json.RawMessage) (string, error)
}

// AIToolJudge says whether the backend of a chat may make a tool call of its
// own, by the same rules, and by which decision.
type AIToolJudge interface {
	Judge(ctx context.Context, call AIChatToolCall) (dialogqueueipc.Decision, error)
}

type aiConverseResult struct {
	Answer string
	Steps  []AIChatMessage
}

func (a *AI) offeredTools(ctx context.Context) []AITool {
	if a.tools == nil {
		return nil
	}
	return a.tools.Tools(ctx)
}

// callTool calls a tool until it answers, the turn is stopped or the call has
// had its time: a tool that heeds neither holds up no turn.
func (a *AI) callTool(ctx context.Context, name string, args json.RawMessage) (string, error) {
	if a.tools == nil {
		return "", &mcp.ToolFailure{Outcome: mcp.OutcomeError, Err: mcp.ErrUnknownTool}
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(a.toolTimeout, aiToolTimeout))
	defer cancel()
	type answer struct {
		text string
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		text, err := a.tools.Call(ctx, name, args)
		answered <- answer{text, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case got := <-answered:
		return got.text, got.err
	}
}

func toolStatusLabel(status string) string {
	switch status {
	case aiToolStatusRun:
		return i18n.T("launcher-ai-tool-status-running")
	case aiToolStatusOK:
		return i18n.T("launcher-ai-tool-status-succeeded")
	case aiToolStatusFail:
		return i18n.T("launcher-ai-tool-status-failed")
	default:
		return status
	}
}

// publicOf is the Public of the tool called name, which is nothing for one
// that nobody offers.
func publicOf(tools []AITool, name string) mcp.Public {
	i := slices.IndexFunc(tools, func(t AITool) bool { return t.Name == name })
	if i < 0 {
		return mcp.Public{}
	}
	return tools[i].Public
}

func toolArgsForDisplay(call AIChatToolCall) mcp.Masked { return call.Public.Mask(call.Arguments) }

func toolOutputForDisplay(call AIChatToolCall, text string) string {
	if !call.Public.Result {
		if strings.TrimSpace(text) == "" {
			return ""
		}
		return i18n.T("launcher-ai-tool-redacted")
	}
	return boundedText(text, aiToolOutputMax)
}

func toolErrorDisplay(err error) string {
	if err == nil {
		return ""
	}
	if failure, ok := errors.AsType[*mcp.ToolFailure](err); ok && failure.Outcome == mcp.OutcomeTimeout {
		return i18n.T("launcher-ai-tool-confirm-timed-out")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return i18n.T("launcher-ai-tool-timed-out")
	}
	if errors.Is(err, mcp.ErrUnconfirmed) {
		return i18n.T("launcher-ai-tool-confirm-unavailable")
	}
	if errors.Is(err, mcp.ErrUnknownTool) {
		return i18n.T("launcher-ai-tool-unknown")
	}
	if failure, ok := errors.AsType[*mcp.ToolFailure](err); ok && failure.Outcome == mcp.OutcomeDenied {
		return i18n.T("launcher-ai-tool-denied")
	}
	return i18n.T("launcher-ai-tool-failed")
}

func boundedText(text string, max int) string {
	if max <= 0 || len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "\n" + i18n.T("launcher-ai-tool-truncated")
}

func cloneMessages(messages []AIChatMessage) []AIChatMessage {
	out := make([]AIChatMessage, len(messages))
	for i, m := range messages {
		m.ToolCalls = append([]AIChatToolCall(nil), m.ToolCalls...)
		for j := range m.ToolCalls {
			m.ToolCalls[j].Arguments = append(json.RawMessage(nil), m.ToolCalls[j].Arguments...)
		}
		out[i] = m
	}
	return out
}
