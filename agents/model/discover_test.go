package model

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
)

func TestAServerTellsOfItsModels(t *testing.T) {
	const listed = `{"data":[{"id":"a"},{"id":"b"},{"id":"c"}]}`
	free := &agentsapi.Price{}
	for name, tc := range map[string]struct {
		cfg     config.LauncherAIProvider
		answers map[string]string
		want    []Offered
	}{
		"LM Studio": {config.LauncherAIProvider{Type: config.ProviderLMStudio}, map[string]string{
			"GET http://127.0.0.1:1234/v1/models ": listed,
			"GET http://127.0.0.1:1234/api/v1/models ": `{"models":[{"key":"a","max_context_length":9000,"loaded_instances":[{"config":{"context_length":4096}}],"capabilities":{"vision":true}},` +
				`{"key":"b","max_context_length":9000,"capabilities":{"vision":false}}]}`,
		}, []Offered{{"a", Info{Window: 4096, Price: free}}, {"b", Info{Window: 9000, Blind: true, Price: free}}, {"c", Info{Price: free}}}},
		"an old LM Studio": {config.LauncherAIProvider{Type: config.ProviderLMStudio}, map[string]string{
			"GET http://127.0.0.1:1234/v1/models ": listed,
		}, []Offered{{"a", Info{Price: free}}, {"b", Info{Price: free}}, {"c", Info{Price: free}}}},
		"llama.cpp": {config.LauncherAIProvider{Type: config.ProviderLlamaCpp, Models: []config.LauncherAIModel{{ID: "b", ContextLimit: 5}}}, map[string]string{
			"GET http://127.0.0.1:8080/v1/models ": `{"data":[{"id":"a","meta":{"n_ctx":2048,"n_ctx_train":9000}},{"id":"b","meta":{"n_ctx_train":9000}}]}`,
		}, []Offered{{"a", Info{Window: 2048, Price: free}}, {"b", Info{Window: 5, Price: free}}}},
		"LiteLLM": {config.LauncherAIProvider{Type: config.ProviderLiteLLM}, map[string]string{
			"GET http://127.0.0.1:4000/v1/models ":  listed,
			"GET http://127.0.0.1:4000/model/info ": `{"data":[{"model_name":"a","model_info":{"max_input_tokens":100,"max_output_tokens":10,"input_cost_per_token":0.000001,"output_cost_per_token":0.000002}},{"model_name":"b","model_info":{"supports_vision":false}}]}`,
		}, []Offered{{"a", Info{Window: 100, MaxOutput: 10, Price: priceOf(config.LauncherAIModelPrice{Input: 1, Output: 2})}}, {"b", Info{Blind: true}}, {"c", Info{}}}},
		"oMLX": {config.LauncherAIProvider{Type: config.ProviderOMLX}, map[string]string{
			"GET http://127.0.0.1:8000/v1/models ":        `{"data":[{"id":"a"}]}`,
			"GET http://127.0.0.1:8000/v1/models/status ": `{"models":[{"id":"a","max_context_window":100,"max_tokens":-1}]}`,
		}, []Offered{{"a", Info{Window: 100, Price: free}}}},
		"Ollama": {config.LauncherAIProvider{Type: config.ProviderOllama}, map[string]string{
			"GET http://127.0.0.1:11434/api/tags ":               `{"models":[{"name":"a"},{"name":"b"},{"name":"c"}]}`,
			`POST http://127.0.0.1:11434/api/show {"model":"a"}`: `{"parameters":"stop x\nnum_ctx    2048\n","capabilities":["completion","vision"]}`,
			`POST http://127.0.0.1:11434/api/show {"model":"b"}`: `{"model_info":{"llama.context_length":9000},"capabilities":["completion"]}`,
			`POST http://127.0.0.1:11434/api/show {"model":"c"}`: `{"model_info":{"llama.context_length":9000}}`,
			"GET http://127.0.0.1:11434/api/ps ":                 `{"models":[{"name":"b","context_length":4096}]}`,
		}, []Offered{{"a", Info{Window: 2048, Price: free}}, {"b", Info{Window: 4096, Blind: true, Price: free}}, {"c", Info{Price: free}}}},
		"a service": {compatible("https://llm.example/v1"), map[string]string{"GET https://llm.example/v1/models ": `{"data":[{"id":"a"}]}`}, []Offered{{ID: "a"}}},
	} {
		t.Run(name, func(t *testing.T) {
			options := Options{Credential: keyOf("k"), Transport: carrier(func(r *http.Request) (*http.Response, error) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				answer, ok := tc.answers[r.Method+" "+r.URL.String()+" "+string(body)]
				if !ok {
					return says(404, "{}"), nil
				}
				return says(200, answer), nil
			})}
			got, err := Discover(t.Context(), tc.cfg, options)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("it has %+v, %v, want %+v", got, err, tc.want)
			}
			opened, err := New(tc.cfg, "a", options)
			if err != nil {
				t.Fatal(err)
			}
			if info, err := opened.Info(t.Context()); err != nil || !reflect.DeepEqual(info, tc.want[0].Info) {
				t.Errorf("of the one it tells %+v, %v", info, err)
			}
		})
	}
}

func TestAServerThatFailsToTellOfItsModels(t *testing.T) {
	for name, answer := range map[string]struct {
		status int
		body   string
	}{"refused": {401, "{}"}, "nonsense": {200, "<html>"}} {
		_, err := Discover(t.Context(), config.LauncherAIProvider{Type: config.ProviderOMLX}, Options{Transport: carrier(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/v1/models" {
				return says(200, `{"data":[{"id":"a"}]}`), nil
			}
			return says(answer.status, answer.body), nil
		})})
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	down := errors.New("down")
	if _, err := Discover(t.Context(), config.LauncherAIProvider{Type: config.ProviderOllama}, Options{Transport: carrier(func(*http.Request) (*http.Response, error) { return nil, down })}); !errors.Is(err, down) {
		t.Errorf("a server that is not there: %v", err)
	}
}

func TestAKeyIsTriedWhereTheListIsAnyones(t *testing.T) {
	for address, proof := range map[string]string{
		"https://openrouter.ai/api/v1": "/key", "https://ai-gateway.vercel.sh/v1": "/credits", "https://llm.example/v1": "/models",
	} {
		for key, ok := range map[string]bool{"good": true, "bad": false} {
			got, err := Try(t.Context(), compatible(address), Options{Credential: keyOf(key), Transport: carrier(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() == address+proof && r.Header.Get("Authorization") != "Bearer good" {
					return says(401, "{}"), nil
				}
				return says(200, `{"data":[{"id":"a"}]}`), nil
			})})
			if (err == nil) != ok || ok && len(got) != 1 {
				t.Errorf("%s takes the %s key: %+v, %v", address, key, got, err)
			}
		}
	}
}
