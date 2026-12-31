package config

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/secrets/client"
)

const aiConfigYAML = `launcher:
  search:
    ai:
      provider: claude
      default-model: claude/sonnet
      recent-models: [claude/sonnet, gpt/gpt-4o]
      timeout-seconds: 30
      providers:
        claude:
          type: anthropic
          base-url: https://proxy.example/v1
          headers:
            X-Title: lys
            HTTP-Referer: https://example.org
          discover-models: true
          default-model: sonnet
          recent-models: [sonnet, opus]
          timeout-seconds: 45
          http1-only: true
          models:
            - id: sonnet
              context-limit: 200000
              capabilities: [tools, vision]
            - id: opus
              context-limit: 200000
              capabilities: [tools, vision, reasoning]
        gpt:
          type: openai
          models:
            - id: gpt-4o
              capabilities: [tools]
            - id: "team/model-with-slash"
        local:
          type: ollama
          base-url: http://127.0.0.1:11434
        compat:
          type: openai-compat
          base-url: https://compat.example/v1
      commands:
        - name: Fix
          prompt: Fix {selection}
          keyword: fix
`

func loadAIConfig(t *testing.T, yaml string) *Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestAIProviderRegistryRoundTripsThroughTheConfig(t *testing.T) {
	cfg := loadAIConfig(t, aiConfigYAML)
	ai := cfg.Launcher.Search.AI
	if !slices.Equal(ai.ProviderIDs(), []string{"claude", "compat", "gpt", "local"}) {
		t.Fatalf("provider ids = %v", ai.ProviderIDs())
	}
	claude, ok := ai.ProviderByID("claude")
	if !ok || claude.Type != ProviderAnthropic || claude.BaseURL != "https://proxy.example/v1" || !claude.DiscoverModels || claude.TimeoutSeconds != 45 || !claude.HTTP1Only {
		t.Fatalf("claude = %+v %v", claude, ok)
	}
	if !slices.Equal(claude.RecentModels, []string{"sonnet", "opus"}) || claude.Headers["X-Title"] != "lys" || claude.Headers["HTTP-Referer"] != "https://example.org" {
		t.Errorf("claude headers/recent = %+v %v", claude.Headers, claude.RecentModels)
	}
	m, ok := claude.ModelByID("sonnet")
	if !ok || m.ContextLimit != 200000 || !slices.Equal(m.Capabilities, []string{"tools", "vision"}) {
		t.Errorf("sonnet = %+v %v", m, ok)
	}
	if id, p, ok := ai.DefaultProvider(); !ok || id != "claude" || p.Type != ProviderAnthropic {
		t.Errorf("default provider = %q %+v %v", id, p, ok)
	}
	if pid, mid, ok := ai.SelectedModel(); !ok || pid != "claude" || mid != "sonnet" {
		t.Errorf("selected model = %q %q %v", pid, mid, ok)
	}
	if got := claude.BaseURLOrDefault(); got != "https://proxy.example/v1" {
		t.Errorf("claude base url = %q", got)
	}
	gpt, _ := ai.ProviderByID("gpt")
	if got := gpt.BaseURLOrDefault(); got != "https://api.openai.com/v1" {
		t.Errorf("gpt default base url = %q", got)
	}
	local, _ := ai.ProviderByID("local")
	if got := local.BaseURLOrDefault(); got != "http://127.0.0.1:11434" {
		t.Errorf("local base url = %q", got)
	}
	if got := gpt.DefaultModelID(); got != "gpt-4o" {
		t.Errorf("gpt default model = %q", got)
	}
	if _, ok := gpt.ModelByID("team/model-with-slash"); !ok {
		t.Error("a model id with a slash was lost")
	}
	if pid, mid, ok := SplitAIModelRef("gpt/team/model-with-slash"); !ok || pid != "gpt" || mid != "team/model-with-slash" {
		t.Errorf("SplitAIModelRef = %q %q %v", pid, mid, ok)
	}
	if got := AIModelRef("gpt", "team/model-with-slash"); got != "gpt/team/model-with-slash" {
		t.Errorf("AIModelRef = %q", got)
	}
	if err := ai.Validate(); err != nil {
		t.Errorf("valid config refused: %v", err)
	}
}

func TestAIProviderConfigSchemaDocumentsTheRegistry(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(GenerateSchema(settingslocale.English)), &doc); err != nil {
		t.Fatal(err)
	}
	defs := doc["$defs"].(map[string]any)
	ai := defs["LauncherAIConfig"].(map[string]any)
	props := ai["properties"].(map[string]any)
	for _, key := range []string{"provider", "default-model", "recent-models", "providers", "commands", "timeout-seconds"} {
		if _, ok := props[key]; !ok {
			t.Errorf("LauncherAIConfig lacks %q", key)
		}
	}
	providers := props["providers"].(map[string]any)
	mapDef := defs["AIProviderList"].(map[string]any)
	if mapDef["type"] != "object" || mapDef["additionalProperties"] == nil || providers["$ref"] == nil {
		t.Errorf("providers schema = %#v / %#v, want an object keyed by id", providers, mapDef)
	}
	provider := defs["LauncherAIProvider"].(map[string]any)
	pprops := provider["properties"].(map[string]any)
	for _, key := range []string{"type", "base-url", "region", "api-version", "project", "location", "headers", "discover-models", "models", "default-model", "recent-models", "timeout-seconds", "http1-only"} {
		if _, ok := pprops[key]; !ok {
			t.Errorf("LauncherAIProvider lacks %q", key)
		}
	}
	if _, ok := pprops["api-key"]; ok {
		t.Error("the provider schema carries a plaintext api-key field")
	}
	model := defs["LauncherAIModel"].(map[string]any)
	mprops := model["properties"].(map[string]any)
	for _, key := range []string{"id", "context-limit", "capabilities", "price"} {
		if _, ok := mprops[key]; !ok {
			t.Errorf("LauncherAIModel lacks %q", key)
		}
	}
	enum := defs["LauncherProviderType"].(map[string]any)
	raw, _ := json.Marshal(enum)
	for _, want := range LauncherProviderTypes() {
		if !strings.Contains(string(raw), strconv.Quote(string(want))) {
			t.Errorf("provider type schema %s lacks %s", raw, want)
		}
	}
}

func TestTheFormerAIProviderListMigratesToTheRegistry(t *testing.T) {
	tree, err := ParseYAML(`launcher:
  search:
    ai:
      provider: claude
      providers:
        - name: claude
          kind: anthropic
          url: https://api.anthropic.com
          model: claude-3-5-sonnet
          timeout-seconds: 30
        - name: local
          kind: ollama
          model: llama3.2
        - name: openai
          kind: openai
          url: https://api.openai.com/v1
`)
	if err != nil {
		t.Fatal(err)
	}
	got := migrate(tree)
	providers, _ := PathValue(got, AIProvidersPath)
	registry, ok := providers.(map[string]any)
	if !ok || len(registry) != 3 {
		t.Fatalf("migrated providers = %#v", providers)
	}
	claude := registry["claude"].(map[string]any)
	if claude["type"] != "anthropic" || claude["base-url"] != "https://api.anthropic.com" || claude["default-model"] != "claude-3-5-sonnet" || claude["timeout-seconds"] != int64(30) {
		t.Errorf("claude = %#v", claude)
	}
	models, _ := claude["models"].([]any)
	if len(models) != 1 || models[0].(map[string]any)["id"] != "claude-3-5-sonnet" {
		t.Errorf("claude models = %#v", models)
	}
	if _, has := claude["name"]; has {
		t.Error("name survived as a field")
	}
	if _, has := claude["kind"]; has {
		t.Error("kind survived as a field")
	}
	// The original tree is untouched.
	orig, _ := PathValue(tree, AIProvidersPath)
	if _, isList := orig.([]any); !isList {
		t.Error("migration changed the tree it was given")
	}
	// Loading the migrated shape applies it.
	cfg := loadAIConfig(t, `launcher:
  search:
    ai:
      provider: claude
      providers:
        - name: claude
          kind: anthropic
          model: claude-3-5-sonnet
`)
	p, ok := cfg.Launcher.Search.AI.ProviderByID("claude")
	if !ok || p.Type != ProviderAnthropic || p.DefaultModel != "claude-3-5-sonnet" || len(p.Models) != 1 {
		t.Errorf("migrated provider loaded as %+v", p)
	}
}

func TestAIProviderValidationRefusesBadConfigurations(t *testing.T) {
	valid := LauncherAIProvider{
		Type: ProviderAnthropic, BaseURL: "https://api.anthropic.com",
		Headers:      map[string]string{"X-Title": "lys"},
		Models:       []LauncherAIModel{{ID: "claude", ContextLimit: 1000, Capabilities: []string{"tools"}, Price: &LauncherAIModelPrice{Input: 3, Output: 15}}},
		DefaultModel: "claude",
	}
	if err := valid.Validate("claude"); err != nil {
		t.Fatalf("valid provider refused: %v", err)
	}
	cases := map[string]struct {
		id string
		p  LauncherAIProvider
	}{
		"empty id":         {" ", valid},
		"slash id":         {"a/b", valid},
		"missing type":     {"x", LauncherAIProvider{}},
		"unknown type":     {"x", LauncherAIProvider{Type: "mystery"}},
		"bad url":          {"x", LauncherAIProvider{Type: ProviderOpenAI, BaseURL: "://bad"}},
		"non-local http":   {"x", LauncherAIProvider{Type: ProviderOpenAI, BaseURL: "http://example.org/v1"}},
		"no region":        {"x", LauncherAIProvider{Type: ProviderBedrock}},
		"unknown region":   {"x", LauncherAIProvider{Type: ProviderBedrock, Region: "moon-1"}},
		"needless region":  {"x", LauncherAIProvider{Type: ProviderOpenAI, Region: "eu-north-1"}},
		"needless version": {"x", LauncherAIProvider{Type: ProviderOpenAI, APIVersion: "2024-10-21"}},
		"needless project": {"x", LauncherAIProvider{Type: ProviderGemini, Project: "p"}},
		"azure needs url":  {"x", LauncherAIProvider{Type: ProviderAzure}},
		"odd version":      {"x", LauncherAIProvider{Type: ProviderAzure, BaseURL: "https://me.openai.azure.com", APIVersion: "1&x=2"}},
		"no project":       {"x", LauncherAIProvider{Type: ProviderVertex, Location: "global"}},
		"no location":      {"x", LauncherAIProvider{Type: ProviderVertex, Project: "p"}},
		"odd location":     {"x", LauncherAIProvider{Type: ProviderVertex, Project: "p", Location: "evil.example/"}},
		"compat needs url": {"x", LauncherAIProvider{Type: ProviderOpenAICompat}},
		"bad header name":  {"x", LauncherAIProvider{Type: ProviderOllama, Headers: map[string]string{"Bad Name": "x"}}},
		"newline header":   {"x", LauncherAIProvider{Type: ProviderOllama, Headers: map[string]string{"X-Test": "a\nb"}}},
		"empty model id":   {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: " "}}}},
		"duplicate model":  {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: "m"}, {ID: "m"}}}},
		"empty capability": {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: "m", Capabilities: []string{""}}}}},
		"negative price":   {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: "m", Price: &LauncherAIModelPrice{Input: -1}}}}},
		"absurd price":     {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: "m", Price: &LauncherAIModelPrice{CacheRead: new(1e9)}}}}},
		"missing default":  {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: "m"}}, DefaultModel: "nope"}},
		"missing recent":   {"x", LauncherAIProvider{Type: ProviderOllama, Models: []LauncherAIModel{{ID: "m"}}, RecentModels: []string{"nope"}}},
	}
	for name, tc := range cases {
		if err := tc.p.Validate(tc.id); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := (LauncherAIProvider{Type: ProviderOllama, BaseURL: "http://localhost:11434"}).Validate("local"); err != nil {
		t.Errorf("localhost http refused: %v", err)
	}
	if err := (LauncherAIProvider{Type: ProviderOpenAI, BaseURL: "http://127.0.0.1:8080/v1"}).Validate("local"); err != nil {
		t.Errorf("loopback http refused: %v", err)
	}
	valid.Name = "x"
	cfg := LauncherAIConfig{
		Provider:     "missing",
		DefaultModel: "nope/m",
		RecentModels: []string{"bad", "missing/m"},
		Providers:    AIProviderList{valid},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("a config with a missing default provider/model was accepted")
	}
}

func TestAIProviderConfigDoesNotExpandSecretsOrShellVariables(t *testing.T) {
	cfg := loadAIConfig(t, `launcher:
  search:
    ai:
      providers:
        custom:
          type: openai-compat
          base-url: "https://example.org/$HOME"
          headers:
            X-Token: "$NOT_A_VARIABLE"
`)
	p, ok := cfg.Launcher.Search.AI.ProviderByID("custom")
	if !ok || p.BaseURL != "https://example.org/$HOME" || p.Headers["X-Token"] != "$NOT_A_VARIABLE" {
		t.Errorf("config text was expanded: %+v", p)
	}
}

type fakeAIKeyring struct {
	values map[string][]byte
	calls  int
}

func (k *fakeAIKeyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	k.calls++
	if attrs["xdg:schema"] != AIProviderKeySchema {
		return nil, false, errors.New("unexpected schema")
	}
	v, ok := k.values[attrs["provider"]]
	return slices.Clone(v), ok, nil
}

func TestAIProviderKeyIsLookedUpByIdInTheSecretService(t *testing.T) {
	want := AIProviderKeyAttributes("claude")
	if want["xdg:schema"] != AIProviderKeySchema || want["provider"] != "claude" {
		t.Fatalf("attributes = %v", want)
	}
	if got := AIProviderKeyLabel("claude"); !strings.Contains(got, "claude") {
		t.Errorf("label = %q", got)
	}
	kr := &fakeAIKeyring{values: map[string][]byte{"claude": []byte("  sk-test  ")}}
	got, err := LookupAIProviderKey(context.Background(), kr, "claude")
	if err != nil || got != "sk-test" {
		t.Fatalf("key = %q, %v", got, err)
	}
	if _, err := LookupAIProviderKey(context.Background(), kr, "missing"); !errors.Is(err, client.ErrNoPassword) {
		t.Errorf("missing key error = %v, want ErrNoPassword", err)
	}
	if _, err := LookupAIProviderKey(context.Background(), kr, "empty"); !errors.Is(err, client.ErrNoPassword) {
		t.Errorf("empty key error = %v, want ErrNoPassword", err)
	}
	kr.values["empty"] = []byte("  ")
	if _, err := LookupAIProviderKey(context.Background(), nil, "claude"); err == nil {
		t.Error("a nil keyring was accepted")
	}
	if _, err := LookupAIProviderKey(context.Background(), kr, " "); err == nil {
		t.Error("an empty provider id was accepted")
	}
}

func TestAProviderOfBedrockAnswersInItsRegion(t *testing.T) {
	p, ok := loadAIConfig(t, `launcher:
  search:
    ai:
      providers:
        aws:
          type: bedrock
          region: eu-north-1
`).Launcher.Search.AI.ProviderByID("aws")
	if !ok || p.Region != "eu-north-1" || p.Validate("aws") != nil {
		t.Fatalf("it is %+v, %v", p, p.Validate("aws"))
	}
	if got := p.BaseURLOrDefault(); got != "https://bedrock-runtime.eu-north-1.amazonaws.com" {
		t.Errorf("it answers at %q", got)
	}
	if written, _ := p.MarshalConfig().(map[string]any); written["region"] != "eu-north-1" {
		t.Errorf("it is written as %v", written)
	}
	p.BaseURL = "https://gateway.example"
	if got := p.BaseURLOrDefault(); got != p.BaseURL {
		t.Errorf("behind a gateway it answers at %q", got)
	}
}

func TestAProviderOfVertexAnswersInItsLocation(t *testing.T) {
	for location, want := range map[string]string{
		"global": "https://aiplatform.googleapis.com", "eu": "https://aiplatform.eu.rep.googleapis.com", "europe-west1": "https://europe-west1-aiplatform.googleapis.com",
	} {
		p, ok := loadAIConfig(t, `launcher:
  search:
    ai:
      providers:
        cloud:
          type: vertex
          project: my-project
          location: `+location+`
`).Launcher.Search.AI.ProviderByID("cloud")
		if !ok || p.Project != "my-project" || p.Validate("cloud") != nil || p.BaseURLOrDefault() != want {
			t.Errorf("in %s it is %+v at %q, %v", location, p, p.BaseURLOrDefault(), p.Validate("cloud"))
		}
		if written, _ := p.MarshalConfig().(map[string]any); written["project"] != "my-project" || written["location"] != location {
			t.Errorf("it is written as %v", written)
		}
	}
}

func TestTheSecretsOfAProviderAreMasked(t *testing.T) {
	was := LauncherAIProvider{Type: ProviderOllama, Headers: map[string]string{"X-Key": "secret", "X-Name": "${KEY}", "X-Empty": ""}}
	shown := was.Masked()
	if want := map[string]string{"X-Key": MaskedSecret, "X-Name": "${KEY}", "X-Empty": ""}; !maps.Equal(shown.Headers, want) || was.Headers["X-Key"] != "secret" {
		t.Fatalf("it shows %v of %v", shown.Headers, was.Headers)
	}
	shown.Headers["X-Name"] = "new"
	if got, err := shown.Unmasked(was); err != nil || !maps.Equal(got.Headers, map[string]string{"X-Key": "secret", "X-Name": "new", "X-Empty": ""}) {
		t.Errorf("changed it has %v, %v", got.Headers, err)
	}
	shown.Headers["X-Other"] = MaskedSecret
	if _, err := shown.Unmasked(was); err == nil {
		t.Error("a mask of no secret was taken for one")
	}
}

func TestAProviderTakesFieldsOfAnother(t *testing.T) {
	was := LauncherAIProvider{Name: "x", Type: ProviderOpenAI, BaseURL: "https://a.example", DefaultModel: "m"}
	got, err := was.With([]string{"base-url", "http1-only"}, LauncherAIProvider{Name: "y", Type: ProviderOllama, HTTP1Only: true})
	if want := (LauncherAIProvider{Name: "x", Type: ProviderOpenAI, HTTP1Only: true, DefaultModel: "m"}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("it is %+v, %v, want %+v", got, err, want)
	}
	if _, err := was.With([]string{"api-key"}, was); err == nil {
		t.Error("a setting that is none was taken")
	}
}
