// Package modeltest is a model that answers from a script, for the tests of
// what asks one: as a model.Client, and as a server that speaks Ollama's
// protocol, for a test of whole programs.
package modeltest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
)

// Answer is one answer of the script.
type Answer struct {
	Parts agentsapi.Parts
	// Stop is why it ends, "" for the calls it has, or for being done.
	Stop  agentsapi.StopReason
	Usage agentsapi.Usage
	// Err ends it in place of a reply, after its parts were told.
	Err error
	// Hold keeps it from ending until it is closed or the request is taken
	// back; Told is closed once its parts were told.
	Hold <-chan struct{}
	Told chan<- struct{}
	// Panic makes the client fault.
	Panic bool
}

// Say is an answer of text.
func Say(text string) Answer { return Answer{Parts: agentsapi.Parts{agentsapi.Text{Text: text}}} }

// Use is an answer that calls tools.
func Use(calls ...agentsapi.Call) Answer {
	parts := make(agentsapi.Parts, len(calls))
	for i, c := range calls {
		parts[i] = c
	}
	return Answer{Parts: parts}
}

func (a Answer) stop() agentsapi.StopReason {
	if a.Stop != "" {
		return a.Stop
	}
	if slices.ContainsFunc(a.Parts, func(p agentsapi.Part) bool { _, ok := p.(agentsapi.Call); return ok }) {
		return agentsapi.StopTools
	}
	return agentsapi.StopDone
}

// Model answers from a script.
type Model struct {
	// Tells is what it says of itself.
	Tells model.Info

	mu       sync.Mutex
	next     func(n int, req model.Request) Answer
	requests []model.Request
}

var _ model.Client = (*Model)(nil)

// New answers with answers in order; a request past the last is an error.
func New(answers ...Answer) *Model {
	return Func(func(n int, _ model.Request) Answer {
		if n >= len(answers) {
			return Answer{Err: fmt.Errorf("request %d is past the script's %d answers", n+1, len(answers))}
		}
		return answers[n]
	})
}

// Func answers request n, from 0, with what next makes of it.
func Func(next func(n int, req model.Request) Answer) *Model { return &Model{next: next} }

// Requests are the requests made so far.
func (m *Model) Requests() []model.Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

// Info implements model.Client.
func (m *Model) Info(context.Context) (model.Info, error) { return m.Tells, nil }

func (m *Model) take(req model.Request) Answer {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.requests)
	m.requests = append(m.requests, req)
	return m.next(n, req)
}

// Stream implements model.Client. Text comes in two pieces.
func (m *Model) Stream(ctx context.Context, req model.Request, sink model.Sink) (model.Reply, error) {
	a := m.take(req)
	if a.Panic {
		panic("the script says to")
	}
	for i, p := range a.Parts {
		if t, ok := p.(agentsapi.Text); ok {
			half := len(t.Text) / 2
			sink.Set(i, agentsapi.Text{})
			sink.Grow(i, t.Text[:half])
			sink.Grow(i, t.Text[half:])
		}
		sink.Set(i, p)
	}
	if a.Told != nil {
		close(a.Told)
	}
	if a.Hold != nil {
		select {
		case <-ctx.Done():
			return model.Reply{}, ctx.Err()
		case <-a.Hold:
		}
	}
	if a.Err != nil {
		return model.Reply{}, a.Err
	}
	content, err := json.Marshal(a.Parts)
	if err != nil {
		return model.Reply{}, err
	}
	return model.Reply{Parts: a.Parts, Stop: a.stop(), Usage: a.Usage, Sent: &model.Sent{Origin: "script", Content: content}}, nil
}

// Ollama serves the scripts of models, by their names, as an Ollama server
// would. What their requests hold is the text of the messages and the tools.
func Ollama(models map[string]*Model) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var asked struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Function model.Tool `json:"function"`
			} `json:"tools"`
		}
		body, err := io.ReadAll(r.Body)
		if err == nil {
			err = json.Unmarshal(body, &asked)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		m, ok := models[asked.Model]
		if !ok {
			http.Error(w, "no model "+asked.Model, http.StatusNotFound)
			return
		}
		var req model.Request
		for _, t := range asked.Tools {
			req.Tools = append(req.Tools, t.Function)
		}
		for _, said := range asked.Messages {
			req.Messages = append(req.Messages, model.Message{Role: model.Role(said.Role), Parts: agentsapi.Parts{agentsapi.Text{Text: said.Content}}})
		}
		a := m.take(req)
		if a.Err != nil {
			http.Error(w, a.Err.Error(), http.StatusBadRequest)
			return
		}
		type called struct {
			Function map[string]any `json:"function"`
		}
		lines := json.NewEncoder(w)
		for _, p := range a.Parts {
			message := map[string]any{}
			switch p := p.(type) {
			case agentsapi.Text:
				message["content"] = p.Text
			case agentsapi.Reasoning:
				message["thinking"] = p.Text
			case agentsapi.Call:
				message["tool_calls"] = []called{{Function: map[string]any{"name": p.Tool, "arguments": json.RawMessage(p.Args)}}}
			}
			_ = lines.Encode(map[string]any{"message": message})
		}
		_ = http.NewResponseController(w).Flush()
		if a.Told != nil {
			close(a.Told)
		}
		if a.Hold != nil {
			select {
			case <-r.Context().Done():
				return
			case <-a.Hold:
			}
		}
		_ = lines.Encode(map[string]any{"done": true, "done_reason": "stop", "prompt_eval_count": a.Usage.Input, "eval_count": a.Usage.Output})
	})
}
