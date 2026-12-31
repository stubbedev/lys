package modeltest_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/desktop/config"
)

const served = "m"

func serve(t *testing.T, m *modeltest.Model) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(modeltest.Ollama(map[string]*modeltest.Model{served: m}))
	t.Cleanup(server.Close)
	return server
}

func open(t *testing.T, server *httptest.Server, id string) *model.HTTP {
	t.Helper()
	client, err := model.New(config.LauncherAIProvider{Type: config.ProviderOllama, BaseURL: server.URL}, id, model.Options{Transport: server.Client().Transport})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func status(err error) int {
	if refused, ok := errors.AsType[*model.Error](err); ok {
		return refused.Status
	}
	return 0
}

func says(text string) model.Request {
	return model.Request{Messages: []model.Message{{Role: model.RoleUser, Parts: agentsapi.Parts{agentsapi.Text{Text: text}}}}}
}

func TestAnOllamaServerTellsOfItsModelWhatTheModelTells(t *testing.T) {
	for name, tells := range map[string]model.Info{
		"nothing": {}, "its window": {Window: 4096}, "that it is blind": {Blind: true}, "both": {Window: 8192, Blind: true},
	} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.New()
			m.Tells = tells
			want := tells
			want.Price = &agentsapi.Price{}
			got, err := open(t, serve(t, m), served).Info(t.Context())
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("the client reads %+v, %v, want %+v at no price", got, err, tells)
			}
		})
	}
}

func TestAnOllamaServerRefusesToTellWhatOllamaCannot(t *testing.T) {
	for name, tells := range map[string]model.Info{
		"a bound of the answer": {MaxOutput: 1},
		"efforts":               {Efforts: []agentsapi.Effort{agentsapi.EffortHigh}},
		"a way of thinking":     {Thinking: model.ThinkingAdaptive},
		"a price":               {Price: &agentsapi.Price{Input: agentsapi.Dollar}},
	} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.New()
			m.Tells = tells
			if got, err := open(t, serve(t, m), served).Info(t.Context()); status(err) != http.StatusInternalServerError {
				t.Fatalf("the client reads %+v, %v", got, err)
			}
		})
	}
}

func TestAnOllamaServerAnswersFromTheScript(t *testing.T) {
	call := agentsapi.Call{Tool: "read", Args: `{"path":"a.txt"}`}
	last := modeltest.Say("One, two.")
	last.Usage = agentsapi.Usage{Input: 7, Output: 3}
	m := modeltest.New(modeltest.Use(call), last)
	client := open(t, serve(t, m), served)

	asked := says("read it")
	asked.Tools = []model.Tool{{Name: call.Tool, Description: "Reads a file."}}
	first, err := client.Stream(t.Context(), asked, model.Discard{})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Parts) != 1 || first.Stop != agentsapi.StopTools {
		t.Fatalf("the first answer is %+v", first)
	}
	if got, ok := first.Parts[0].(agentsapi.Call); !ok || got.Tool != call.Tool || got.Args != call.Args {
		t.Errorf("the first answer calls %+v, want %+v", first.Parts[0], call)
	}

	second, err := client.Stream(t.Context(), says("and then"), model.Discard{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (model.Reply{Parts: last.Parts, Stop: agentsapi.StopDone, Usage: last.Usage}); !reflect.DeepEqual(second, want) {
		t.Errorf("the second answer is %+v, want %+v", second, want)
	}

	heard := m.Requests()
	if len(heard) != 2 || !reflect.DeepEqual(heard[0].Tools, asked.Tools) || !reflect.DeepEqual(heard[0].Messages, asked.Messages) {
		t.Errorf("the model heard %+v", heard)
	}
	if _, err := client.Stream(t.Context(), says("once more"), model.Discard{}); status(err) != http.StatusBadRequest {
		t.Errorf("a request past the script: %v", err)
	}
}

func TestAnOllamaServerHasNoModelItWasNotGiven(t *testing.T) {
	client := open(t, serve(t, modeltest.New(modeltest.Say("ok"))), "other")
	if _, err := client.Stream(t.Context(), says("hello"), model.Discard{}); status(err) != http.StatusNotFound {
		t.Errorf("a chat with it: %v", err)
	}
}

func TestAnOllamaServerAnswersOnlyWhatOllamaIsAsked(t *testing.T) {
	server := serve(t, modeltest.New())
	for name, tc := range map[string]struct {
		method, path string
		want         int
	}{
		"a path that Ollama has not":     {http.MethodPost, "/api/nothing", http.StatusNotFound},
		"the root":                       {http.MethodGet, "/", http.StatusNotFound},
		"the chat, read":                 {http.MethodGet, model.OllamaChatPath, http.StatusMethodNotAllowed},
		"the loaded models, written":     {http.MethodPost, model.OllamaRunningPath, http.StatusMethodNotAllowed},
		"what it has of a model, read":   {http.MethodGet, model.OllamaShowPath, http.StatusMethodNotAllowed},
		"what it has of a model unnamed": {http.MethodPost, model.OllamaShowPath, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), tc.method, server.URL+tc.path, http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tc.want {
				t.Errorf("it answers %s", resp.Status)
			}
		})
	}
}
