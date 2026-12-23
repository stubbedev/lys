package search

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/mcp"
)

// ErrAIToolsMissing is when lys-mcp is not on PATH or cannot be started.
var ErrAIToolsMissing = errors.New("the MCP tool server is not installed")

const (
	aiToolTimeout    = 2 * time.Minute
	aiToolOutputMax  = 8 << 10
	aiToolErrorMax   = 1 << 10
	aiToolStatusRun  = "running"
	aiToolStatusOK   = "succeeded"
	aiToolStatusFail = "failed"
)

type aiConverseResult struct {
	Answer string
	Steps  []AIChatMessage
}

type aiToolRunner struct {
	tools   AITools
	timeout time.Duration
	chatID  string

	mu      sync.Mutex
	session AIToolSession
	closed  bool
}

func newAIToolRunner(tools AITools, timeout time.Duration, chatID string) *aiToolRunner {
	if timeout <= 0 {
		timeout = aiToolTimeout
	}
	return &aiToolRunner{tools: tools, timeout: timeout, chatID: chatID}
}

func (r *aiToolRunner) ensure(ctx context.Context) (AIToolSession, string) {
	if r == nil || r.tools == nil {
		return nil, ""
	}
	crashed := false
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, ""
	}
	if r.session != nil {
		sess := r.session
		if a, ok := sess.(AIToolSessionAlive); ok && !a.Alive() {
			r.session = nil
			r.mu.Unlock()
			sess.Close()
			crashed = true
		} else {
			r.mu.Unlock()
			return sess, ""
		}
	} else {
		r.mu.Unlock()
	}
	sess, err := r.tools.Open(WithAIChatID(ctx, r.chatID))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ""
		}
		if errors.Is(err, ErrAIToolsMissing) {
			return nil, i18n.T("launcher-ai-tools-missing")
		}
		log.Printf("launcher: AI tools: %s", boundedText(err.Error(), aiToolErrorMax))
		if crashed {
			return nil, i18n.T("launcher-ai-tools-crashed")
		}
		return nil, i18n.T("launcher-ai-tools-failed")
	}
	if sess == nil {
		if crashed {
			return nil, i18n.T("launcher-ai-tools-crashed")
		}
		return nil, i18n.T("launcher-ai-tools-missing")
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		sess.Close()
		return nil, ""
	}
	r.session = sess
	r.mu.Unlock()
	return sess, ""
}

func (r *aiToolRunner) drop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	sess := r.session
	r.session = nil
	r.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

func (r *aiToolRunner) close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.closed = true
	sess := r.session
	r.session = nil
	r.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

func (r *aiToolRunner) call(ctx context.Context, sess AIToolSession, name string, args json.RawMessage) (string, error) {
	timeout := r.timeout
	if timeout <= 0 {
		timeout = aiToolTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	text, err := sess.Call(callCtx, name, args)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			return "", context.DeadlineExceeded
		}
		return "", err
	}
	if callCtx.Err() == context.DeadlineExceeded {
		return "", context.DeadlineExceeded
	}
	return text, nil
}

func toolSessionCrashed(sess AIToolSession) bool {
	a, ok := sess.(AIToolSessionAlive)
	return ok && !a.Alive()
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
func publicOf(tools []AITool, name string) *mcp.Public {
	i := slices.IndexFunc(tools, func(t AITool) bool { return t.Name == name })
	if i < 0 {
		return &mcp.Public{}
	}
	return tools[i].Public
}

func toolArgsForDisplay(call AIChatToolCall) mcp.Masked {
	return cmp.Or(call.Public.Mask(call.Name, call.Arguments), "{}")
}

func toolOutputForDisplay(call AIChatToolCall, text string) string {
	if call.Public.HidesResult(call.Name) {
		if strings.TrimSpace(text) == "" {
			return ""
		}
		return i18n.T("launcher-ai-tool-redacted")
	}
	return boundedText(text, aiToolOutputMax)
}

func toolErrorDisplay(call AIChatToolCall, err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return i18n.T("launcher-ai-tool-timed-out")
	}
	failure, ok := errors.AsType[*mcp.ToolFailure](err)
	if !ok {
		return i18n.T("launcher-ai-tool-failed")
	}
	switch failure.Outcome {
	case mcp.OutcomeDenied:
		if strings.Contains(failure.Detail, "confirmation unavailable") || strings.Contains(failure.Detail, "no shell dialog") {
			return i18n.T("launcher-ai-tool-confirm-unavailable")
		}
		return i18n.T("launcher-ai-tool-denied")
	case mcp.OutcomeTimeout:
		return i18n.T("launcher-ai-tool-confirm-timed-out")
	}
	if call.Public.HidesResult(call.Name) {
		return i18n.T("launcher-ai-tool-redacted")
	}
	lower := strings.ToLower(failure.Detail)
	if strings.Contains(lower, "unknown tool") || strings.Contains(lower, "unknown resource") || strings.Contains(lower, "not found") {
		return i18n.T("launcher-ai-tool-unknown")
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
