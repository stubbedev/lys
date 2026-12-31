package model

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/mediatype"
)

func compatible(base string) config.LauncherAIProvider {
	return config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: base}
}

var (
	atCopilot = compatible("https://api.githubcopilot.com")
	inBelgium = config.LauncherAIProvider{Type: config.ProviderVertex, Project: "my-project", Location: "europe-west1"}
	onAzure   = config.LauncherAIProvider{Type: config.ProviderAzure, BaseURL: "https://mine.openai.azure.com/"}
)

// routedTo is a model that the catalogue sends to a format at a provider.
func routedTo(t *testing.T, cfg config.LauncherAIProvider, wire catalogue.Wire) string {
	t.Helper()
	for _, m := range catalogue.At(catalogue.AddressOf(cfg)) {
		if m.Route.Wire == wire {
			return m.ID
		}
	}
	t.Fatalf("no model of %+v goes to %q", cfg, wire)
	return ""
}

func TestAModelIsAskedWhereItIsAndWithItsKey(t *testing.T) {
	const authorization, apiKey, goog, azureKey = "Authorization", "X-Api-Key", "X-Goog-Api-Key", "Api-Key"
	openCode, openCodeGo := compatible("https://opencode.ai/inference/openai/v1"), compatible("https://opencode.ai/inference/go/openai/v1")
	formerly := compatible("https://opencode.ai/zen/v1")
	dated := onAzure
	dated.APIVersion = "2025-04-01-preview"
	preview := onAzure
	preview.APIVersion = "preview"
	whole := onAzure
	whole.BaseURL = "https://mine.openai.azure.com/openai/v1/"
	worldwide := inBelgium
	worldwide.Location = "global"
	european := inBelgium
	european.Location = "eu"
	for name, tc := range map[string]struct {
		cfg     config.LauncherAIProvider
		model   string
		address string
		header  string
		key     string
	}{
		"Copilot":                      {atCopilot, "none such", "https://api.githubcopilot.com/chat/completions", authorization, "Bearer k"},
		"Copilot, Responses":           {atCopilot, routedTo(t, atCopilot, catalogue.WireResponses), "https://api.githubcopilot.com/responses", authorization, "Bearer k"},
		"Copilot, Messages":            {atCopilot, routedTo(t, atCopilot, catalogue.WireMessages), "https://api.githubcopilot.com/v1/messages", authorization, "Bearer k"},
		"OpenCode":                     {openCode, "none such", "https://opencode.ai/inference/openai/v1/chat/completions", authorization, "Bearer k"},
		"OpenCode, Responses":          {openCode, routedTo(t, openCode, catalogue.WireResponses), "https://opencode.ai/inference/openai/v1/responses", authorization, "Bearer k"},
		"OpenCode, Messages":           {openCode, routedTo(t, openCode, catalogue.WireMessages), "https://opencode.ai/inference/anthropic/v1/messages", apiKey, "k"},
		"OpenCode Go, Messages":        {openCodeGo, routedTo(t, openCodeGo, catalogue.WireMessages), "https://opencode.ai/inference/go/anthropic/v1/messages", apiKey, "k"},
		"OpenCode, its former address": {formerly, routedTo(t, formerly, catalogue.WireMessages), "https://opencode.ai/inference/anthropic/v1/messages", apiKey, "k"},
		"MiniMax":                      {config.LauncherAIProvider{Type: config.ProviderAnthropic, BaseURL: "https://api.minimax.io/anthropic"}, "MiniMax-M4", "https://api.minimax.io/anthropic/v1/messages", authorization, "Bearer k"},
		"Azure":                        {onAzure, "my-deployment", "https://mine.openai.azure.com/openai/v1/responses", azureKey, "k"},
		"Azure, Chat":                  {onAzure, routedTo(t, onAzure, catalogue.WireChat), "https://mine.openai.azure.com/openai/v1/chat/completions", azureKey, "k"},
		"Azure, the whole address":     {whole, "my-deployment", "https://mine.openai.azure.com/openai/v1/responses", azureKey, "k"},
		"Azure, a preview":             {preview, "my-deployment", "https://mine.openai.azure.com/openai/v1/responses?api-version=preview", azureKey, "k"},
		"Azure, of a date":             {dated, "my-deployment", "https://mine.openai.azure.com/openai/responses?api-version=2025-04-01-preview", azureKey, "k"},
		"Vertex, Claude": {
			inBelgium, "claude-opus-5-6@default", "https://europe-west1-aiplatform.googleapis.com/v1/projects/my-project/locations/europe-west1/publishers/anthropic/models/claude-opus-5-6@default:streamRawPredict",
			authorization, "Bearer k",
		},
		"Vertex, everywhere": {
			worldwide, "gemini-4-neon", "https://aiplatform.googleapis.com/v1/projects/my-project/locations/global/publishers/google/models/gemini-4-neon:streamGenerateContent?alt=sse",
			authorization, "Bearer k",
		},
		"Vertex, in Europe": {
			european, "gemini-4-neon", "https://aiplatform.eu.rep.googleapis.com/v1/projects/my-project/locations/eu/publishers/google/models/gemini-4-neon:streamGenerateContent?alt=sse",
			authorization, "Bearer k",
		},
		"LM Studio": {config.LauncherAIProvider{Type: config.ProviderLMStudio}, "m", "http://127.0.0.1:1234/v1/chat/completions", authorization, "Bearer k"},
	} {
		t.Run(name, func(t *testing.T) {
			h := provider(t, tc.cfg, tc.model, func(r *http.Request) (*http.Response, error) {
				if got := r.URL.String(); got != tc.address {
					t.Errorf("asked at %s, want %s", got, tc.address)
				}
				for _, header := range []string{authorization, apiKey, goog, azureKey} {
					want := ""
					if header == tc.header {
						want = tc.key
					}
					if got := r.Header.Get(header); got != want {
						t.Errorf("%s is %q, want %q", header, got, want)
					}
				}
				return says(500, ""), nil
			})
			if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
				t.Error("a refusal is an answer")
			}
		})
	}
	gemini := routedTo(t, openCode, catalogue.WireGenerate)
	h := provider(t, openCode, gemini, func(r *http.Request) (*http.Response, error) {
		if want := "https://opencode.ai/inference/google/v1beta/models/" + gemini + ":streamGenerateContent?alt=sse"; r.URL.String() != want || r.Header.Get(goog) != "k" {
			t.Errorf("asked at %s with %v, want %s", r.URL, r.Header, want)
		}
		return says(200, `data: {"candidates":[{"content":{"parts":[{"text":"Yes"}]},"finishReason":"STOP"}]}`), nil
	})
	if got, err := h.Stream(t.Context(), Request{}, Discard{}); err != nil || (agentsapi.Message{Parts: got.Parts}).Text() != "Yes" {
		t.Errorf("Gemini at OpenCode answers %+v, %v", got, err)
	}
}

func TestAnAzureDeploymentOfADateIsNamedInTheAddressOfItsChat(t *testing.T) {
	cfg := onAzure
	cfg.APIVersion = "2024-10-21"
	model := routedTo(t, cfg, catalogue.WireChat)
	h := provider(t, cfg, model, func(r *http.Request) (*http.Response, error) {
		if want := "https://mine.openai.azure.com/openai/deployments/" + model + "/chat/completions?api-version=2024-10-21"; r.URL.String() != want {
			t.Errorf("asked at %s, want %s", r.URL, want)
		}
		return says(500, ""), nil
	})
	if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
		t.Error("a refusal is an answer")
	}
}

func TestClaudeOnVertexIsNamedInTheAddressAlone(t *testing.T) {
	h := provider(t, inBelgium, "claude-opus-5-6@default", nil)
	want := `{"anthropic_version":"vertex-2023-10-16","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"hi"}],` +
		`"thinking":{"type":"adaptive","display":"summarized"},"output_config":{"effort":"low"},"cache_control":{"type":"ephemeral"}}`
	req := Request{Messages: []Message{{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Text{Text: "hi"}}}}, MaxOutput: 100, Effort: agentsapi.EffortLow, Thinking: h.known.Thinking}
	if got := bodyOf(t, h, req); got != want {
		t.Errorf("sent %s\nwant %s", got, want)
	}
}

func TestACallGoesBackWithTheIDThatItsModelGave(t *testing.T) {
	h := provider(t, inBelgium, "gemini-4-neon", nil)
	body := bodyOf(t, h, Request{Messages: []Message{
		{Role: RoleAssistant, Sent: &Sent{Origin: h.wire.(vertexGemini).contents.origin, Content: json.RawMessage(`[{"functionCall":{"id":"theirs","name":"a"}},{"functionCall":{"name":"b"}}]`)}, Parts: agentsapi.Parts{
			agentsapi.Call{ID: "theirs", Tool: "a"}, agentsapi.Call{ID: "ours", Tool: "b"},
		}},
		{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Result{Call: "theirs", Status: agentsapi.StatusOK, Text: "1"}, agentsapi.Result{Call: "ours", Status: agentsapi.StatusOK, Text: "2"}}},
	}})
	if want := `[{"functionResponse":{"id":"theirs","name":"a","response":{"output":"1"}}},{"functionResponse":{"name":"b","response":{"output":"2"}}}]`; !strings.Contains(body, want) {
		t.Errorf("sent %s, want %s in it", body, want)
	}
}

func TestAnAnswerOfAnotherFormatIsNotSentBack(t *testing.T) {
	origins := map[string]bool{}
	for _, id := range []string{"none such", routedTo(t, atCopilot, catalogue.WireResponses), routedTo(t, atCopilot, catalogue.WireMessages)} {
		switch w := provider(t, atCopilot, id, nil).wire.(type) {
		case chat:
			origins[w.origin] = true
		case responses:
			origins[w.origin] = true
		case anthropic:
			origins[w.origin] = true
		}
	}
	if len(origins) != 3 {
		t.Errorf("the formats of one provider are %v", origins)
	}
	if claude, gemini := newVertex("claude-a", "v").(vertexClaude), newVertex("gemini-a", "v").(vertexGemini); claude.messages.origin == gemini.contents.origin {
		t.Errorf("both formats of Vertex are %q", claude.messages.origin)
	}
}

func TestAVendorIsToldWhoAsks(t *testing.T) {
	for base, want := range map[string]map[string]string{
		"https://openrouter.ai/api/v1":     {"X-Title": "lys", "HTTP-Referer": "https://github.com/stubbedev/lys"},
		"https://ai-gateway.vercel.sh/v1":  {"X-Title": "lys", "HTTP-Referer": "https://github.com/stubbedev/lys"},
		"https://router.huggingface.co/v1": {"X-Title": "lys"},
		"https://api.cerebras.ai/v1":       {"X-Cerebras-3rd-Party-Integration": "lys"},
		"https://api.githubcopilot.com":    {"Copilot-Integration-Id": "vscode-chat", "User-Agent": "GitHubCopilotChat/0.32.4"},
		"https://llm.example/v1":           {"X-Title": "", "HTTP-Referer": "", "X-Initiator": "", "Copilot-Integration-Id": ""},
	} {
		cfg := compatible(base)
		cfg.Headers = map[string]string{"X-Own": "mine"}
		ask := func(cfg config.LauncherAIProvider) (sent http.Header) {
			h := provider(t, cfg, "m", func(r *http.Request) (*http.Response, error) {
				sent = r.Header
				return says(500, ""), nil
			})
			if _, err := h.Stream(t.Context(), Request{}, Discard{}); err == nil {
				t.Error("a refusal is an answer")
			}
			return sent
		}
		sent := ask(cfg)
		for name, value := range want {
			if sent.Get(name) != value || sent.Get("X-Own") != "mine" {
				t.Errorf("%s hears %s %q, want %q", base, name, sent.Get(name), value)
			}
		}
		cfg.Headers = map[string]string{"x-title": "another"}
		if got := ask(cfg).Values("X-Title"); !slices.Equal(got, []string{"another"}) {
			t.Errorf("%s hears the title %q in place of the one of the config", base, got)
		}
	}
}

func TestCopilotIsToldWhetherTheUserAsks(t *testing.T) {
	picture := agentsapi.File{Name: "p.png", MIME: mediatype.PNG, Data: []byte("PNG")}
	asks := Message{Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Text{Text: "go"}}}
	answers := Message{Role: RoleAssistant, Parts: agentsapi.Parts{agentsapi.Call{ID: "1", Tool: "look", Args: "{}"}}}
	for name, tc := range map[string]struct {
		messages       []Message
		initiator, see string
	}{
		"the user":              {[]Message{asks}, "user", ""},
		"the user, again":       {[]Message{asks, answers, {Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Result{Call: "1"}}}, asks}, "user", ""},
		"the agent":             {[]Message{asks, answers, {Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Result{Call: "1"}}}}, "agent", ""},
		"the user of a picture": {[]Message{{Role: RoleUser, Parts: agentsapi.Parts{picture}}}, "user", "true"},
		"a result of a picture": {[]Message{asks, answers, {Role: RoleUser, Parts: agentsapi.Parts{agentsapi.Result{Call: "1", Files: []agentsapi.File{picture}}}}}, "agent", "true"},
	} {
		h := provider(t, atCopilot, "m", func(r *http.Request) (*http.Response, error) {
			if got, see := r.Header.Get("X-Initiator"), r.Header.Get("Copilot-Vision-Request"); got != tc.initiator || see != tc.see {
				t.Errorf("%s: %q with pictures %q, want %q and %q", name, got, see, tc.initiator, tc.see)
			}
			return says(500, ""), nil
		})
		if _, err := h.Stream(t.Context(), Request{Messages: tc.messages}, Discard{}); err == nil {
			t.Error("a refusal is an answer")
		}
	}
}

func TestARefusedCredentialIsRenewedOnce(t *testing.T) {
	const good = "data: {\"choices\":[{\"delta\":{\"content\":\"Yes\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n"
	broken := errors.New("signed out")
	for name, tc := range map[string]struct {
		renewed string
		failed  error
		takes   string
		status  int
		asked   []string
		want    error
		ok      bool
	}{
		"renewed":           {renewed: "new", takes: "new", status: 401, asked: []string{"old", "new"}, ok: true},
		"renewed in vain":   {renewed: "new", takes: "none", status: 401, asked: []string{"old", "new"}},
		"the same again":    {renewed: "old", takes: "none", status: 401, asked: []string{"old"}},
		"not to be renewed": {failed: broken, takes: "none", status: 401, asked: []string{"old"}, want: broken},
		"another refusal":   {renewed: "new", takes: "new", status: 403, asked: []string{"old"}},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			h, err := New(compatible("https://llm.example/v1"), "m", Options{
				Credential: func(_ context.Context, refused string) (Credential, error) {
					if refused == "" {
						return Credential{Key: "old", Headers: map[string]string{"X-Org": "org"}}, nil
					}
					if refused != "old" {
						t.Errorf("refused was %q", refused)
					}
					return Credential{Key: tc.renewed}, tc.failed
				},
				Transport: carrier(func(r *http.Request) (*http.Response, error) {
					key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
					if body, err := io.ReadAll(r.Body); err != nil || !strings.Contains(string(body), `"model":"m"`) {
						t.Errorf("sent %s, %v", body, err)
					}
					if (r.Header.Get("X-Org") == "org") != (key == "old") {
						t.Errorf("%q goes with %v", key, r.Header)
					}
					asked = append(asked, key)
					if key == tc.takes {
						return says(200, good), nil
					}
					return says(tc.status, ""), nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = h.Stream(t.Context(), Request{}, Discard{})
			refused, _ := errors.AsType[*Error](err)
			if (err == nil) != tc.ok || !tc.ok && refused == nil || tc.want != nil && !errors.Is(err, tc.want) || !slices.Equal(asked, tc.asked) {
				t.Errorf("asked with %q: %v", asked, err)
			}
		})
	}
}

func TestAServerOfThisMachineDoesWithoutAKey(t *testing.T) {
	missing := func(context.Context, string) (Credential, error) { return Credential{}, ErrKeyMissing }
	for name, tc := range map[string]struct {
		cfg        config.LauncherAIProvider
		credential CredentialSource
		ok         bool
	}{
		"llama.cpp":                    {config.LauncherAIProvider{Type: config.ProviderLlamaCpp}, missing, true},
		"a server here":                {compatible("http://127.0.0.1:9000/v1"), missing, true},
		"a server here, nobody to ask": {compatible("http://localhost:9000/v1"), nil, true},
		"a locked keyring":             {compatible("http://127.0.0.1:9000/v1"), func(context.Context, string) (Credential, error) { return Credential{}, errors.New("locked") }, false},
		"a server elsewhere":           {compatible("https://llm.example/v1"), missing, false},
		"Vertex":                       {inBelgium, missing, false},
	} {
		ids, err := Models(t.Context(), tc.cfg, Options{Credential: tc.credential, Transport: carrier(func(r *http.Request) (*http.Response, error) {
			if len(r.Header.Values("Authorization")) > 0 {
				t.Errorf("%s: authorized with %q", name, r.Header.Get("Authorization"))
			}
			return says(200, `{"data":[{"id":"a"}]}`), nil
		})})
		if (err == nil) != tc.ok || tc.ok && !slices.Equal(ids, []string{"a"}) {
			t.Errorf("%s: %q, %v", name, ids, err)
		}
	}
}

func TestTheModelsBehindAGatewayAreListedAtItsOwnAddress(t *testing.T) {
	dated := onAzure
	dated.APIVersion = "2024-10-21"
	for name, tc := range map[string]struct {
		cfg     config.LauncherAIProvider
		address string
	}{
		"OpenCode":                     {compatible("https://opencode.ai/inference/openai/v1"), "https://opencode.ai/inference/v1/models"},
		"OpenCode Go":                  {compatible("https://opencode.ai/inference/go/openai/v1"), "https://opencode.ai/inference/go/v1/models"},
		"OpenCode, its former address": {compatible("https://opencode.ai/zen/v1"), "https://opencode.ai/zen/v1/models"},
		"Azure":                        {onAzure, "https://mine.openai.azure.com/openai/v1/models"},
		"Azure, of a date":             {dated, "https://mine.openai.azure.com/openai/models?api-version=2024-10-21"},
		"Copilot":                      {atCopilot, "https://api.githubcopilot.com/models"},
	} {
		got, err := Models(t.Context(), tc.cfg, Options{Credential: keyOf("k"), Transport: carrier(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != tc.address {
				t.Errorf("%s: asked %s, want %s", name, r.URL, tc.address)
			}
			return says(200, `{"data":[{"id":"a"}]}`), nil
		})})
		if err != nil || !slices.Equal(got, []string{"a"}) {
			t.Errorf("%s lists %q, %v", name, got, err)
		}
	}
	answers := map[bool]int{true: 200, false: 403}
	for allowed, status := range answers {
		got, err := Models(t.Context(), inBelgium, Options{Credential: keyOf("k"), Transport: carrier(func(r *http.Request) (*http.Response, error) {
			if want := "https://europe-west1-aiplatform.googleapis.com/v1/projects/my-project/locations/europe-west1/endpoints?pageSize=1"; r.URL.String() != want {
				t.Errorf("asked %s, want %s", r.URL, want)
			}
			return says(status, `{}`), nil
		})})
		if (err == nil) != allowed || allowed != (len(got) > 0) {
			t.Errorf("Vertex, allowed %v, lists %d models, %v", allowed, len(got), err)
		}
	}
}

func TestHowAModelThatIsRoutedThinks(t *testing.T) {
	for _, tc := range []struct {
		cfg  config.LauncherAIProvider
		id   string
		want Thinking
	}{
		{atCopilot, "claude-opus-5.6", ThinkingAdaptive},
		{atCopilot, "claude-haiku-4.5", ThinkingBudget},
		{atCopilot, routedTo(t, atCopilot, catalogue.WireResponses), ThinkingDefault},
		{inBelgium, "claude-opus-4-5@20251101", ThinkingBudget},
		{inBelgium, "claude-opus-5-6@default", ThinkingAdaptive},
		{inBelgium, "gemini-4-neon", ThinkingAdaptive},
		{inBelgium, "claude-unheard-of", ThinkingDefault},
		{compatible("https://opencode.ai/inference/go/openai/v1"), "qwen4-max", ThinkingDefault},
	} {
		h := provider(t, tc.cfg, tc.id, func(r *http.Request) (*http.Response, error) {
			t.Errorf("%s: asked %s", tc.id, r.URL)
			return nil, errors.New("no")
		})
		if got, err := h.Info(t.Context()); err != nil || got.Thinking != tc.want {
			t.Errorf("%s thinks %q, %v, want %q", tc.id, got.Thinking, err, tc.want)
		}
	}
}
