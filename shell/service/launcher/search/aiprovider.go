package search

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/endpoint"
)

// AITool is a tool offered to an AI provider.
type AITool struct {
	Name        string
	Description string
	InputSchema map[string]any
	// Public is what a transcript may repeat of its calls, nil for a tool
	// that does not tell.
	Public *mcp.Public
}

// AIResource is a resource an MCP server offers to a chat.
type AIResource struct {
	URI      string
	Name     string
	MimeType string
}

// AIToolSession is an open tool session for one AI chat.
type AIToolSession interface {
	Tools() []AITool
	Call(ctx context.Context, name string, args json.RawMessage) (string, error)
	Close()
}

// AIToolResourceSession is a tool session that exposes MCP resources.
type AIToolResourceSession interface {
	Resources() []AIResource
	ReadResource(ctx context.Context, uri string) (string, error)
}

// AIToolRefresher is a tool session that reloads its tools and resources.
type AIToolRefresher interface {
	Refresh(ctx context.Context) error
}

// AIToolSessionAlive reports whether a tool session's server is still running.
type AIToolSessionAlive interface {
	Alive() bool
}

// AITools opens the tool session a chat calls through.
type AITools interface {
	Open(ctx context.Context) (AIToolSession, error)
}

// AIMessage is one message of a provider conversation.
type AIMessage struct {
	Role       string
	Content    string
	ToolCalls  []AIToolCall
	ToolCallID string
	Name       string
}

// AIToolCall is a tool call the model asked for.
type AIToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type aiProvider interface {
	stream(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error)
}

type aiResourceProvider interface {
	streamWithResources(ctx context.Context, messages []AIMessage, tools []AITool, resources []AIResource, emit func(string)) (AIMessage, error)
}

type httpAIProvider struct {
	kind    string
	url     string
	model   string
	headers map[string]string
	http    *http.Client
	key     func(context.Context) (string, error)
}

const (
	aiDefaultTimeout = 60 * time.Second
	aiMaxReplyBytes  = 1 << 20
	aiMaxTokens      = 2048
)

func newHTTPAIProvider(cfg config.LauncherAIProvider, timeout time.Duration, key func(context.Context) (string, error)) (*httpAIProvider, error) {
	kind := strings.ToLower(strings.TrimSpace(cfg.Kind))
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return nil, errors.New("no model configured")
	}
	address := strings.TrimSpace(cfg.URL)
	if address == "" {
		address = strings.TrimSpace(cfg.BaseURL)
	}
	switch kind {
	case "anthropic":
		if address == "" {
			address = "https://api.anthropic.com"
		}
		if key == nil {
			return nil, fmt.Errorf("%w: no Secret Service to read the API key from", errAIKeyMissing)
		}
	case "openai", "openai-compat":
		if address == "" {
			if kind == "openai-compat" {
				return nil, errors.New("openai-compat needs a base URL")
			}
			address = "https://api.openai.com/v1"
		}
		if key == nil {
			return nil, fmt.Errorf("%w: no Secret Service to read the API key from", errAIKeyMissing)
		}
	case "ollama":
		if address == "" {
			address = "http://127.0.0.1:11434"
		}
	default:
		return nil, fmt.Errorf("unknown provider kind %q", cfg.Kind)
	}
	base, err := endpoint.Parse(address)
	if err != nil {
		return nil, err
	}
	target := strings.TrimRight(base.String(), "/")
	switch kind {
	case "anthropic":
		target += "/v1/messages"
	case "openai", "openai-compat":
		target += "/chat/completions"
	case "ollama":
		target += "/api/chat"
	}
	if timeout <= 0 {
		timeout = aiDefaultTimeout
	}
	headers := maps.Clone(cfg.Headers)
	if headers == nil {
		headers = map[string]string{}
	}
	return &httpAIProvider{kind: kind, url: target, model: model, headers: headers, http: &http.Client{Timeout: timeout}, key: key}, nil
}

func (p *httpAIProvider) stream(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	switch p.kind {
	case "anthropic":
		return p.anthropic(ctx, messages, tools, emit)
	case "openai", "openai-compat":
		return p.openai(ctx, messages, tools, emit)
	case "ollama":
		return p.ollama(ctx, messages, tools, emit)
	}
	return AIMessage{}, fmt.Errorf("unknown provider kind %q", p.kind)
}

func (p *httpAIProvider) post(ctx context.Context, body any, headers map[string]string) (*http.Response, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if chatID := AIChatIDFromContext(ctx); chatID != "" {
		for _, name := range aiSessionHeaders {
			req.Header.Set(name, aiSessionKey(chatID))
		}
	}
	for k, v := range p.headers {
		req.Header.Set(k, v)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		_ = resp.Body.Close()
		msg := strings.TrimSpace(string(data))
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("%s: %d: %s", p.kind, resp.StatusCode, msg)
	}
	return resp, nil
}

// aiSessionHeaders name a chat's conversation to the providers that route
// or cache by it; OpenCode Go refuses a chat completion without its own.
var aiSessionHeaders = []string{"x-session-id", "x-session-affinity", "x-opencode-session"}

func aiSessionKey(chatID string) string {
	sum := sha256.Sum256([]byte(chatID))
	return hex.EncodeToString(sum[:16])
}

func (p *httpAIProvider) apiKey(ctx context.Context) (string, error) {
	if p.kind == "ollama" {
		return "", nil
	}
	if p.key == nil {
		return "", errAIKeyMissing
	}
	key, err := p.key(ctx)
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", fmt.Errorf("%w: no key in the Secret Service", errAIKeyMissing)
	}
	return key, nil
}

type aiAnthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type aiAnthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

func anthropicMessages(messages []AIMessage) []aiAnthropicMessage {
	out := make([]aiAnthropicMessage, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case "tool":
			out = append(out, aiAnthropicMessage{Role: "user", Content: []any{map[string]any{
				"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content,
			}}})
		case "assistant":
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
			out = append(out, aiAnthropicMessage{Role: "user", Content: m.Content})
		}
	}
	return out
}

func (p *httpAIProvider) anthropic(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	key, err := p.apiKey(ctx)
	if err != nil {
		return AIMessage{}, err
	}
	reqBody := struct {
		Model     string               `json:"model"`
		MaxTokens int                  `json:"max_tokens"`
		Stream    bool                 `json:"stream"`
		Messages  []aiAnthropicMessage `json:"messages"`
		Tools     []aiAnthropicTool    `json:"tools,omitempty"`
	}{Model: p.model, MaxTokens: aiMaxTokens, Stream: true, Messages: anthropicMessages(messages)}
	for _, t := range tools {
		reqBody.Tools = append(reqBody.Tools, aiAnthropicTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}
	resp, err := p.post(ctx, reqBody, map[string]string{"x-api-key": key, "anthropic-version": "2023-06-01"})
	if err != nil {
		return AIMessage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	type block struct {
		kind  string
		id    string
		name  string
		input json.RawMessage
		args  strings.Builder
	}
	blocks := map[int]*block{}
	text := strings.Builder{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), aiMaxReplyBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Index   int    `json:"index"`
			Content struct {
				Type  string          `json:"type"`
				ID    string          `json:"id"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"content_block"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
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
			blocks[ev.Index] = &block{kind: ev.Content.Type, id: ev.Content.ID, name: ev.Content.Name, input: ev.Content.Input}
		case "content_block_delta":
			switch ev.Delta.Type {
			case "text_delta":
				if ev.Delta.Text != "" {
					text.WriteString(ev.Delta.Text)
					if emit != nil {
						emit(ev.Delta.Text)
					}
				}
			case "input_json_delta":
				if b := blocks[ev.Index]; b != nil {
					b.args.WriteString(ev.Delta.PartialJSON)
				}
			}
		case "error":
			return AIMessage{}, errors.New(ev.Error.Message)
		}
	}
	if err := scanner.Err(); err != nil {
		return AIMessage{}, err
	}
	out := AIMessage{Role: "assistant", Content: text.String()}
	indexes := make([]int, 0, len(blocks))
	for i := range blocks {
		indexes = append(indexes, i)
	}
	slicesSortInts(indexes)
	for _, i := range indexes {
		b := blocks[i]
		if b.kind != "tool_use" {
			continue
		}
		args := json.RawMessage(b.args.String())
		if len(args) == 0 {
			args = b.input
		}
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		out.ToolCalls = append(out.ToolCalls, AIToolCall{ID: b.id, Name: b.name, Arguments: args})
	}
	return out, nil
}

type aiOpenAIFunction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}

type aiOpenAITool struct {
	Type     string           `json:"type"`
	Function aiOpenAIFunction `json:"function"`
}

type aiOpenAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type aiOpenAIMessage struct {
	Role       string             `json:"role"`
	Content    string             `json:"content,omitempty"`
	ToolCalls  []aiOpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string             `json:"tool_call_id,omitempty"`
	Name       string             `json:"name,omitempty"`
}

func openAITools(tools []AITool) []aiOpenAITool {
	out := make([]aiOpenAITool, len(tools))
	for i, t := range tools {
		out[i] = aiOpenAITool{Type: "function", Function: aiOpenAIFunction{Name: t.Name, Description: t.Description, Parameters: t.InputSchema}}
	}
	return out
}

func openAIMessages(messages []AIMessage) []aiOpenAIMessage {
	out := make([]aiOpenAIMessage, 0, len(messages))
	for _, m := range messages {
		msg := aiOpenAIMessage{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID, Name: m.Name}
		for _, c := range m.ToolCalls {
			args := string(c.Arguments)
			if args == "" {
				args = "{}"
			}
			tc := aiOpenAIToolCall{ID: c.ID, Type: "function"}
			tc.Function.Name, tc.Function.Arguments = c.Name, args
			msg.ToolCalls = append(msg.ToolCalls, tc)
		}
		out = append(out, msg)
	}
	return out
}

func (p *httpAIProvider) openai(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	key, err := p.apiKey(ctx)
	if err != nil {
		return AIMessage{}, err
	}
	reqBody := struct {
		Model    string            `json:"model"`
		Stream   bool              `json:"stream"`
		Messages []aiOpenAIMessage `json:"messages"`
		Tools    []aiOpenAITool    `json:"tools,omitempty"`
	}{Model: p.model, Stream: true, Messages: openAIMessages(messages), Tools: openAITools(tools)}
	resp, err := p.post(ctx, reqBody, map[string]string{"Authorization": "Bearer " + key})
	if err != nil {
		return AIMessage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	type callAccum struct {
		id, name string
		args     strings.Builder
	}
	calls := map[int]*callAccum{}
	text := strings.Builder{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), aiMaxReplyBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		var ev struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return AIMessage{}, err
		}
		if ev.Error.Message != "" {
			return AIMessage{}, errors.New(ev.Error.Message)
		}
		for _, ch := range ev.Choices {
			if ch.Delta.Content != "" {
				text.WriteString(ch.Delta.Content)
				if emit != nil {
					emit(ch.Delta.Content)
				}
			}
			for _, tc := range ch.Delta.ToolCalls {
				c := calls[tc.Index]
				if c == nil {
					c = &callAccum{}
					calls[tc.Index] = c
				}
				if tc.ID != "" {
					c.id = tc.ID
				}
				if tc.Function.Name != "" {
					if c.name == "" {
						c.name = tc.Function.Name
					} else if !strings.HasSuffix(c.name, tc.Function.Name) {
						c.name += tc.Function.Name
					}
				}
				c.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return AIMessage{}, err
	}
	out := AIMessage{Role: "assistant", Content: text.String()}
	indexes := make([]int, 0, len(calls))
	for i := range calls {
		indexes = append(indexes, i)
	}
	slicesSortInts(indexes)
	for _, i := range indexes {
		c := calls[i]
		if c.name == "" {
			continue
		}
		args := json.RawMessage(c.args.String())
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		out.ToolCalls = append(out.ToolCalls, AIToolCall{ID: c.id, Name: c.name, Arguments: args})
	}
	return out, nil
}

type aiOllamaToolCall struct {
	Function struct {
		Name      string `json:"name"`
		Arguments any    `json:"arguments"`
	} `json:"function"`
}

type aiOllamaMessage struct {
	Role      string             `json:"role"`
	Content   string             `json:"content"`
	ToolCalls []aiOllamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string             `json:"tool_name,omitempty"`
}

func ollamaMessages(messages []AIMessage) []aiOllamaMessage {
	out := make([]aiOllamaMessage, 0, len(messages))
	for _, m := range messages {
		msg := aiOllamaMessage{Role: m.Role, Content: m.Content, ToolName: m.Name}
		for _, c := range m.ToolCalls {
			var tc aiOllamaToolCall
			tc.Function.Name = c.Name
			tc.Function.Arguments = rawObject(c.Arguments)
			msg.ToolCalls = append(msg.ToolCalls, tc)
		}
		out = append(out, msg)
	}
	return out
}

func (p *httpAIProvider) ollama(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	reqBody := struct {
		Model    string            `json:"model"`
		Stream   bool              `json:"stream"`
		Messages []aiOllamaMessage `json:"messages"`
		Tools    []aiOpenAITool    `json:"tools,omitempty"`
	}{Model: p.model, Stream: true, Messages: ollamaMessages(messages), Tools: openAITools(tools)}
	resp, err := p.post(ctx, reqBody, nil)
	if err != nil {
		return AIMessage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	text := strings.Builder{}
	var calls []AIToolCall
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64<<10), aiMaxReplyBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string          `json:"name"`
						Arguments json.RawMessage `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			Done  bool   `json:"done"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return AIMessage{}, err
		}
		if ev.Error != "" {
			return AIMessage{}, errors.New(ev.Error)
		}
		if ev.Message.Content != "" {
			text.WriteString(ev.Message.Content)
			if emit != nil {
				emit(ev.Message.Content)
			}
		}
		for _, tc := range ev.Message.ToolCalls {
			if tc.Function.Name == "" {
				continue
			}
			args := ollamaArguments(tc.Function.Arguments)
			calls = append(calls, AIToolCall{ID: tc.ID, Name: tc.Function.Name, Arguments: args})
		}
	}
	if err := scanner.Err(); err != nil {
		return AIMessage{}, err
	}
	return AIMessage{Role: "assistant", Content: text.String(), ToolCalls: calls}, nil
}

func ollamaArguments(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage("{}")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err == nil && strings.TrimSpace(s) != "" {
			return json.RawMessage(s)
		}
		return json.RawMessage("{}")
	}
	return trimmed
}

func rawObject(raw json.RawMessage) any {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return map[string]any{}
	}
	var v any
	if err := json.Unmarshal(trimmed, &v); err != nil || v == nil {
		return map[string]any{}
	}
	return v
}

func slicesSortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
