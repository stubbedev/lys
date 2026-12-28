package search

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/model"
)

const (
	aiDefaultContextLimit  = 8192
	aiKeepRecentToolGroups = 2
	// aiPictureTokens is about what a provider counts for a picture of the
	// size they are sent in.
	aiPictureTokens = 1600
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

// aiContextTeller is a provider that knows how many tokens its model takes, 0
// for one that does not say.
type aiContextTeller interface {
	contextWindow(ctx context.Context) (int, error)
}

// learnContext asks the provider how many tokens its model takes, unless the
// config says or it was answered before.
func (p *aiProviderEntry) learnContext(ctx context.Context) {
	if p == nil || p.contextTokens > 0 || p.answeredContext.Load() {
		return
	}
	teller, ok := p.p.(aiContextTeller)
	if !ok {
		return
	}
	tokens, err := teller.contextWindow(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: AI provider %q does not tell the context limit of %s: %v", p.name, p.model, err)
		}
		if refused, ok := errors.AsType[*model.Error](err); !ok || refused.Status != http.StatusNotFound {
			return
		}
	}
	p.learnedContext.Store(int64(tokens))
	p.answeredContext.Store(true)
}

func (p *aiProviderEntry) contextLimit() int {
	if p == nil {
		return aiDefaultContextLimit
	}
	return cmp.Or(p.contextTokens, int(p.learnedContext.Load()), aiDefaultContextLimit)
}

func aiInputBudget(limit int) int {
	if limit <= 0 {
		limit = aiDefaultContextLimit
	}
	reserve := model.DefaultMaxOutput
	if limit <= reserve*2 {
		reserve = limit / 4
	}
	budget := max(limit-reserve, 1)
	return budget
}

func aiMessageTokens(m AIMessage) int {
	tokens := 4 + (len(m.Content)+3)/4 + len(m.Pictures)*aiPictureTokens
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
		line.WriteString(withPictureNotes(m.Content, len(m.Pictures), aiPictureNote))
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
