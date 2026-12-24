package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher"
)

const aiTestNow = "2026-12-15T09:30:00Z"

func aiNow() time.Time {
	t, _ := time.Parse(time.RFC3339, aiTestNow)
	return t
}

type fakeAIProvider struct {
	mu     sync.Mutex
	calls  []aiProviderCall
	run    func(call int, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error)
	runCtx func(ctx context.Context, call int, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error)
}

type aiProviderCall struct {
	messages []AIMessage
	tools    []AITool
}

func (f *fakeAIProvider) stream(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	f.mu.Lock()
	idx := len(f.calls)
	f.calls = append(f.calls, aiProviderCall{messages: slices.Clone(messages), tools: slices.Clone(tools)})
	run, runCtx := f.run, f.runCtx
	f.mu.Unlock()
	if runCtx != nil {
		return runCtx(ctx, idx, messages, tools, emit)
	}
	if run != nil {
		return run(idx, messages, tools, emit)
	}
	emit("answer")
	return AIMessage{Role: "assistant", Content: "answer"}, nil
}

func (f *fakeAIProvider) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func testAI(t *testing.T, cfg config.LauncherAIConfig, provider aiProvider, d AIDeps) *AI {
	t.Helper()
	if len(cfg.Providers) == 0 {
		cfg.Providers = []config.LauncherAIProvider{{Name: "fake", Kind: config.ProviderOllama, Model: "model-1"}}
	}
	if cfg.Provider == "" {
		cfg.Provider = cfg.Providers[0].Name
	}
	if d.Now == nil {
		d.Now = aiNow
	}
	if d.providerFactory == nil {
		d.providerFactory = func(config.LauncherAIProvider, func(context.Context) (string, error), time.Duration) (aiProvider, error) {
			return provider, nil
		}
	}
	ai := NewAI(cfg, d)
	if ai == nil {
		t.Fatal("NewAI returned nil")
	}
	return ai
}

type fakeAIKeyring struct {
	mu      sync.Mutex
	keys    map[string][]byte
	lookups int
	err     error
}

func (k *fakeAIKeyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.lookups++
	if k.err != nil {
		return nil, false, k.err
	}
	value, ok := k.keys[attrs["provider"]]
	return value, ok, nil
}

func (k *fakeAIKeyring) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.lookups
}

func previewUpdates(t *testing.T, e Entry) []string {
	t.Helper()
	var updates []string
	err := e.Preview.Stream(context.Background(), func(c launcher.PreviewContent) {
		updates = append(updates, c.Text)
	})
	if err != nil {
		t.Fatal(err)
	}
	return updates
}

type fakeToolSession struct {
	mu        sync.Mutex
	tools     []AITool
	resources []AIResource
	calls     []string
	args      []json.RawMessage
	result    string
	err       error
	call      func(ctx context.Context, name string, args json.RawMessage) (string, error)
	refresh   func()
	read      func(ctx context.Context, uri string) (string, error)
	dead      bool
	closed    bool
}

func (s *fakeToolSession) Tools() []AITool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tools)
}

func (s *fakeToolSession) Resources() []AIResource {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.resources)
}

func (s *fakeToolSession) ReadResource(ctx context.Context, uri string) (string, error) {
	s.mu.Lock()
	read := s.read
	s.mu.Unlock()
	if read == nil {
		return "", errors.New("not found")
	}
	return read(ctx, uri)
}

func (s *fakeToolSession) Refresh(context.Context) error {
	s.mu.Lock()
	refresh := s.refresh
	s.mu.Unlock()
	if refresh != nil {
		refresh()
	}
	return nil
}

func (s *fakeToolSession) Alive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.dead
}

func (s *fakeToolSession) setTools(tools []AITool) {
	s.mu.Lock()
	s.tools = slices.Clone(tools)
	s.mu.Unlock()
}

func (s *fakeToolSession) setDead() {
	s.mu.Lock()
	s.dead = true
	s.mu.Unlock()
}

func (s *fakeToolSession) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	s.mu.Lock()
	s.calls = append(s.calls, name)
	s.args = append(s.args, slices.Clone(args))
	call, result, err := s.call, s.result, s.err
	s.mu.Unlock()
	if call != nil {
		return call(ctx, name, args)
	}
	if err != nil {
		return "", err
	}
	return result, nil
}

func (s *fakeToolSession) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func (s *fakeToolSession) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *fakeToolSession) callNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

type fakeAITools struct {
	mu      sync.Mutex
	session *fakeToolSession
	open    func(call int) (AIToolSession, error)
	opens   int
}

func (f *fakeAITools) Open(ctx context.Context) (AIToolSession, error) {
	f.mu.Lock()
	f.opens++
	idx := f.opens
	open := f.open
	session := f.session
	f.mu.Unlock()
	if open != nil {
		return open(idx)
	}
	return session, nil
}

func (f *fakeAITools) openCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens
}

func TestAIChatStreamsInPreviewIsSearchableAndIsDeletedWithItsRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chats.json")
	store := NewAIChatStore(path, aiNow)
	provider := &fakeAIProvider{run: func(_ int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		emit("hello ")
		emit("world")
		return AIMessage{Role: "assistant", Content: "hello world"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store})
	push, ok := ai.Ask("hi there").(Push)
	if !ok || push.Level == nil {
		t.Fatalf("Ask = %#v, want a chat level", ai.Ask("hi there"))
	}
	rows := loaded(t, &aiChatLevel{s: push.Level.Providers[0].(*aiChatLevel).s})
	if len(rows) != 1 || rows[0].Title != "hi there" {
		t.Fatalf("chat rows %+v", rows)
	}
	updates := previewUpdates(t, rows[0])
	if len(updates) < 2 || !strings.Contains(updates[0], "AI: hello") || !strings.Contains(updates[len(updates)-1], "AI: hello world") {
		t.Errorf("streamed preview updates %q", updates)
	}
	if provider.callCount() != 1 {
		t.Errorf("provider called %d times, want once", provider.callCount())
	}
	if got := actionTitled(t, push.Level.Providers[0].(*aiChatLevel).Actions(rows[0]), i18n.T("launcher-action-copy")).Run(context.Background()); got != (Copy{Text: "hello world"}) {
		t.Errorf("Copy = %#v", got)
	}

	reopened := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: NewAIChatStore(path, aiNow)})
	chatRows := loaded(t, reopened)
	if len(chatRows) != 2 || chatRows[0].Title != i18n.T("launcher-ai-new-chat") || chatRows[1].Title != "hi there" || !strings.Contains(chatRows[1].Keywords, "hello world") {
		t.Fatalf("persisted chat rows %+v", chatRows)
	}
	chatRows = chatRows[1:]
	if len(loaded(t, &aiChatLevel{s: push.Level.Providers[0].(*aiChatLevel).s})) != 1 {
		t.Error("the level lost its answer row")
	}
	if _, ok := actionTitled(t, reopened.Actions(loaded(t, reopened)[0]), i18n.T("launcher-action-new-chat")).Run(context.Background()).(Push); !ok {
		t.Error("New Chat did not enter a chat level")
	}
	open := actionTitled(t, reopened.Actions(chatRows[0]), i18n.T("launcher-action-open"))
	if _, ok := open.Run(context.Background()).(Push); !ok {
		t.Errorf("Open = %#v, want a chat level", open.Run(context.Background()))
	}
	del := actionTitled(t, reopened.Actions(chatRows[0]), i18n.T("launcher-action-delete-chat"))
	if del.Key != ActionKeyDelete {
		t.Error("Delete Chat is not on Ctrl+Backspace")
	}
	if _, ok := del.Run(context.Background()).(Reload); !ok {
		t.Fatal("Delete Chat did not reload")
	}
	if rows := loaded(t, reopened); len(rows) != 1 || rows[0].ID != aiNewChatEntryID {
		t.Errorf("rows after Delete Chat %+v", rows)
	}
	gone := actionTitled(t, reopened.Actions(chatRows[0]), i18n.T("launcher-action-open")).Run(context.Background())
	if f, ok := gone.(Failed); !ok || f.Summary != i18n.T("launcher-ai-chat-gone", i18n.Str("title", "hi there")) || !errors.Is(f.Err, errAIChatGone) {
		t.Errorf("Open on a deleted chat = %#v, want it said gone", gone)
	}
}

func TestAIFollowUpKeepsTheConversationAndCallsTools(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	toolSession := &fakeToolSession{
		tools:  []AITool{{Name: "mail.archive", Description: "Archive mail", InputSchema: map[string]any{"type": "object"}}},
		result: "archived 3 messages",
	}
	tools := &fakeAITools{session: toolSession}
	provider := &fakeAIProvider{run: func(call int, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
		switch call {
		case 0:
			if len(tools) != 1 || tools[0].Name != "mail.archive" {
				t.Errorf("tools offered = %+v", tools)
			}
			if len(messages) != 1 || messages[0].Content != "archive today" {
				t.Errorf("messages = %+v", messages)
			}
			return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "c1", Name: "mail.archive", Arguments: json.RawMessage(`{"query":"today"}`)}}}, nil
		case 1:
			if len(messages) != 3 || messages[2].Role != "tool" || messages[2].Content != "archived 3 messages" || messages[2].ToolCallID != "c1" {
				t.Errorf("messages after tool = %+v", messages)
			}
			emit("Archived.")
			return AIMessage{Role: "assistant", Content: "Archived."}, nil
		default:
			if len(messages) != 5 || messages[0].Content != "archive today" || messages[1].Role != "assistant" || len(messages[1].ToolCalls) != 1 || messages[2].Role != "tool" || messages[3].Content != "Archived." || messages[4].Role != "user" || messages[4].Content != "and yesterday" {
				t.Errorf("follow-up messages = %+v", messages)
			}
			emit("Done.")
			return AIMessage{Role: "assistant", Content: "Done."}, nil
		}
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
	push := ai.Ask("archive today").(Push)
	providerInLevel := push.Level.Providers[0].(*aiChatLevel)
	row := loaded(t, providerInLevel)[0]
	updates := previewUpdates(t, row)
	if len(updates) == 0 || !strings.Contains(updates[len(updates)-1], "Archived.") {
		t.Fatalf("streamed preview %q", updates)
	}
	if !slices.Equal(toolSession.callNames(), []string{"mail.archive"}) || string(toolSession.args[0]) != `{"query":"today"}` || toolSession.isClosed() {
		t.Errorf("tool calls %q, args %q, closed %v", toolSession.callNames(), toolSession.args, toolSession.isClosed())
	}
	if tools.openCount() != 1 {
		t.Errorf("tool session opened %d times, want once", tools.openCount())
	}
	if rep, ok := push.Level.Submit(context.Background(), "and yesterday").(Replace); !ok || rep.Level == nil {
		t.Fatal("a follow-up did not replace the chat level")
	}
	row = loaded(t, providerInLevel)[0]
	previewUpdates(t, row)
	if provider.callCount() != 3 {
		t.Errorf("provider called %d times, want two rounds and the follow-up", provider.callCount())
	}
	if tools.openCount() != 1 {
		t.Errorf("the follow-up opened the tool session again: %d opens", tools.openCount())
	}
	chats, err := store.List()
	if err != nil || len(chats) != 1 || len(chats[0].Messages) != 6 || chats[0].Messages[3].Content != "Archived." || chats[0].Messages[5].Content != "Done." {
		t.Fatalf("saved chat %+v, %v", chats, err)
	}
	if step := chats[0].Messages[2]; step.Role != "tool" || step.Name != "mail.archive" || step.Status != aiToolStatusOK || step.Content != "archived 3 messages" {
		t.Errorf("stored tool step %+v", step)
	}
}

func TestAIProviderReadsAHeaderThatNamesAVariableForEachRequest(t *testing.T) {
	var got []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Clone())
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\ndata: [DONE]\n")
	}))
	defer srv.Close()
	const variable = "LYS_SHELL_TEST_GATEWAY_KEY"
	cfg := config.LauncherAIProvider{
		Name: "gw", Kind: config.ProviderOpenAICompat, URL: srv.URL + "/v1", Model: "m",
		Headers: map[string]string{"Authorization": "$" + variable, "X-Price": "$5 a month"},
	}
	p, err := newHTTPAIProvider(cfg, time.Second, func(context.Context) (string, error) { return "k", nil })
	if err != nil {
		t.Fatal(err)
	}
	ask := func() error {
		_, err := p.stream(context.Background(), []AIMessage{{Role: "user", Content: "hello"}}, nil, nil)
		return err
	}
	unset, ok := errors.AsType[*config.UnsetHeaderError](ask())
	if !ok || unset.Header != "Authorization" || unset.Variable != variable || len(got) != 0 {
		t.Fatalf("an unset variable: got %v and %d requests, want none sent", unset, len(got))
	}
	want := i18n.T("launcher-ai-header-unset", i18n.Str("header", "Authorization"), i18n.Str("variable", variable))
	if text := aiChatErrorText(fmt.Errorf("ask: %w", unset)); !strings.HasSuffix(text, want) || !strings.Contains(text, variable) {
		t.Errorf("the chat says %q, want %q", text, want)
	}
	for _, value := range []string{"Bearer one", "Bearer two"} {
		t.Setenv(variable, value)
		if err := ask(); err != nil {
			t.Fatal(err)
		}
		if sent := got[len(got)-1]; sent.Get("Authorization") != value || sent.Get("X-Price") != "$5 a month" {
			t.Errorf("sent %v, want the variable's %q and the other header as written", sent, value)
		}
	}
}

func TestAIProviderNamesTheChatInItsSessionHeaders(t *testing.T) {
	for _, tc := range []struct {
		name, chatID string
	}{
		{"a chat's request", "chat-1"},
		{"a request outside a chat", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got http.Header
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Clone()
				_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\ndata: [DONE]\n")
			}))
			defer srv.Close()
			cfg := config.LauncherAIProvider{Name: "go", Kind: config.ProviderOpenAICompat, URL: srv.URL + "/v1", Model: "m"}
			p, err := newHTTPAIProvider(cfg, time.Second, func(context.Context) (string, error) { return "k", nil })
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.stream(WithAIChatID(context.Background(), tc.chatID), []AIMessage{{Role: "user", Content: "hello"}}, nil, nil); err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.chatID != "" {
				want = aiSessionKey(tc.chatID)
			}
			for _, name := range aiSessionHeaders {
				if got.Get(name) != want {
					t.Errorf("%s = %q, want %q", name, got.Get(name), want)
				}
			}
			if tc.chatID != "" && strings.Contains(want, tc.chatID) {
				t.Errorf("the session key %q shows the chat id", want)
			}
		})
	}
}

func TestAIProviderHTTPFakes(t *testing.T) {
	t.Run("anthropic streams and reads its key from the Secret Service only when asked", func(t *testing.T) {
		keys := &fakeAIKeyring{keys: map[string][]byte{"claude": []byte("sk-ant")}}
		var requests int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "sk-ant" || r.Header.Get("anthropic-version") == "" {
				t.Errorf("request path %q headers %v", r.URL.Path, r.Header)
			}
			var body struct {
				Model    string `json:"model"`
				Stream   bool   `json:"stream"`
				Messages []struct {
					Role string `json:"role"`
				} `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "claude-test" || !body.Stream || len(body.Messages) != 1 || body.Messages[0].Role != "user" {
				t.Errorf("anthropic body %+v, %v", body, err)
			}
			_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi \"}}\n\n")
			_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"there\"}}\n\n")
		}))
		defer srv.Close()
		cfg := config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "claude", Kind: config.ProviderAnthropic, URL: srv.URL, Model: "claude-test"}}, TimeoutSeconds: 5}
		ai := NewAI(cfg, AIDeps{Secrets: keys, Chats: NewAIChatStore("", aiNow), Now: aiNow})
		if ai == nil || keys.count() != 0 || requests != 0 {
			t.Fatalf("creating AI read %d keys and sent %d requests", keys.count(), requests)
		}
		push := ai.Ask("hello").(Push)
		if keys.count() != 0 || requests != 0 {
			t.Fatalf("asking before the answer streamed read %d keys and sent %d requests", keys.count(), requests)
		}
		row := loaded(t, push.Level.Providers[0].(*aiChatLevel))[0]
		updates := previewUpdates(t, row)
		if len(updates) < 2 || !strings.Contains(updates[len(updates)-1], "Hi there") {
			t.Errorf("anthropic preview %q", updates)
		}
		if keys.count() != 1 || requests != 1 {
			t.Errorf("key lookups %d, requests %d, want one each", keys.count(), requests)
		}
	})

	t.Run("openai-compatible streams with bearer auth", func(t *testing.T) {
		keys := &fakeAIKeyring{keys: map[string][]byte{"gpt": []byte("sk-openai")}}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-openai" {
				t.Errorf("request path %q headers %v", r.URL.Path, r.Header)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != "gpt-test" || body["stream"] != true {
				t.Errorf("openai body %+v, %v", body, err)
			}
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\ndata: [DONE]\n")
		}))
		defer srv.Close()
		cfg := config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "gpt", Kind: config.ProviderOpenAI, URL: srv.URL + "/v1", Model: "gpt-test"}}}
		ai := NewAI(cfg, AIDeps{Secrets: keys, Chats: NewAIChatStore("", aiNow), Now: aiNow})
		push := ai.Ask("hello").(Push)
		updates := previewUpdates(t, loaded(t, push.Level.Providers[0].(*aiChatLevel))[0])
		if len(updates) < 2 || !strings.Contains(updates[len(updates)-1], "Hello") {
			t.Errorf("openai preview %q", updates)
		}
		if keys.count() != 1 {
			t.Errorf("key lookups %d, want 1", keys.count())
		}
	})

	t.Run("ollama streams locally without a key", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/chat" || r.Header.Get("Authorization") != "" {
				t.Errorf("request path %q headers %v", r.URL.Path, r.Header)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != "llama" || body["stream"] != true {
				t.Errorf("ollama body %+v, %v", body, err)
			}
			_, _ = io.WriteString(w, "{\"message\":{\"role\":\"assistant\",\"content\":\"Yo\"},\"done\":false}\n")
			_, _ = io.WriteString(w, "{\"message\":{\"role\":\"assistant\",\"content\":\"!\"},\"done\":true}\n")
		}))
		defer srv.Close()
		cfg := config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "local", Kind: config.ProviderOllama, URL: srv.URL, Model: "llama"}}}
		ai := NewAI(cfg, AIDeps{Chats: NewAIChatStore("", aiNow), Now: aiNow})
		push := ai.Ask("hello").(Push)
		updates := previewUpdates(t, loaded(t, push.Level.Providers[0].(*aiChatLevel))[0])
		if len(updates) < 2 || !strings.Contains(updates[len(updates)-1], "Yo!") {
			t.Errorf("ollama preview %q", updates)
		}
	})

	t.Run("a missing key sends nothing and a failed request says so", func(t *testing.T) {
		var requests int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			http.Error(w, "nope", http.StatusInternalServerError)
		}))
		defer srv.Close()
		cfg := config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "claude", Kind: config.ProviderAnthropic, URL: srv.URL, Model: "m"}}}
		ai := NewAI(cfg, AIDeps{Secrets: &fakeAIKeyring{}, Chats: NewAIChatStore("", aiNow), Now: aiNow})
		push := ai.Ask("hello").(Push)
		rows := loaded(t, push.Level.Providers[0].(*aiChatLevel))
		updates := previewUpdates(t, rows[0])
		if requests != 0 || len(updates) == 0 || !strings.Contains(updates[len(updates)-1], i18n.T("launcher-ai-request-failed")) {
			t.Errorf("missing key: %d requests, preview %q", requests, updates)
		}
		ai = NewAI(cfg, AIDeps{Secrets: &fakeAIKeyring{keys: map[string][]byte{"claude": []byte("k")}}, Chats: NewAIChatStore("", aiNow), Now: aiNow})
		push = ai.Ask("hello").(Push)
		updates = previewUpdates(t, loaded(t, push.Level.Providers[0].(*aiChatLevel))[0])
		if requests != 1 || len(updates) == 0 || !strings.Contains(updates[len(updates)-1], i18n.T("launcher-ai-request-failed")) {
			t.Errorf("failed request: %d requests, preview %q", requests, updates)
		}
	})
}

func TestAIProviderRejectsUnknownKindAndCleartextRemote(t *testing.T) {
	if ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "bad", Kind: "nope", Model: "m"}}}, AIDeps{Now: aiNow}); ai != nil {
		t.Error("an unknown provider kind made an AI")
	}
	if ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "remote", Kind: config.ProviderOllama, URL: "http://example.org:11434", Model: "m"}}}, AIDeps{Chats: NewAIChatStore("", aiNow), Now: aiNow}); ai != nil {
		t.Error("a cleartext remote Ollama URL made an AI")
	}
}

func TestAICommandsFillPlaceholdersAndSayWhatTheySend(t *testing.T) {
	selectionReads := 0
	clipboardReads := 0
	provider := &fakeAIProvider{run: func(_ int, messages []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		if len(messages) != 1 {
			t.Errorf("messages = %+v", messages)
		}
		emit("fixed")
		return AIMessage{Role: "assistant", Content: "fixed"}, nil
	}}
	cmds := []config.LauncherAICommand{
		{Name: "Fix Spelling", Prompt: "Fix: {selection}", Keyword: "fix"},
		{Name: "Summarise Clipboard", Prompt: "Summarise: {clipboard}"},
		{Name: "Translate", Prompt: "Translate to {argument}: {selection}", Keyword: "tr"},
		{Name: "Bad", Prompt: "Fix: {selection:oops}"},
	}
	ai := testAI(t, config.LauncherAIConfig{Commands: cmds}, provider, AIDeps{
		Selection: func(context.Context) (Selected, error) {
			selectionReads++
			return SelectedText("the cat"), nil
		},
		Clipboard: func() (string, bool) {
			clipboardReads++
			return "clipboard words", true
		},
	})
	commands := NewAICommands(cmds, ai)
	rows := loaded(t, commands)
	if len(rows) != 4 {
		t.Fatalf("command rows %+v", rows)
	}
	if selectionReads != 0 || clipboardReads != 0 || provider.callCount() != 0 {
		t.Fatalf("loading commands read selection %d, clipboard %d and called AI %d times", selectionReads, clipboardReads, provider.callCount())
	}
	if !strings.Contains(rows[0].Subtitle, "selection") || !strings.Contains(rows[0].Subtitle, "fake") {
		t.Errorf("selection command subtitle %q", rows[0].Subtitle)
	}
	if !strings.Contains(rows[1].Subtitle, "clipboard") || !strings.Contains(rows[1].Subtitle, "fake") {
		t.Errorf("clipboard command subtitle %q", rows[1].Subtitle)
	}

	run := actionTitled(t, commands.Actions(rows[0]), i18n.T("launcher-action-run"))
	push, ok := run.Run(context.Background()).(Push)
	if !ok || push.Level == nil {
		t.Fatalf("Fix Spelling = %#v", run.Run(context.Background()))
	}
	if selectionReads != 1 || provider.callCount() != 0 {
		t.Errorf("run read selection %d, called AI %d; want one read and no call until streamed", selectionReads, provider.callCount())
	}
	answerRow := loaded(t, push.Level.Providers[0].(*aiCommandLevel))[0]
	updates := previewUpdates(t, answerRow)
	if len(updates) == 0 || updates[len(updates)-1] != "fixed" {
		t.Errorf("command preview %q", updates)
	}
	if provider.calls[0].messages[0].Content != "Fix: the cat" {
		t.Errorf("selection prompt %q", provider.calls[0].messages[0].Content)
	}
	actions := push.Level.Providers[0].(*aiCommandLevel).Actions(answerRow)
	if got := actionTitled(t, actions, i18n.T("launcher-action-paste")).Run(context.Background()); got != (Type{Text: "fixed"}) {
		t.Errorf("Paste = %#v", got)
	}
	if got := actionTitled(t, actions, i18n.T("launcher-action-replace-selection")).Run(context.Background()); got != (Type{Text: "fixed"}) {
		t.Errorf("Replace Selection = %#v", got)
	}
	if got := actionTitled(t, actions, i18n.T("launcher-action-copy")).Run(context.Background()); got != (Copy{Text: "fixed"}) {
		t.Errorf("Copy = %#v", got)
	}
	if provider.callCount() != 1 {
		t.Errorf("provider called %d times, want the answer reused", provider.callCount())
	}

	clipRun := actionTitled(t, commands.Actions(rows[1]), i18n.T("launcher-action-run")).Run(context.Background())
	clipPush, ok := clipRun.(Push)
	if !ok {
		t.Fatalf("Summarise Clipboard = %#v", clipRun)
	}
	clipRow := loaded(t, clipPush.Level.Providers[0].(*aiCommandLevel))[0]
	previewUpdates(t, clipRow)
	if clipboardReads != 1 || provider.calls[1].messages[0].Content != "Summarise: clipboard words" {
		t.Errorf("clipboard reads %d, prompt %q", clipboardReads, provider.calls[1].messages[0].Content)
	}

	trRun := actionTitled(t, commands.Actions(rows[2]), i18n.T("launcher-action-run")).Run(context.Background())
	trPush, ok := trRun.(Push)
	if !ok || trPush.Level.Submit == nil {
		t.Fatalf("Translate = %#v, want its argument form", trRun)
	}
	trResult := trPush.Level.Submit(context.Background(), "German")
	trPush2, ok := trResult.(Push)
	if !ok {
		t.Fatalf("Translate argument = %#v", trResult)
	}
	previewUpdates(t, loaded(t, trPush2.Level.Providers[0].(*aiCommandLevel))[0])
	if provider.calls[2].messages[0].Content != "Translate to German: the cat" {
		t.Errorf("argument prompt %q", provider.calls[2].messages[0].Content)
	}

	bad := actionTitled(t, commands.Actions(rows[3]), i18n.T("launcher-action-run")).Run(context.Background())
	if f, ok := bad.(Failed); !ok || f.Summary != i18n.T("launcher-ai-command-unusable", i18n.Str("name", "Bad")) {
		t.Errorf("malformed command = %#v, want unusable", bad)
	}
}

func TestAICommandsWithMissingSelectionOrClipboardSendNothing(t *testing.T) {
	provider := &fakeAIProvider{}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{
		Selection: func(context.Context) (Selected, error) { return nil, ErrNoSelection },
		Clipboard: func() (string, bool) { return "", false },
	})
	commands := NewAICommands([]config.LauncherAICommand{
		{Name: "Sel", Prompt: "Fix {selection}"},
		{Name: "Clip", Prompt: "Use {clipboard}"},
	}, ai)
	rows := loaded(t, commands)
	for i, row := range rows {
		o := actionTitled(t, commands.Actions(row), i18n.T("launcher-action-run")).Run(context.Background())
		if f, ok := o.(Failed); !ok || !strings.Contains(f.Summary, row.Title) || f.Err == nil {
			t.Errorf("row %d with nothing to read = %#v, want Failed naming it", i, o)
		}
	}
	if provider.callCount() != 0 {
		t.Errorf("provider called %d times with nothing to send", provider.callCount())
	}
}

func TestAIAndItsCommandsAreOnlySourcesWhenAProviderIsConfigured(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchAI, config.SearchAICommands}
	cfg.AI.Commands = []config.LauncherAICommand{{Name: "Fix", Prompt: "Fix {selection}"}}
	if root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: aiNow}, t.TempDir()); len(root.Providers) != 0 || root.QuickAI != nil {
		t.Errorf("without an AI provider: %d providers, QuickAI %v", len(root.Providers), root.QuickAI != nil)
	}
	provider := &fakeAIProvider{}
	deps := Deps{Getenv: noEnv, Now: aiNow, AI: AIDeps{
		Now: aiNow,
		providerFactory: func(config.LauncherAIProvider, func(context.Context) (string, error), time.Duration) (aiProvider, error) {
			return provider, nil
		},
	}}
	cfg.AI.Providers = []config.LauncherAIProvider{{Name: "fake", Kind: config.ProviderOllama, Model: "m"}}
	root := NewRoot(cfg, config.DefaultsPower(), deps, t.TempDir())
	if len(root.Providers) != 2 || root.QuickAI == nil {
		t.Fatalf("with an AI provider: %d providers, QuickAI %v", len(root.Providers), root.QuickAI != nil)
	}
	if push, ok := root.QuickAI(context.Background(), "what is this?").(Push); !ok || push.Level == nil {
		t.Errorf("QuickAI = %#v, want a chat level", root.QuickAI(context.Background(), "what is this?"))
	}

	cfg.Providers = []config.LauncherSearchProvider{config.SearchWeb}
	cfg.Fallbacks = []config.LauncherFallback{config.FallbackAI}
	fallbacks := NewFallbacks(FallbacksConfig{Order: cfg.Fallbacks, AskAI: func(context.Context, string) Outcome { return Close{} }})
	rows := fallbacks.Fallbacks("explain this", nil, true)
	if len(rows) != 1 || rows[0].Title != i18n.T("launcher-fallback-ai", i18n.Str("query", "explain this")) {
		t.Fatalf("Ask AI fallback rows %+v", rows)
	}
	if got := actionTitled(t, fallbacks.Actions(rows[0]), i18n.T("launcher-action-ask-ai")).Run(context.Background()); got != (Close{}) {
		t.Errorf("Ask AI fallback action = %#v", got)
	}
	noAI := NewFallbacks(FallbacksConfig{Order: []config.LauncherFallback{config.FallbackAI}})
	if rows := noAI.Fallbacks("explain this", nil, true); len(rows) != 0 {
		t.Errorf("Ask AI fallback without AI offered %+v", rows)
	}
}

func TestAINewChatEntersMultilineChatWithStableIDAndResumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chats.json")
	store := NewAIChatStore(path, aiNow)
	provider := &fakeAIProvider{}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store})
	rows := loaded(t, ai)
	if len(rows) != 1 || rows[0].ID != aiNewChatEntryID || rows[0].Title != i18n.T("launcher-ai-new-chat") {
		t.Fatalf("AI rows %+v, want New Chat", rows)
	}
	started, ok := actionTitled(t, ai.Actions(rows[0]), i18n.T("launcher-action-new-chat")).Run(context.Background()).(Push)
	if !ok || started.Level == nil {
		t.Fatalf("New Chat = %#v, want a chat level", started)
	}
	level := started.Level
	if !level.Multiline || !level.SubmitTyped {
		t.Errorf("chat level multiline %v, submit typed %v", level.Multiline, level.SubmitTyped)
	}
	if _, ok := level.Providers[0].(*aiChatLevel); !ok {
		t.Fatalf("chat level provider = %T", level.Providers[0])
	}
	first, ok := level.Submit(context.Background(), "line one\nline two").(Replace)
	if !ok || first.Level == nil {
		t.Fatalf("first message = %#v, want the chat level replaced", first)
	}
	session := first.Level.Providers[0].(*aiChatLevel).s
	previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	chats, err := store.List()
	if err != nil || len(chats) != 1 {
		t.Fatalf("chats after first message %+v, %v", chats, err)
	}
	id := chats[0].ID
	if id == "" || chats[0].Messages[0].Content != "line one\nline two" || chats[0].Title != "line one" || chats[0].Model != "model-1" {
		t.Fatalf("stored chat %+v", chats[0])
	}
	second, ok := first.Level.Submit(context.Background(), "follow up").(Replace)
	if !ok || second.Level == nil {
		t.Fatalf("second message = %#v, want the chat level replaced", second)
	}
	session = second.Level.Providers[0].(*aiChatLevel).s
	previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	chats, err = store.List()
	if err != nil || len(chats) != 1 || chats[0].ID != id || len(chats[0].Messages) != 4 {
		t.Fatalf("chat after follow-up %+v, %v", chats, err)
	}
	if provider.callCount() != 2 {
		t.Errorf("provider called %d times, want 2", provider.callCount())
	}

	reopened := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: NewAIChatStore(path, aiNow)})
	chatRows := loaded(t, reopened)
	var saved Entry
	for _, row := range chatRows {
		if row.ID == "ai-chat:"+id {
			saved = row
		}
	}
	if saved.ID == "" {
		t.Fatalf("saved chat %s not listed in %+v", id, chatRows)
	}
	open, ok := actionTitled(t, reopened.Actions(saved), i18n.T("launcher-action-open")).Run(context.Background()).(Push)
	if !ok || open.Level == nil {
		t.Fatalf("Open = %#v, want a chat level", open)
	}
	resumed := open.Level.Providers[0].(*aiChatLevel).s
	updates := previewUpdates(t, loaded(t, &aiChatLevel{s: resumed})[0])
	if len(updates) != 1 || !strings.Contains(updates[0], "line one") || !strings.Contains(updates[0], "follow up") {
		t.Errorf("resumed transcript %q", updates)
	}
	if provider.callCount() != 2 {
		t.Errorf("resuming sent %d provider calls, want none more than 2", provider.callCount())
	}
	next, ok := open.Level.Submit(context.Background(), "again").(Replace)
	if !ok || next.Level == nil {
		t.Fatalf("resumed follow-up = %#v", next)
	}
	previewUpdates(t, loaded(t, &aiChatLevel{s: next.Level.Providers[0].(*aiChatLevel).s})[0])
	chats, _ = NewAIChatStore(path, aiNow).List()
	if provider.callCount() != 3 || len(chats) != 1 || chats[0].ID != id || len(chats[0].Messages) != 6 {
		t.Errorf("resumed chat calls %d, chats %+v", provider.callCount(), chats)
	}
}

func TestAIChatStopCancelsTurnAndKeepsThePartialAnswer(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	started := make(chan struct{})
	provider := &fakeAIProvider{runCtx: func(ctx context.Context, call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		if call == 0 {
			emit("partial ")
			close(started)
			<-ctx.Done()
			return AIMessage{}, ctx.Err()
		}
		emit("complete")
		return AIMessage{Role: "assistant", Content: "complete"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store})
	push, ok := ai.Ask("start").(Push)
	if !ok || push.Level == nil {
		t.Fatalf("Ask = %#v", push)
	}
	session := push.Level.Providers[0].(*aiChatLevel).s
	row := loaded(t, &aiChatLevel{s: session})[0]
	updates := make(chan string, 8)
	done := make(chan error, 1)
	go func() {
		done <- row.Preview.Stream(context.Background(), func(c launcher.PreviewContent) {
			updates <- c.Text
		})
	}()
	<-started
	stop := actionTitled(t, (&aiChatLevel{s: session}).Actions(row), i18n.T("launcher-action-stop"))
	if _, ok := stop.Run(context.Background()).(Return); !ok {
		t.Errorf("Stop = %#v, want it to leave the actions panel", stop.Run(context.Background()))
	}
	if err := <-done; err != nil {
		t.Fatalf("stream after Stop: %v", err)
	}
	chat, found, err := store.Get(session.snapshot().ID)
	if err != nil || !found {
		t.Fatalf("stored chat %v, %v", found, err)
	}
	if len(chat.Messages) != 2 || chat.Messages[1].Role != "assistant" || chat.Messages[1].Content != "partial " || !chat.Messages[1].Stopped {
		t.Fatalf("chat after Stop %+v, want the partial answer kept", chat.Messages)
	}
	sawPartial := false
	for {
		select {
		case text := <-updates:
			if strings.Contains(text, "partial ") {
				sawPartial = true
			}
			continue
		default:
		}
		break
	}
	if !sawPartial {
		t.Error("the preview never showed the partial answer")
	}
	next, ok := push.Level.Submit(context.Background(), "continue").(Replace)
	if !ok || next.Level == nil {
		t.Fatalf("follow-up after Stop = %#v", next)
	}
	previewUpdates(t, loaded(t, &aiChatLevel{s: next.Level.Providers[0].(*aiChatLevel).s})[0])
	chat, _, _ = store.Get(chat.ID)
	if provider.callCount() != 2 || len(chat.Messages) != 4 || chat.Messages[3].Content != "complete" {
		t.Errorf("resumed after Stop: calls %d, messages %+v", provider.callCount(), chat.Messages)
	}
}

func TestAIChatErrorIsInlineAndLeavesTheInputUsable(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	provider := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		if call == 0 {
			return AIMessage{}, errors.New("boom")
		}
		emit("fine")
		return AIMessage{Role: "assistant", Content: "fine"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store})
	push := ai.Ask("bad").(Push)
	session := push.Level.Providers[0].(*aiChatLevel).s
	updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	wantError := i18n.T("launcher-ai-role-error") + ": " + i18n.T("launcher-ai-request-failed")
	if len(updates) == 0 || !strings.Contains(updates[len(updates)-1], wantError) {
		t.Fatalf("failed preview %q, want %q", updates, wantError)
	}
	chat := session.snapshot()
	if len(chat.Messages) != 2 || chat.Messages[1].Role != "error" || !strings.Contains(chat.Messages[1].Content, i18n.T("launcher-ai-request-failed")) {
		t.Fatalf("stored failure %+v", chat.Messages)
	}
	next, ok := push.Level.Submit(context.Background(), "good").(Replace)
	if !ok || next.Level == nil {
		t.Fatalf("follow-up after an error = %#v, want the input usable", next)
	}
	updates = previewUpdates(t, loaded(t, &aiChatLevel{s: next.Level.Providers[0].(*aiChatLevel).s})[0])
	if len(updates) == 0 || !strings.Contains(updates[len(updates)-1], "AI: fine") {
		t.Errorf("preview after the error %q", updates)
	}
	chat, _, _ = store.Get(chat.ID)
	if provider.callCount() != 2 || len(chat.Messages) != 4 || chat.Messages[3].Content != "fine" {
		t.Errorf("calls %d, messages %+v", provider.callCount(), chat.Messages)
	}
}

func TestAIChatMissingProviderIsSaidAndChangesNothing(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	ai := &AI{chats: store, now: aiNow}
	for _, got := range []Outcome{ai.Ask("hello"), ai.NewChat()} {
		failed, ok := got.(Failed)
		if !ok || failed.Summary != i18n.T("launcher-ai-no-provider") || !errors.Is(failed.Err, errAINoProvider) {
			t.Errorf("missing provider = %#v, want it said", got)
		}
	}
	if chats, err := store.List(); err != nil || len(chats) != 0 {
		t.Errorf("missing provider stored chats %+v, %v", chats, err)
	}
	session := &aiChatSession{ai: ai, chat: AIChat{ID: "saved", Title: "Saved", Messages: []AIChatMessage{
		{Role: "user", Content: "hi"}, {Role: "assistant", Content: "hello"},
	}}}
	got := session.ask("more")
	if failed, ok := got.(Failed); !ok || failed.Summary != i18n.T("launcher-ai-no-provider") || !errors.Is(failed.Err, errAINoProvider) {
		t.Errorf("ask without a provider = %#v, want it said", got)
	}
	if chat := session.snapshot(); len(chat.Messages) != 2 || chat.Messages[1].Content != "hello" {
		t.Errorf("chat changed without a provider: %+v", chat.Messages)
	}
	if chats, err := store.List(); err != nil || len(chats) != 0 {
		t.Errorf("saved chat written without a provider: %+v, %v", chats, err)
	}
}

func TestAIChatShapeKeepsRolesToolCallsAndModel(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	now := aiNow()
	chat := AIChat{
		ID: "c1", Title: "tools", Provider: "fake", Model: "model-1", Created: now, Updated: now,
		Messages: []AIChatMessage{
			{Role: "user", Content: "archive"},
			{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "call-1", Name: "mail.archive", Arguments: json.RawMessage(`{"query":"today"}`)}}},
			{Role: "tool", Content: "archived 3", ToolCallID: "call-1", Name: "mail.archive"},
			{Role: "assistant", Content: "partial", Stopped: true},
		},
	}
	if err := store.Save(chat); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.Get("c1")
	if err != nil || !found || got.Model != "model-1" || len(got.Messages) != 4 {
		t.Fatalf("stored chat %+v, %v, %v", got, found, err)
	}
	if got.Messages[1].ToolCalls[0].Name != "mail.archive" || string(got.Messages[1].ToolCalls[0].Arguments) != `{"query":"today"}` ||
		got.Messages[2].ToolCallID != "call-1" || !got.Messages[3].Stopped {
		t.Errorf("stored messages %+v", got.Messages)
	}
	got.Messages[1].ToolCalls[0].Arguments[0] = 'x'
	if again, _, _ := store.Get("c1"); string(again.Messages[1].ToolCalls[0].Arguments) != `{"query":"today"}` {
		t.Error("a stored tool call was not cloned")
	}
	providerMsgs := chatMessages(got)
	if len(providerMsgs) != 4 || len(providerMsgs[1].ToolCalls) != 1 || providerMsgs[2].ToolCallID != "call-1" || providerMsgs[2].Name != "mail.archive" {
		t.Errorf("provider messages %+v", providerMsgs)
	}
	transcript := renderTranscript(got)
	if !strings.Contains(transcript, "→ mail.archive") || !strings.Contains(transcript, i18n.T("launcher-ai-role-tool-named", i18n.Str("name", "mail.archive"))) || !strings.Contains(transcript, i18n.T("launcher-ai-stopped")) {
		t.Errorf("transcript %q", transcript)
	}
}

func TestAIChatLevelKeepsItsRowWhileTyping(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	ai := testAI(t, config.LauncherAIConfig{}, &fakeAIProvider{}, AIDeps{Chats: store})
	push := ai.Ask("hello").(Push)
	s := &sink{}
	e := startLevel(t, s, push.Level, nil)
	waittest.Until(t, func() bool { return len(s.last().Rows) == 1 }, "the chat row")
	f := s.last()
	id := f.Rows[0].Entry.ID
	if !f.Multiline || !f.SubmitTyped || f.Query != "" {
		t.Errorf("chat frame multiline %v, submit typed %v, query %q", f.Multiline, f.SubmitTyped, f.Query)
	}
	e.SetQuery("a follow-up", 1)
	waittest.Until(t, func() bool {
		f := s.last()
		return f.Query == "a follow-up" && len(f.Rows) == 1 && f.Rows[0].Entry.ID == id
	}, "the chat row staying while the message is typed")
}

func TestAINewChatIsSuggestedBeforeTyping(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchAI}
	cfg.AI.Providers = []config.LauncherAIProvider{{Name: "fake", Kind: config.ProviderOllama, Model: "model-1"}}
	deps := Deps{Getenv: noEnv, Now: aiNow, AI: AIDeps{
		Now: aiNow,
		providerFactory: func(config.LauncherAIProvider, func(context.Context) (string, error), time.Duration) (aiProvider, error) {
			return &fakeAIProvider{}, nil
		},
	}}
	root := NewRoot(cfg, config.DefaultsPower(), deps, t.TempDir())
	s := &sink{}
	startLevel(t, s, root, nil)
	waittest.Until(t, func() bool {
		for _, r := range s.last().Rows {
			if r.Entry != nil && r.Entry.ID == aiNewChatEntryID {
				return true
			}
		}
		return false
	}, "New Chat suggested before typing")
}

type fakeResourceProvider struct {
	*fakeAIProvider
	mu        sync.Mutex
	resources [][]AIResource
}

func (f *fakeResourceProvider) streamWithResources(ctx context.Context, messages []AIMessage, tools []AITool, resources []AIResource, emit func(string)) (AIMessage, error) {
	f.mu.Lock()
	f.resources = append(f.resources, slices.Clone(resources))
	f.mu.Unlock()
	return f.stream(ctx, messages, tools, emit)
}

func TestAIChatRendersToolStepsBoundedAndSecretFree(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	long := strings.Repeat("x", aiToolOutputMax+100)
	toolSession := &fakeToolSession{tools: []AITool{{Name: "mail_send"}}, result: long}
	tools := &fakeAITools{session: toolSession}
	provider := &fakeAIProvider{run: func(call int, messages []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		if call == 0 {
			return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{
				ID: "c1", Name: "mail_send", Arguments: json.RawMessage(`{"to":["a@b"],"body":"secret body text"}`),
			}}}, nil
		}
		emit("sent")
		return AIMessage{Role: "assistant", Content: "sent"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
	push := ai.Ask("send it").(Push)
	session := push.Level.Providers[0].(*aiChatLevel).s
	updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	last := updates[len(updates)-1]
	for _, want := range []string{"mail_send", `"body":"[redacted]"`, i18n.T("launcher-ai-tool-status-succeeded"), i18n.T("launcher-ai-tool-truncated"), "sent"} {
		if !strings.Contains(last, want) {
			t.Errorf("final transcript lacks %q:\n%s", want, last)
		}
	}
	sawRunning := false
	for _, update := range updates {
		if strings.Contains(update, i18n.T("launcher-ai-tool-status-running")) {
			sawRunning = true
		}
	}
	if !sawRunning {
		t.Error("the live transcript never showed the tool running")
	}
	for _, update := range updates {
		if strings.Contains(update, "secret body text") {
			t.Fatalf("transcript showed a redacted body: %q", update)
		}
	}
	chat, _, _ := store.Get(session.snapshot().ID)
	if len(chat.Messages) != 4 || chat.Messages[2].Status != aiToolStatusOK || !strings.Contains(chat.Messages[2].Content, i18n.T("launcher-ai-tool-truncated")) {
		t.Fatalf("stored tool step %+v", chat.Messages)
	}
	if strings.Contains(renderTranscript(chat), "secret body text") {
		t.Error("stored transcript leaked a redacted body")
	}
}

func TestAIChatSecretToolResultNeverEntersTranscript(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	toolSession := &fakeToolSession{tools: []AITool{{Name: "secrets.read"}}, result: "s3cr3t-value"}
	tools := &fakeAITools{session: toolSession}
	var modelToolResult string
	provider := &fakeAIProvider{run: func(call int, messages []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		if call == 0 {
			return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{
				ID: "s1", Name: "secrets.read", Arguments: json.RawMessage(`{"item":"github"}`),
			}}}, nil
		}
		if len(messages) > 2 {
			modelToolResult = messages[2].Content
		}
		emit("done")
		return AIMessage{Role: "assistant", Content: "done"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
	push := ai.Ask("read it").(Push)
	session := push.Level.Providers[0].(*aiChatLevel).s
	updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	for _, update := range updates {
		if strings.Contains(update, "s3cr3t-value") || strings.Contains(update, `"item"`) {
			t.Fatalf("transcript leaked the secret tool: %q", update)
		}
	}
	chat, _, _ := store.Get(session.snapshot().ID)
	if strings.Contains(renderTranscript(chat), "s3cr3t-value") || chat.Messages[2].Content != i18n.T("launcher-ai-tool-redacted") {
		t.Errorf("stored secret tool step %+v", chat.Messages[2])
	}
	if !strings.Contains(modelToolResult, "s3cr3t-value") {
		t.Errorf("model result = %q, want the tool's answer for the current turn", modelToolResult)
	}
}

func TestAIChatToolFailureKeepsReasonAndTimesOutPerTool(t *testing.T) {
	t.Run("denied and confirmation timeout reasons are inline", func(t *testing.T) {
		for _, c := range []struct {
			failure  *mcp.ToolFailure
			wantText string
		}{
			{&mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Detail: "denied by user"}, i18n.T("launcher-ai-tool-denied")},
			{&mcp.ToolFailure{Outcome: mcp.OutcomeTimeout, Detail: "confirmation timed out: context deadline exceeded"}, i18n.T("launcher-ai-tool-confirm-timed-out")},
		} {
			store := NewAIChatStore("", aiNow)
			toolSession := &fakeToolSession{tools: []AITool{{Name: "mail_send"}}, err: c.failure}
			tools := &fakeAITools{session: toolSession}
			var modelResult string
			provider := &fakeAIProvider{run: func(call int, messages []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
				if call == 0 {
					return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "f1", Name: "mail_send", Arguments: json.RawMessage(`{}`)}}}, nil
				}
				if len(messages) > 2 {
					modelResult = messages[2].Content
				}
				emit("failed")
				return AIMessage{Role: "assistant", Content: "failed"}, nil
			}}
			ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
			push := ai.Ask("send").(Push)
			session := push.Level.Providers[0].(*aiChatLevel).s
			updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
			last := updates[len(updates)-1]
			if !strings.Contains(last, i18n.T("launcher-ai-tool-status-failed")) || !strings.Contains(last, c.wantText) || strings.Contains(last, c.failure.Detail) {
				t.Errorf("transcript for %q = %q", c.failure.Detail, last)
			}
			chat, _, _ := store.Get(session.snapshot().ID)
			if chat.Messages[2].Status != aiToolStatusFail || chat.Messages[2].Content != c.wantText {
				t.Errorf("stored failure %+v", chat.Messages[2])
			}
			if !strings.Contains(modelResult, c.wantText) {
				t.Errorf("model result = %q, want reason %q", modelResult, c.wantText)
			}
		}
	})

	t.Run("a tool call times out on its own and the turn finishes", func(t *testing.T) {
		store := NewAIChatStore("", aiNow)
		toolSession := &fakeToolSession{tools: []AITool{{Name: "mail_list"}}}
		toolSession.call = func(ctx context.Context, _ string, _ json.RawMessage) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		}
		tools := &fakeAITools{session: toolSession}
		provider := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
			if call == 0 {
				return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "t1", Name: "mail_list", Arguments: json.RawMessage(`{}`)}}}, nil
			}
			emit("plain")
			return AIMessage{Role: "assistant", Content: "plain"}, nil
		}}
		ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools, ToolTimeout: 20 * time.Millisecond})
		push := ai.Ask("list").(Push)
		session := push.Level.Providers[0].(*aiChatLevel).s
		updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
		last := updates[len(updates)-1]
		if !strings.Contains(last, i18n.T("launcher-ai-tool-timed-out")) || !strings.Contains(last, "plain") {
			t.Errorf("timed out transcript = %q", last)
		}
		chat, _, _ := store.Get(session.snapshot().ID)
		if chat.Messages[2].Status != aiToolStatusFail || chat.Messages[2].Content != i18n.T("launcher-ai-tool-timed-out") {
			t.Errorf("stored timeout %+v", chat.Messages[2])
		}
	})
}

func TestAIChatDegradesToPlainChatWhenToolsAreMissingOrCrash(t *testing.T) {
	t.Run("missing lys-mcp offers no tools and says so", func(t *testing.T) {
		store := NewAIChatStore("", aiNow)
		tools := &fakeAITools{open: func(int) (AIToolSession, error) { return nil, nil }}
		provider := &fakeAIProvider{run: func(_ int, _ []AIMessage, offered []AITool, emit func(string)) (AIMessage, error) {
			if len(offered) != 0 {
				t.Errorf("offered tools without a server: %+v", offered)
			}
			emit("plain answer")
			return AIMessage{Role: "assistant", Content: "plain answer"}, nil
		}}
		ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
		push := ai.Ask("hello").(Push)
		session := push.Level.Providers[0].(*aiChatLevel).s
		updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
		last := updates[len(updates)-1]
		if !strings.Contains(last, i18n.T("launcher-ai-tools-missing")) || !strings.Contains(last, "plain answer") {
			t.Errorf("missing tools preview = %q", last)
		}
		chat, _, _ := store.Get(session.snapshot().ID)
		if len(chat.Messages) < 3 || chat.Messages[1].Role != "notice" || chat.Messages[1].Content != i18n.T("launcher-ai-tools-missing") {
			t.Errorf("stored chat = %+v", chat.Messages)
		}
	})

	t.Run("a crashed server fails the step and reconnects next turn", func(t *testing.T) {
		store := NewAIChatStore("", aiNow)
		crashed := &fakeToolSession{tools: []AITool{{Name: "mail_list"}}}
		crashed.call = func(context.Context, string, json.RawMessage) (string, error) {
			crashed.setDead()
			return "", errors.New("broken pipe")
		}
		healthy := &fakeToolSession{tools: []AITool{{Name: "mail_list"}}, result: "ok"}
		tools := &fakeAITools{open: func(call int) (AIToolSession, error) {
			if call == 1 {
				return crashed, nil
			}
			return healthy, nil
		}}
		provider := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
			switch call {
			case 0:
				return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "c1", Name: "mail_list", Arguments: json.RawMessage(`{}`)}}}, nil
			case 1:
				emit("first")
				return AIMessage{Role: "assistant", Content: "first"}, nil
			case 2:
				return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "c2", Name: "mail_list", Arguments: json.RawMessage(`{}`)}}}, nil
			default:
				emit("second")
				return AIMessage{Role: "assistant", Content: "second"}, nil
			}
		}}
		ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
		push := ai.Ask("list").(Push)
		session := push.Level.Providers[0].(*aiChatLevel).s
		updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
		last := updates[len(updates)-1]
		if !strings.Contains(last, i18n.T("launcher-ai-tools-crashed")) || !strings.Contains(last, i18n.T("launcher-ai-tool-failed")) || strings.Contains(last, "broken pipe") || !crashed.isClosed() {
			t.Errorf("crashed transcript = %q, closed %v", last, crashed.isClosed())
		}
		next, ok := push.Level.Submit(context.Background(), "again").(Replace)
		if !ok || next.Level == nil {
			t.Fatal("follow-up after crash did not replace the chat")
		}
		previewUpdates(t, loaded(t, &aiChatLevel{s: next.Level.Providers[0].(*aiChatLevel).s})[0])
		if tools.openCount() != 2 || !slices.Equal(healthy.callNames(), []string{"mail_list"}) {
			t.Errorf("opens %d, healthy calls %q", tools.openCount(), healthy.callNames())
		}
	})
}

func TestAIChatRefreshesChangedToolsAndPassesResources(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	toolSession := &fakeToolSession{
		tools:     []AITool{{Name: "mail_list"}, {Name: "secrets.read"}},
		resources: []AIResource{{URI: "mail://account/a", Name: "mail account a", MimeType: "application/json"}},
		result:    "listed",
	}
	tools := &fakeAITools{session: toolSession}
	base := &fakeAIProvider{run: func(call int, _ []AIMessage, offered []AITool, emit func(string)) (AIMessage, error) {
		switch call {
		case 0:
			if len(offered) != 2 {
				t.Errorf("first round tools = %+v", offered)
			}
			toolSession.setTools([]AITool{{Name: "mail_list"}})
			return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "r1", Name: "mail_list", Arguments: json.RawMessage(`{}`)}}}, nil
		case 1:
			if len(offered) != 1 || offered[0].Name != "mail_list" {
				t.Errorf("refreshed tools = %+v", offered)
			}
			emit("done")
			return AIMessage{Role: "assistant", Content: "done"}, nil
		default:
			emit("follow")
			return AIMessage{Role: "assistant", Content: "follow"}, nil
		}
	}}
	provider := &fakeResourceProvider{fakeAIProvider: base}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
	push := ai.Ask("list").(Push)
	session := push.Level.Providers[0].(*aiChatLevel).s
	previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	provider.mu.Lock()
	resourceRounds := len(provider.resources)
	provider.mu.Unlock()
	if resourceRounds < 2 {
		t.Fatalf("provider heard about resources in %d rounds, want every round", resourceRounds)
	}
	for _, passed := range provider.resources {
		if len(passed) != 1 || passed[0].URI != "mail://account/a" {
			t.Errorf("resources passed = %+v", passed)
		}
	}
}
