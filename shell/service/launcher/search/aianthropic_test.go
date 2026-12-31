package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logtest"
)

// sentRequest is what a request to Anthropic held.
type sentRequest struct {
	Tools []struct {
		Name         string `json:"name"`
		DeferLoading bool   `json:"defer_loading"`
	} `json:"tools"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	} `json:"messages"`
	Cache map[string]string `json:"cache_control"`
}

func (r sentRequest) deferred() []string {
	var names []string
	for _, tool := range r.Tools {
		if tool.DeferLoading {
			names = append(names, tool.Name)
		}
	}
	return names
}

// thoughtCall is a reply that thinks and then calls a tool.
func thoughtCall(id, name, args string) string {
	return modeltest.Events(
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"signed-`+id+`"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"redacted_thinking","data":"sealed"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Looking. "}}`,
		`{"type":"content_block_stop","index":2}`,
		`{"type":"content_block_start","index":3,"content_block":{"type":"tool_use","id":"`+id+`","name":"`+name+`","input":{}}}`,
		`{"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":`+fmt.Sprintf("%q", args)+`}}`,
		`{"type":"content_block_stop","index":3}`,
	) + modeltest.AnthropicEnd("tool_use")
}

func thoughtOf(id, name string, input map[string]any) []any {
	return []any{
		map[string]any{"type": "thinking", "thinking": "", "signature": "signed-" + id},
		map[string]any{"type": "redacted_thinking", "data": "sealed"},
		map[string]any{"type": "text", "text": "Looking. "},
		map[string]any{"type": "tool_use", "id": id, "name": name, "input": input},
	}
}

// anthropicChat has model answer a question with replies, and is each
// request it got.
func anthropicChat(t *testing.T, model string, tools *fakeAITools, replies ...string) []sentRequest {
	t.Helper()
	var requests []sentRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request sentRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		requests = append(requests, request)
		_, _ = io.WriteString(w, replies[len(requests)-1])
	}))
	defer srv.Close()
	ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{
		Name: "it", Type: config.ProviderAnthropic, BaseURL: srv.URL, DefaultModel: model, Models: []config.LauncherAIModel{{ID: model, ContextLimit: 200000}},
	}}}, AIDeps{Access: (&fakeAIKeyring{keys: map[string][]byte{"it": []byte("k")}}).source, Now: aiNow, Tools: tools})
	chat := chatOf(ai.Ask("how loud is it?").(Push).Level)
	turnShown(chat)
	if len(requests) != len(replies) {
		t.Fatalf("%d requests, want %d: %+v", len(requests), len(replies), chat.snapshot().Messages)
	}
	return requests
}

const addVolume = `{"tools":["audio_volume"]}`

var anthropicDone = modeltest.AnthropicText("Done") + modeltest.AnthropicEnd("end_turn")

func soundTools() *fakeAITools {
	return &fakeAITools{result: "35", tools: []AITool{{Name: "audio_volume"}, {Name: "audio_mute"}}}
}

func TestClaudeKeepsItsReasoningWhileItAnswers(t *testing.T) {
	requests := anthropicChat(t, "claude-test", soundTools(),
		thoughtCall("1", addToolName, addVolume), thoughtCall("2", "audio_volume", `{}`), thoughtCall("3", addToolName, `{"tools":["audio_volume","audio_mute"]}`), anthropicDone)
	last := requests[len(requests)-1]
	want := []any{
		"how loud is it?",
		thoughtOf("1", addToolName, map[string]any{"tools": []any{"audio_volume"}}),
		[]any{map[string]any{"type": "tool_result", "tool_use_id": "1", "content": []any{map[string]any{"type": "tool_reference", "tool_name": "audio_volume"}}}},
		thoughtOf("2", "audio_volume", map[string]any{}),
		[]any{map[string]any{"type": "tool_result", "tool_use_id": "2", "content": "35"}},
		thoughtOf("3", addToolName, map[string]any{"tools": []any{"audio_volume", "audio_mute"}}),
		[]any{map[string]any{"type": "tool_result", "tool_use_id": "3", "content": []any{map[string]any{"type": "tool_reference", "tool_name": "audio_mute"}}}},
	}
	for i, m := range last.Messages {
		if !reflect.DeepEqual(m.Content, want[i]) {
			t.Errorf("message %d is %v, want %v", i, m.Content, want[i])
		}
	}
	if len(last.Messages) != len(want) {
		t.Errorf("%d messages, want %d", len(last.Messages), len(want))
	}
	for i, r := range requests {
		if r.Cache["type"] != "ephemeral" {
			t.Errorf("request %d is not cached: %v", i, r.Cache)
		}
		if i == 0 {
			continue
		}
		before := requests[i-1]
		if !reflect.DeepEqual(r.Messages[:len(before.Messages)], before.Messages) || !reflect.DeepEqual(r.Tools[:len(before.Tools)], before.Tools) {
			t.Errorf("request %d changes what the one before held", i)
		}
	}
	if got := last.deferred(); !slices.Equal(got, []string{"audio_volume", "audio_mute"}) {
		t.Errorf("%q are deferred", got)
	}
}

func TestReasoningIsLeftOutOnceTheToolsChanged(t *testing.T) {
	tools := soundTools()
	tools.groups = []AIToolGroup{{Name: "sound", Tools: tools.tools}}
	tools.call = func(context.Context, string, json.RawMessage) (string, error) {
		tools.mu.Lock()
		defer tools.mu.Unlock()
		tools.groups = []AIToolGroup{{Name: "other", Tools: []AITool{{Name: "power_status"}}}}
		return "35", nil
	}
	requests := anthropicChat(t, "claude-test", tools, thoughtCall("1", addToolName, addVolume), thoughtCall("2", "audio_volume", `{}`), anthropicDone)
	last := requests[len(requests)-1]
	raw, err := json.Marshal(last)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "signed-") || strings.Contains(string(raw), "tool_reference") || len(last.deferred()) != 0 {
		t.Errorf("after the tools changed the model gets %s", raw)
	}
	if !strings.Contains(string(raw), `"tool_use_id":"2"`) {
		t.Errorf("the calls are gone too: %s", raw)
	}
}

func TestAnotherModelIsGivenItsToolsOutright(t *testing.T) {
	requests := anthropicChat(t, "other", soundTools(), thoughtCall("1", addToolName, addVolume), anthropicDone)
	last := requests[1]
	result := last.Messages[2].Content.([]any)[0].(map[string]any)["content"]
	if len(last.Tools) != 3 || len(last.deferred()) != 0 || result != `{"added":["audio_volume"]}` {
		t.Errorf("offered %+v with the result %v", last.Tools, result)
	}
}

func TestAChatLearnsHowMuchClaudeTakes(t *testing.T) {
	logtest.Capture(t)
	for name, c := range map[string]struct {
		status     int
		body       string
		configured uint32
		want       int
		asked      int
	}{
		"told":               {200, `{"max_input_tokens":1000000}`, 0, 1000000, 1},
		"set in the config":  {200, `{"max_input_tokens":1000000}`, 50000, 50000, 0},
		"not told":           {200, `{}`, 0, aiDefaultContextLimit, 1},
		"an unknown address": {404, `nothing here`, 0, aiDefaultContextLimit, 1},
		"a busy provider":    {529, `{}`, 0, aiDefaultContextLimit, 2},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					_, _ = io.WriteString(w, anthropicDone)
					return
				}
				asked++
				if r.URL.EscapedPath() != "/v1/models/claude%2Ftest" || r.Header.Get("x-api-key") != "k" {
					t.Errorf("asked %s with %v", r.URL.EscapedPath(), r.Header)
				}
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			defer srv.Close()
			ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{
				Name: "it", Type: config.ProviderAnthropic, BaseURL: srv.URL, DefaultModel: "claude/test", Models: []config.LauncherAIModel{{ID: "claude/test", ContextLimit: c.configured}},
			}}}, AIDeps{Access: (&fakeAIKeyring{keys: map[string][]byte{"it": []byte("k")}}).source, Now: aiNow})
			chat := chatOf(ai.Ask("hello").(Push).Level)
			chat.run(t.Context())
			chat.ask(t.Context(), "again")
			chat.run(t.Context())
			if got, want := chat.Conversation().Context.Budget, aiInputBudget(c.want); got != want || asked != c.asked {
				t.Errorf("the budget is %d after asking %d times, want %d after %d", got, asked, want, c.asked)
			}
			if last := chat.snapshot().Messages; len(last) != 4 || last[3].Content != "Done" {
				t.Errorf("the chat went on as %+v", last)
			}
		})
	}
}
