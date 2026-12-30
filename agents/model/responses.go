package model

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/urischeme"
)

const (
	itemMessage   = "message"
	itemReasoning = "reasoning"
	itemCall      = "function_call"
	itemResult    = "function_call_output"

	encryptedReasoning = "reasoning.encrypted_content"
)

// responses is OpenAI's Responses API, asked to keep nothing: what a model
// thought comes sealed and goes back with the answer it belongs to.
type responses struct{ model, origin string }

type responsesTool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
	Strict      bool           `json:"strict"`
}

type responsesContent struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	Image string `json:"image_url,omitempty"`
}

type responsesItem struct {
	Type      string           `json:"type"`
	Role      Role             `json:"role,omitempty"`
	Content   any              `json:"content,omitempty"`
	CallID    agentsapi.CallID `json:"call_id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Arguments string           `json:"arguments,omitempty"`
	Output    *string          `json:"output,omitempty"`
}

type responsesReasoning struct {
	Effort  agentsapi.Effort `json:"effort,omitempty"`
	Summary string           `json:"summary"`
}

type responsesRequest struct {
	Model        string              `json:"model"`
	Stream       bool                `json:"stream"`
	Store        bool                `json:"store"`
	Instructions string              `json:"instructions,omitempty"`
	Input        []any               `json:"input"`
	Tools        []responsesTool     `json:"tools,omitempty"`
	Include      []string            `json:"include,omitempty"`
	Reasoning    *responsesReasoning `json:"reasoning,omitempty"`
	Max          int                 `json:"max_output_tokens,omitempty"`
	CacheKey     string              `json:"prompt_cache_key,omitempty"`
}

func (responses) path() string { return "/responses" }

func (responses) authorize(r *http.Request, _ []byte, key string) error { return bearer(r, key) }

func (responses) models(get getter) ([]string, error) { return dataIDs(openAIModels, get) }

// thoughtless are the families that do not reason and refuse to be asked
// how.
var thoughtless = []string{"gpt-3", "gpt-4", "chatgpt-"}

func (w responses) reasons() bool {
	return !slices.ContainsFunc(thoughtless, func(family string) bool { return strings.HasPrefix(w.model, family) })
}

func (w responses) request(req Request) (any, error) {
	out := responsesRequest{
		Model: w.model, Stream: true, Instructions: strings.Join(req.System, "\n\n"), Input: w.input(req.Messages), Max: req.MaxOutput,
	}
	for _, t := range req.Tools {
		out.Tools = append(out.Tools, responsesTool{Type: functionType, Name: t.Name, Description: t.Description, Parameters: t.Schema})
	}
	if w.reasons() {
		out.Include = []string{encryptedReasoning}
		out.Reasoning = &responsesReasoning{Effort: req.Effort, Summary: "auto"}
	}
	if req.Session != "" {
		out.CacheKey = sessionKey(req.Session)
	}
	return out, nil
}

func (w responses) input(messages []Message) []any {
	out := []any{}
	for _, m := range messages {
		if m.Role == RoleAssistant {
			out = append(out, w.answered(m)...)
			continue
		}
		s := spreadOf(m)
		var pictures []agentsapi.File
		for _, r := range s.results {
			text := resultText(r)
			out = append(out, responsesItem{Type: itemResult, CallID: r.Call, Output: &text})
			pictures = append(pictures, r.Files...)
		}
		var content []responsesContent
		if s.text != "" {
			content = append(content, responsesContent{Type: "input_text", Text: s.text})
		}
		for _, f := range append(pictures, s.pictures...) {
			content = append(content, responsesContent{Type: "input_image", Image: urischeme.DataURL(f.MIME, f.Data)})
		}
		if len(content) > 0 {
			out = append(out, responsesItem{Type: itemMessage, Role: m.Role, Content: content})
		}
	}
	return out
}

func (w responses) answered(m Message) []any {
	var out []any
	if raw, ok := m.sentBack(w.origin); ok {
		if items, err := elements(raw); err == nil {
			return items
		}
	}
	if text := (agentsapi.Message{Parts: m.Parts}).Text(); text != "" {
		out = append(out, responsesItem{Type: itemMessage, Role: m.Role, Content: text})
	}
	for _, c := range m.calls() {
		out = append(out, responsesItem{Type: itemCall, CallID: c.ID, Name: c.Tool, Arguments: string(arguments(c.Args))})
	}
	return out
}

type responsesEvent struct {
	Type  string          `json:"type"`
	Index int             `json:"output_index"`
	Part  int             `json:"summary_index"`
	Delta string          `json:"delta"`
	Item  json.RawMessage `json:"item"`
	// Code and Message are those of an error event.
	Code     string `json:"code"`
	Message  string `json:"message"`
	Response struct {
		Error      *said `json:"error"`
		Incomplete struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Usage *struct {
			Input        int64 `json:"input_tokens"`
			Output       int64 `json:"output_tokens"`
			InputDetails struct {
				Cached  int64 `json:"cached_tokens"`
				Written int64 `json:"cache_write_tokens"`
			} `json:"input_tokens_details"`
			OutputDetails struct {
				Reasoning int64 `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	} `json:"response"`
}

func (w responses) read(stream io.Reader, a *answer) (*Sent, error) {
	pieces, items := map[int]*piece{}, map[int]json.RawMessage{}
	declined := false
	err := eachLine(stream, eventData, func(data []byte) error {
		var ev responsesEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return err
		}
		if u := ev.Response.Usage; u != nil {
			a.usage = openAIUsage(u.Input, u.InputDetails.Cached, u.InputDetails.Written, u.Output, u.OutputDetails.Reasoning)
		}
		switch ev.Type {
		case "response.output_item.added":
			p, err := beginItem(a, ev.Item)
			if err != nil {
				return err
			}
			pieces[ev.Index] = p
		case "response.reasoning_summary_part.added":
			if p := pieces[ev.Index]; p != nil && ev.Part > 0 {
				a.grow(p, "\n\n")
			}
		case "response.output_text.delta", "response.refusal.delta", "response.reasoning_summary_text.delta", "response.function_call_arguments.delta":
			declined = declined || ev.Type == "response.refusal.delta"
			if p := pieces[ev.Index]; p != nil {
				a.grow(p, ev.Delta)
			}
		case "response.output_item.done":
			items[ev.Index] = ev.Item
			if p := pieces[ev.Index]; p != nil {
				a.end(p)
			}
		case "response.completed":
			return errWhole
		case "response.incomplete":
			a.stop = agentsapi.StopLength
			if ev.Response.Incomplete.Reason == "content_filter" {
				a.stop = agentsapi.StopDeclined
			}
			return errWhole
		case "response.failed":
			if ev.Response.Error != nil {
				return ev.Response.Error.inStream()
			}
			return said{message: "the answer failed"}.inStream()
		case "error":
			return said{kind: ev.Code, message: ev.Message}.inStream()
		}
		return nil
	}, never)
	if err != nil {
		return nil, err
	}
	if a.stop != "" {
		for _, p := range a.parts {
			a.end(p)
		}
		return nil, nil
	}
	switch {
	case declined:
		a.stop = agentsapi.StopDeclined
	case a.hasCalls():
		a.stop = agentsapi.StopTools
	default:
		a.stop = agentsapi.StopDone
	}
	if len(items) == 0 {
		return nil, nil
	}
	whole := make([]json.RawMessage, 0, len(items))
	for _, i := range slices.Sorted(maps.Keys(items)) {
		whole = append(whole, items[i])
	}
	return newSent(w.origin, whole)
}

func beginItem(a *answer, data json.RawMessage) (*piece, error) {
	var item responsesItem
	if err := json.Unmarshal(data, &item); err != nil {
		return nil, err
	}
	switch item.Type {
	case itemMessage:
		return a.begin(agentsapi.Text{}), nil
	case itemReasoning:
		return a.begin(agentsapi.Reasoning{}), nil
	case itemCall:
		return a.begin(agentsapi.Call{ID: item.CallID, Tool: item.Name}), nil
	}
	return nil, nil
}
