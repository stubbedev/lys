package agent

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

// AgentParams is the shape consumed by UI tool-call renderers when displaying
// historical agent tool invocations. New tool-call inputs decode with
// AgentDispatchParams; AgentParams stays wire-compatible so older inputs still
// decode cleanly.
type (
	AgentParams struct {
		SubagentType string `json:"subagent_type,omitempty"`
		Prompt       string `json:"prompt" description:"The task for the agent to perform"`
	}
)

// AgentDispatchParams is the input to the dispatcher agent tool. With a
// prompt it dispatches; without one it used to wait for background
// agents, which the wait tool now does (see coordinator.Wait). A
// promptless call is still classified as AgentCallWait so historical
// transcripts and their renderers keep decoding.
type (
	AgentDispatchParams struct {
		SubagentType string `json:"subagent_type,omitempty"`
		Prompt       string `json:"prompt,omitempty"`
		Isolation    string `json:"isolation,omitempty"`
		// Blocking opts into waiting for the child: the tool call returns its
		// result inline once the run finishes. The default (omitted or false)
		// dispatches in the background — the call returns a handle immediately
		// and the orchestrator keeps working while the child runs.
		Blocking bool `json:"blocking,omitempty"`
		// Handles names the background agents a message or cancel applies to.
		Handles []string `json:"handles,omitempty"`
		// Message is text for running background agents, delivered to each
		// as a user message before its next step.
		Message string `json:"message,omitempty"`
		// Cancel stops the running background agents named in Handles.
		Cancel bool `json:"cancel,omitempty"`
		// Resume continues the agents named in Handles in their own sessions,
		// or every interrupted agent of the session when Handles is empty.
		Resume bool `json:"resume,omitempty"`
	}
)

// AgentType names the subagent a dispatch runs. Dispatch leans light: an
// omitted type runs the cheap fast agent on the small model, and task is
// an explicit escalation the model must ask for by name.
func (p AgentDispatchParams) AgentType() string {
	if p.SubagentType == "" {
		return config.AgentFast
	}
	return p.SubagentType
}

// AgentCallKind is the form a dispatcher tool call takes, decided by
// which of its mutually exclusive fields is set.
type (
	AgentCallKind int
)

const (
	AgentCallDispatch AgentCallKind = iota
	AgentCallWait
	AgentCallMessage
	AgentCallCancel
	AgentCallResume
)

// Kind classifies complete params.
func (p AgentDispatchParams) Kind() AgentCallKind {
	switch {
	case p.Prompt != "":
		return AgentCallDispatch
	case p.Message != "":
		return AgentCallMessage
	case p.Cancel:
		return AgentCallCancel
	case p.Resume:
		return AgentCallResume
	default:
		return AgentCallWait
	}
}

const (
	AgentToolName = toolname.Agent
)

// DecodeAgentCall decodes a dispatcher tool call as far as its input has
// streamed and classifies it. An unfinished input is repaired into the
// JSON it is a prefix of, so a dispatch is recognised, with its prompt so
// far, from the first characters of the prompt. decided is false while a
// streaming call has not yet shown its form: a wait is only known once
// the input is complete without a prompt, message or cancel. Single
// source for the task strip's rows and the transcript's renderer choice.
func DecodeAgentCall(call message.ToolCall) (params AgentDispatchParams, kind AgentCallKind, decided bool) {
	if err := json.Unmarshal([]byte(call.Input), &params); err != nil && !call.Finished {
		_ = json.Unmarshal([]byte(closed(call.Input)), &params)
	}
	kind = params.Kind()
	return params, kind, call.Finished || kind != AgentCallWait
}

// IsAgentControlCall reports whether a tool call is the dispatcher tool
// acting on agents already dispatched (waiting for, messaging or
// cancelling them) rather than dispatching a new one. A call that has not
// shown its form yet is neither.
func IsAgentControlCall(call message.ToolCall) bool {
	if call.Name != AgentToolName {
		return false
	}
	_, kind, decided := DecodeAgentCall(call)
	return decided && kind != AgentCallDispatch
}

// closed is the JSON object that begins as text does: its open string and
// brackets are closed, and what stands after the last whole member is left out.
func closed(text string) string {
	var open []byte
	whole, wholeOpen := 0, 0
	quoted, escaped, value := false, false, false
	for i := range len(text) {
		c := text[i]
		switch {
		case escaped:
			escaped = false
		case quoted && c == '\\':
			escaped = true
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{':
			open, value = append(open, '}'), false
			whole, wholeOpen = i+1, len(open)
		case c == '[':
			open, value = append(open, ']'), true
			whole, wholeOpen = i+1, len(open)
		case (c == '}' || c == ']') && len(open) > 0:
			open = open[:len(open)-1]
			whole, wholeOpen = i+1, len(open)
		case c == ':':
			value = true
		case c == ',':
			whole, wholeOpen = i, len(open)
			value = len(open) > 0 && open[len(open)-1] == ']'
		}
	}
	if quoted && value {
		if escaped {
			text = text[:len(text)-1]
		}
		text += `"`
	} else {
		text, open = text[:whole], open[:wholeOpen]
	}
	var textSb162 strings.Builder
	for _, o := range slices.Backward(open) {
		textSb162.WriteString(string(o))
	}
	text += textSb162.String()
	return text
}
