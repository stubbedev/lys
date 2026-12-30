package settings

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"
	"github.com/stubbedev/lys/settings/internal/locale"
)

// keyringKit is a kit whose keyring is lys-secrets' Secret Service on a private
// bus, and that bus.
func keyringKit(t *testing.T) (*kit, *dbus.Conn) {
	t.Helper()
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "login-pw")
	k := testKit(t, "")
	k.keyring = func(ctx context.Context) (*client.Client, func(), error) {
		conn, err := dbus.Connect(bus.Address)
		if err != nil {
			return nil, nil, err
		}
		c, err := client.OpenEncrypted(ctx, conn)
		if err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		return c, func() { c.Close(); _ = conn.Close() }, nil
	}
	return k, bus.Conn(t)
}

func aiProvidersControl(t *testing.T, k *kit) *aiProviders {
	t.Helper()
	p, ok := pageByID(layout(config.Defaults(), bothParts), launcherAIPageID)
	if !ok {
		t.Fatalf("no %s page", launcherAIPageID)
	}
	var spec rowSpec
	for _, sec := range p.sections {
		for _, r := range sec.flatRows() {
			if r.path == config.AIProvidersPath {
				spec = r
			}
		}
	}
	if spec.path == "" {
		t.Fatalf("no row holding %s on page %s", config.AIProvidersPath, launcherAIPageID)
	}
	c, ok := partAt[*aiProviders](fieldControl(k, k.store, spec).widget())
	if !ok {
		t.Fatalf("%s is not edited as providers", config.AIProvidersPath)
	}
	return c
}

func TestAProviderIsAddedEditedAndRoundTripsThroughSettings(t *testing.T) {
	k := testKit(t, "")
	a := aiProvidersControl(t, k)
	if len(a.slot.shown()) != 0 {
		t.Fatalf("providers before adding = %v", a.slot.shown())
	}

	f := newAIProviderForm(a, "", nil)
	f.id.SetText("claude")
	f.kind.show(slices.Index(f.kinds, config.ProviderAnthropic))
	f.baseURL.SetText("https://proxy.example/v1")
	f.headers.SetText("X-Title: lys\nHTTP-Referer: https://example.org\n")
	f.discover.SetOn(true)
	f.http1.SetOn(true)
	f.addModel(config.LauncherAIModel{ID: "sonnet", ContextLimit: 200000, Capabilities: []string{"tools", "vision"}, Price: &config.LauncherAIModelPrice{Input: 3, Output: 15, CacheRead: new(0.3)}})
	f.addModel(config.LauncherAIModel{ID: "opus", ContextLimit: 200000, Capabilities: []string{"tools", "vision", "reasoning"}})
	f.defaultM = "sonnet"
	f.syncDefaultChoices()
	f.recent.SetText("opus")
	f.timeout.SetText("30")
	closed := false
	f.submit(func() { closed = true })
	if !closed {
		t.Fatalf("the form did not close; problem: %s", f.messages.Text())
	}
	got := k.store.value(config.AIProvidersPath)
	m, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("stored providers = %#v", got)
	}
	raw, _ := json.Marshal(m)
	for _, want := range []string{`"claude"`, `"type":"anthropic"`, `"base-url":"https://proxy.example/v1"`, `"X-Title":"lys"`, `"discover-models":true`, `"http1-only":true`, `"default-model":"sonnet"`, `"recent-models":["opus"]`, `"timeout-seconds":30`, `"context-limit":200000`, `"capabilities":["tools","vision"]`, `"price":{"cache-read":0.3,"input":3,"output":15}`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("stored providers %s lacks %s", raw, want)
		}
	}
	if got := k.store.value(launcherAIDefaultModel); got != "claude/sonnet" {
		t.Errorf("default model after adding = %v, want claude/sonnet", got)
	}
	recent, _ := k.store.value(launcherAIRecentModels).([]any)
	if !slices.Equal(recent, []any{"claude/sonnet"}) {
		t.Errorf("recent models after adding = %v", recent)
	}
	a.refresh()
	if len(a.slot.shown()) != 1 || a.slot.shown()["claude"].Type != config.ProviderAnthropic {
		t.Fatalf("the row did not reload the provider: %+v", a.slot.shown())
	}

	// Editing changes the provider in place and records the newly picked
	// default model as recently used.
	p := a.slot.shown()["claude"]
	edit := newAIProviderForm(a, "claude", &p)
	if edit.id.Text() != "claude" || edit.kind.Selected() != 0 || edit.baseURL.Text() != "https://proxy.example/v1" || len(edit.entries) != 2 {
		t.Fatalf("edit form filled %q %d %q %d", edit.id.Text(), edit.kind.Selected(), edit.baseURL.Text(), len(edit.entries))
	}
	edit.defaultM = "opus"
	edit.syncDefaultChoices()
	edit.submit(func() {})
	a.refresh()
	p = a.slot.shown()["claude"]
	if p.DefaultModel != "opus" || len(p.Models) != 2 || p.Models[1].ID != "opus" || p.TimeoutSeconds != 30 {
		t.Errorf("edited provider = %+v", p)
	}
	if got := k.store.value(launcherAIDefaultModel); got != "claude/opus" {
		t.Errorf("recently used model did not become default: %v", got)
	}
	recent, _ = k.store.value(launcherAIRecentModels).([]any)
	if len(recent) != 2 || recent[0] != "claude/opus" || recent[1] != "claude/sonnet" {
		t.Errorf("recent models after edit = %v", recent)
	}
}

func TestAIProviderHeaderAndModelValidationShowProblems(t *testing.T) {
	k := testKit(t, "")
	a := aiProvidersControl(t, k)
	f := newAIProviderForm(a, "", nil)
	f.id.SetText("custom")
	f.kind.show(slices.Index(f.kinds, config.ProviderOpenAICompat))
	f.baseURL.SetText("https://compat.example/v1")
	f.headers.SetText("Not a header line")
	f.submit(func() {})
	if !strings.Contains(f.messages.Text(), locale.T().Get("settings-launcher-ai-bad-headers")) {
		t.Errorf("bad headers message = %q", f.messages.Text())
	}
	if len(a.slot.shown()) != 0 {
		t.Fatalf("a bad provider was written: %+v", a.slot.shown())
	}
	f.headers.SetText("X-Title: lys")
	f.addModel(config.LauncherAIModel{ID: "m"})
	f.entries[0].context.SetText("lots")
	f.submit(func() {})
	if !strings.Contains(f.messages.Text(), locale.T().Get("settings-launcher-ai-bad-context")) {
		t.Errorf("bad context message = %q", f.messages.Text())
	}
	f.entries[0].context.SetText("")
	// openai-compat without a base URL is refused by config validation.
	f.baseURL.SetText("")
	f.submit(func() {})
	if !strings.Contains(f.messages.Text(), locale.T().Get("settings-launcher-ai-provider-invalid")) {
		t.Errorf("invalid provider message = %q", f.messages.Text())
	}
}

func TestAIProviderKeyIsKeptInTheSecretServiceAndRemovedWithItsProvider(t *testing.T) {
	k, conn := keyringKit(t)
	a := aiProvidersControl(t, k)
	f := newAIProviderForm(a, "", nil)
	f.id.SetText("claude")
	f.kind.show(slices.Index(f.kinds, config.ProviderAnthropic))
	f.addModel(config.LauncherAIModel{ID: "sonnet"})
	f.defaultM = "sonnet"
	f.syncDefaultChoices()
	f.key.SetText("sk-secret")
	closed := false
	f.submit(func() { closed = true })
	if !closed {
		t.Fatalf("the form did not close: %s", f.messages.Text())
	}
	if f.key.Text() != "" {
		t.Error("the API key entry was not cleared after storing")
	}
	if _, ok := a.slot.shown()["claude"]; !ok {
		t.Fatal("the provider was not saved")
	}
	key, err := client.Password(context.Background(), client.NewKeychain(conn), config.AIProviderKeyAttributes("claude"))
	if err != nil || string(key) != "sk-secret" {
		t.Fatalf("stored key = %q, %v", key, err)
	}
	a.remove("claude")
	if len(a.slot.shown()) != 0 {
		t.Fatalf("provider survived removal: %+v", a.slot.shown())
	}
	if _, err := client.Password(context.Background(), client.NewKeychain(conn), config.AIProviderKeyAttributes("claude")); !errors.Is(err, client.ErrNoPassword) {
		t.Errorf("key after removing the provider: %v", err)
	}
}

func TestParsingAndFormattingAIHeaders(t *testing.T) {
	headers, err := parseAIHeaders("# comment\nX-Title: lys\n\nHTTP-Referer:https://example.org\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(headers) != 2 || headers["X-Title"] != "lys" || headers["HTTP-Referer"] != "https://example.org" {
		t.Errorf("headers = %v", headers)
	}
	formatted := formatAIHeaders(headers)
	if !strings.Contains(formatted, "HTTP-Referer: https://example.org") || !strings.Contains(formatted, "X-Title: lys") {
		t.Errorf("formatted = %q", formatted)
	}
	if _, err := parseAIHeaders("no colon"); err == nil {
		t.Error("a line without a colon was accepted")
	}
	if _, err := parseAIHeaders(": value"); err == nil {
		t.Error("an empty header name was accepted")
	}
}

func TestTheProviderTestListsModelsWithTheStoredKeyAndExtraHeaders(t *testing.T) {
	k, _ := keyringKit(t)
	if err := k.storeAPIKey(aiProviderKey("claude"), []byte("sk-ant")); err != nil {
		t.Fatal(err)
	}
	var gotPath, gotKey, gotTitle string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey, gotTitle = r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("X-Title")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"id": "claude-a"}, map[string]any{"id": "claude-b"}}})
	}))
	defer srv.Close()
	p := config.LauncherAIProvider{Type: config.ProviderAnthropic, BaseURL: srv.URL, Headers: map[string]string{"X-Title": "lys"}}
	models, err := fetchAIProviderModels(context.Background(), k, "claude", p, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(models, []string{"claude-a", "claude-b"}) {
		t.Errorf("models = %v", models)
	}
	if gotPath != "/v1/models" || gotKey != "sk-ant" || gotTitle != "lys" {
		t.Errorf("request path %q key %q title %q", gotPath, gotKey, gotTitle)
	}
	const variable = "LYS_SETTINGS_TEST_TITLE"
	p.Headers["X-Title"] = "$" + variable
	gotTitle = ""
	_, err = fetchAIProviderModels(context.Background(), k, "claude", p, time.Second)
	if unset, ok := errors.AsType[*config.UnsetHeaderError](err); !ok || unset.Header != "X-Title" || unset.Variable != variable || gotTitle != "" {
		t.Errorf("a header whose variable is not set: got %v and sent %q", err, gotTitle)
	}
	t.Setenv(variable, "from the environment")
	if _, err := fetchAIProviderModels(context.Background(), k, "claude", p, time.Second); err != nil || gotTitle != "from the environment" {
		t.Errorf("a header that names a variable: got %v and sent %q", err, gotTitle)
	}
	// A missing key is reported precisely, without making a request.
	p.BaseURL = "http://127.0.0.1:1"
	if _, err := fetchAIProviderModels(context.Background(), k, "other", p, time.Second); !errors.Is(err, client.ErrNoPassword) {
		t.Errorf("missing key error = %v, want ErrNoPassword", err)
	}
}

func TestTheProviderTestListsOllamaModelsWithoutAKeyAndReportsHTTPErrors(t *testing.T) {
	k, _ := keyringKit(t)
	k.keyring = func(context.Context) (*client.Client, func(), error) {
		return nil, nil, errors.New("no Secret Service needed")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("ollama path = %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{map[string]any{"name": "llama3.2"}}})
	}))
	defer srv.Close()
	p := config.LauncherAIProvider{Type: config.ProviderOllama, BaseURL: srv.URL}
	models, err := fetchAIProviderModels(context.Background(), k, "local", p, time.Second)
	if err != nil || !slices.Equal(models, []string{"llama3.2"}) {
		t.Fatalf("ollama models = %v, %v", models, err)
	}

	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not allowed", http.StatusUnauthorized)
	})
	if _, err := fetchAIProviderModels(context.Background(), k, "local", p, time.Second); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("401 error = %v", err)
	}
}

func TestModelDiscoveryMergesNewModelsIntoTheForm(t *testing.T) {
	k := testKit(t, "")
	a := aiProvidersControl(t, k)
	f := newAIProviderForm(a, "", nil)
	f.id.SetText("local")
	f.kind.show(slices.Index(f.kinds, config.ProviderOllama))
	f.addModel(config.LauncherAIModel{ID: "llama3.2"})
	f.mergeModels([]string{"llama3.2", "qwen2.5"})
	if len(f.entries) != 2 || f.entries[1].id.Text() != "qwen2.5" {
		t.Fatalf("merged models = %d %+v", len(f.entries), f.entries)
	}
	if labels := f.pick.Items(); !slices.Contains(labels, "qwen2.5") || !slices.Contains(labels, "llama3.2") {
		t.Errorf("default model choices = %v", labels)
	}
}

func TestAModelIsPickedFromThoseOfItsProvider(t *testing.T) {
	k := testKit(t, "")
	f := newAIProviderForm(aiProvidersControl(t, k), "", nil)
	f.id.SetText("claude")
	f.kind.show(slices.Index(f.kinds, config.ProviderAnthropic))
	offered := catalogue.At(config.ProviderAnthropic.DefaultBaseURL())
	i := slices.IndexFunc(offered, func(m catalogue.Model) bool { return m.Window > 0 && m.Price != nil && m.Price.Input > 0 })
	if i < 0 {
		t.Fatal("nothing is known of the models of the provider")
	}
	m := offered[i]
	f.addModel(config.LauncherAIModel{ID: m.ID})
	e := f.entries[0]
	if got := e.context.Placeholder(); got != strconv.Itoa(m.Window) {
		t.Errorf("its context reads %q", got)
	}
	if got := e.price[0].Placeholder(); got != formatRate(m.Price.Input.Dollars()) {
		t.Errorf("its price reads %q", got)
	}
	if got := aiModelFacts(m); !strings.Contains(got, locale.T().Integer(int64(m.Window))) || !strings.Contains(got, "$") {
		t.Errorf("it is offered with %q", got)
	}
	_, p, problem, err := f.input()
	if problem != "" || err != nil || p.Models[0].ContextLimit != 0 || p.Models[0].Price != nil {
		t.Errorf("what is known is written down: %+v, %s, %v", p.Models, problem, err)
	}

	f.baseURL.SetText("https://nowhere.example/v1")
	f.showKnown()
	if got := e.price[0].Placeholder(); got != "" {
		t.Errorf("elsewhere it still costs %q", got)
	}
	f.offerModels()
	if len(f.entries) != 2 {
		t.Errorf("where nothing is known there are %d models to fill in", len(f.entries))
	}
}

func TestAPriceNeedsItsNumbers(t *testing.T) {
	for name, tc := range map[string]struct {
		rates [4]string
		want  *config.LauncherAIModelPrice
		bad   bool
	}{
		"none":        {},
		"both":        {rates: [4]string{"3", "15"}, want: &config.LauncherAIModelPrice{Input: 3, Output: 15}},
		"a comma":     {rates: [4]string{"0,5", "2", "0.05"}, want: &config.LauncherAIModelPrice{Input: 0.5, Output: 2, CacheRead: new(0.05)}},
		"nothing":     {rates: [4]string{"0", "0"}, want: &config.LauncherAIModelPrice{}},
		"half":        {rates: [4]string{"3"}, bad: true},
		"only cached": {rates: [4]string{"", "", "1"}, bad: true},
		"words":       {rates: [4]string{"cheap", "15"}, bad: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAIProviderForm(aiProvidersControl(t, testKit(t, "")), "", nil)
			f.addModel(config.LauncherAIModel{ID: "m"})
			for i, rate := range tc.rates {
				f.entries[0].price[i].SetText(rate)
			}
			models, problem, err := f.collectModels()
			if tc.bad {
				if problem != "settings-launcher-ai-bad-price" || err == nil {
					t.Errorf("it is taken: %+v", models)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(models[0].Price, tc.want) {
				t.Errorf("it is %+v, %v", models, err)
			}
		})
	}
}
