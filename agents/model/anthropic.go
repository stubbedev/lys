package model

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/lib/authchallenge"
)

const (
	anthropicVersion = "2023-06-01"
	// anthropicBudget is what a model that thinks within a budget gets; it
	// must stay under the bound of the whole answer.
	anthropicBudget    = 16_000
	minAnthropicBudget = 1024
	// schemaFailed ends an answer whose tool calls do not match their
	// schemas, which another attempt may do.
	schemaFailed = "schema_enforcement_failed"

	blockText     = "text"
	blockThinking = "thinking"
	blockToolUse  = "tool_use"
)

// anthropic is the Messages API.
type anthropic struct {
	model, origin string
	// own is Anthropic's own service, not a gateway to it.
	own bool
	// bearer is that the key goes as a bearer token.
	bearer bool
}

type anthropicMessage struct {
	Role    Role `json:"role"`
	Content any  `json:"content"`
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	// DeferLoading keeps a tool from the model until a result refers to it.
	DeferLoading bool `json:"defer_loading,omitempty"`
	// Eager streams the arguments as they are written; gateways refuse it.
	Eager bool `json:"eager_input_streaming,omitempty"`
}

type anthropicCache struct {
	Type string `json:"type"`
}

type anthropicBlock struct {
	Type      string           `json:"type"`
	Text      string           `json:"text,omitempty"`
	Source    *anthropicSource `json:"source,omitempty"`
	ToolUseID string           `json:"tool_use_id,omitempty"`
	Content   any              `json:"content,omitempty"`
	IsError   bool             `json:"is_error,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
	Cache     *anthropicCache  `json:"cache_control,omitempty"`
}

type anthropicSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicToolUse struct {
	Type  string           `json:"type"`
	ID    agentsapi.CallID `json:"id"`
	Name  string           `json:"name"`
	Input json.RawMessage  `json:"input"`
}

type anthropicThinking struct {
	Type    string `json:"type"`
	Display string `json:"display,omitempty"`
	Budget  int    `json:"budget_tokens,omitempty"`
}

type anthropicOutput struct {
	Effort agentsapi.Effort `json:"effort"`
}

type anthropicRequest struct {
	// Version is that of the API where no header has it.
	Version   string             `json:"anthropic_version,omitempty"`
	Model     string             `json:"model,omitempty"`
	MaxTokens int                `json:"max_tokens"`
	Stream    bool               `json:"stream"`
	System    []anthropicBlock   `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
	Tools     []anthropicTool    `json:"tools,omitempty"`
	Thinking  *anthropicThinking `json:"thinking,omitempty"`
	Output    *anthropicOutput   `json:"output_config,omitempty"`
	Cache     *anthropicCache    `json:"cache_control"`
}

func (anthropic) path() string { return "/v1/messages" }

func (w anthropic) authorize(r *http.Request, _ []byte, key string) error {
	addHeader(r, "anthropic-version", anthropicVersion)
	if token, ok := strings.CutPrefix(key, authchallenge.Bearer); ok || w.bearer {
		return bearer(r, token)
	}
	addHeader(r, "x-api-key", key)
	return nil
}

func (anthropic) models(get getter) ([]string, error) { return dataIDs("/v1/models", get) }

func (w anthropic) infoPath() string { return "/v1/models/" + url.PathEscape(w.model) }

func (anthropic) readInfo(body []byte) (Info, error) {
	type supported struct {
		Supported bool `json:"supported"`
	}
	var told struct {
		MaxInput     int `json:"max_input_tokens"`
		MaxOutput    int `json:"max_tokens"`
		Capabilities *struct {
			Image    supported `json:"image_input"`
			Thinking struct {
				Types struct {
					Adaptive supported `json:"adaptive"`
					Enabled  supported `json:"enabled"`
				} `json:"types"`
			} `json:"thinking"`
			Effort map[string]json.RawMessage `json:"effort"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(body, &told); err != nil {
		return Info{}, err
	}
	info := Info{Window: told.MaxInput, MaxOutput: told.MaxOutput}
	c := told.Capabilities
	if c == nil {
		return info, nil
	}
	info.Blind = !c.Image.Supported
	switch {
	case c.Thinking.Types.Adaptive.Supported:
		info.Thinking = ThinkingAdaptive
	case c.Thinking.Types.Enabled.Supported:
		info.Thinking = ThinkingBudget
	}
	info.Efforts = []agentsapi.Effort{}
	for _, e := range agentsapi.Efforts() {
		var s supported
		if json.Unmarshal(c.Effort[string(e)], &s) == nil && s.Supported {
			info.Efforts = append(info.Efforts, e)
		}
	}
	return info, nil
}

func (w anthropic) request(req Request) (any, error) { return w.asked(req), nil }

func (w anthropic) asked(req Request) anthropicRequest {
	referred := map[string]bool{}
	if w.refersToTools() {
		referred = referredTools(req)
	}
	out := anthropicRequest{
		Model: w.model, MaxTokens: req.MaxOutput, Stream: true, Messages: w.messages(req.Messages, referred),
		Cache: &anthropicCache{Type: "ephemeral"},
	}
	if out.MaxTokens <= 0 {
		out.MaxTokens = DefaultMaxOutput
	}
	for i, text := range req.System {
		block := anthropicBlock{Type: blockText, Text: text}
		if i == len(req.System)-1 {
			block.Cache = out.Cache
		}
		out.System = append(out.System, block)
	}
	for _, t := range req.Tools {
		out.Tools = append(out.Tools, anthropicTool{
			Name: t.Name, Description: t.Description, InputSchema: t.Schema, DeferLoading: referred[t.Name], Eager: w.own,
		})
	}
	out.Thinking = anthropicThinks(req.Thinking, out.MaxTokens)
	if req.Effort != agentsapi.EffortDefault {
		out.Output = &anthropicOutput{Effort: req.Effort}
	}
	return out
}

// anthropicThinks is how a model of Anthropic is told to think within an answer
// of at most maxTokens, nil for not at all.
func anthropicThinks(how Thinking, maxTokens int) *anthropicThinking {
	switch how {
	case ThinkingAdaptive:
		return &anthropicThinking{Type: string(ThinkingAdaptive), Display: "summarized"}
	case ThinkingBudget:
		if budget := min(anthropicBudget, maxTokens/2); budget >= minAnthropicBudget {
			return &anthropicThinking{Type: thinkingOn, Budget: budget}
		}
	}
	return nil
}

// claudeThinking is how the model m of Anthropic is told to think. Those that
// decide for themselves how much are those that take the most effort.
func claudeThinking(m catalogue.Model) Thinking {
	switch {
	case !strings.HasPrefix(m.ID, agentsapi.ClaudeModels) || !m.Thinks:
		return ThinkingDefault
	case slices.Contains(m.Efforts, agentsapi.EffortMax):
		return ThinkingAdaptive
	}
	return ThinkingBudget
}

// refersToTools reports a model that is shown a tool by a reference in a
// result. Others that speak the protocol may know of none.
func (w anthropic) refersToTools() bool { return strings.HasPrefix(w.model, agentsapi.ClaudeModels) }

// referredTools is those of the tools that a result shows the model.
func referredTools(req Request) map[string]bool {
	offered := map[string]bool{}
	for _, t := range req.Tools {
		offered[t.Name] = true
	}
	referred := map[string]bool{}
	for _, m := range req.Messages {
		for _, names := range m.Introduced {
			for _, name := range names {
				if offered[name] {
					referred[name] = true
				}
			}
		}
	}
	return referred
}

func (w anthropic) messages(messages []Message, referred map[string]bool) []anthropicMessage {
	out := make([]anthropicMessage, 0, len(messages))
	for _, m := range messages {
		var content any
		if m.Role == RoleAssistant {
			content = w.answered(m)
		} else {
			content = anthropicAsked(m, referred)
		}
		if content != nil {
			out = append(out, anthropicMessage{Role: m.Role, Content: content})
		}
	}
	return out
}

// answered is the content of an answer, nil for one that said nothing.
func (w anthropic) answered(m Message) any {
	if raw, ok := m.sentBack(w.origin); ok {
		return raw
	}
	text, calls := agentsapi.Message{Parts: m.Parts}.Text(), m.calls()
	if len(calls) == 0 {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return text
	}
	blocks := make([]any, 0, len(calls)+1)
	if strings.TrimSpace(text) != "" {
		blocks = append(blocks, anthropicBlock{Type: blockText, Text: text})
	}
	for _, c := range calls {
		blocks = append(blocks, anthropicToolUse{Type: blockToolUse, ID: c.ID, Name: c.Tool, Input: arguments(c.Args)})
	}
	return blocks
}

func anthropicPicture(f agentsapi.File) anthropicBlock {
	return anthropicBlock{Type: "image", Source: &anthropicSource{Type: "base64", MediaType: f.MIME, Data: base64.StdEncoding.EncodeToString(f.Data)}}
}

// anthropicAsked is the content of a message of the user: its text, or
// blocks, the results of calls first as the API wants them.
func anthropicAsked(m Message, referred map[string]bool) any {
	s := spreadOf(m)
	if len(s.pictures) == 0 && len(s.results) == 0 {
		if s.text == "" {
			return nil
		}
		return s.text
	}
	blocks := make([]anthropicBlock, 0, len(s.results)+len(s.pictures)+1)
	for _, r := range s.results {
		blocks = append(blocks, anthropicBlock{
			Type: "tool_result", ToolUseID: string(r.Call), Content: anthropicResult(r, m.Introduced[r.Call], referred), IsError: r.Status.Failed(),
		})
	}
	for _, f := range s.pictures {
		blocks = append(blocks, anthropicPicture(f))
	}
	if s.text != "" {
		blocks = append(blocks, anthropicBlock{Type: blockText, Text: s.text})
	}
	return blocks
}

// anthropicResult is the content of r: a reference to each tool it is the
// first to offer, which goes with no text, or its text and its pictures.
func anthropicResult(r agentsapi.Result, introduced []string, referred map[string]bool) any {
	var blocks []anthropicBlock
	for _, name := range introduced {
		if referred[name] {
			blocks = append(blocks, anthropicBlock{Type: "tool_reference", ToolName: name})
		}
	}
	if len(blocks) > 0 {
		return blocks
	}
	if len(r.Files) == 0 {
		return r.Text
	}
	if r.Text != "" {
		blocks = append(blocks, anthropicBlock{Type: blockText, Text: r.Text})
	}
	for _, f := range r.Files {
		blocks = append(blocks, anthropicPicture(f))
	}
	return blocks
}

type anthropicEvent struct {
	Type    string  `json:"type"`
	Index   int     `json:"index"`
	Content started `json:"content_block"`
	Message struct {
		Usage anthropicUsage `json:"usage"`
	} `json:"message"`
	Delta struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		Thinking    string `json:"thinking"`
		Signature   string `json:"signature"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage anthropicUsage `json:"usage"`
	Error said           `json:"error"`
}

// anthropicUsage counts what was used so far; a count an event does not
// have is as it was.
type anthropicUsage struct {
	Input      *int64 `json:"input_tokens"`
	CacheWrite *int64 `json:"cache_creation_input_tokens"`
	CacheRead  *int64 `json:"cache_read_input_tokens"`
	Output     *int64 `json:"output_tokens"`
	Details    struct {
		Thinking *int64 `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
}

func (u anthropicUsage) into(total *agentsapi.Usage) {
	for _, count := range []struct {
		from *int64
		to   *int64
	}{
		{u.Input, &total.Input},
		{u.CacheWrite, &total.CacheWrite},
		{u.CacheRead, &total.CacheRead},
		{u.Output, &total.Output},
		{u.Details.Thinking, &total.Reasoning},
	} {
		if count.from != nil {
			*count.to = *count.from
		}
	}
}

// anthropicPiece is a block of an answer: what it began with, and the part
// that shows it, nil for one that shows as nothing.
type anthropicPiece struct {
	start     started
	piece     *piece
	signature strings.Builder
}

// anthropicStops are why an answer ended, by the API's names. An answer
// that ended for another reason said all it had to.
var anthropicStops = map[string]agentsapi.StopReason{
	"tool_use":                      agentsapi.StopTools,
	"max_tokens":                    agentsapi.StopLength,
	"model_context_window_exceeded": agentsapi.StopLength,
	"refusal":                       agentsapi.StopDeclined,
}

func (w anthropic) read(stream io.Reader, a *answer) (*Sent, error) {
	blocks := map[int]*anthropicPiece{}
	reason := ""
	err := eachLine(stream, eventData, func(data []byte) error {
		var ev anthropicEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return err
		}
		switch ev.Type {
		case "message_start":
			ev.Message.Usage.into(&a.usage)
		case "content_block_start":
			blocks[ev.Index] = beginAnthropic(a, ev.Content)
		case "content_block_delta":
			if b := blocks[ev.Index]; b != nil {
				b.signature.WriteString(ev.Delta.Signature)
				if b.piece != nil {
					a.grow(b.piece, ev.Delta.Text+ev.Delta.Thinking+ev.Delta.PartialJSON)
				}
			}
		case "content_block_stop":
			if b := blocks[ev.Index]; b != nil && b.piece != nil {
				a.end(b.piece)
			}
		case "message_delta":
			ev.Usage.into(&a.usage)
			if ev.Delta.StopReason != "" {
				reason = ev.Delta.StopReason
			}
		case "message_stop":
			if reason == "" {
				return ErrTruncated
			}
			return errWhole
		case "error":
			return ev.Error.inStream()
		}
		return nil
	}, never)
	if err != nil {
		return nil, err
	}
	if reason == schemaFailed {
		return nil, said{kind: schemaFailed, message: "the tool calls of the answer did not match their schemas"}.inStream()
	}
	stop, abnormal := anthropicStops[reason]
	if !abnormal {
		stop = agentsapi.StopDone
	}
	a.stop = stop
	content := make([]map[string]any, 0, len(blocks))
	for _, i := range slices.Sorted(maps.Keys(blocks)) {
		if back := blocks[i].sentBack(); back != nil {
			content = append(content, back)
		}
	}
	if len(content) == 0 {
		return nil, nil
	}
	return newSent(w.origin, content)
}

func beginAnthropic(a *answer, start started) *anthropicPiece {
	b := &anthropicPiece{start: start}
	switch b.start.field("type") {
	case blockText:
		b.piece = a.begin(agentsapi.Text{})
		a.grow(b.piece, b.start.field(blockText))
	case blockThinking:
		b.piece = a.begin(agentsapi.Reasoning{})
		a.grow(b.piece, b.start.field(blockThinking))
	case blockToolUse:
		b.piece = a.begin(agentsapi.Call{ID: agentsapi.CallID(b.start.field("id")), Tool: b.start.field("name")})
	}
	return b
}

// sentBack is the whole block, as the model has to get it back, nil for one
// it would refuse: empty text, and thinking that was cut off before it was
// signed.
func (b *anthropicPiece) sentBack() map[string]any {
	whole := make(map[string]any, len(b.start)+1)
	for name, value := range b.start {
		whole[name] = value
	}
	switch b.start.field("type") {
	case blockText:
		if strings.TrimSpace(b.piece.text.String()) == "" {
			return nil
		}
		whole[blockText] = b.piece.text.String()
	case blockThinking:
		signature := b.start.field("signature") + b.signature.String()
		if signature == "" {
			return nil
		}
		whole[blockThinking], whole["signature"] = b.piece.text.String(), signature
	case blockToolUse:
		if b.piece.text.Len() > 0 || b.start["input"] == nil {
			whole["input"] = arguments(b.piece.text.String())
		}
	}
	return whole
}
