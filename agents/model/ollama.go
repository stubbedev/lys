package model

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// ollama is Ollama's own chat API.
type ollama struct {
	model, origin string
	// window is the context the config says to run the model with, 0 for the
	// server's default.
	window int
}

type ollamaCalled struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ollamaCall struct {
	ID       agentsapi.CallID `json:"id,omitempty"`
	Function ollamaCalled     `json:"function"`
}

type ollamaMessage struct {
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	Thinking  string       `json:"thinking,omitempty"`
	ToolCalls []ollamaCall `json:"tool_calls,omitempty"`
	ToolName  string       `json:"tool_name,omitempty"`
	Images    [][]byte     `json:"images,omitempty"`
}

type ollamaOptions struct {
	Window int `json:"num_ctx,omitempty"`
	Max    int `json:"num_predict,omitempty"`
}

type ollamaRequest struct {
	Model    string         `json:"model"`
	Stream   bool           `json:"stream"`
	Messages []any          `json:"messages"`
	Tools    []chatTool     `json:"tools,omitempty"`
	Think    any            `json:"think,omitempty"`
	Options  *ollamaOptions `json:"options,omitempty"`
}

// The paths of Ollama's own API, under the provider's base URL.
const (
	OllamaChatPath    = "/api/chat"
	OllamaRunningPath = "/api/ps"
	OllamaShowPath    = "/api/show"
)

// OllamaRunning is what Ollama answers at OllamaRunningPath: the models it has
// loaded.
type OllamaRunning struct {
	Models []OllamaLoaded `json:"models"`
}

// OllamaLoaded is a model that Ollama has loaded, with the window it runs with.
type OllamaLoaded struct {
	Name   string `json:"name"`
	Window int    `json:"context_length"`
}

// OllamaShow asks Ollama at OllamaShowPath what it has of a model.
type OllamaShow struct {
	Model string `json:"model"`
}

// OllamaShown is what Ollama answers to OllamaShow.
type OllamaShown struct {
	// Parameters are those of the model's file, a name and a value to the line.
	Parameters string `json:"parameters"`
	// Can are the model's capabilities, none from a server too old to say.
	Can []string `json:"capabilities"`
}

func (ollama) path() string { return OllamaChatPath }

func (ollama) authorize(*http.Request, []byte, string) error { return nil }

func (ollama) models(get getter) ([]string, error) {
	body, err := get("/api/tags")
	if err != nil {
		return nil, err
	}
	var listed struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}
	out := make([]string, len(listed.Models))
	for i, m := range listed.Models {
		out[i] = m.Name
	}
	return out, nil
}

func imagesOf(files []agentsapi.File) [][]byte {
	out := make([][]byte, len(files))
	for i, f := range files {
		out[i] = f.Data
	}
	return out
}

func (w ollama) messages(req Request) []any {
	var out []any
	for _, text := range req.System {
		out = append(out, ollamaMessage{Role: roleSystem, Content: text})
	}
	names := callNames(req.Messages)
	for _, m := range req.Messages {
		if m.Role == RoleAssistant {
			if raw, ok := m.sentBack(w.origin); ok {
				out = append(out, raw)
			} else if back := ollamaAnswer(m.Parts); back.Content != "" || len(back.ToolCalls) > 0 {
				back.Thinking = ""
				out = append(out, back)
			}
			continue
		}
		s := spreadOf(m)
		for _, r := range s.results {
			out = append(out, ollamaMessage{Role: roleTool, Content: r.Text, ToolName: names[r.Call], Images: imagesOf(r.Files)})
		}
		if s.text != "" || len(s.pictures) > 0 {
			out = append(out, ollamaMessage{Role: string(m.Role), Content: s.text, Images: imagesOf(s.pictures)})
		}
	}
	return out
}

func ollamaAnswer(parts agentsapi.Parts) ollamaMessage {
	m := ollamaMessage{Role: string(RoleAssistant), Content: agentsapi.Message{Parts: parts}.Text()}
	for _, p := range parts {
		switch p := p.(type) {
		case agentsapi.Reasoning:
			m.Thinking += p.Text
		case agentsapi.Call:
			m.ToolCalls = append(m.ToolCalls, ollamaCall{Function: ollamaCalled{Name: p.Tool, Arguments: arguments(p.Args)}})
		}
	}
	return m
}

func (w ollama) request(req Request) (any, error) {
	out := ollamaRequest{Model: w.model, Stream: true, Messages: w.messages(req), Tools: chatTools(req.Tools)}
	switch req.Effort {
	case agentsapi.EffortDefault:
	case agentsapi.EffortNone:
		out.Think = false
	default:
		out.Think = req.Effort
	}
	if w.window > 0 || req.MaxOutput > 0 {
		out.Options = &ollamaOptions{Window: w.window, Max: req.MaxOutput}
	}
	return out, nil
}

type ollamaEvent struct {
	Message    ollamaMessage `json:"message"`
	Done       bool          `json:"done"`
	DoneReason string        `json:"done_reason"`
	Input      int64         `json:"prompt_eval_count"`
	Output     int64         `json:"eval_count"`
	Error      *said         `json:"error"`
}

func (w ollama) read(stream io.Reader, a *answer) (*Sent, error) {
	var text, thought *piece
	reason := ""
	err := eachLine(stream, wholeLine, func(data []byte) error {
		var ev ollamaEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return err
		}
		if ev.Error != nil {
			return ev.Error.inStream()
		}
		if ev.Message.Thinking != "" {
			if thought == nil {
				thought = a.begin(agentsapi.Reasoning{})
			}
			a.grow(thought, ev.Message.Thinking)
		}
		if thought != nil && (ev.Message.Content != "" || len(ev.Message.ToolCalls) > 0) {
			a.end(thought)
		}
		if ev.Message.Content != "" {
			if text == nil {
				text = a.begin(agentsapi.Text{})
			}
			a.grow(text, ev.Message.Content)
		}
		for _, c := range ev.Message.ToolCalls {
			if c.Function.Name != "" {
				a.grow(a.begin(agentsapi.Call{ID: c.ID, Tool: c.Function.Name}), ollamaArguments(c.Function.Arguments))
			}
		}
		if ev.Done {
			reason = ev.DoneReason
			a.usage = agentsapi.Usage{Input: ev.Input, Output: ev.Output}
			return errWhole
		}
		return nil
	}, never)
	if err != nil {
		return nil, err
	}
	var parts agentsapi.Parts
	for _, p := range a.parts {
		a.end(p)
		parts = append(parts, p.part)
	}
	switch {
	case reason == "length":
		a.stop = agentsapi.StopLength
		return nil, nil
	case a.hasCalls():
		a.stop = agentsapi.StopTools
	default:
		a.stop = agentsapi.StopDone
	}
	if thought == nil {
		return nil, nil
	}
	return newSent(w.origin, ollamaAnswer(parts))
}

// ollamaArguments is the arguments of a call, which some models write as a
// string that holds the object.
func ollamaArguments(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return string(trimmed)
	}
	var s string
	if json.Unmarshal(trimmed, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}
