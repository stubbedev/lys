package model

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/internal/eventstream"
	"github.com/stubbedev/lys/agents/model/internal/eventstream/eventstreamtest"
	"github.com/stubbedev/lys/agents/model/internal/sigv4"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/mediatype"
)

var inFrankfurt = config.LauncherAIProvider{Type: config.ProviderBedrock, Region: "eu-central-1"}

func bodyOf(t *testing.T, h *HTTP, req Request) string {
	t.Helper()
	body, err := h.wire.request(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestARefusalSaysWhatItIsAndWhetherToAskAgain(t *testing.T) {
	gemini := config.LauncherAIProvider{Type: config.ProviderGemini}
	mistral := config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://api.mistral.ai/v1"}
	for name, tc := range map[string]struct {
		cfg               config.LauncherAIProvider
		status            int
		amzn, body        string
		kind, said        string
		again, isTooLarge bool
	}{
		"Gemini, a key refused": {cfg: gemini, status: 401, body: `{"error":{"code":"authentication","message":"No such key."}}`, kind: "authentication", said: "No such key."},
		"Gemini, too fast":      {cfg: gemini, status: 429, body: `{"error":{"code":"rate_limit_exceeded","message":"Slow down."}}`, kind: "rate_limit_exceeded", said: "Slow down.", again: true},
		"Gemini, a day's quota": {cfg: gemini, status: 429, body: `{"error":{"code":"quota_exceeded","message":"Come back tomorrow."}}`, kind: "quota_exceeded", said: "Come back tomorrow."},
		"Gemini, too long": {
			cfg: gemini, status: 400, body: `{"error":{"code":"invalid_request","message":"The input token count (9) exceeds the maximum number of tokens allowed (8)."}}`,
			kind: "invalid_request", said: "The input token count (9) exceeds the maximum number of tokens allowed (8).", isTooLarge: true,
		},
		"Bedrock, a key refused":     {cfg: inFrankfurt, status: 403, amzn: "AccessDeniedException:http://internal.amazon.com/coral/", body: `{"message":"Not yours."}`, kind: "AccessDeniedException", said: "Not yours."},
		"Bedrock, too fast":          {cfg: inFrankfurt, status: 429, amzn: "ThrottlingException", body: `{"message":"Slow down."}`, kind: "ThrottlingException", said: "Slow down.", again: true},
		"Bedrock, too long":          {cfg: inFrankfurt, status: 400, amzn: "ValidationException", body: `{"message":"Input is too long for requested model."}`, kind: "ValidationException", said: "Input is too long for requested model.", isTooLarge: true},
		"Bedrock, in a namespace":    {cfg: inFrankfurt, status: 400, amzn: "com.amazon.coral.validate#ValidationException", body: `{"message":"No."}`, kind: "ValidationException", said: "No."},
		"Gemini, as Google's others": {cfg: gemini, status: 400, body: `{"error":{"code":400,"message":"API key not valid.","status":"INVALID_ARGUMENT"}}`, kind: "INVALID_ARGUMENT", said: "API key not valid."},
		"Mistral, a key refused":     {cfg: mistral, status: 401, body: `{"object":"error","message":"No such key.","type":"invalid_key"}`, kind: "invalid_key", said: "No such key."},
		"a page":                     {cfg: mistral, status: 502, body: `<html>`, again: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := provider(t, tc.cfg, "m", func(*http.Request) (*http.Response, error) {
				resp := says(tc.status, tc.body)
				if tc.amzn != "" {
					resp.Header.Set("X-Amzn-Errortype", tc.amzn)
				}
				return resp, nil
			})
			_, err := h.Stream(t.Context(), Request{}, Discard{})
			refused, ok := errors.AsType[*Error](err)
			if !ok || refused.Kind != tc.kind || refused.Said != tc.said || refused.Status != tc.status {
				t.Fatalf("refused with %+v", err)
			}
			if _, again := Retryable(err); again != tc.again || TooLarge(err) != tc.isTooLarge {
				t.Errorf("asked again %v, too large %v", again, TooLarge(err))
			}
			logged := Loggable(err).Error()
			if !strings.Contains(logged, tc.kind) || tc.said != "" && strings.Contains(logged, tc.said) {
				t.Errorf("logged as %q", logged)
			}
		})
	}
}

func TestAnErrorWithinAStreamIsNoAnswer(t *testing.T) {
	exception := func(kind, payload string) string {
		return string(eventstreamtest.Frame(eventstream.Message{Headers: map[string]string{eventstream.MessageType: eventstream.TypeException, eventstream.ExceptionType: kind}, Payload: []byte(payload)}))
	}
	begun := converseEvents("contentBlockDelta {\"contentBlockIndex\":0,\"delta\":{\"text\":\"Once\"}}\n")
	gemini := wires["gemini"].cfg
	for name, tc := range map[string]struct {
		cfg    config.LauncherAIProvider
		stream string
		said   string
		again  bool
	}{
		"Gemini, overloaded":          {gemini, `data: {"error":{"code":"service_unavailable","message":"Later."},"event_type":"error"}`, "Later.", true},
		"Gemini, out of quota":        {gemini, `data: {"error":{"code":"quota_exceeded","message":"Tomorrow."},"event_type":"error"}`, "Tomorrow.", false},
		"Gemini, a call in shreds":    {gemini, `data: {"error":{"code":"malformed_function_call","message":"Shreds."},"event_type":"error"}`, "Shreds.", true},
		"Gemini, failed":              {gemini, `data: {"interaction":{"status":"failed"},"event_type":"interaction.completed"}`, "the answer ended as failed", false},
		"Bedrock, too fast":           {inFrankfurt, begun + exception("throttlingException", `{"message":"Slow down."}`), "Slow down.", true},
		"Bedrock, the model failed":   {inFrankfurt, begun + exception("modelStreamErrorException", `{"message":"Again."}`), "Again.", true},
		"Bedrock, unavailable":        {inFrankfurt, exception("serviceUnavailableException", `{"message":"Later."}`), "Later.", true},
		"Bedrock, a bad request":      {inFrankfurt, exception("validationException", `{"message":"No."}`), "No.", false},
		"Bedrock, an exception bare":  {inFrankfurt, exception("internalServerException", `oops`), "oops", true},
		"Bedrock, a call in shreds":   {inFrankfurt, converseEvents("messageStop {\"stopReason\":\"malformed_tool_use\"}\nmetadata {}\n"), "the answer of the model could not be read", true},
		"Bedrock, an error unmodeled": {inFrankfurt, string(eventstreamtest.Frame(eventstream.Message{Headers: map[string]string{eventstream.MessageType: eventstream.TypeError, eventstream.ErrorCode: "InternalError", eventstream.ErrorMessage: "Broken."}})), "Broken.", false},
	} {
		t.Run(name, func(t *testing.T) {
			h := provider(t, tc.cfg, "m", func(*http.Request) (*http.Response, error) { return says(200, tc.stream), nil })
			_, err := h.Stream(t.Context(), Request{}, Discard{})
			failed, ok := errors.AsType[*Error](err)
			if !ok || failed.Said != tc.said || failed.Provider != string(tc.cfg.Type) {
				t.Fatalf("failed with %+v", err)
			}
			if _, again := Retryable(err); again != tc.again {
				t.Errorf("asked again %v", again)
			}
			if logged := Loggable(err).Error(); failed.Kind == "" || !strings.HasSuffix(logged, "("+failed.Kind+")") || strings.Contains(logged, tc.said) {
				t.Errorf("logged as %q", logged)
			}
		})
	}
}

func TestAnEventThatIsCutOrWrongIsNoAnswer(t *testing.T) {
	whole := converseEvents(streams["bedrock"][0].stream)
	ask := func(cfg config.LauncherAIProvider, stream string) error {
		_, err := provider(t, cfg, "m", func(*http.Request) (*http.Response, error) { return says(200, stream), nil }).Stream(t.Context(), Request{}, Discard{})
		return err
	}
	if err := ask(inFrankfurt, whole[:100]); !errors.Is(err, ErrTruncated) {
		t.Errorf("cut within an event: %v", err)
	}
	if err := ask(inFrankfurt, strings.Replace(whole, "assistant", "assistent", 1)); err == nil || errors.Is(err, ErrTruncated) {
		t.Errorf("an event with another content than its checksum: %v", err)
	}
	if err := ask(wires["gemini"].cfg, strings.Replace(streams["gemini"][0].stream, `{"index":1,"event_type":"step.stop"}`, streamDone, 1)); !errors.Is(err, ErrTruncated) {
		t.Errorf("an answer of Gemini that is done before it is whole: %v", err)
	}
}

func TestEachKeyIsSentItsOwnWay(t *testing.T) {
	const id = "AKIDEXAMPLEEXAMPLE"
	for name, tc := range map[string]struct {
		cfg  config.LauncherAIProvider
		key  string
		want map[string]string
	}{
		"Gemini":                   {wires["gemini"].cfg, "k", map[string]string{"X-Goog-Api-Key": "k", "Authorization": ""}},
		"an API key of Bedrock":    {inFrankfurt, "bedrock-api-key-a:b", map[string]string{"Authorization": "Bearer bedrock-api-key-a:b", "X-Amz-Date": ""}},
		"an access key":            {inFrankfurt, id + ":secret/+", map[string]string{"X-Amz-Date": "20260102T030405Z", "X-Amz-Security-Token": ""}},
		"an access key for a time": {inFrankfurt, id + ":secret:token", map[string]string{"X-Amz-Date": "20260102T030405Z", "X-Amz-Security-Token": "token"}},
	} {
		t.Run(name, func(t *testing.T) {
			var sent http.Header
			h := provider(t, tc.cfg, "m", func(r *http.Request) (*http.Response, error) {
				sent = r.Header
				return says(500, ""), nil
			})
			if _, ok := h.wire.(bedrock); ok {
				signAt(h, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
			}
			h.credential = keyOf(tc.key)
			if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
				t.Fatal("a refusal is an answer")
			}
			for header, want := range tc.want {
				if got := sent.Get(header); got != want {
					t.Errorf("%s is %q, want %q", header, got, want)
				}
			}
			signed := strings.HasPrefix(sent.Get("Authorization"), "AWS4-HMAC-SHA256 Credential="+id+"/20260102/eu-central-1/bedrock/aws4_request, SignedHeaders=content-type;host;x-amz-date")
			if signed != strings.HasPrefix(tc.key, id) || strings.Contains(sent.Get("Authorization"), "secret") {
				t.Errorf("authorized with %q", sent.Get("Authorization"))
			}
		})
	}
	h := provider(t, config.LauncherAIProvider{Type: config.ProviderBedrock, BaseURL: "https://gateway.example"}, "m", func(*http.Request) (*http.Response, error) {
		t.Error("asked with a signature for no region")
		return nil, errors.New("no")
	})
	h.credential = keyOf(id + ":secret")
	if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
		t.Error("an access key without a region is taken")
	}
}

func TestTheModelsOfBedrockAreAskedAsTheirFamilyWants(t *testing.T) {
	picture := agentsapi.File{Name: "p.png", MIME: mediatype.PNG, Data: []byte("PNG")}
	history := []Message{
		{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Text{Text: "one"}}},
		{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Text{Text: "two"}}},
		{Role: RoleAssistant, Parts: agentsapi.Parts{agentsapi.Call{ID: "c", Tool: "t", Args: "{}"}}},
		{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Result{Call: "c", Status: agentsapi.StatusFailed, Files: []agentsapi.File{picture}}}},
	}
	const (
		image  = `{"image":{"format":"png","source":{"bytes":"UE5H"}}}`
		mark   = `{"cachePoint":{"type":"default"}}`
		asked  = `{"role":"user","content":[{"text":"one"},{"text":"two"}]},{"role":"assistant","content":[{"toolUse":{"toolUseId":"c","name":"t","input":{}}}]}`
		rich   = `{"role":"user","content":[{"toolResult":{"toolUseId":"c","content":[` + image + `],"status":"error"}}`
		tool   = `"toolConfig":{"tools":[{"toolSpec":{"name":"t","inputSchema":{"json":{"type":"object"}}}}`
		budget = `"inferenceConfig":{"maxTokens":4000},"additionalModelRequestFields":{"thinking":{"type":"enabled","budget_tokens":2000}}`
	)
	for id, want := range map[string]string{
		"us.anthropic.claude-sonnet-4-5-20250929-v1:0": `{"messages":[` + asked + `,` + rich + `]}],` + tool + `]},` + budget + `}`,
		"anthropic.claude-opus-4-5-20251101-v1:0":      `{"messages":[` + asked + `,` + rich + `,` + mark + `]}],` + tool + `,` + mark + `]},` + budget + `}`,
		"us.amazon.nova-2-lite-v1:0": `{"messages":[` + asked + `,` + rich + `,` + mark + `]}],` + tool + `]},"inferenceConfig":{"maxTokens":4000},` +
			`"additionalModelRequestFields":{"reasoningConfig":{"type":"enabled","maxReasoningEffort":"high"}}}`,
		"global.anthropic.claude-opus-5-5": `{"messages":[` + asked + `,` + rich + `,` + mark + `]}],` + tool + `,` + mark + `]},"inferenceConfig":{"maxTokens":4000},` +
			`"additionalModelRequestFields":{"output_config":{"effort":"high"},"thinking":{"type":"adaptive","display":"summarized"}}}`,
		"openai.gpt-oss-120b-1:0": `{"messages":[` + asked + `,{"role":"user","content":[{"toolResult":{"toolUseId":"c","content":[{"text":"(the pictures of this result are in the next message)"}]}},` + image + `]}],` +
			tool + `]},"inferenceConfig":{"maxTokens":4000},"outputConfig":{"effort":"high"}}`,
	} {
		h := provider(t, inFrankfurt, id, nil)
		req := Request{Messages: history, Tools: []Tool{{Name: "t", Schema: map[string]any{"type": "object"}}}, MaxOutput: 4000}
		if known := Known(inFrankfurt, id); len(known.Efforts) > 0 {
			req.Effort = agentsapi.EffortHigh
		}
		req.Thinking = Known(inFrankfurt, id).Thinking
		if got := bodyOf(t, h, req); got != want {
			t.Errorf("%s is sent\n%s\nwant\n%s", id, got, want)
		}
	}
}

func TestHowAModelOfBedrockThinks(t *testing.T) {
	for id, want := range map[string]Thinking{
		"anthropic.claude-3-haiku-20240307-v1:0":            ThinkingDefault,
		"anthropic.claude-3-5-sonnet-20241022-v2:0":         ThinkingDefault,
		"us.anthropic.claude-3-7-sonnet-20250219-v1:0":      ThinkingBudget,
		"anthropic.claude-sonnet-4-20250514-v1:0":           ThinkingBudget,
		"us.anthropic.claude-opus-4-1-20250805-v1:0":        ThinkingBudget,
		"global.anthropic.claude-haiku-4-5-20251001-v1:0":   ThinkingBudget,
		"anthropic.claude-opus-4-6-v1":                      ThinkingAdaptive,
		"global.anthropic.claude-opus-5-6":                  ThinkingAdaptive,
		"meta.llama4-maverick-17b-instruct-v1:0":            ThinkingDefault,
		"arn:aws:bedrock:us-east-1:1:inference-profile/any": ThinkingDefault,
	} {
		if got := familyOf(id).thinking; got != want {
			t.Errorf("%s thinks %q, want %q", id, got, want)
		}
	}
}

func TestEachVendorIsAskedForAnEffortItsOwnWay(t *testing.T) {
	const answered = `{"role":"assistant","content":"Yes","reasoning_content":"Hm"}`
	for name, tc := range map[string]struct {
		base   string
		effort agentsapi.Effort
		resent bool
		want   string
	}{
		"anyone":                          {"https://llm.example/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low"`},
		"anyone, not at all":              {"https://llm.example/v1", agentsapi.EffortNone, false, `"reasoning_effort":"none"`},
		"OpenRouter":                      {"https://openrouter.ai/api/v1", agentsapi.EffortHigh, false, `"reasoning":{"effort":"high"}`},
		"OpenRouter, by default":          {"https://openrouter.ai/api/v1", agentsapi.EffortDefault, false, ``},
		"Together":                        {"https://api.together.xyz/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low"`},
		"Together, not at all":            {"https://api.together.xyz/v1", agentsapi.EffortNone, false, `"reasoning":{"enabled":false}`},
		"DeepSeek":                        {"https://api.deepseek.com", agentsapi.EffortMax, false, `"reasoning_effort":"max"`},
		"DeepSeek, not at all":            {"https://api.deepseek.com", agentsapi.EffortNone, false, `"thinking":{"type":"disabled"}`},
		"Z.ai":                            {"https://api.z.ai/api/paas/v4", agentsapi.EffortHigh, false, `"reasoning_effort":"high","thinking":{"type":"enabled"}`},
		"Z.ai, by default":                {"https://api.z.ai/api/paas/v4", agentsapi.EffortDefault, false, ``},
		"Z.ai, after a thought":           {"https://api.z.ai/api/paas/v4", agentsapi.EffortDefault, true, `"thinking":{"type":"enabled","clear_thinking":false}`},
		"Z.ai, not at all":                {"https://open.bigmodel.cn/api/paas/v4", agentsapi.EffortNone, false, `"thinking":{"type":"disabled"}`},
		"Alibaba":                         {"https://dashscope-intl.aliyuncs.com/compatible-mode/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low","enable_thinking":true`},
		"Alibaba, by default":             {"https://dashscope-intl.aliyuncs.com/compatible-mode/v1", agentsapi.EffortDefault, false, ``},
		"Alibaba, not at all":             {"https://dashscope-intl.aliyuncs.com/compatible-mode/v1", agentsapi.EffortNone, false, `"enable_thinking":false`},
		"Vercel":                          {"https://ai-gateway.vercel.sh/v1", agentsapi.EffortLow, false, `"reasoning":{"effort":"low"}`},
		"io.net":                          {"https://api.intelligence.io.solutions/api/v1", agentsapi.EffortNone, false, `"reasoning":{"effort":"none"}`},
		"Fireworks":                       {"https://api.fireworks.ai/inference/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low"`},
		"Kimi for coding":                 {"https://api.kimi.ai/coding/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low"`},
		"Baseten":                         {"https://inference.baseten.co/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low","chat_template_args":{"enable_thinking":true}`},
		"Baseten, not at all":             {"https://inference.baseten.co/v1", agentsapi.EffortNone, false, `"reasoning_effort":"none","chat_template_args":{"enable_thinking":false}`},
		"Baseten, by default":             {"https://inference.baseten.co/v1", agentsapi.EffortDefault, false, ``},
		"OpenCode":                        {"https://opencode.ai/inference/openai/v1", agentsapi.EffortLow, false, `"reasoning_effort":"low"`},
		"one whose name ends as a vendor": {"https://notz.ai/v1", agentsapi.EffortNone, false, `"reasoning_effort":"none"`},
	} {
		h := provider(t, config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: tc.base}, "m", nil)
		req, sent := Request{Effort: tc.effort}, "null"
		if tc.resent {
			req.Messages = []Message{{Role: RoleAssistant, Sent: &Sent{Origin: h.wire.(chat).origin, Content: json.RawMessage(answered)}}}
			sent = "[" + answered + "]"
		}
		want := `{"model":"m","stream":true,"stream_options":{"include_usage":true},"messages":` + sent
		if tc.want != "" {
			want += "," + tc.want
		}
		if got := bodyOf(t, h, req); got != want+"}" {
			t.Errorf("%s is sent %s, want %s}", name, got, want)
		}
	}
}

func TestMiniMaxAtOpenCodeDecidesHowMuchItThinks(t *testing.T) {
	for effort, want := range map[agentsapi.Effort]string{
		agentsapi.EffortDefault: `"messages":null}`,
		agentsapi.EffortLow:     `"messages":null,"thinking":{"type":"adaptive"},"reasoning_split":true}`,
		agentsapi.EffortNone:    `"messages":null,"thinking":{"type":"disabled"}}`,
	} {
		h := provider(t, compatible("https://opencode.ai/inference/openai/v1"), "minimax-m4", nil)
		if got := bodyOf(t, h, Request{Effort: effort}); !strings.HasSuffix(got, want) {
			t.Errorf("with effort %q it is sent %s, want %s", effort, got, want)
		}
	}
}

func TestZaiStreamsTheArgumentsOfCalls(t *testing.T) {
	h := provider(t, compatible("https://api.z.ai/api/paas/v4"), "m", nil)
	if got := bodyOf(t, h, Request{Tools: []Tool{{Name: "read"}}}); !strings.Contains(got, `"tool_stream":true`) {
		t.Errorf("sent %s", got)
	}
}

func TestAThoughtGoesBackToTheVendorsThatWantIt(t *testing.T) {
	const stream = "data: {\"choices\":[{\"delta\":{\"reasoning\":\"Hm\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"Yes\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n"
	for _, base := range []string{"https://api.cerebras.ai/v1", "https://api.together.ai/v1", "https://openrouter.ai/api/v1"} {
		h := provider(t, config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: base}, "m", func(*http.Request) (*http.Response, error) { return says(200, stream), nil })
		got, err := h.Stream(t.Context(), Request{}, Discard{})
		if want := `{"role":"assistant","content":"Yes","reasoning":"Hm"}`; err != nil || got.Sent == nil || string(got.Sent.Content) != want {
			t.Errorf("%s gets back %+v, %v, want %s", base, got.Sent, err, want)
		}
	}
}

func TestTheModelsOfAProviderAreListed(t *testing.T) {
	const data = `{"data":[{"id":"a"},{"id":" "},{"id":"b"},{"id":"a"}]}`
	ab := []string{"a", "b"}
	for name, tc := range map[string]struct {
		cfg     config.LauncherAIProvider
		answers map[string]string
		want    []string
	}{
		"Anthropic": {config.LauncherAIProvider{Type: config.ProviderAnthropic}, map[string]string{"https://api.anthropic.com/v1/models": data}, ab},
		"OpenAI":    {config.LauncherAIProvider{Type: config.ProviderOpenAI}, map[string]string{"https://api.openai.com/v1/models": data}, ab},
		"a server":  {config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://llm.example/v1/"}, map[string]string{"https://llm.example/v1/models": data}, ab},
		"Ollama":    {config.LauncherAIProvider{Type: config.ProviderOllama}, map[string]string{"http://127.0.0.1:11434/api/tags": `{"models":[{"name":"a"},{"name":"b"}]}`}, ab},
		"Gemini": {config.LauncherAIProvider{Type: config.ProviderGemini}, map[string]string{
			"https://generativelanguage.googleapis.com/v1/models?pageSize=1000":                `{"models":[{"name":"models/a","supportedGenerationMethods":["generateContent"]},{"name":"models/embeds","supportedGenerationMethods":["embedContent"]}],"nextPageToken":"n&"}`,
			"https://generativelanguage.googleapis.com/v1/models?pageSize=1000&pageToken=n%26": `{"models":[{"name":"models/b","supportedGenerationMethods":["generateContent"]}]}`,
		}, ab},
		"Bedrock": {inFrankfurt, map[string]string{
			"https://bedrock.eu-central-1.amazonaws.com/foundation-models?byOutputModality=TEXT": `{"modelSummaries":[{"modelId":"a","inferenceTypesSupported":["ON_DEMAND"],"responseStreamingSupported":true},` +
				`{"modelId":"x","inferenceTypesSupported":["INFERENCE_PROFILE"],"responseStreamingSupported":true},{"modelId":"whole","inferenceTypesSupported":["ON_DEMAND"]}]}`,
			"https://bedrock.eu-central-1.amazonaws.com/inference-profiles?maxResults=1000": `{"inferenceProfileSummaries":[{"inferenceProfileId":"eu.x","status":"ACTIVE","models":[{"modelArn":"arn:aws:bedrock:eu-central-1::foundation-model/x"},{"modelArn":"arn:aws:bedrock:eu-north-1::foundation-model/x"}]},` +
				`{"inferenceProfileId":"eu.pictures","status":"ACTIVE","models":[{"modelArn":"arn:aws:bedrock:eu-central-1::foundation-model/pictures"}]}]}`,
		}, []string{"a", "eu.x"}},
	} {
		got, err := Models(t.Context(), tc.cfg, Options{Credential: keyOf("k"), Transport: carrier(func(r *http.Request) (*http.Response, error) {
			body, ok := tc.answers[r.URL.String()]
			if !ok || r.Method != http.MethodGet {
				t.Errorf("%s: asked %s %s", name, r.Method, r.URL)
			}
			return says(200, body), nil
		})})
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s lists %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

func TestAListThatCannotBeReadIsAnError(t *testing.T) {
	cfg := config.LauncherAIProvider{Type: config.ProviderGemini}
	for name, resp := range map[string]func() *http.Response{
		"refused":        func() *http.Response { return says(403, `{"error":{"code":"permission_denied","message":"No."}}`) },
		"no list":        func() *http.Response { return says(200, `<html>`) },
		"without an end": func() *http.Response { return says(200, `{"nextPageToken":"again"}`) },
		"too long": func() *http.Response {
			resp := says(200, "")
			resp.Body = io.NopCloser(io.LimitReader(blanks{}, maxListBody+1))
			return resp
		},
	} {
		if got, err := Models(t.Context(), cfg, Options{Credential: keyOf("k"), Transport: carrier(func(*http.Request) (*http.Response, error) { return resp(), nil })}); err == nil {
			t.Errorf("%s: listed %q", name, got)
		}
	}
}

func TestGeminiTellsOfItsModel(t *testing.T) {
	cfg := config.LauncherAIProvider{Type: config.ProviderGemini}
	h := provider(t, cfg, "gemini-new", func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/models/gemini-new" {
			t.Errorf("asked %s", r.URL)
		}
		return says(200, `{"name":"models/gemini-new","inputTokenLimit":1000,"outputTokenLimit":100,"thinking":true}`), nil
	})
	want := Info{Window: 1000, MaxOutput: 100, Thinking: ThinkingAdaptive, Efforts: geminiEfforts}
	if got, err := h.Info(t.Context()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("told %+v, %v, want %+v", got, err, want)
	}
}

func signAt(h *HTTP, at time.Time) {
	w := h.wire.(bedrock)
	w.now = func() time.Time { return at }
	h.wire = w
}

func TestTheHeadersOfTheConfigAreSigned(t *testing.T) {
	const key = "AKIDEXAMPLEEXAMPLE:secret"
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cfg := inFrankfurt
	cfg.Headers = map[string]string{"x-amz-custom": "a  b", "X-Title": "lys"}
	h := provider(t, cfg, "m", func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got := r.Header.Get("Authorization")
		if !strings.Contains(got, "SignedHeaders=content-type;host;x-amz-custom;x-amz-date,") {
			t.Errorf("authorized with %q", got)
		}
		keys, _ := awsKeys(key)
		again := r.Clone(t.Context())
		sigv4.Sign(again, body, keys, sigv4.Scope{Region: string(cfg.Region), Service: "bedrock"}, at)
		if want := again.Header.Get("Authorization"); got != want || r.Header.Get("X-Title") != "lys" {
			t.Errorf("what is sent has the signature %q, want %q", got, want)
		}
		return says(500, ""), nil
	})
	h.credential = keyOf(key)
	signAt(h, at)
	if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
		t.Error("a refusal is an answer")
	}
}

func TestAConfigThatAuthorizesItselfIsLeftAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		cfg    config.LauncherAIProvider
		header string
	}{
		"Bedrock":   {inFrankfurt, "Authorization"},
		"a server":  {wires["chat"].cfg, "Authorization"},
		"Anthropic": {wires["anthropic"].cfg, "X-Api-Key"},
		"Gemini":    {wires["gemini"].cfg, "X-Goog-Api-Key"},
	} {
		tc.cfg.Headers = map[string]string{strings.ToLower(tc.header): "its own"}
		h := provider(t, tc.cfg, "m", func(r *http.Request) (*http.Response, error) {
			if got := r.Header.Values(tc.header); !slices.Equal(got, []string{"its own"}) || r.Header.Get("X-Amz-Date") != "" {
				t.Errorf("%s: sent %q", name, got)
			}
			return says(500, ""), nil
		})
		h.credential = keyOf("AKIDEXAMPLEEXAMPLE:secret")
		if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
			t.Errorf("%s: a refusal is an answer", name)
		}
	}
}
