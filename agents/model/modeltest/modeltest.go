// Package modeltest is a model that answers from a script, for the tests of
// what asks one: as a model.Client, and as a server that speaks Ollama's
// protocol, for a test of whole programs.
package modeltest

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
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
// would: the chat, the models it has loaded, which are all of them, and what it
// has of one. Of what a model tells, Ollama says the window and whether it
// reads pictures, and the server refuses to tell of one that tells more. What
// the requests of a chat hold is the text of the messages and the tools.
func Ollama(models map[string]*Model) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" "+model.OllamaRunningPath, func(w http.ResponseWriter, _ *http.Request) {
		running := model.OllamaRunning{Models: make([]model.OllamaLoaded, 0, len(models))}
		for _, name := range slices.Sorted(maps.Keys(models)) {
			running.Models = append(running.Models, model.OllamaLoaded{Name: name, Window: models[name].Tells.Window})
		}
		_ = json.NewEncoder(w).Encode(running)
	})
	mux.HandleFunc(http.MethodPost+" "+model.OllamaShowPath, asking(models, func(asked model.OllamaShow) string { return asked.Model }, show))
	mux.HandleFunc(http.MethodPost+" "+model.OllamaChatPath, asking(models, func(asked chatAsked) string { return asked.Model }, chat))
	return mux
}

// asking answers a request that names one of models, once it is read and the
// model found.
func asking[T any](models map[string]*Model, name func(T) string, answer func(http.ResponseWriter, *http.Request, *Model, T)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var asked T
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		m, ok := models[name(asked)]
		if !ok {
			http.Error(w, "no model "+name(asked), http.StatusNotFound)
			return
		}
		answer(w, r, m, asked)
	}
}

func show(w http.ResponseWriter, _ *http.Request, m *Model, _ model.OllamaShow) {
	if said := (model.Info{Window: m.Tells.Window, Blind: m.Tells.Blind}); !reflect.DeepEqual(said, m.Tells) {
		http.Error(w, "the model tells more than Ollama says of one, which is its window and whether it reads pictures", http.StatusInternalServerError)
		return
	}
	can := []string{"completion"}
	if !m.Tells.Blind {
		can = append(can, config.CapabilityVision)
	}
	_ = json.NewEncoder(w).Encode(model.OllamaShown{Can: can})
}

type chatAsked struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Function model.Tool `json:"function"`
	} `json:"tools"`
}

func chat(w http.ResponseWriter, r *http.Request, m *Model, asked chatAsked) {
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
}
