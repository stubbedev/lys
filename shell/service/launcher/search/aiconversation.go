package search

import (
	"cmp"
	"errors"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// conversationOf is a stored chat as it shows, p what answers it, nil for
// a provider that is gone.
func conversationOf(chat AIChat, p *aiProviderEntry) conversation.Conversation {
	return conversation.Conversation{Title: chatShownTitle(chat), Provider: providerLabel(chat, p), Context: contextOf(chat, p), Items: itemsOf(chat.Messages)}
}

func chatShownTitle(chat AIChat) string {
	if chat.Title == "" {
		return shelllocale.T("launcher-ai-untitled")
	}
	return chat.Title
}

func providerLabel(chat AIChat, p *aiProviderEntry) string {
	name, model := chat.Provider, chat.Model
	if p != nil {
		name, model = p.name, p.model
	}
	if name == "" {
		return shelllocale.T("launcher-ai-unknown-provider")
	}
	return i18n.Detail(name, model)
}

func contextOf(chat AIChat, p *aiProviderEntry) conversation.Context {
	budget := aiInputBudget(p.contextLimit())
	_, usage, err := fitChatMessages(chatMessages(chat), budget)
	if errors.Is(err, errAIContextExhausted) {
		return conversation.Context{Used: usage.Total, Budget: budget}
	}
	return conversation.Context{Used: usage.Used, Budget: budget, Trimmed: usage.Trimmed}
}

// itemsOf are messages as they show, a tool's result with the call it
// answers.
func itemsOf(messages []AIChatMessage) []conversation.Item {
	items := make([]conversation.Item, 0, len(messages))
	type placed struct {
		at   int
		call conversation.ToolCall
	}
	calls := map[string]placed{}
	add := func(id conversation.ID, body conversation.Body) {
		items = append(items, conversation.Item{ID: id, Body: body})
	}
	for i, m := range messages {
		id := conversation.ID{Message: i + 1}
		switch m.Role {
		case "user":
			add(id, conversation.Asked{Text: m.Content, Pictures: m.Pictures})
		case "error":
			add(id, conversation.Failed{Reason: cmp.Or(m.private, m.Content)})
		case "tool":
			made, ok := calls[m.ToolCallID]
			if !ok {
				add(id, conversation.ToolCall{Name: m.Name, Result: m.Content, State: callStateOf(m.Status)})
				continue
			}
			made.call.Result, made.call.State = m.Content, callStateOf(m.Status)
			items[made.at].Body = made.call
		case "assistant":
			if m.Content != "" || m.Stopped {
				state := conversation.Whole
				if m.Stopped {
					state = conversation.Stopped
				}
				add(id, conversation.Answered{Text: m.Content, State: state})
			}
			for j, c := range m.ToolCalls {
				call := conversation.ToolCall{Name: c.Name, Arguments: string(toolArgsForDisplay(c))}
				calls[c.ID] = placed{at: len(items), call: call}
				add(conversation.ID{Message: i + 1, Call: j + 1}, call)
			}
		}
	}
	return items
}

// callStateOf is the state of a call whose result was stored with status,
// which chats of an older version have none of.
func callStateOf(status string) conversation.CallState {
	switch status {
	case aiToolStatusRun:
		return conversation.CallRunning
	case aiToolStatusFail:
		return conversation.CallFailed
	}
	return conversation.CallSucceeded
}

func callRunning(items []conversation.Item) bool {
	if len(items) == 0 {
		return false
	}
	call, ok := items[len(items)-1].Body.(conversation.ToolCall)
	return ok && call.State == conversation.CallRunning
}

// settleCalls marks the calls still running in a chat nothing answers any
// more as failed.
func settleCalls(items []conversation.Item) {
	for i, it := range items {
		if call, ok := it.Body.(conversation.ToolCall); ok && call.State == conversation.CallRunning {
			call.State = conversation.CallFailed
			items[i].Body = call
		}
	}
}
