package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/agents/model/copilot"
	"github.com/stubbedev/lys/agents/models"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/urischeme"
)

type carrier func(*http.Request) string

func (c carrier) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(c(r)))}, nil
}

type user struct {
	*Service
	settings *config.Service
	keys     *credentialtest.Keyring
	changes  atomic.Int32
	home     string
}

func newUser(t *testing.T, yaml string, answers carrier) *user {
	t.Helper()
	u := &user{keys: credentialtest.New(), home: t.TempDir()}
	if err := os.WriteFile(filepath.Join(u.home, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	u.settings = config.Load(u.home, func(d config.Diagnostic) { t.Errorf("the config is faulty: %v", d) })
	t.Cleanup(u.settings.Close)
	allowed := access.New(access.Effects{Keyring: u.keys, Over: answers, Now: time.Now, Env: func(name string) string {
		return map[string]string{"HOME": u.home}[name]
	}})
	u.Service = New(Deps{
		Settings: u.settings, Access: allowed, Changed: func() { u.changes.Add(1) }, Now: time.Now, NewID: func() string { return "id" },
		Models: models.New(func() models.Settings {
			c := u.settings.Config()
			return models.Settings{AI: c.Launcher.Search.AI, Agents: c.Agents}
		}, allowed.Source),
	})
	return u
}

func coded(err error) agentsapi.Code {
	if e, ok := errors.AsType[*agentsapi.Error](err); ok {
		return e.Code
	}
	return ""
}

const someProviders = `launcher:
  search:
    ai:
      provider: work
      providers:
        work:
          type: openai-compat
          base-url: https://llm.example/v1
          headers: {X-Secret: hush, X-Name: "${TEAM}"}
          models: [{id: a, context-limit: 9}]
        claude: {type: anthropic}
        here: {type: ollama, models: [{id: m}]}
        broken: {type: vertex, project: p}
`

func TestTheProvidersThatLysKnows(t *testing.T) {
	all, err := newUser(t, "", nil).ReadyProviders(t.Context(), agentsapi.None{})
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]agentsapi.ReadyProvider{}
	for _, p := range all {
		if _, twice := known[p.ID]; twice {
			t.Errorf("%s is there twice", p.ID)
		}
		known[p.ID] = p
		filled := p.Settings
		filled.Name = p.ID
		if err := models.Usable(filled); (err == nil) != (len(p.Fields) == 0) {
			t.Errorf("%s has to have %q filled in: %v", p.ID, p.Fields, err)
		}
		if len(p.Models) == 0 && !p.Settings.DiscoverModels {
			t.Errorf("%s has no models and is not asked for any", p.ID)
		}
	}
	for id, want := range map[string]agentsapi.ReadyProvider{
		"anthropic":      {SignIns: []agentsapi.SignInKind{agentsapi.SignInKey}},
		"github-copilot": {SignIns: []agentsapi.SignInKind{agentsapi.SignInDevice, agentsapi.SignInCopilot}, Headers: copilot.Headers},
		"opencode-go":    {SignIns: []agentsapi.SignInKind{agentsapi.SignInKey, agentsapi.SignInDevice}},
		"google-vertex":  {SignIns: []agentsapi.SignInKind{agentsapi.SignInElsewhere}, Fields: []string{"project", "location"}},
		"amazon-bedrock": {SignIns: []agentsapi.SignInKind{agentsapi.SignInKey}, Fields: []string{"region"}},
		"azure":          {SignIns: []agentsapi.SignInKind{agentsapi.SignInKey}, Fields: []string{"base-url"}},
		"ollama":         {},
		"lmstudio":       {SignIns: []agentsapi.SignInKind{agentsapi.SignInKeyMaybe}},
	} {
		got, ok := known[id]
		if !ok || !reflect.DeepEqual(got.SignIns, want.SignIns) || !slices.Equal(got.Fields, want.Fields) || want.Headers != nil && !reflect.DeepEqual(got.Headers, want.Headers) {
			t.Errorf("%s is %+v", id, agentsapi.ReadyProvider{SignIns: got.SignIns, Fields: got.Fields, Headers: got.Headers})
		}
	}
	if len(known["ollama"].Models) != 0 || len(known["lmstudio"].Models) != 0 || len(known["openrouter"].Models) < 10 {
		t.Error("a server of the user has models that nobody asked it for, or OpenRouter has none")
	}
}

func TestTheProvidersThatAreSetUp(t *testing.T) {
	u := newUser(t, someProviders, nil)
	if err := u.deps.Access.KeepKey(t.Context(), "claude", "sk"); err != nil {
		t.Fatal(err)
	}
	all, err := u.ConfiguredProviders(t.Context(), agentsapi.None{})
	if err != nil {
		t.Fatal(err)
	}
	type told struct {
		id, name string
		state    agentsapi.ProviderState
		signedIn agentsapi.SignInKind
		usual    bool
	}
	var got []told
	for _, p := range all {
		got = append(got, told{p.ID, p.Name, p.State, p.SignedIn, p.Default})
		if (p.State == agentsapi.ProviderFaulty) != (p.Problem != "") || (p.State == agentsapi.ProviderFaulty) != (len(p.Models) == 0) {
			t.Errorf("%s has the problem %q and %d models", p.ID, p.Problem, len(p.Models))
		}
	}
	want := []told{
		{"broken", "broken", agentsapi.ProviderFaulty, "", false},
		{"claude", "Anthropic", agentsapi.ProviderReady, agentsapi.SignInKey, false},
		{"here", "Ollama", agentsapi.ProviderReady, "", false},
		{"work", "work", agentsapi.ProviderSignedOut, "", true},
	}
	want[0].name = models.NameOf(config.LauncherAIProvider{Name: "broken", Type: config.ProviderVertex})
	if !slices.Equal(got, want) {
		t.Errorf("they are %+v, want %+v", got, want)
	}
	u.keys.Fail(errors.New("no bus"))
	all, err = u.ConfiguredProviders(t.Context(), agentsapi.None{})
	if err != nil || !strings.Contains(all[1].Problem, "no bus") || all[1].State != agentsapi.ProviderSignedOut || all[2].Problem != "" {
		t.Errorf("without a keyring they are %+v, %v", all, err)
	}
}

func TestAProviderIsChangedByItsFields(t *testing.T) {
	u := newUser(t, someProviders, nil)
	now, err := u.ProviderSettings(t.Context(), "work")
	if err != nil || now.Settings.Headers["X-Secret"] != agentsapi.MaskedHeader || now.Settings.Headers["X-Name"] != "${TEAM}" {
		t.Fatalf("it is set up as %+v, %v", now.Settings, err)
	}
	next := now.Settings
	next.BaseURL, next.TimeoutSeconds = "https://llm.example/v2", 7
	next.Headers["X-Name"] = "new"
	saved, err := u.SaveProvider(t.Context(), agentsapi.SaveProvider{ID: "work", Settings: next, Fields: []string{"base-url", "headers"}, Key: new(agentsapi.Password("sk-1"))})
	if err != nil || saved.Provider.SignedIn != agentsapi.SignInKey || saved.Settings.Headers["X-Name"] != agentsapi.MaskedHeader {
		t.Fatalf("it is saved as %+v, %v", saved, err)
	}
	p, _ := u.config().ProviderByID("work")
	want := config.LauncherAIProvider{
		Name: "work", Type: config.ProviderOpenAICompat, BaseURL: "https://llm.example/v2", Headers: map[string]string{"X-Secret": "hush", "X-Name": "new"},
		Models: []config.LauncherAIModel{{ID: "a", ContextLimit: 9}},
	}
	if !reflect.DeepEqual(p, want) || len(u.config().Providers) != 4 {
		t.Errorf("it is %+v, want %+v", p, want)
	}
	written, err := os.ReadFile(u.settings.RuntimePath())
	if err != nil || strings.Contains(string(written), "sk-1") {
		t.Errorf("the config holds the key: %v", err)
	}
	if _, err := u.SaveProvider(t.Context(), agentsapi.SaveProvider{ID: "work", Settings: next, Fields: []string{"base-url"}, Key: new(agentsapi.Password(""))}); err != nil || u.keys.Len() != 0 {
		t.Errorf("the key is not forgotten: %v", err)
	}
}

func TestSettingsThatCannotBeUsedAreNotSaved(t *testing.T) {
	compat := config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: "https://llm.example/v1"}
	with := func(change func(*config.LauncherAIProvider)) config.LauncherAIProvider {
		p := compat
		change(&p)
		return p
	}
	for name, req := range map[string]agentsapi.SaveProvider{
		"no name":            {Settings: compat},
		"no address":         {ID: "x", Settings: with(func(p *config.LauncherAIProvider) { p.BaseURL = "" })},
		"a part to fill in":  {ID: "x", Settings: with(func(p *config.LauncherAIProvider) { p.BaseURL = "https://${HOST}/v1" })},
		"in the clear":       {ID: "x", Settings: with(func(p *config.LauncherAIProvider) { p.BaseURL = "http://llm.example/v1" })},
		"a mask of nothing":  {ID: "x", Settings: with(func(p *config.LauncherAIProvider) { p.Headers = map[string]string{"X": agentsapi.MaskedHeader} })},
		"no such field":      {ID: "work", Settings: compat, Fields: []string{"api-key"}},
		"a key for Ollama":   {ID: "x", Settings: config.LauncherAIProvider{Type: config.ProviderOllama}, Key: new(agentsapi.Password("k"))},
		"a key for Copilot":  {ID: "x", Settings: with(func(p *config.LauncherAIProvider) { p.BaseURL = urischeme.HTTPS + copilot.Host }), Key: new(agentsapi.Password("k"))},
		"half of what it is": {ID: "claude", Settings: config.LauncherAIProvider{Type: config.ProviderVertex}, Fields: []string{"type"}},
	} {
		u := newUser(t, someProviders, nil)
		if _, err := u.SaveProvider(t.Context(), req); coded(err) != agentsapi.CodeInvalid {
			t.Errorf("%s is saved with %v", name, err)
		}
		if _, err := os.Stat(u.settings.RuntimePath()); err == nil && len(u.config().Providers) != 4 || u.keys.Len() != 0 {
			t.Errorf("%s: something is saved", name)
		}
		if _, err := u.TestProvider(t.Context(), req); coded(err) != agentsapi.CodeInvalid {
			t.Errorf("%s is tested with %v", name, err)
		}
	}
}

func TestAProviderIsRemovedWithItsKey(t *testing.T) {
	u := newUser(t, someProviders, nil)
	if err := u.deps.Access.KeepKey(t.Context(), "claude", "sk"); err != nil {
		t.Fatal(err)
	}
	if _, err := u.RemoveProvider(t.Context(), "claude"); err != nil || u.keys.Len() != 0 {
		t.Errorf("it is removed with %v, and %d kept", err, u.keys.Len())
	}
	if _, err := u.ProviderSettings(t.Context(), "claude"); coded(err) != agentsapi.CodeNotFound {
		t.Errorf("it is still set up: %v", err)
	}
	if _, err := u.RemoveProvider(t.Context(), "claude"); coded(err) != agentsapi.CodeNotFound {
		t.Errorf("it is removed again: %v", err)
	}
}

func TestSettingsAreTestedBeforeTheyAreSaved(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path != "/v1/models":
			w.WriteHeader(http.StatusInternalServerError)
		case r.Header.Get("Authorization") != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			_, _ = io.WriteString(w, `{"data":[{"id":"a"}]}`)
		}
	}))
	defer server.Close()
	at := func(path string) config.LauncherAIProvider {
		return config.LauncherAIProvider{Type: config.ProviderOpenAI, BaseURL: server.URL + path}
	}
	u := newUser(t, someProviders, nil)
	if err := u.deps.Access.KeepKey(t.Context(), "claude", "good"); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		req  agentsapi.SaveProvider
		want agentsapi.Code
	}{
		"a good key":    {agentsapi.SaveProvider{ID: "x", Settings: at(catalogue.V1), Key: new(agentsapi.Password("good\n"))}, ""},
		"the kept key":  {agentsapi.SaveProvider{ID: "claude", Settings: at(catalogue.V1)}, ""},
		"a bad key":     {agentsapi.SaveProvider{ID: "claude", Settings: at(catalogue.V1), Key: new(agentsapi.Password("bad"))}, agentsapi.CodeSignIn},
		"no key":        {agentsapi.SaveProvider{ID: "x", Settings: at(catalogue.V1)}, agentsapi.CodeSignIn},
		"another place": {agentsapi.SaveProvider{ID: "x", Settings: at("/v2"), Key: new(agentsapi.Password("good"))}, agentsapi.CodeModel},
	} {
		got, err := u.TestProvider(t.Context(), tc.req)
		if coded(err) != tc.want || err == nil && (len(got.Models) != 1 || got.Models[0].Ref != agentsapi.ModelRef{Provider: tc.req.ID, Model: "a"}) {
			t.Errorf("%s: %+v, %v, want the code %q", name, got, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "Bearer") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if u.keys.Len() != 1 || len(u.config().Providers) != 4 || u.changes.Load() != 0 {
		t.Error("a test saves something")
	}
}

func atGitHub(r *http.Request) string {
	switch r.URL.Path {
	case "/login/device/code":
		return `{"device_code":"d","user_code":"AB-CD","verification_uri":"https://github.com/login/device","expires_in":900,"interval":1}`
	case "/login/oauth/access_token":
		return `{"access_token":"gho","token_type":"bearer"}`
	case "/copilot_internal/v2/token":
		return `{"token":"tid","expires_at":4000000000}`
	}
	return ""
}

func TestTheUserSignsInToAProviderThatIsNotSetUpYet(t *testing.T) {
	u := newUser(t, someProviders, atGitHub)
	at := config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: urischeme.HTTPS + copilot.Host}
	begun, err := u.StartSignIn(t.Context(), agentsapi.StartSignIn{Provider: "pilot", Settings: &at})
	if err != nil || begun.Code != "AB-CD" || begun.Address != "https://github.com/login/device" {
		t.Fatalf("it begins as %+v, %v", begun, err)
	}
	if _, err := u.AwaitSignIn(t.Context(), begun.ID); err != nil || u.changes.Load() != 1 {
		t.Fatalf("it ends with %v, told of %d times", err, u.changes.Load())
	}
	saved, err := u.SaveProvider(t.Context(), agentsapi.SaveProvider{ID: "pilot", Settings: at})
	if err != nil || saved.Provider.SignedIn != agentsapi.SignInDevice || saved.Provider.State != agentsapi.ProviderReady || saved.Provider.Name != "GitHub Copilot" {
		t.Errorf("it is saved as %+v, %v", saved.Provider, err)
	}
	for name, tc := range map[string]struct {
		req  agentsapi.StartSignIn
		want agentsapi.Code
	}{
		"nobody":       {agentsapi.StartSignIn{Provider: "nobody"}, agentsapi.CodeNotFound},
		"without code": {agentsapi.StartSignIn{Provider: "claude"}, agentsapi.CodeInvalid},
	} {
		if _, err := u.StartSignIn(t.Context(), tc.req); coded(err) != tc.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := u.AwaitSignIn(t.Context(), "other"); coded(err) != agentsapi.CodeNotFound {
		t.Errorf("a sign-in that never began: %v", err)
	}
}

func TestCopilotIsImported(t *testing.T) {
	u := newUser(t, someProviders, atGitHub)
	if _, err := u.ImportCopilot(t.Context(), "pilot"); coded(err) != agentsapi.CodeNotFound {
		t.Errorf("from nobody: %v", err)
	}
	dir := filepath.Join(u.home, ".config", "github-copilot")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "apps.json"), []byte(`{"github.com:`+copilot.ClientID+`":{"oauth_token":"gho"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := u.ImportCopilot(t.Context(), "claude"); coded(err) != agentsapi.CodeInvalid {
		t.Errorf("for Anthropic: %v", err)
	}
	if _, err := u.ImportCopilot(t.Context(), "pilot"); err != nil || u.keys.Len() != 1 || u.changes.Load() != 1 {
		t.Errorf("it is imported with %v, told of %d times", err, u.changes.Load())
	}
}

func TestClientsAreToldOfWhatChanges(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"data":[{"id":"a"}]}`) }))
	defer server.Close()
	u := newUser(t, "", nil)
	told := make(chan struct{}, 10)
	u.deps.Changed = func() { told <- struct{}{} }
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		u.Run(ctx)
	}()
	defer func() { stop(); <-ended }()
	if _, err := u.SaveProvider(t.Context(), agentsapi.SaveProvider{
		ID: "here", Settings: config.LauncherAIProvider{Type: config.ProviderOpenAICompat, BaseURL: server.URL + catalogue.V1}, Key: new(agentsapi.Password("k")),
	}); err != nil {
		t.Fatal(err)
	}
	for {
		<-told
		all, err := u.ConfiguredProviders(t.Context(), agentsapi.None{})
		if err != nil {
			t.Fatal(err)
		}
		if len(all) == 1 && len(all[0].Models) == 1 && all[0].Models[0].Default {
			return
		}
	}
}
