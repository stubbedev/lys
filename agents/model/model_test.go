package model

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/agents/model/internal/eventstream/eventstreamtest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/mediatype"
)

// carrier answers requests in place of a network.
type carrier func(*http.Request) (*http.Response, error)

func (c carrier) RoundTrip(r *http.Request) (*http.Response, error) { return c(r) }

func says(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func keyOf(key string) CredentialSource {
	return func(context.Context, string) (Credential, error) { return Credential{Key: key}, nil }
}

func provider(t *testing.T, cfg config.LauncherAIProvider, model string, answer carrier) *HTTP {
	t.Helper()
	h, err := New(cfg, model, Options{Credential: keyOf("k"), Transport: answer})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestTheProtocolIsTheOneOfTheConfig(t *testing.T) {
	spoken := make(chan string, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		spoken <- r.Proto
		w.WriteHeader(http.StatusBadRequest)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	for want, only := range map[string]bool{"HTTP/1.1": true, "HTTP/2.0": false} {
		h, err := New(config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: server.URL, HTTP1Only: only}, "m", Options{Credential: keyOf("k")})
		if err != nil {
			t.Fatal(err)
		}
		carries := h.http.Transport.(*http.Transport)
		carries.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		if _, err := h.Stream(t.Context(), Request{Messages: []Message{{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Text{Text: "hi"}}}}}, nil); err == nil {
			t.Error("a refusal is an answer")
		}
		if got := <-spoken; got != want {
			t.Errorf("with HTTP/1.1 only %t the provider is asked over %s, want %s", only, got, want)
		}
		carries.CloseIdleConnections()
	}
}

// wires are the formats, each as a provider that speaks it.
var wires = map[string]struct {
	cfg   config.LauncherAIProvider
	model string
	path  string
	// ends is in the line after which the answer lacks nothing any more, "" for
	// its last.
	ends string
	// carried is a recorded answer as it comes over the network, nil for as it is
	// written down.
	carried func(stream string) string
}{
	"anthropic": {config.LauncherAIProvider{Type: config.ProviderAnthropic}, "claude-test", "/v1/messages", "", nil},
	"responses": {config.LauncherAIProvider{Type: config.ProviderOpenAI}, "gpt-9", "/v1/responses", "", nil},
	"chat":      {config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "http://127.0.0.1:1/v1"}, "m", "/v1/chat/completions", "finish_reason", nil},
	"ollama":    {config.LauncherAIProvider{Type: config.ProviderOllama, Models: []config.LauncherAIModel{{ID: "m", ContextLimit: 9000}}}, "m", "/api/chat", "", nil},
	"gemini":    {config.LauncherAIProvider{Type: config.ProviderGemini}, "gemini-test", "/v1/interactions", "", nil},
	"bedrock":   {config.LauncherAIProvider{Type: config.ProviderBedrock, Region: "eu-north-1"}, "eu.anthropic.claude-test", "/model/eu.anthropic.claude-test/converse-stream", "messageStop", converseEvents},
	"generate":  {config.LauncherAIProvider{Type: config.ProviderVertex, Project: "p", Location: "global"}, "gemini-test", "/v1/projects/p/locations/global/publishers/google/models/gemini-test:streamGenerateContent", "finishReason", nil},
}

// converseEvents are the events of lines, each its kind and its payload.
func converseEvents(lines string) string {
	var out strings.Builder
	for line := range strings.Lines(lines) {
		kind, payload, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		out.Write(eventstreamtest.Event(kind, payload))
	}
	return out.String()
}

func carriedBy(wire, stream string) string {
	if carried := wires[wire].carried; carried != nil {
		return carried(stream)
	}
	return stream
}

// heard follows an answer as an interface does.
type heard struct{ message agentsapi.Message }

func (h *heard) Set(index int, part agentsapi.Part) {
	if index == len(h.message.Parts) {
		h.message.Parts = append(h.message.Parts, part)
		return
	}
	h.message.Parts[index] = part
}

func (h *heard) Grow(index int, text string) {
	have := h.message.Parts[index]
	at := 0
	switch p := have.(type) {
	case agentsapi.Text:
		at = len(p.Text)
	case agentsapi.Reasoning:
		at = len(p.Text)
	case agentsapi.Call:
		at = len(p.Args)
	}
	grown, err := agentsapi.Extend(have, at, text)
	if err != nil {
		panic(err)
	}
	h.message.Parts[index] = grown
}

// untimed is parts without how long the model thought, and without the ids
// the client made up.
func untimed(parts agentsapi.Parts) agentsapi.Parts {
	out := make(agentsapi.Parts, len(parts))
	for i, p := range parts {
		switch p := p.(type) {
		case agentsapi.Reasoning:
			p.Took = 0
			out[i] = p
		case agentsapi.Call:
			if strings.HasPrefix(string(p.ID), "call_") && len(p.ID) > 20 {
				p.ID = "made-up"
			}
			out[i] = p
		default:
			out[i] = p
		}
	}
	return out
}

// streams are recorded answers of each format, cut nowhere.
var streams = map[string][]struct {
	name   string
	stream string
	want   Reply
	// sent is what goes back, "" for the parts.
	sent string
}{
	"anthropic": {
		{
			name: "thought, text and two calls",
			stream: `event: message_start
data: {"type":"message_start","message":{"usage":{"input_tokens":5,"cache_creation_input_tokens":7,"cache_read_input_tokens":11,"output_tokens":1}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Hm."}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"redacted_thinking","data":"sealed"}}

data: {"type":"content_block_stop","index":1}

data: {"type":"ping"}

data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}

data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Look"}}

data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"ing"}}

data: {"type":"content_block_stop","index":2}

data: {"type":"content_block_start","index":3,"content_block":{"type":"tool_use","id":"t1","name":"read","input":{}}}

data: {"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":""}}

data: {"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}

data: {"type":"content_block_delta","index":3,"delta":{"type":"input_json_delta","partial_json":"\"a\"}"}}

data: {"type":"content_block_stop","index":3}

data: {"type":"content_block_start","index":4,"content_block":{"type":"tool_use","id":"t2","name":"list","input":{}}}

data: {"type":"content_block_stop","index":4}

data: {"type":"a_new_event","delta":{"text":"ignored"}}

data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":30,"output_tokens_details":{"thinking_tokens":9}}}

data: {"type":"message_stop"}
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Reasoning{Text: "Hm."},
					agentsapi.Text{Text: "Looking"},
					agentsapi.Call{ID: "t1", Tool: "read", Args: `{"path":"a"}`},
					agentsapi.Call{ID: "t2", Tool: "list", Args: `{}`},
				},
				Stop:  agentsapi.StopTools,
				Usage: agentsapi.Usage{Input: 5, CacheWrite: 7, CacheRead: 11, Output: 30, Reasoning: 9},
			},
			sent: `[{"signature":"sig","thinking":"Hm.","type":"thinking"},{"data":"sealed","type":"redacted_thinking"},{"text":"Looking","type":"text"},{"id":"t1","input":{"path":"a"},"name":"read","type":"tool_use"},{"id":"t2","input":{},"name":"list","type":"tool_use"}]`,
		},
		{
			name: "cut off within a call",
			stream: `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"On it"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t1","name":"write","input":{}}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"a"}}

data: {"type":"content_block_stop","index":1}

data: {"type":"message_delta","delta":{"stop_reason":"max_tokens"},"usage":{"output_tokens":4}}

data: {"type":"message_stop"}
`,
			want: Reply{
				Parts: agentsapi.Parts{agentsapi.Text{Text: "On it"}, agentsapi.Call{ID: "t1", Tool: "write", Args: `{"path":"a`, Incomplete: true}},
				Stop:  agentsapi.StopLength, Usage: agentsapi.Usage{Output: 4},
			},
			sent: `[{"text":"On it","type":"text"},{"id":"t1","input":{},"name":"write","type":"tool_use"}]`,
		},
		{
			name: "cut off while it thinks",
			stream: `data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Hm"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"message_delta","delta":{"stop_reason":"model_context_window_exceeded"}}

data: {"type":"message_stop"}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "Hm"}}, Stop: agentsapi.StopLength},
		},
		{
			name: "declined",
			stream: `data: {"type":"message_delta","delta":{"stop_reason":"refusal"}}

data: {"type":"message_stop"}
`,
			want: Reply{Stop: agentsapi.StopDeclined},
		},
	},
	"responses": {
		{
			name: "thought, text and a call",
			stream: `data: {"type":"response.created","response":{}}

data: {"type":"response.output_item.added","output_index":0,"item":{"id":"rs","type":"reasoning","summary":[]}}

data: {"type":"response.reasoning_summary_part.added","output_index":0,"summary_index":0}

data: {"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"Hm"}

data: {"type":"response.reasoning_summary_part.added","output_index":0,"summary_index":1}

data: {"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":1,"delta":"So"}

data: {"type":"response.output_item.done","output_index":0,"item":{"id":"rs","type":"reasoning","summary":[],"encrypted_content":"sealed"}}

data: {"type":"response.output_item.added","output_index":1,"item":{"type":"message","role":"assistant","content":[]}}

data: {"type":"response.output_text.delta","output_index":1,"delta":"Look"}

data: {"type":"response.output_text.delta","output_index":1,"delta":"ing"}

data: {"type":"response.output_item.done","output_index":1,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Looking"}]}}

data: {"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","call_id":"c1","name":"read","arguments":""}}

data: {"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"path\":\"a\"}"}

data: {"type":"response.output_item.done","output_index":2,"item":{"type":"function_call","call_id":"c1","name":"read","arguments":"{\"path\":\"a\"}"}}

data: {"type":"response.completed","response":{"usage":{"input_tokens":100,"input_tokens_details":{"cached_tokens":80},"output_tokens":20,"output_tokens_details":{"reasoning_tokens":6}}}}
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Reasoning{Text: "Hm\n\nSo"}, agentsapi.Text{Text: "Looking"}, agentsapi.Call{ID: "c1", Tool: "read", Args: `{"path":"a"}`},
				},
				Stop: agentsapi.StopTools, Usage: agentsapi.Usage{Input: 20, CacheRead: 80, Output: 20, Reasoning: 6},
			},
			sent: `[{"id":"rs","type":"reasoning","summary":[],"encrypted_content":"sealed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Looking"}]},{"type":"function_call","call_id":"c1","name":"read","arguments":"{\"path\":\"a\"}"}]`,
		},
		{
			name: "cut off within a call",
			stream: `data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","call_id":"c1","name":"read"}}

data: {"type":"response.function_call_arguments.delta","output_index":0,"delta":"{\"pa"}

data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"max_output_tokens"}}}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Call{ID: "c1", Tool: "read", Args: `{"pa`, Incomplete: true}}, Stop: agentsapi.StopLength},
		},
		{
			name: "filtered",
			stream: `data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"content_filter"}}}
`,
			want: Reply{Stop: agentsapi.StopDeclined},
		},
	},
	"chat": {
		{
			name: "text and two calls",
			stream: `data: {"choices":[{"delta":{"role":"assistant","content":"Look"}}]}

data: {"choices":[{"delta":{"content":"ing"}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"read","arguments":""}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"path\":"}},{"index":1,"id":"c2","function":{"name":"list","arguments":"{}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a\"}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}

data: {"choices":[],"usage":{"prompt_tokens":50,"completion_tokens":8,"prompt_tokens_details":{"cached_tokens":40},"completion_tokens_details":{"reasoning_tokens":2}}}

data: [DONE]
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Text{Text: "Looking"}, agentsapi.Call{ID: "c1", Tool: "read", Args: `{"path":"a"}`}, agentsapi.Call{ID: "c2", Tool: "list", Args: `{}`},
				},
				Stop: agentsapi.StopTools, Usage: agentsapi.Usage{Input: 10, CacheRead: 40, Output: 8, Reasoning: 2},
			},
		},
		{
			name: "calls that all have the first index, and stop for being done",
			stream: `data: {"choices":[{"delta":{"tool_calls":[{"id":"c1","function":{"name":"a","arguments":"{}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"id":"c2","function":{"name":"b","arguments":"{}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"stop"}]}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Call{ID: "c1", Tool: "a", Args: `{}`}, agentsapi.Call{ID: "c2", Tool: "b", Args: `{}`}}, Stop: agentsapi.StopTools},
		},
		{
			name: "thought that must go back",
			stream: `data: {"choices":[{"delta":{"reasoning_content":"Hm"}}]}

data: {"choices":[{"delta":{"content":"Yes"}}]}

data: {"choices":[{"delta":{},"finish_reason":"stop"}]}

data: [DONE]
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "Hm"}, agentsapi.Text{Text: "Yes"}}, Stop: agentsapi.StopDone},
			sent: `{"role":"assistant","content":"Yes","reasoning_content":"Hm"}`,
		},
		{
			name: "a thought in chunks, as Mistral writes it",
			stream: `data: {"choices":[{"delta":{"role":"assistant","content":""}}]}

data: {"choices":[{"delta":{"content":[{"type":"thinking","thinking":[{"type":"text","text":"H"}]}]}}]}

data: {"choices":[{"delta":{"content":[{"type":"thinking","thinking":[{"type":"text","text":"m"}],"signature":"sig"},{"type":"text","text":"Y"}]}}]}

data: {"choices":[{"delta":{"content":"es"}}]}

data: {"choices":[{"delta":{"content":""},"finish_reason":"stop"}]}

data: [DONE]
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "Hm"}, agentsapi.Text{Text: "Yes"}}, Stop: agentsapi.StopDone},
			sent: `{"role":"assistant","content":[{"type":"thinking","thinking":[{"type":"text","text":"Hm"}],"signature":"sig"},{"type":"text","text":"Yes"}]}`,
		},
		{
			name: "a thought in details, as OpenRouter writes it",
			stream: `data: {"choices":[{"delta":{"reasoning":"H","reasoning_details":[{"type":"reasoning.text","text":"H","signature":null,"index":0}]}}]}

data: {"choices":[{"delta":{"reasoning":"m","reasoning_details":[{"type":"reasoning.text","text":"m","index":0},{"type":"reasoning.encrypted","data":"c2Vh","index":1}]}}]}

data: {"choices":[{"delta":{"reasoning_details":[{"type":"reasoning.text","text":"","signature":"sig","index":0},{"type":"reasoning.summary","summary":"So","index":2}]}}]}

data: {"choices":[{"delta":{"content":"Yes"}}]}

data: {"choices":[{"delta":{},"finish_reason":"stop"}]}

data: [DONE]
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "Hm"}, agentsapi.Text{Text: "Yes"}}, Stop: agentsapi.StopDone},
			sent: `{"role":"assistant","content":"Yes","reasoning_details":[{"index":0,"signature":null,"text":"Hm","type":"reasoning.text"},{"data":"c2Vh","index":1,"type":"reasoning.encrypted"},{"index":0,"signature":"sig","text":"","type":"reasoning.text"},{"index":2,"summary":"So","type":"reasoning.summary"}]}`,
		},
		{
			name: "a thought that nobody wants back",
			stream: `data: {"choices":[{"delta":{"reasoning":"Hm"}}]}

data: {"choices":[{"delta":{"content":"Yes"},"finish_reason":"stop"}]}

data: [DONE]
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "Hm"}, agentsapi.Text{Text: "Yes"}}, Stop: agentsapi.StopDone},
		},
		{
			name: "cut off within a call",
			stream: `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"read","arguments":"{\"p"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"length"}]}

data: [DONE]
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Call{ID: "c1", Tool: "read", Args: `{"p`, Incomplete: true}}, Stop: agentsapi.StopLength},
		},
	},
	"gemini": {
		{
			name: "thought, text and two calls",
			stream: `event: interaction.created
data: {"interaction":{"id":"","status":"in_progress","object":"interaction"},"event_type":"interaction.created"}

data: {"interaction_id":"","status":"in_progress","event_type":"interaction.status_update"}

data: {"index":0,"step":{"type":"thought"},"event_type":"step.start"}

data: {"index":0,"delta":{"content":{"text":"Hm","type":"text"},"type":"thought_summary"},"event_type":"step.delta"}

data: {"index":0,"delta":{"signature":"sig","type":"thought_signature"},"event_type":"step.delta"}

data: {"index":0,"event_type":"step.stop"}

data: {"index":1,"step":{"content":[{"text":"Look","type":"text"}],"type":"model_output"},"event_type":"step.start"}

data: {"index":1,"delta":{"text":"ing","type":"text"},"event_type":"step.delta"}

data: {"index":1,"event_type":"step.stop"}

data: {"index":2,"step":{"id":"c1","signature":"own","type":"function_call","name":"read","arguments":{}},"event_type":"step.start"}

data: {"index":2,"delta":{"arguments":"{\"path\":","type":"arguments_delta"},"event_type":"step.delta"}

data: {"index":2,"delta":{"arguments":"\"a\"}","type":"arguments_delta"},"event_type":"step.delta"}

data: {"index":2,"event_type":"step.stop"}

data: {"index":3,"step":{"id":"c2","type":"function_call","name":"list","arguments":{}},"event_type":"step.start"}

data: {"index":3,"event_type":"step.stop"}

data: {"event_type":"a.new.event","delta":{"text":"ignored"}}

data: {"interaction":{"status":"requires_action","usage":{"total_input_tokens":100,"total_cached_tokens":80,"total_output_tokens":14,"total_thought_tokens":6}},"event_type":"interaction.completed"}
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Reasoning{Text: "Hm"},
					agentsapi.Text{Text: "Looking"},
					agentsapi.Call{ID: "c1", Tool: "read", Args: `{"path":"a"}`},
					agentsapi.Call{ID: "c2", Tool: "list", Args: `{}`},
				},
				Stop: agentsapi.StopTools, Usage: agentsapi.Usage{Input: 20, CacheRead: 80, Output: 20, Reasoning: 6},
			},
			sent: `[{"signature":"sig","summary":[{"type":"text","text":"Hm"}],"type":"thought"},{"content":[{"type":"text","text":"Looking"}],"type":"model_output"},{"arguments":{"path":"a"},"id":"c1","name":"read","signature":"own","type":"function_call"},{"arguments":{},"id":"c2","name":"list","type":"function_call"}]`,
		},
		{
			name: "a thought that is signed and not told",
			stream: `data: {"index":0,"step":{"type":"thought","signature":"si"},"event_type":"step.start"}

data: {"index":0,"delta":{"signature":"g","type":"thought_signature"},"event_type":"step.delta"}

data: {"index":1,"step":{"type":"model_output"},"event_type":"step.start"}

data: {"index":1,"delta":{"text":"Yes","type":"text"},"event_type":"step.delta"}

data: {"interaction":{"status":"completed"},"event_type":"interaction.completed"}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Text{Text: "Yes"}}, Stop: agentsapi.StopDone},
			sent: `[{"signature":"sig","type":"thought"},{"content":[{"type":"text","text":"Yes"}],"type":"model_output"}]`,
		},
		{
			name: "cut off within a call",
			stream: `data: {"index":0,"step":{"id":"c1","type":"function_call","name":"read","arguments":{}},"event_type":"step.start"}

data: {"index":0,"delta":{"arguments":"{\"pa","type":"arguments_delta"},"event_type":"step.delta"}

data: {"interaction":{"status":"incomplete"},"event_type":"interaction.completed"}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Call{ID: "c1", Tool: "read", Args: `{"pa`, Incomplete: true}}, Stop: agentsapi.StopLength},
		},
		{
			name: "held back",
			stream: `data: {"index":0,"step":{"type":"model_output"},"event_type":"step.start"}

data: {"index":0,"delta":{"text":"Once","type":"text"},"event_type":"step.delta"}

data: {"error":{"message":"Blocked.","code":"safety"},"event_type":"error"}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Text{Text: "Once"}}, Stop: agentsapi.StopDeclined},
		},
	},
	"bedrock": {
		{
			name: "thought, text and two calls",
			stream: `messageStart {"role":"assistant"}
contentBlockDelta {"contentBlockIndex":0,"delta":{"reasoningContent":{"text":"Hm"}}}
contentBlockDelta {"contentBlockIndex":0,"delta":{"reasoningContent":{"signature":"sig"}}}
contentBlockStop {"contentBlockIndex":0}
contentBlockDelta {"contentBlockIndex":1,"delta":{"reasoningContent":{"redactedContent":"c2VhbGVk"}}}
contentBlockStop {"contentBlockIndex":1}
contentBlockDelta {"contentBlockIndex":2,"delta":{"text":"Look"},"p":"abcd"}
contentBlockDelta {"contentBlockIndex":2,"delta":{"text":"ing"}}
contentBlockStop {"contentBlockIndex":2}
contentBlockStart {"contentBlockIndex":3,"start":{"toolUse":{"toolUseId":"t1","name":"read"}}}
contentBlockDelta {"contentBlockIndex":3,"delta":{"toolUse":{"input":"{\"path\":"}}}
contentBlockDelta {"contentBlockIndex":3,"delta":{"toolUse":{"input":"\"a\"}"}}}
contentBlockStop {"contentBlockIndex":3}
contentBlockStart {"contentBlockIndex":4,"start":{"toolUse":{"toolUseId":"t2","name":"list"}}}
contentBlockStop {"contentBlockIndex":4}
aNewEvent {"delta":{"text":"ignored"}}
messageStop {"stopReason":"tool_use"}
metadata {"usage":{"inputTokens":5,"outputTokens":30,"totalTokens":53,"cacheReadInputTokens":11,"cacheWriteInputTokens":7},"metrics":{"latencyMs":1}}
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Reasoning{Text: "Hm"},
					agentsapi.Text{Text: "Looking"},
					agentsapi.Call{ID: "t1", Tool: "read", Args: `{"path":"a"}`},
					agentsapi.Call{ID: "t2", Tool: "list", Args: `{}`},
				},
				Stop: agentsapi.StopTools, Usage: agentsapi.Usage{Input: 5, CacheWrite: 7, CacheRead: 11, Output: 30},
			},
			sent: `[{"reasoningContent":{"reasoningText":{"text":"Hm","signature":"sig"}}},{"reasoningContent":{"redactedContent":"c2VhbGVk"}},{"text":"Looking"},{"toolUse":{"toolUseId":"t1","name":"read","input":{"path":"a"}}},{"toolUse":{"toolUseId":"t2","name":"list","input":{}}}]`,
		},
		{
			name: "cut off within a call, with a thought that nobody signed",
			stream: `contentBlockDelta {"contentBlockIndex":0,"delta":{"reasoningContent":{"text":"Hm"}}}
contentBlockStart {"contentBlockIndex":1,"start":{"toolUse":{"toolUseId":"t1","name":"read"}}}
contentBlockDelta {"contentBlockIndex":1,"delta":{"toolUse":{"input":"{\"pa"}}}
messageStop {"stopReason":"max_tokens"}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "Hm"}, agentsapi.Call{ID: "t1", Tool: "read", Args: `{"pa`, Incomplete: true}}, Stop: agentsapi.StopLength},
			sent: `[{"toolUse":{"toolUseId":"t1","name":"read","input":{}}}]`,
		},
		{
			name: "held back",
			stream: `messageStop {"stopReason":"guardrail_intervened"}
`,
			want: Reply{Stop: agentsapi.StopDeclined},
		},
	},
	"ollama": {
		{
			name: "thought, text and calls with either kind of arguments",
			stream: `{"message":{"role":"assistant","thinking":"Hm"},"done":false}
{"message":{"content":"Look"},"done":false}
{"message":{"content":"ing"},"done":false}
{"message":{"tool_calls":[{"function":{"name":"read","arguments":{"path":"a"}}},{"function":{"name":"list","arguments":"{\"all\":true}"}}]},"done":false}
{"message":{"content":""},"done":true,"done_reason":"stop","prompt_eval_count":12,"eval_count":3}
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Reasoning{Text: "Hm"},
					agentsapi.Text{Text: "Looking"},
					agentsapi.Call{ID: "made-up", Tool: "read", Args: `{"path":"a"}`},
					agentsapi.Call{ID: "made-up", Tool: "list", Args: `{"all":true}`},
				},
				Stop: agentsapi.StopTools, Usage: agentsapi.Usage{Input: 12, Output: 3},
			},
			sent: `{"role":"assistant","content":"Looking","thinking":"Hm","tool_calls":[{"function":{"name":"read","arguments":{"path":"a"}}},{"function":{"name":"list","arguments":{"all":true}}}]}`,
		},
		{
			name: "cut off",
			stream: `{"message":{"content":"Once"},"done":true,"done_reason":"length"}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Text{Text: "Once"}}, Stop: agentsapi.StopLength},
		},
	},
	"generate": {
		{
			name: "thought, text and two calls",
			stream: `data: {"candidates":[{"content":{"role":"model","parts":[{"text":"H","thought":true}]}}]}

data: {"candidates":[{"content":{"role":"model","parts":[{"text":"m.","thought":true}]}}]}

data: {"candidates":[{"content":{"role":"model","parts":[{"text":"Look"}]}}],"usageMetadata":{"promptTokenCount":100}}

data: {"candidates":[{"content":{"role":"model","parts":[{"text":"ing"}]}}]}

data: {"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"id":"c1","name":"read","args":{"path":"a"}},"thoughtSignature":"sig"},{"functionCall":{"name":"list"}}]}}]}

data: {"candidates":[{"content":{"role":"model","parts":[{"text":"","thoughtSignature":"end"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":80,"candidatesTokenCount":20,"thoughtsTokenCount":6}}
`,
			want: Reply{
				Parts: agentsapi.Parts{
					agentsapi.Reasoning{Text: "Hm."},
					agentsapi.Text{Text: "Looking"},
					agentsapi.Call{ID: "c1", Tool: "read", Args: `{"path":"a"}`},
					agentsapi.Call{ID: "made-up", Tool: "list", Args: `{}`},
				},
				Stop:  agentsapi.StopTools,
				Usage: agentsapi.Usage{Input: 20, CacheRead: 80, Output: 26, Reasoning: 6},
			},
			sent: `[{"text":"Looking"},{"thoughtSignature":"sig","functionCall":{"id":"c1","name":"read","args":{"path":"a"}}},{"functionCall":{"name":"list"}},{"thoughtSignature":"end","text":""}]`,
		},
		{
			name: "too long",
			stream: `data: {"candidates":[{"content":{"parts":[{"text":"On"}]},"finishReason":"MAX_TOKENS"}]}
`,
			want: Reply{Parts: agentsapi.Parts{agentsapi.Text{Text: "On"}}, Stop: agentsapi.StopLength},
		},
		{
			name: "declined",
			stream: `data: {"candidates":[{"finishReason":"SAFETY"}]}
`,
			want: Reply{Stop: agentsapi.StopDeclined},
		},
		{
			name: "a question declined",
			stream: `data: {"promptFeedback":{"blockReason":"PROHIBITED_CONTENT"}}
`,
			want: Reply{Stop: agentsapi.StopDeclined},
		},
	},
}

func TestRecordedStreamsAreRead(t *testing.T) {
	for name, w := range wires {
		for _, tc := range streams[name] {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				h := provider(t, w.cfg, w.model, func(r *http.Request) (*http.Response, error) {
					if r.URL.Path != w.path {
						t.Errorf("asked %s", r.URL)
					}
					return says(200, carriedBy(name, tc.stream)), nil
				})
				var live heard
				got, err := h.Stream(t.Context(), Request{}, &live)
				if err != nil {
					t.Fatal(err)
				}
				sent := ""
				if got.Sent != nil {
					sent = string(got.Sent.Content)
				}
				if sent != tc.sent {
					t.Errorf("sends back %s\nwant %s", sent, tc.sent)
				}
				if !reflect.DeepEqual(untimed(live.message.Parts), untimed(got.Parts)) {
					t.Errorf("told of %+v, but answered %+v", live.message.Parts, got.Parts)
				}
				got.Sent, got.Parts = nil, untimed(got.Parts)
				want := tc.want
				want.Parts = untimed(want.Parts)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("read %+v\nwant %+v", got, want)
				}
			})
		}
	}
}

func TestAStreamCutOffAnywhereIsAnErrorToRetry(t *testing.T) {
	for name, w := range wires {
		for _, tc := range streams[name] {
			lines := strings.SplitAfter(tc.stream, "\n")
			last := len(lines) - 1
			for last > 0 && strings.TrimSpace(lines[last]) == "" {
				last--
			}
			for cut := range last {
				if w.ends != "" && strings.Contains(strings.Join(lines[:cut], ""), w.ends) {
					break
				}
				h := provider(t, w.cfg, w.model, func(*http.Request) (*http.Response, error) {
					return says(200, carriedBy(name, strings.Join(lines[:cut], ""))), nil
				})
				_, err := h.Stream(t.Context(), Request{}, Discard{})
				if _, again := Retryable(err); !errors.Is(err, ErrTruncated) || !again {
					t.Errorf("%s/%s cut after line %d: %v", name, tc.name, cut, err)
				}
			}
		}
	}
}

// conversation is what every format is asked to carry: a picture, an answer
// of its own, one without what was sent, results with pictures and a failed
// one, and a call whose arguments never were JSON.
func conversation(origin, kept string) []Message {
	picture := agentsapi.File{Name: "p.png", MIME: mediatype.PNG, Data: []byte("PNG")}
	return []Message{
		{Role: RoleUser, Parts: agentsapi.Parts{picture, agentsapi.File{Name: "n.txt", MIME: mediatype.Text, Data: []byte("note")}, agentsapi.Text{Text: "look"}}},
		{Role: RoleAssistant, Parts: agentsapi.Parts{agentsapi.Text{Text: "gone"}}, Sent: &Sent{Origin: "another", Content: json.RawMessage(`"never"`)}},
		{Role: RoleAssistant, Parts: agentsapi.Parts{agentsapi.Text{Text: "kept"}}, Sent: &Sent{Origin: origin, Content: json.RawMessage(kept)}},
		{Role: RoleAssistant, Parts: agentsapi.Parts{
			agentsapi.Reasoning{Text: "secret"}, agentsapi.Call{ID: "c1", Tool: "read", Args: `{"path":"a"}`}, agentsapi.Call{ID: "c2", Tool: "write", Args: `{"pa`},
		}},
		{Role: RoleUser, Parts: agentsapi.Parts{
			agentsapi.Result{Call: "c1", Status: agentsapi.StatusOK, Text: "a picture", Files: []agentsapi.File{picture}},
			agentsapi.Result{Call: "c2", Status: agentsapi.StatusFailed, Text: "bad arguments"},
			agentsapi.Text{Text: "and?"},
		}},
		{Role: RoleAssistant, Parts: agentsapi.Parts{agentsapi.Reasoning{Text: "nothing said"}}},
	}
}

func TestEveryFormatCarriesAConversation(t *testing.T) {
	tools := []Tool{{Name: "read", Description: "Reads.", Schema: map[string]any{"type": "object"}}}
	for name, want := range map[string]string{
		"anthropic": `{"model":"claude-test","max_tokens":32000,"stream":true,` +
			`"system":[{"type":"text","text":"one"},{"type":"text","text":"two","cache_control":{"type":"ephemeral"}}],"messages":[` +
			`{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"UE5H"}},{"type":"text","text":"File n.txt:\n\nnote\n\nlook"}]},` +
			`{"role":"assistant","content":"gone"},{"role":"assistant","content":[{"kept":true}]},` +
			`{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"read","input":{"path":"a"}},{"type":"tool_use","id":"c2","name":"write","input":{}}]},` +
			`{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":[{"type":"text","text":"a picture"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"UE5H"}}]},` +
			`{"type":"tool_result","tool_use_id":"c2","content":"bad arguments","is_error":true},{"type":"text","text":"and?"}]}],` +
			`"tools":[{"name":"read","description":"Reads.","input_schema":{"type":"object"},"eager_input_streaming":true}],` +
			`"thinking":{"type":"adaptive","display":"summarized"},"output_config":{"effort":"high"},"cache_control":{"type":"ephemeral"}}`,
		"responses": `{"model":"gpt-9","stream":true,"store":false,"instructions":"one\n\ntwo","input":[` +
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"File n.txt:\n\nnote\n\nlook"},{"type":"input_image","image_url":"data:image/png;base64,UE5H"}]},` +
			`{"type":"message","role":"assistant","content":"gone"},{"kept":true},` +
			`{"type":"function_call","call_id":"c1","name":"read","arguments":"{\"path\":\"a\"}"},{"type":"function_call","call_id":"c2","name":"write","arguments":"{}"},` +
			`{"type":"function_call_output","call_id":"c1","output":"a picture\n(the pictures of this result are in the next message)"},{"type":"function_call_output","call_id":"c2","output":"bad arguments"},` +
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"and?"},{"type":"input_image","image_url":"data:image/png;base64,UE5H"}]}],` +
			`"tools":[{"type":"function","name":"read","description":"Reads.","parameters":{"type":"object"},"strict":false}],` +
			`"include":["reasoning.encrypted_content"],"reasoning":{"effort":"high","summary":"auto"},"prompt_cache_key":"` + sessionKey("s") + `"}`,
		"chat": `{"model":"m","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"system","content":"one"},{"role":"system","content":"two"},` +
			`{"role":"user","content":[{"type":"text","text":"File n.txt:\n\nnote\n\nlook"},{"type":"image_url","image_url":{"url":"data:image/png;base64,UE5H"}}]},` +
			`{"role":"assistant","content":"gone"},[{"kept":true}],` +
			`{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"read","arguments":"{\"path\":\"a\"}"}},{"id":"c2","type":"function","function":{"name":"write","arguments":"{}"}}]},` +
			`{"role":"tool","content":"a picture\n(the pictures of this result are in the next message)","tool_call_id":"c1","name":"read"},{"role":"tool","content":"bad arguments","tool_call_id":"c2","name":"write"},` +
			`{"role":"user","content":[{"type":"text","text":"and?"},{"type":"image_url","image_url":{"url":"data:image/png;base64,UE5H"}}]}],` +
			`"tools":[{"type":"function","function":{"name":"read","description":"Reads.","parameters":{"type":"object"}}}],"reasoning_effort":"high"}`,
		"ollama": `{"model":"m","stream":true,"messages":[{"role":"system","content":"one"},{"role":"system","content":"two"},` +
			`{"role":"user","content":"File n.txt:\n\nnote\n\nlook","images":["UE5H"]},{"role":"assistant","content":"gone"},[{"kept":true}],` +
			`{"role":"assistant","content":"","tool_calls":[{"function":{"name":"read","arguments":{"path":"a"}}},{"function":{"name":"write","arguments":{}}}]},` +
			`{"role":"tool","content":"a picture","tool_name":"read","images":["UE5H"]},{"role":"tool","content":"bad arguments","tool_name":"write"},{"role":"user","content":"and?"}],` +
			`"tools":[{"type":"function","function":{"name":"read","description":"Reads.","parameters":{"type":"object"}}}],"think":"high","options":{"num_ctx":9000}}`,
		"gemini": `{"model":"gemini-test","stream":true,"store":false,"system_instruction":"one\n\ntwo","input":[` +
			`{"type":"user_input","content":[{"type":"image","mime_type":"image/png","data":"UE5H"},{"type":"text","text":"File n.txt:\n\nnote\n\nlook"}]},` +
			`{"type":"model_output","content":[{"type":"text","text":"gone"}]},{"kept":true},` +
			`{"type":"function_call","id":"c1","name":"read","arguments":{"path":"a"}},{"type":"function_call","id":"c2","name":"write","arguments":{}},` +
			`{"type":"function_result","call_id":"c1","name":"read","result":[{"type":"image","mime_type":"image/png","data":"UE5H"},{"type":"text","text":"a picture"}]},` +
			`{"type":"function_result","call_id":"c2","name":"write","result":[{"type":"text","text":"bad arguments"}],"is_error":true},` +
			`{"type":"user_input","content":[{"type":"text","text":"and?"}]}],` +
			`"tools":[{"type":"function","name":"read","description":"Reads.","parameters":{"type":"object"}}],` +
			`"generation_config":{"thinking_level":"high","thinking_summaries":"auto"}}`,
		"generate": `{"systemInstruction":{"parts":[{"text":"one\n\ntwo"}]},"contents":[` +
			`{"role":"user","parts":[{"inlineData":{"mimeType":"image/png","data":"UE5H"}},{"text":"File n.txt:\n\nnote\n\nlook"}]},` +
			`{"role":"model","parts":[{"text":"gone"}]},{"role":"model","parts":[{"text":"kept","thoughtSignature":"sig"}]},` +
			`{"role":"model","parts":[{"functionCall":{"name":"read","args":{"path":"a"}}},{"functionCall":{"name":"write","args":{}}}]},` +
			`{"role":"user","parts":[{"functionResponse":{"name":"read","response":{"output":"a picture\n(the pictures of this result are in the next message)"}}},{"functionResponse":{"name":"write","response":{"error":"bad arguments"}}}]},` +
			`{"role":"user","parts":[{"inlineData":{"mimeType":"image/png","data":"UE5H"}},{"text":"and?"}]}],` +
			`"tools":[{"functionDeclarations":[{"name":"read","description":"Reads.","parametersJsonSchema":{"type":"object"}}]}],` +
			`"generationConfig":{"thinkingConfig":{"includeThoughts":true,"thinkingLevel":"HIGH"}}}`,
		"bedrock": `{"system":[{"text":"one"},{"text":"two"},{"cachePoint":{"type":"default"}}],"messages":[` +
			`{"role":"user","content":[{"image":{"format":"png","source":{"bytes":"UE5H"}}},{"text":"File n.txt:\n\nnote\n\nlook"}]},` +
			`{"role":"assistant","content":[{"text":"gone"},{"kept":true},{"toolUse":{"toolUseId":"c1","name":"read","input":{"path":"a"}}},{"toolUse":{"toolUseId":"c2","name":"write","input":{}}}]},` +
			`{"role":"user","content":[{"toolResult":{"toolUseId":"c1","content":[{"image":{"format":"png","source":{"bytes":"UE5H"}}},{"text":"a picture"}],"status":"success"}},` +
			`{"toolResult":{"toolUseId":"c2","content":[{"text":"bad arguments"}],"status":"error"}},{"text":"and?"},{"cachePoint":{"type":"default"}}]}],` +
			`"toolConfig":{"tools":[{"toolSpec":{"name":"read","description":"Reads.","inputSchema":{"json":{"type":"object"}}}},{"cachePoint":{"type":"default"}}]},` +
			`"additionalModelRequestFields":{"output_config":{"effort":"high"},"thinking":{"type":"adaptive","display":"summarized"}}}`,
	} {
		w := wires[name]
		h := provider(t, w.cfg, w.model, nil)
		_, err := h.wire.read(strings.NewReader(carriedBy(name, streams[name][0].stream)), &answer{sink: Discard{}})
		if err != nil {
			t.Fatal(err)
		}
		origin := map[string]string{
			"anthropic": "anthropic api.anthropic.com", "responses": "openai api.openai.com gpt-9", "chat": "openai-compat 127.0.0.1:1 m", "ollama": "ollama 127.0.0.1:11434 m",
			"gemini": "gemini generativelanguage.googleapis.com", "generate": "vertex aiplatform.googleapis.com google", "bedrock": "bedrock bedrock-runtime.eu-north-1.amazonaws.com eu.anthropic.claude-test",
		}[name]
		kept := `[{"kept":true}]`
		if name == "generate" {
			kept = `[{"text":"kept","thoughtSignature":"sig"}]`
		}
		body, err := h.wire.request(Request{
			System: []string{"one", "two"}, Messages: conversation(origin, kept), Tools: tools, Effort: agentsapi.EffortHigh, Thinking: ThinkingAdaptive, Session: "s",
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s sends\n%s\nwant\n%s", name, got, want)
		}
	}
}

func TestOnlyAnthropicItselfIsAskedForEagerArguments(t *testing.T) {
	tools := []Tool{{Name: "read"}}
	for base, eager := range map[string]bool{"": true, "https://gateway.example": false} {
		h := provider(t, config.LauncherAIProvider{Type: config.ProviderAnthropic, BaseURL: base}, "claude-test", nil)
		body, err := h.wire.request(Request{Tools: tools, Thinking: ThinkingBudget, MaxOutput: 4000})
		if err != nil {
			t.Fatal(err)
		}
		sent := body.(anthropicRequest)
		if sent.Tools[0].Eager != eager {
			t.Errorf("%q: eager %v, want %v", base, sent.Tools[0].Eager, eager)
		}
		if *sent.Thinking != (anthropicThinking{Type: "enabled", Budget: 2000}) {
			t.Errorf("thinks with %+v within 4000 tokens", sent.Thinking)
		}
	}
}

func TestAModelThatCannotReasonIsNotAskedHow(t *testing.T) {
	for id, reasons := range map[string]bool{"gpt-4.1": false, "gpt-4o-mini": false, "gpt-9": true, "o7": true} {
		body, err := responses{model: id}.request(Request{Effort: agentsapi.EffortLow})
		if err != nil {
			t.Fatal(err)
		}
		if got := body.(responsesRequest); (got.Reasoning != nil) != reasons || (len(got.Include) > 0) != reasons {
			t.Errorf("%s is asked %+v", id, got)
		}
	}
}

func TestAnthropicTellsOfItsModel(t *testing.T) {
	cfg := config.LauncherAIProvider{Type: config.ProviderAnthropic, Models: []config.LauncherAIModel{{ID: "listed", ContextLimit: 1000, Capabilities: []string{"tools"}}}}
	for id, tc := range map[string]struct {
		body string
		want Info
	}{
		"new": {
			`{"max_input_tokens":1000000,"max_tokens":128000,"capabilities":{"image_input":{"supported":true},"thinking":{"supported":true,"types":{"enabled":{"supported":false},"adaptive":{"supported":true}}},"effort":{"supported":true,"low":{"supported":true},"max":{"supported":true},"xhigh":{"supported":false}}}}`,
			Info{Window: 1000000, MaxOutput: 128000, Thinking: ThinkingAdaptive, Efforts: []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortMax}},
		},
		"old": {
			`{"max_input_tokens":200000,"capabilities":{"thinking":{"types":{"enabled":{"supported":true}}},"effort":{"supported":false}}}`,
			Info{Window: 200000, Thinking: ThinkingBudget, Efforts: []agentsapi.Effort{}, Blind: true},
		},
		"listed": {`{"max_input_tokens":200000}`, Info{Window: 1000, Blind: true}},
		"bare":   {`{}`, Info{}},
	} {
		h := provider(t, cfg, id, func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet || r.URL.Path != "/v1/models/"+id || r.Header.Get("x-api-key") != "k" {
				t.Errorf("asked %s %s with %v", r.Method, r.URL, r.Header)
			}
			return says(200, tc.body), nil
		})
		if got, err := h.Info(t.Context()); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v (%v), want %+v", id, got, err, tc.want)
		}
	}
	for status, answered := range map[int]bool{http.StatusNotFound: true, http.StatusUnauthorized: false} {
		h := provider(t, cfg, "gone", func(*http.Request) (*http.Response, error) { return says(status, `{}`), nil })
		if got, err := h.Info(t.Context()); (err == nil) != answered || !reflect.DeepEqual(got, Info{}) {
			t.Errorf("a model that is told of with %d has %+v, %v", status, got, err)
		}
	}
	h := provider(t, config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://llm.example/v1", Models: []config.LauncherAIModel{{ID: "m", ContextLimit: 5}}}, "m", func(*http.Request) (*http.Response, error) {
		t.Error("asked a provider that tells nothing")
		return nil, errors.New("no")
	})
	if got, err := h.Info(t.Context()); err != nil || got.Window != 5 {
		t.Errorf("a listed model: %+v, %v", got, err)
	}
}

func TestWhatIsKnownOfAModel(t *testing.T) {
	at := config.LauncherAIProvider{Type: config.ProviderAnthropic}
	offered := catalogue.At(at.BaseURLOrDefault())
	i := slices.IndexFunc(offered, func(m catalogue.Model) bool { return m.Window > 0 && m.Sees && m.Price != nil && m.Price.Input > 0 })
	if i < 0 {
		t.Fatal("nothing is known of the models of Anthropic")
	}
	m := offered[i]
	in := func(p config.LauncherAIProvider, listed config.LauncherAIModel) config.LauncherAIProvider {
		p.Models = []config.LauncherAIModel{listed}
		return p
	}
	listed := config.LauncherAIModel{ID: m.ID, ContextLimit: 5, Capabilities: []string{"tools"}, Price: &config.LauncherAIModelPrice{Input: 1, Output: 2, CacheRead: new(0.1)}}
	price := &agentsapi.Price{Input: agentsapi.Dollar, Output: 2 * agentsapi.Dollar, CacheRead: agentsapi.Dollar / 10, CacheWrite: agentsapi.Dollar}
	unknown := config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://nowhere.example/v1"}
	for name, tc := range map[string]struct {
		cfg   config.LauncherAIProvider
		model string
		want  Info
	}{
		"in the catalogue": {at, m.ID, Info{Window: m.Window, MaxOutput: m.MaxOutput, Efforts: m.Efforts, Price: m.Price}},
		"in the config":    {in(at, listed), m.ID, Info{Window: 5, MaxOutput: m.MaxOutput, Efforts: m.Efforts, Blind: true, Price: price}},
		"in none":          {at, "no-such-model", Info{}},
		"of somebody else": {unknown, m.ID, Info{}},
		"on this computer": {config.LauncherAIProvider{Type: config.ProviderOllama}, "llama", Info{Price: &agentsapi.Price{}}},
	} {
		if got := Known(tc.cfg, tc.model); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
	h := provider(t, at, m.ID, func(*http.Request) (*http.Response, error) { return says(200, `{"max_input_tokens":77}`), nil })
	if got, err := h.Info(t.Context()); err != nil || got.Window != 77 || got.MaxOutput != m.MaxOutput || got.Price != m.Price && !got.Price.Same(*m.Price) {
		t.Errorf("the provider tells %+v, %v", got, err)
	}
}

func TestAProviderThatCannotBeAskedIsRefused(t *testing.T) {
	for name, cfg := range map[string]config.LauncherAIProvider{
		"an unknown kind":     {Type: "none such"},
		"no address":          {Type: config.ProviderOpenAICompat},
		"no region":           {Type: config.ProviderBedrock},
		"an address in clear": {Type: config.ProviderAnthropic, BaseURL: "http://models.example"},
	} {
		if _, err := New(cfg, "m", Options{Credential: keyOf("k")}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := New(config.LauncherAIProvider{Type: config.ProviderOllama}, "", Options{}); err == nil {
		t.Error("no model was accepted")
	}
	if _, err := New(config.LauncherAIProvider{Type: config.ProviderOpenAI}, "m", Options{}); !errors.Is(err, ErrKeyMissing) {
		t.Errorf("no key: %v", err)
	}
	h, err := New(config.LauncherAIProvider{Type: config.ProviderOpenAI}, "m", Options{Credential: keyOf(""), Transport: carrier(func(*http.Request) (*http.Response, error) {
		t.Error("asked without a key")
		return nil, errors.New("no")
	})})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Stream(t.Context(), Request{}, Discard{}); !errors.Is(err, ErrKeyMissing) {
		t.Errorf("an empty key: %v", err)
	}
}

func TestAHeaderThatNamesAVariableIsReadForEachRequest(t *testing.T) {
	const variable = "LYS_TEST_GATEWAY_KEY"
	var got []http.Header
	h := provider(t, config.LauncherAIProvider{
		Type: config.ProviderOpenAICompat, BaseURL: "http://127.0.0.1/v1", Headers: map[string]string{"Authorization": "$" + variable, "X-Price": "$5 a month"},
	}, "m", func(r *http.Request) (*http.Response, error) {
		got = append(got, r.Header)
		return says(200, "data: [DONE]\n"), nil
	})
	ask := func() error {
		_, err := h.Stream(t.Context(), Request{}, Discard{})
		return err
	}
	unset, ok := errors.AsType[*config.UnsetHeaderError](ask())
	if !ok || unset.Header != "Authorization" || unset.Variable != variable || len(got) != 0 {
		t.Fatalf("an unset variable: %v and %d requests, want none sent", unset, len(got))
	}
	for _, value := range []string{"Bearer one", "Bearer two"} {
		t.Setenv(variable, value)
		if err := ask(); err != nil {
			t.Fatal(err)
		}
		if sent := got[len(got)-1]; sent.Get("Authorization") != value || sent.Get("X-Price") != "$5 a month" {
			t.Errorf("sent %v, want %q and the other header as written", sent, value)
		}
	}
}

func TestASessionIsNamedByADigest(t *testing.T) {
	for _, session := range []string{"chat-1", ""} {
		h := provider(t, wires["chat"].cfg, "m", func(r *http.Request) (*http.Response, error) {
			want := ""
			if session != "" {
				want = sessionKey(session)
			}
			for _, name := range sessionHeaders {
				if got := r.Header.Get(name); got != want || session != "" && strings.Contains(got, session) {
					t.Errorf("session %q: %s is %q, want %q", session, name, got, want)
				}
			}
			return says(200, "data: [DONE]\n"), nil
		})
		if _, err := h.Stream(t.Context(), Request{Session: session}, Discard{}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAToolIsShownByTheResultThatIntroducesIt(t *testing.T) {
	req := Request{
		Tools: []Tool{{Name: "find"}, {Name: "added"}},
		Messages: []Message{{
			Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Result{Call: "1", Text: "added"}},
			Introduced: map[agentsapi.CallID][]string{"1": {"added", "gone"}},
		}},
	}
	for model, reference := range map[string]bool{"claude-test": true, "other": false} {
		body, err := anthropic{model: model}.request(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(data), `"content":[{"type":"tool_reference","tool_name":"added"}]`); got != reference || strings.Contains(string(data), `"defer_loading":true`) != reference {
			t.Errorf("%s is sent %s", model, data)
		}
	}
}

func TestTheClientSpeaksOverANetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" || r.Header.Get("Content-Type") != mediatype.JSON {
			t.Errorf("headers %v", r.Header)
		}
		_, _ = io.WriteString(w, streams["chat"][0].stream)
	}))
	defer srv.Close()
	h, err := New(config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: srv.URL + "/v1/"}, "m", Options{Credential: keyOf("k")})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.Stream(t.Context(), Request{}, Discard{}); err != nil || got.Stop != agentsapi.StopTools {
		t.Errorf("answered %+v, %v", got, err)
	}
}

func FuzzStream(f *testing.F) {
	for name, tcs := range streams {
		for _, tc := range tcs {
			f.Add(name, tc.stream)
		}
	}
	f.Fuzz(func(t *testing.T, name, stream string) {
		w, ok := wires[name]
		if !ok {
			return
		}
		h, err := New(w.cfg, w.model, Options{Credential: keyOf("k"), Transport: carrier(func(*http.Request) (*http.Response, error) { return says(200, carriedBy(name, stream)), nil })})
		if err != nil {
			t.Fatal(err)
		}
		var live heard
		reply, err := h.Stream(t.Context(), Request{}, &live)
		if err != nil {
			return
		}
		for _, p := range reply.Parts {
			if c, ok := p.(agentsapi.Call); ok && c.Incomplete != (reply.Stop != agentsapi.StopTools) {
				t.Errorf("an answer that stopped for %q has the call %+v", reply.Stop, c)
			}
		}
		if _, err := json.Marshal(conversationOf(h, reply)); err != nil {
			t.Errorf("what was answered cannot go back: %v", err)
		}
	})
}

func conversationOf(h *HTTP, reply Reply) any {
	body, _ := h.wire.request(Request{Messages: []Message{{Role: RoleAssistant, Parts: reply.Parts, Sent: reply.Sent}}})
	return body
}

// blanks is white space without an end.
type blanks struct{}

func (blanks) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}
