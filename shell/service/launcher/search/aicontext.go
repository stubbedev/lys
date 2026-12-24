package search

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

const (
	aiDefaultContextLimit  = 8192
	aiKeepRecentToolGroups = 2
)

var errAIContextExhausted = errors.New("the context budget is exhausted")

type aiContextExhaustedError struct {
	Tokens int
	Budget int
	Empty  bool
}

func (e *aiContextExhaustedError) Error() string {
	if e.Empty {
		return errAIContextExhausted.Error() + ": no input tokens remain"
	}
	return fmt.Sprintf("%s: %d tokens exceed the %d-token input budget", errAIContextExhausted, e.Tokens, e.Budget)
}

func (e *aiContextExhaustedError) Unwrap() error { return errAIContextExhausted }

type aiContextUsage struct {
	Limit      int
	Budget     int
	Total      int
	Used       int
	Trimmed    int
	Summarised bool
	Exhausted  bool
}

func (p *aiProviderEntry) contextLimit() int {
	if p != nil && p.contextTokens > 0 {
		return p.contextTokens
	}
	return aiDefaultContextLimit
}

func aiInputBudget(limit int) int {
	if limit <= 0 {
		limit = aiDefaultContextLimit
	}
	reserve := aiMaxTokens
	if limit <= reserve*2 {
		reserve = limit / 4
	}
	budget := max(limit-reserve, 1)
	return budget
}

func aiMessageTokens(m AIMessage) int {
	tokens := 4 + (len(m.Content)+3)/4
	for _, c := range m.ToolCalls {
		tokens += 4 + (len(c.Name)+len(c.Arguments)+3)/4
	}
	return tokens
}

func aiMessagesTokens(messages []AIMessage) int {
	total := 0
	for _, m := range messages {
		total += aiMessageTokens(m)
	}
	return total
}

func groupAIMessages(messages []AIMessage) [][]AIMessage {
	var groups [][]AIMessage
	for i := 0; i < len(messages); i++ {
		m := messages[i]
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			group := []AIMessage{m}
			for i+1 < len(messages) && messages[i+1].Role == "tool" {
				i++
				group = append(group, messages[i])
			}
			groups = append(groups, group)
			continue
		}
		groups = append(groups, []AIMessage{m})
	}
	return groups
}

func groupHasTool(group []AIMessage) bool {
	return slices.ContainsFunc(group, func(m AIMessage) bool { return m.Role == "tool" })
}

func summariseAIMessages(messages []AIMessage, maxChars int) string {
	const prefix = "[Earlier conversation summary]"
	if maxChars <= len(prefix)+1 {
		return ""
	}
	var b strings.Builder
	b.WriteString(prefix)
	for _, m := range messages {
		if b.Len() >= maxChars {
			break
		}
		role := m.Role
		switch role {
		case "user":
			role = "User"
		case "assistant":
			role = "Assistant"
		case "tool":
			if m.Name != "" {
				role = "Tool " + m.Name
			} else {
				role = "Tool"
			}
		}
		var line strings.Builder
		line.WriteString("\n")
		line.WriteString(role)
		line.WriteString(": ")
		line.WriteString(m.Content)
		for _, c := range m.ToolCalls {
			line.WriteString(" [tool ")
			line.WriteString(c.Name)
			line.WriteByte(']')
		}
		text := line.String()
		if b.Len()+len(text) > maxChars {
			remaining := maxChars - b.Len()
			if remaining <= 1 {
				break
			}
			text = cutRunes(text, remaining-1) + "…"
		}
		b.WriteString(text)
	}
	if b.Len() <= len(prefix) {
		return ""
	}
	return b.String()
}

func cutRunes(text string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// fitChatMessages trims the oldest messages of a conversation until its
// estimated tokens fit budget, summarising what was dropped and keeping
// recent tool results as long as possible. A conversation whose newest
// message alone exceeds the budget fails with errAIContextExhausted rather
// than being sent truncated.
func fitChatMessages(messages []AIMessage, budget int) ([]AIMessage, aiContextUsage, error) {
	usage := aiContextUsage{Limit: 0, Budget: budget}
	total := aiMessagesTokens(messages)
	usage.Total = total
	if budget <= 0 {
		usage.Exhausted = true
		return nil, usage, &aiContextExhaustedError{Budget: budget, Empty: true}
	}
	if total <= budget {
		usage.Used = total
		return slices.Clone(messages), usage, nil
	}
	groups := groupAIMessages(messages)
	sizes := make([]int, len(groups))
	for i, g := range groups {
		for _, m := range g {
			sizes[i] += aiMessageTokens(m)
		}
	}
	protected := make([]bool, len(groups))
	if len(groups) > 0 {
		protected[len(groups)-1] = true
	}
	recentTools := 0
	for i := len(groups) - 1; i >= 0; i-- {
		if groupHasTool(groups[i]) {
			recentTools++
			if recentTools <= aiKeepRecentToolGroups {
				protected[i] = true
			}
		}
	}
	dropped := make([]bool, len(groups))
	raw := total
	summaryReserve := 0
	if budget > 32 {
		summaryReserve = max(budget/8, 16)
	}
	target := budget
	if summaryReserve > 0 && budget > summaryReserve*2 {
		target = budget - summaryReserve
	}
	dropOldest := func(allowProtected bool) bool {
		for i := range groups {
			if i == len(groups)-1 {
				continue
			}
			if dropped[i] || protected[i] && !allowProtected {
				continue
			}
			dropped[i] = true
			raw -= sizes[i]
			return true
		}
		return false
	}
	for raw > target {
		if !dropOldest(false) {
			break
		}
	}
	for raw > budget {
		if !dropOldest(true) {
			break
		}
	}
	if raw > budget {
		usage.Used = raw
		usage.Exhausted = true
		return nil, usage, &aiContextExhaustedError{Tokens: raw, Budget: budget}
	}
	var droppedMessages []AIMessage
	for i, g := range groups {
		if dropped[i] {
			droppedMessages = append(droppedMessages, g...)
		}
	}
	var out []AIMessage
	var summaryMsg *AIMessage
	if len(droppedMessages) > 0 {
		remaining := budget - raw
		if remaining > 4 {
			summary := summariseAIMessages(droppedMessages, max(0, (remaining-4)*4-8))
			if summary != "" {
				msg := AIMessage{Role: "user", Content: summary}
				cost := aiMessageTokens(msg)
				if cost <= remaining {
					summaryMsg = &msg
					raw += cost
					usage.Summarised = true
				}
			}
		}
		usage.Trimmed = len(droppedMessages)
	}
	for i, g := range groups {
		if !dropped[i] {
			out = append(out, slices.Clone(g)...)
		}
	}
	if summaryMsg != nil {
		if len(out) > 0 && out[0].Role == "user" {
			out[0].Content = summaryMsg.Content + "\n\n" + out[0].Content
		} else {
			out = append([]AIMessage{*summaryMsg}, out...)
		}
	}
	usage.Used = raw
	return out, usage, nil
}

func chatContextLine(chat AIChat, p *aiProviderEntry) string {
	budget := aiInputBudget(p.contextLimit())
	_, usage, err := fitChatMessages(chatMessages(chat), budget)
	if errors.Is(err, errAIContextExhausted) {
		return shelllocale.T("launcher-ai-context-line-exceeded", i18n.Int("used", int64(usage.Total)), i18n.Int("budget", int64(budget)))
	}
	if usage.Trimmed > 0 {
		return shelllocale.T("launcher-ai-context-line-summarised", i18n.Int("used", int64(usage.Used)), i18n.Int("budget", int64(budget)), i18n.Int("trimmed", int64(usage.Trimmed)))
	}
	return shelllocale.T("launcher-ai-context-line", i18n.Int("used", int64(usage.Used)), i18n.Int("budget", int64(budget)))
}

func renderChatTranscript(chat AIChat, p *aiProviderEntry) string {
	header := chatContextLine(chat, p)
	body := renderTranscript(chat)
	if body == "" {
		return header
	}
	return header + "\n\n" + body
}

func renderChatTranscriptMessages(chat AIChat, messages []AIChatMessage, pending string, p *aiProviderEntry) string {
	header := chatContextLine(chat, p)
	body := renderTranscriptMessages(messages, pending)
	if body == "" {
		return header
	}
	return header + "\n\n" + body
}
