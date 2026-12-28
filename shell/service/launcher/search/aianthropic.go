package search

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

type aiAnthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type aiAnthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	// DeferLoading keeps a tool from the model until a result refers to it.
	DeferLoading bool `json:"defer_loading,omitempty"`
}

type aiAnthropicCache struct {
	Type string `json:"type"`
}

// aiContextWindowTimeout bounds how long a chat waits to learn how much its
// model takes.
const aiContextWindowTimeout = 10 * time.Second

func (p *httpAIProvider) anthropicHeaders(ctx context.Context) (map[string]string, error) {
	key, err := p.apiKey(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]string{"x-api-key": key, "anthropic-version": "2023-06-01"}, nil
}

// contextWindow implements aiContextTeller.
func (p *httpAIProvider) contextWindow(ctx context.Context) (int, error) {
	if p.modelURL == "" {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, aiContextWindowTimeout)
	defer cancel()
	headers, err := p.anthropicHeaders(ctx)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.modelURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := p.do(req, headers)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	var model struct {
		MaxInputTokens int `json:"max_input_tokens"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, aiMaxReplyBytes)).Decode(&model); err != nil {
		return 0, fmt.Errorf("read what %s tells of %s: %w", p.kind, p.model, err)
	}
	return model.MaxInputTokens, nil
}

// refersToTools reports a model that is shown a tool by a reference in a
// result. Others that speak the protocol may know of none.
func (p *httpAIProvider) refersToTools() bool { return strings.Contains(p.model, "claude") }

// anthropicTools is tools as they are declared, those in referred without
// showing them to the model.
func anthropicTools(tools []AITool, referred map[string]bool) []aiAnthropicTool {
	out := make([]aiAnthropicTool, len(tools))
	for i, t := range tools {
		out[i] = aiAnthropicTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema, DeferLoading: referred[t.Name]}
	}
	return out
}

// referredTools is those of tools that a result in messages shows the model.
func referredTools(messages []AIMessage, tools []AITool) map[string]bool {
	referred := map[string]bool{}
	for _, m := range messages {
		for _, name := range m.Added {
			if slices.ContainsFunc(tools, func(t AITool) bool { return t.Name == name }) {
				referred[name] = true
			}
		}
	}
	return referred
}

// anthropicResult is the content of m, the result of a call: a reference to
// each tool it is the first to offer, which goes with no text, or its text.
func anthropicResult(m AIMessage, referred map[string]bool) any {
	var references []any
	for _, name := range m.Added {
		if referred[name] {
			references = append(references, map[string]any{"type": "tool_reference", "tool_name": name})
		}
	}
	if len(references) == 0 {
		return m.Content
	}
	return references
}

func anthropicMessages(messages []AIMessage, referred map[string]bool) ([]aiAnthropicMessage, error) {
	out := make([]aiAnthropicMessage, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case "tool":
			out = append(out, aiAnthropicMessage{Role: "user", Content: []any{map[string]any{
				"type": "tool_result", "tool_use_id": m.ToolCallID, "content": anthropicResult(m, referred),
			}}})
		case "assistant":
			if m.Sent != nil {
				out = append(out, aiAnthropicMessage{Role: "assistant", Content: m.Sent})
				continue
			}
			if len(m.ToolCalls) == 0 {
				out = append(out, aiAnthropicMessage{Role: "assistant", Content: m.Content})
				continue
			}
			blocks := make([]any, 0, len(m.ToolCalls)+1)
			if m.Content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
			}
			for _, c := range m.ToolCalls {
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": rawObject(c.Arguments)})
			}
			out = append(out, aiAnthropicMessage{Role: "assistant", Content: blocks})
		default:
			content, err := anthropicContent(m)
			if err != nil {
				return nil, err
			}
			out = append(out, aiAnthropicMessage{Role: "user", Content: content})
		}
	}
	return out, nil
}

// anthropicContent is the content of m, a message of the user: its text,
// or blocks for one with pictures.
func anthropicContent(m AIMessage) (any, error) {
	if len(m.Pictures) == 0 {
		return m.Content, nil
	}
	blocks := make([]any, 0, len(m.Pictures)+1)
	for _, path := range m.Pictures {
		p, err := readSentPicture(path)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": p.mime, "data": p.data}})
	}
	if m.Content != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
	}
	return blocks, nil
}

func (p *httpAIProvider) anthropic(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	headers, err := p.anthropicHeaders(ctx)
	if err != nil {
		return AIMessage{}, err
	}
	var referred map[string]bool
	if p.refersToTools() {
		referred = referredTools(messages, tools)
	}
	sent, err := anthropicMessages(messages, referred)
	if err != nil {
		return AIMessage{}, err
	}
	reqBody := struct {
		Model     string               `json:"model"`
		MaxTokens int                  `json:"max_tokens"`
		Stream    bool                 `json:"stream"`
		Messages  []aiAnthropicMessage `json:"messages"`
		Tools     []aiAnthropicTool    `json:"tools,omitempty"`
		Cache     aiAnthropicCache     `json:"cache_control"`
	}{Model: p.model, MaxTokens: aiMaxTokens, Stream: true, Messages: sent, Tools: anthropicTools(tools, referred), Cache: aiAnthropicCache{Type: "ephemeral"}}
	resp, err := p.post(ctx, reqBody, headers)
	if err != nil {
		return AIMessage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	blocks := map[int]*aiAnthropicBlock{}
	text := strings.Builder{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), aiMaxReplyBytes)
	for scanner.Scan() {
		data := eventData(scanner.Text())
		if data == "" {
			continue
		}
		var ev struct {
			Type    string                     `json:"type"`
			Index   int                        `json:"index"`
			Content map[string]json.RawMessage `json:"content_block"`
			Delta   struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				Thinking    string `json:"thinking"`
				Signature   string `json:"signature"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return AIMessage{}, err
		}
		switch ev.Type {
		case "content_block_start":
			blocks[ev.Index] = &aiAnthropicBlock{start: ev.Content}
		case "content_block_delta":
			b := blocks[ev.Index]
			if b == nil {
				b = &aiAnthropicBlock{}
				blocks[ev.Index] = b
			}
			switch ev.Delta.Type {
			case "thinking_delta":
				b.text.WriteString(ev.Delta.Thinking)
			case "signature_delta":
				b.signature += ev.Delta.Signature
			case "text_delta":
				b.text.WriteString(ev.Delta.Text)
				if ev.Delta.Text != "" {
					text.WriteString(ev.Delta.Text)
					if emit != nil {
						emit(ev.Delta.Text)
					}
				}
			case "input_json_delta":
				b.text.WriteString(ev.Delta.PartialJSON)
			}
		case "message_delta":
			if err := aiEndings[ev.Delta.StopReason]; err != nil {
				return AIMessage{}, err
			}
		case "error":
			return AIMessage{}, &aiProviderError{said: ev.Error.Message}
		}
	}
	if err := scanner.Err(); err != nil {
		return AIMessage{}, err
	}
	out := AIMessage{Role: "assistant", Content: text.String()}
	sentBack := make([]map[string]any, 0, len(blocks))
	for _, i := range slices.Sorted(maps.Keys(blocks)) {
		b := blocks[i]
		sentBack = append(sentBack, b.sentBack())
		if b.field("type") == "tool_use" {
			out.ToolCalls = append(out.ToolCalls, AIToolCall{ID: b.field("id"), Name: b.field("name"), Arguments: b.arguments()})
		}
	}
	if len(out.ToolCalls) == 0 {
		return out, nil
	}
	if out.Sent, err = json.Marshal(sentBack); err != nil {
		return AIMessage{}, fmt.Errorf("read the tool calls of %s: %w", p.model, err)
	}
	return out, nil
}

// aiAnthropicBlock is a part of a reply: what it began with, and what came of
// its text, its thinking or its arguments since.
type aiAnthropicBlock struct {
	start     map[string]json.RawMessage
	text      strings.Builder
	signature string
}

// field is a text that the block began with, "" for none.
func (b *aiAnthropicBlock) field(name string) string {
	var text string
	if json.Unmarshal(b.start[name], &text) != nil {
		return ""
	}
	return text
}

func (b *aiAnthropicBlock) arguments() json.RawMessage {
	switch {
	case b.text.Len() > 0:
		return json.RawMessage(b.text.String())
	case len(b.start["input"]) > 0:
		return b.start["input"]
	}
	return json.RawMessage("{}")
}

// sentBack is the whole block, as the model has to get it back.
func (b *aiAnthropicBlock) sentBack() map[string]any {
	whole := make(map[string]any, len(b.start)+1)
	for name, value := range b.start {
		whole[name] = value
	}
	switch b.field("type") {
	case "text":
		whole["text"] = b.field("text") + b.text.String()
	case "thinking":
		whole["thinking"] = b.field("thinking") + b.text.String()
		whole["signature"] = b.field("signature") + b.signature
	case "tool_use":
		whole["input"] = b.arguments()
	}
	return whole
}
