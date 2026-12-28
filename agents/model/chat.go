package model

import (
	"encoding/base64"
	"encoding/json"
	"io"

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
type chat struct{ model, origin string }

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
	// Reasoning goes back to the servers that sent it, even empty.
	Reasoning *string `json:"reasoning_content,omitempty"`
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
}

func (chat) path() string { return "/chat/completions" }

func (chat) headers(key string) map[string]string { return bearer(key) }

func chatTools(tools []Tool) []chatTool {
	out := make([]chatTool, len(tools))
	for i, t := range tools {
		out[i] = chatTool{Type: functionType, Function: chatFunction{Name: t.Name, Description: t.Description, Parameters: t.Schema}}
	}
	return out
}

func dataURL(f agentsapi.File) string {
	return urischeme.Data + f.MIME + ";base64," + base64.StdEncoding.EncodeToString(f.Data)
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
		parts = append(parts, chatPart{Type: "image_url", Image: &chatPicture{URL: dataURL(f)}})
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
	return chatRequest{
		Model: w.model, Stream: true, Options: chatStream{Usage: true}, Messages: w.messages(req), Tools: chatTools(req.Tools),
		Max: req.MaxOutput, Effort: req.Effort,
	}, nil
}

type chatEvent struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
			// The servers that send what the model thought name it so, or so.
			ReasoningContent *string `json:"reasoning_content"`
			Reasoning        string  `json:"reasoning"`
			Refusal          string  `json:"refusal"`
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
	replayed bool
	declined bool
}

func (w chat) read(stream io.Reader, a *answer) (*Sent, error) {
	c := &chatAnswer{answer: a, calls: map[int]*piece{}}
	err := eachLine(stream, eventData, func(data []byte) error {
		if string(data) == "[DONE]" {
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
	if !c.replayed || abnormal {
		return nil, nil
	}
	m := Message{Role: RoleAssistant}
	var thought string
	for _, p := range a.parts {
		if r, ok := p.part.(agentsapi.Reasoning); ok {
			thought = r.Text
			continue
		}
		m.Parts = append(m.Parts, p.part)
	}
	return newSent(w.origin, chatMessage{
		Role: string(RoleAssistant), Content: chatContent(agentsapi.Message{Parts: m.Parts}.Text(), nil), ToolCalls: chatCalls(m.calls()), Reasoning: &thought,
	})
}

func (c *chatAnswer) take(ev chatEvent) {
	for _, choice := range ev.Choices {
		d := choice.Delta
		thought := d.Reasoning
		if d.ReasoningContent != nil {
			c.replayed, thought = true, *d.ReasoningContent
		}
		if thought != "" {
			if c.thought == nil {
				c.thought = c.begin(agentsapi.Reasoning{})
			}
			c.grow(c.thought, thought)
		}
		text := d.Content + d.Refusal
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
