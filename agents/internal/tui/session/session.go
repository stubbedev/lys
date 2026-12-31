package session

import (
	"strings"
)

type (
	TodoStatus string
)

type (
	Todo struct {
		Content string     `json:"content"`
		Status  TodoStatus `json:"status"`
	}
)

type (
	Session struct {
		ID               string
		ParentSessionID  string
		Title            string
		PromptTokens     int64
		CompletionTokens int64
		EstimatedUsage   bool
		SummaryMessageID string
		Cost             float64
		Todos            []Todo
		// Goal is the completion condition the agent works toward, nil
		// when none was set. See Goal.
		Goal      *Goal
		CreatedAt int64
		UpdatedAt int64
	}
)

// agentToolSessionSep joins the two halves of an agent tool session ID.
const (
	agentToolSessionSep = "$$"
)

// AgentToolSessionID is the ID of the child session a sub-agent dispatch
// runs in: the dispatching message and tool call, joined. It is a pure
// function of its inputs, so every process derives the same ID.
func AgentToolSessionID(messageID, toolCallID string) string {
	return messageID + agentToolSessionSep + toolCallID
}

// ParseAgentToolSessionID splits an ID made by AgentToolSessionID into the
// dispatching message and tool call. ok is false for any other ID.
func ParseAgentToolSessionID(sessionID string) (messageID string, toolCallID string, ok bool) {
	messageID, toolCallID, ok = strings.Cut(sessionID, agentToolSessionSep)
	if !ok || strings.Contains(toolCallID, agentToolSessionSep) {
		return "", "", false
	}
	return messageID, toolCallID, true
}
