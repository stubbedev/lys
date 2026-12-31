package model

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/urischeme"
)

const (
	functionType = "function"
	roleSystem   = "system"
	roleTool     = "tool"
	// resultPictures stands in the result of a call for its pictures, which
	// the formats that hold only text there get in a message after it.
	resultPictures = "(the pictures of this result are in the next message)"
)

// chat is OpenAI's Chat Completions, as OpenAI-compatible servers speak it.
type chat struct {
	model, origin string
	vendor        vendor
}

type chatFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type chatTool struct {
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type chatCalled struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatCall struct {
	ID       agentsapi.CallID `json:"id"`
	Type     string           `json:"type"`
	Function chatCalled       `json:"function"`
}

type chatPart struct {
	Type  string       `json:"type"`
	Text  string       `json:"text,omitempty"`
	Image *chatPicture `json:"image_url,omitempty"`
}

type chatPicture struct {
	URL string `json:"url"`
}

type chatMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content,omitempty"`
	ToolCalls  []chatCall       `json:"tool_calls,omitempty"`
	ToolCallID agentsapi.CallID `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
	// ReasoningContent goes back to the servers that sent it, even empty, and so
	// do the details, as which OpenRouter and Vercel send what is signed.
	ReasoningContent *string   `json:"reasoning_content,omitempty"`
	Reasoning        string    `json:"reasoning,omitempty"`
	Details          []started `json:"reasoning_details,omitempty"`
}

type chatStream struct {
	Usage bool `json:"include_usage"`
}

type chatRequest struct {
	Model    string           `json:"model"`
	Stream   bool             `json:"stream"`
	Options  chatStream       `json:"stream_options"`
	Messages []any            `json:"messages"`
	Tools    []chatTool       `json:"tools,omitempty"`
	Max      int              `json:"max_tokens,omitempty"`
	Effort   agentsapi.Effort `json:"reasoning_effort,omitempty"`
	// The rest is what single vendors ask for in place of the effort or with it.
	Reasoning      *chatReasoning `json:"reasoning,omitempty"`
	Thinking       *chatThinking  `json:"thinking,omitempty"`
	EnableThinking *bool          `json:"enable_thinking,omitempty"`
	Template       *chatTemplate  `json:"chat_template_args,omitempty"`
	// Split has what was thought come apart from the answer.
	Split bool `json:"reasoning_split,omitempty"`
	// ToolStream streams the arguments of calls as they are written.
	ToolStream bool `json:"tool_stream,omitempty"`
}

// chatTemplate is what the template of a model's prompts is filled with.
type chatTemplate struct {
	EnableThinking bool `json:"enable_thinking"`
}

type chatReasoning struct {
	Effort  agentsapi.Effort `json:"effort,omitempty"`
	Enabled *bool            `json:"enabled,omitempty"`
}

type chatThinking struct {
	Type string `json:"type"`
	// Clear drops the thoughts of earlier answers.
	Clear *bool `json:"clear_thinking,omitempty"`
}

func (chat) path() string { return "/chat/completions" }

func (chat) authorize(r *http.Request, _ []byte, key string) error { return bearer(r, key) }

func (chat) models(get getter) ([]string, error) { return dataIDs(openAIModels, get) }

func chatTools(tools []Tool) []chatTool {
	out := make([]chatTool, len(tools))
	for i, t := range tools {
		out[i] = chatTool{Type: functionType, Function: chatFunction{Name: t.Name, Description: t.Description, Parameters: t.Schema}}
	}
	return out
}

// chatContent is a message's content: none, its text, or parts for one with
// pictures.
func chatContent(text string, pictures []agentsapi.File) any {
	if len(pictures) == 0 {
		if text == "" {
			return nil
		}
		return text
	}
	parts := make([]chatPart, 0, len(pictures)+1)
	if text != "" {
		parts = append(parts, chatPart{Type: "text", Text: text})
	}
	for _, f := range pictures {
		parts = append(parts, chatPart{Type: "image_url", Image: &chatPicture{URL: urischeme.DataURL(f.MIME, f.Data)}})
	}
	return parts
}

// resultText is the text of r, for a format whose results hold only text.
func resultText(r agentsapi.Result) string {
	if len(r.Files) == 0 {
		return r.Text
	}
	if r.Text == "" {
		return resultPictures
	}
	return r.Text + "\n" + resultPictures
}

func chatCalls(calls []agentsapi.Call) []chatCall {
	out := make([]chatCall, len(calls))
	for i, c := range calls {
		out[i] = chatCall{ID: c.ID, Type: functionType, Function: chatCalled{Name: c.Tool, Arguments: string(arguments(c.Args))}}
	}
	return out
}

func (w chat) messages(req Request) []any {
	var out []any
	for _, text := range req.System {
		out = append(out, chatMessage{Role: roleSystem, Content: text})
	}
	names := callNames(req.Messages)
	for _, m := range req.Messages {
		if m.Role == RoleAssistant {
			if raw, ok := m.sentBack(w.origin); ok {
				out = append(out, raw)
			} else if text, calls := (agentsapi.Message{Parts: m.Parts}).Text(), m.calls(); text != "" || len(calls) > 0 {
				out = append(out, chatMessage{Role: string(m.Role), Content: chatContent(text, nil), ToolCalls: chatCalls(calls)})
			}
			continue
		}
		s := spreadOf(m)
		var pictures []agentsapi.File
		for _, r := range s.results {
			out = append(out, chatMessage{Role: roleTool, Content: resultText(r), ToolCallID: r.Call, Name: names[r.Call]})
			pictures = append(pictures, r.Files...)
		}
		if content := chatContent(s.text, append(pictures, s.pictures...)); content != nil {
			out = append(out, chatMessage{Role: string(m.Role), Content: content})
		}
	}
	return out
}

func (w chat) request(req Request) (any, error) {
	out := chatRequest{
		Model: w.model, Stream: true, Options: chatStream{Usage: true}, Messages: w.messages(req), Tools: chatTools(req.Tools),
		Max: req.MaxOutput, Effort: req.Effort,
	}
	if w.vendor.think != nil {
		w.vendor.think(&out, slices.ContainsFunc(req.Messages, func(m Message) bool { _, sent := m.sentBack(w.origin); return sent }))
	}
	return out, nil
}

// chatSaid is the content of a piece of an answer: text, or as Mistral writes
// it while a model thinks, chunks of what it thinks and says.
type chatSaid struct {
	text, thought, signature string
	// chunked is that the thought came in chunks, as which it goes back.
	chunked bool
}

// chatThought is a chunk of what Mistral's models think.
type chatThought struct {
	Type      string     `json:"type"`
	Thinking  []chatPart `json:"thinking"`
	Signature string     `json:"signature,omitempty"`
}

func (s *chatSaid) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &s.text) == nil {
		return nil
	}
	var chunks []struct {
		chatThought
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &chunks); err != nil {
		return err
	}
	for _, c := range chunks {
		s.text += c.Text
		s.signature += c.Signature
		s.chunked = s.chunked || c.Type == blockThinking
		for _, thought := range c.Thinking {
			s.thought += thought.Text
		}
	}
	return nil
}

type chatEvent struct {
	Choices []struct {
		Delta struct {
			Content chatSaid `json:"content"`
			// The servers that send what the model thought name it so, or so.
			ReasoningContent *string   `json:"reasoning_content"`
			Reasoning        string    `json:"reasoning"`
			Details          []started `json:"reasoning_details"`
			Refusal          string    `json:"refusal"`
			ToolCalls        []struct {
				Index    int              `json:"index"`
				ID       agentsapi.CallID `json:"id"`
				Function chatCalled       `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		Prompt        int64 `json:"prompt_tokens"`
		Completion    int64 `json:"completion_tokens"`
		PromptDetails struct {
			Cached  int64 `json:"cached_tokens"`
			Written int64 `json:"cache_write_tokens"`
		} `json:"prompt_tokens_details"`
		CompletionDetails struct {
			Reasoning int64 `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
	Error *said `json:"error"`
}

// chatStops are the reasons an answer is not whole.
var chatStops = map[string]agentsapi.StopReason{
	"length":         agentsapi.StopLength,
	"content_filter": agentsapi.StopDeclined,
}

// openAIUsage is usage as OpenAI counts it, where what the cache held is
// part of the input.
func openAIUsage(input, cached, written, output, reasoning int64) agentsapi.Usage {
	return agentsapi.Usage{Input: max(0, input-cached-written), CacheRead: cached, CacheWrite: written, Output: output, Reasoning: reasoning}
}

// chatAnswer is an answer in the deltas of one choice.
type chatAnswer struct {
	*answer
	text, thought *piece
	// calls are the calls by the index the server gives them; one that
	// numbers none gives each an id of its own.
	calls    map[int]*piece
	finish   string
	declined bool
	// contentNamed is that the thought came as "reasoning_content", and chunked
	// that it came within the content.
	contentNamed, chunked bool
	signature             strings.Builder
	details               []*chatDetail
}

func (w chat) read(stream io.Reader, a *answer) (*Sent, error) {
	c := &chatAnswer{answer: a, calls: map[int]*piece{}}
	err := eachLine(stream, eventData, func(data []byte) error {
		if string(data) == streamDone {
			return errWhole
		}
		var ev chatEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return err
		}
		if ev.Error != nil {
			return ev.Error.inStream()
		}
		if u := ev.Usage; u != nil {
			a.usage = openAIUsage(u.Prompt, u.PromptDetails.Cached, u.PromptDetails.Written, u.Completion, u.CompletionDetails.Reasoning)
		}
		c.take(ev)
		return nil
	}, func() bool { return c.finish != "" })
	if err != nil {
		return nil, err
	}
	for _, p := range a.parts {
		a.end(p)
	}
	stop, abnormal := chatStops[c.finish]
	switch {
	case abnormal:
	case c.declined:
		stop = agentsapi.StopDeclined
	case a.hasCalls():
		stop = agentsapi.StopTools
	default:
		stop = agentsapi.StopDone
	}
	a.stop = stop
	if abnormal {
		return nil, nil
	}
	return w.sent(c)
}

// sent is the answer as it goes back when the server is to see what was thought,
// nil when it is not.
func (w chat) sent(c *chatAnswer) (*Sent, error) {
	m := Message{Role: RoleAssistant}
	var thought string
	for _, p := range c.parts {
		if r, ok := p.part.(agentsapi.Reasoning); ok {
			thought = r.Text
			continue
		}
		m.Parts = append(m.Parts, p.part)
	}
	text := agentsapi.Message{Parts: m.Parts}.Text()
	back := chatMessage{Role: string(RoleAssistant), Content: chatContent(text, nil), ToolCalls: chatCalls(m.calls())}
	switch {
	case c.contentNamed:
		back.ReasoningContent = &thought
	case len(c.details) > 0:
		for _, d := range c.details {
			detail, err := d.sentBack()
			if err != nil {
				return nil, err
			}
			back.Details = append(back.Details, detail)
		}
	case c.chunked:
		chunks := []any{chatThought{Type: blockThinking, Thinking: []chatPart{{Type: blockText, Text: thought}}, Signature: c.signature.String()}}
		if text != "" {
			chunks = append(chunks, chatPart{Type: blockText, Text: text})
		}
		back.Content = chunks
	case thought != "" && w.vendor.takesReasoning:
		back.Reasoning = thought
	default:
		return nil, nil
	}
	return newSent(w.origin, back)
}

// chatDetail is a piece of what was thought: what it began with, and the field
// of it that grows, "" for none.
type chatDetail struct {
	whole started
	grows string
	text  strings.Builder
}

// addDetail adds a piece of what was thought, which goes on the one before it
// when that is of the same kind and place.
func (c *chatAnswer) addDetail(d started) {
	grows := ""
	for _, name := range []string{"text", "summary"} {
		if d[name] != nil {
			grows = name
		}
	}
	if last := len(c.details) - 1; last >= 0 && grows != "" && c.details[last].goesOn(d, grows) {
		have := c.details[last]
		have.text.WriteString(d.field(grows))
		for key, value := range d {
			if string(value) != "null" {
				have.whole[key] = value
			}
		}
		return
	}
	added := &chatDetail{whole: d, grows: grows}
	added.text.WriteString(d.field(grows))
	c.details = append(c.details, added)
}

func (d *chatDetail) goesOn(next started, grows string) bool {
	return d.grows == grows && d.whole.field("type") == next.field("type") && string(d.whole["index"]) == string(next["index"])
}

// sentBack is the piece with all that it grew to.
func (d *chatDetail) sentBack() (started, error) {
	if d.grows == "" {
		return d.whole, nil
	}
	text, err := json.Marshal(d.text.String())
	d.whole[d.grows] = text
	return d.whole, err
}

func (c *chatAnswer) take(ev chatEvent) {
	for _, choice := range ev.Choices {
		d := choice.Delta
		thought := d.Reasoning + d.Content.thought
		if d.ReasoningContent != nil {
			c.contentNamed, thought = true, *d.ReasoningContent
		}
		c.chunked = c.chunked || d.Content.chunked
		c.signature.WriteString(d.Content.signature)
		for _, detail := range d.Details {
			c.addDetail(detail)
		}
		if thought != "" {
			if c.thought == nil {
				c.thought = c.begin(agentsapi.Reasoning{})
			}
			c.grow(c.thought, thought)
		}
		text := d.Content.text + d.Refusal
		if c.thought != nil && (text != "" || len(d.ToolCalls) > 0) {
			c.end(c.thought)
		}
		if text != "" {
			if c.text == nil {
				c.text = c.begin(agentsapi.Text{})
			}
			c.grow(c.text, text)
		}
		c.declined = c.declined || d.Refusal != ""
		for _, tc := range d.ToolCalls {
			c.call(tc.Index, tc.ID, tc.Function)
		}
		if choice.FinishReason != "" {
			c.finish = choice.FinishReason
		}
	}
}

func (c *chatAnswer) call(index int, id agentsapi.CallID, f chatCalled) {
	p := c.calls[index]
	if p != nil && id != "" {
		if have, _ := p.call(); have.ID != "" && have.ID != id {
			p = nil
		}
	}
	if p == nil {
		p = c.begin(agentsapi.Call{ID: id, Tool: f.Name})
		c.calls[index] = p
	} else if have, _ := p.call(); have.Tool == "" && f.Name != "" {
		have.Tool = f.Name
		p.part = have
		c.sink.Set(p.index, have)
	}
	c.grow(p, f.Arguments)
}
