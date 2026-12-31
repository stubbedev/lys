package bridge

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/config"
	desktop "github.com/stubbedev/lys/desktop/config"
)

const (
	work  = "work"
	there = "https://models.example/v1"
)

// over is the client of a service whose one provider is work, signed in with a
// key.
func over(t *testing.T) (*Workspace, *servicetest.Service) {
	t.Helper()
	service := servicetest.New()
	service.Providing.Configured = []agentsapi.ProviderSettings{{
		Provider: agentsapi.Provider{ID: work, Name: "Work", SignedIn: agentsapi.SignInKey, SignIns: []agentsapi.SignInKind{agentsapi.SignInKey}, Models: []agentsapi.Model{{Ref: agentsapi.ModelRef{Provider: work, Model: "one"}}}},
		Settings: desktop.LauncherAIProvider{Name: work, Type: desktop.ProviderOpenAICompat, BaseURL: there},
	}}
	service.Providing.Ready = []agentsapi.ReadyProvider{{
		ID: "copilot", Name: "GitHub Copilot", Settings: desktop.LauncherAIProvider{Type: desktop.ProviderOpenAICompat, BaseURL: there},
		SignIns: []agentsapi.SignInKind{agentsapi.SignInDevice},
	}}
	w, err := Open(t.Context(), Config{Service: service, Dir: t.TempDir(), Home: t.TempDir(), Environ: func() []string { return nil }, Settings: filepath.Join(t.TempDir(), "terminal.json")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Shutdown)
	return w, service
}

func TestEveryTypeOfProviderSurvivesTheForm(t *testing.T) {
	for own, told := range providerTypes {
		if got := typeOf(told, ""); toldType(got) != told {
			t.Errorf("%s is told as %s and saved as %s", own, told, got)
		}
		if got := typeOf(told, own); got != own {
			t.Errorf("%s that nobody changed is saved as %s", own, got)
		}
	}
	if got := typeOf(catalog.TypeAnthropic, desktop.ProviderOpenAI); got != desktop.ProviderAnthropic {
		t.Errorf("one made Anthropic's is saved as %s", got)
	}
}

func TestAKeyIsNeverShownAndOnlySavedWhenItIsTyped(t *testing.T) {
	w, service := over(t)
	now, set, err := w.ProviderSettings(work)
	if err != nil || !set || now.APIKey != keptKey {
		t.Fatalf("shown as %+v, %v, %v", now, set, err)
	}
	for _, update := range []config.ProviderUpdate{
		{Set: map[config.ProviderField]any{config.ProviderFieldBaseURL: there + "/two"}},
		{Set: map[config.ProviderField]any{config.ProviderFieldAPIKey: "typed"}},
		{Unset: []config.ProviderField{config.ProviderFieldAPIKey}},
	} {
		if err := w.UpdateProvider(t.Context(), config.ScopeGlobal, work, update); err != nil {
			t.Fatal(err)
		}
	}
	typed, none := agentsapi.Password("typed"), agentsapi.Password("")
	var got []*agentsapi.Password
	for _, saved := range service.Providing.Saved {
		got = append(got, saved.Key)
	}
	if want := []*agentsapi.Password{nil, &typed, &none}; !reflect.DeepEqual(got, want) {
		t.Errorf("saved other keys than were typed: %d of them", len(got))
	}
	if first := service.Providing.Saved[0]; !reflect.DeepEqual(first.Fields, []string{"base-url"}) || first.Settings.BaseURL != there+"/two" {
		t.Errorf("saved %q of %+v", first.Fields, first.Settings)
	}
}

func TestASavedProviderIsWaitedForUntilItListsItsModels(t *testing.T) {
	const id = "served"
	first := agentsapi.Model{Ref: agentsapi.ModelRef{Provider: id, Model: "one"}}
	for name, of := range map[string]struct {
		then func(*agentsapi.Provider)
		took time.Duration
		want config.ProviderConfig
	}{
		"it lists them": {func(p *agentsapi.Provider) { p.Models = []agentsapi.Model{first} }, time.Second, config.ProviderConfig{ID: id, Name: id, Models: []catalog.Model{toldModel(first)}}},
		"it fails":      {func(p *agentsapi.Provider) { p.Problem = "nobody listens" }, time.Second, config.ProviderConfig{ID: id, Name: id, Problem: "nobody listens"}},
		"it hangs":      {func(*agentsapi.Provider) {}, patience, config.ProviderConfig{ID: id, Name: id}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w, service := over(t)
				service.Providing.Configured = []agentsapi.ProviderSettings{{Provider: agentsapi.Provider{ID: id, Name: id, State: agentsapi.ProviderReady}}}
				time.AfterFunc(time.Second, func() {
					service.Mu.Lock()
					p := &service.Providing.Configured[0].Provider
					of.then(p)
					service.Offers = p.Models
					service.Mu.Unlock()
					w.happened(agentsapi.Event{What: agentsapi.ProvidersChanged{}})
				})
				began := time.Now()
				update := config.ProviderUpdate{Set: map[config.ProviderField]any{config.ProviderFieldBaseURL: there}}
				if err := w.UpdateProvider(t.Context(), config.ScopeGlobal, id, update); err != nil {
					t.Fatal(err)
				}
				if took := time.Since(began); took != of.took {
					t.Errorf("waited %s, not %s", took, of.took)
				}
				if got, _ := w.Config().Providers.Get(id); !reflect.DeepEqual(got, of.want) {
					t.Errorf("has %+v, not %+v", got, of.want)
				}
			})
		})
	}
}

func TestSigningInIsLeftToTheService(t *testing.T) {
	w, service := over(t)
	if _, can := w.SignInFlow(work); can {
		t.Error("a provider that takes a key alone is signed in to with a code")
	}
	flow, can := w.SignInFlow("copilot")
	if !can {
		t.Fatal("Copilot is not signed in to with a code")
	}
	service.Providing.Asks = agentsapi.SignIn{ID: "i", Code: "AB-12", Address: "https://example.org/device"}
	service.Providing.Signs = make(chan error, 1)
	code, err := flow.RequestDeviceCode(t.Context())
	if err != nil || code.UserCode != "AB-12" || code.VerificationURI != "https://example.org/device" {
		t.Fatalf("shows %+v, %v", code, err)
	}
	if got := service.Providing.Started; len(got) != 1 || got[0].Settings == nil || got[0].Settings.BaseURL != there {
		t.Errorf("began %+v", got)
	}
	denied := errors.New("denied")
	service.Providing.Signs <- denied
	if _, err := flow.PollForToken(t.Context(), code); !errors.Is(err, denied) {
		t.Errorf("ended with %v", err)
	}
	service.Providing.Signs <- nil
	if _, err := flow.PollForToken(t.Context(), code); err != nil {
		t.Error(err)
	}
}
