package models

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

func over(cfg config.LauncherAIConfig, key string, err error) *Models {
	return New(func() Settings { return Settings{AI: cfg} }, func(config.LauncherAIProvider) model.CredentialSource {
		return func(context.Context, string) (model.Credential, error) { return model.Credential{Key: key}, err }
	})
}

func TestList(t *testing.T) {
	cfg := config.LauncherAIConfig{DefaultModel: "b/two", Providers: config.AIProviderList{
		{Name: "b", Type: config.ProviderOpenAI, Models: []config.LauncherAIModel{{ID: "one"}, {ID: "two"}}, DefaultModel: "three"},
		{Name: "a", Type: config.ProviderOllama, DefaultModel: "x/y"},
		{Name: "c", Type: config.ProviderOllama},
	}}
	want := []agentsapi.Model{
		{Ref: agentsapi.ModelRef{Provider: "a", Model: "x/y"}, Price: &agentsapi.Price{}},
		{Ref: agentsapi.ModelRef{Provider: "b", Model: "one"}},
		{Ref: agentsapi.ModelRef{Provider: "b", Model: "two"}, Default: true},
		{Ref: agentsapi.ModelRef{Provider: "b", Model: "three"}},
	}
	if got := over(cfg, "", nil).List(); !reflect.DeepEqual(got, want) {
		t.Errorf("lists %+v", got)
	}
	cfg.DefaultModel = "b/new"
	if got := over(cfg, "", nil).List(); len(got) != 5 || !got[4].Default || got[4].Ref.Model != "new" {
		t.Errorf("a default that is not listed: %+v", got)
	}
	if got := over(config.LauncherAIConfig{}, "", nil).List(); len(got) != 0 {
		t.Errorf("without providers %+v", got)
	}
}

func TestOpen(t *testing.T) {
	var sent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	cfg := config.LauncherAIConfig{Providers: config.AIProviderList{{Name: "a", Type: config.ProviderOpenAI, BaseURL: server.URL}}}
	ref := agentsapi.ModelRef{Provider: "a", Model: "m"}
	bus := errors.New("no bus")
	for name, tc := range map[string]struct {
		key  string
		err  error
		want error
		sent string
	}{
		"a key":  {"secret", nil, nil, "Bearer secret"},
		"no key": {"", model.ErrKeyMissing, model.ErrKeyMissing, ""},
		"no bus": {"", bus, bus, ""},
	} {
		sent = ""
		opened, err := over(cfg, tc.key, tc.err).Open(ref)
		if err != nil {
			t.Fatal(err)
		}
		_, err = opened.Stream(t.Context(), model.Request{}, model.Discard{})
		if err == nil || tc.want != nil && !errors.Is(err, tc.want) || sent != tc.sent {
			t.Errorf("%s: %v, sent %q", name, err, sent)
		}
	}
	for _, ref := range []agentsapi.ModelRef{{Provider: "gone", Model: "m"}, {Provider: "a"}} {
		if _, err := over(cfg, "", nil).Open(ref); !errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeNoModel}) {
			t.Errorf("%+v opens with %v", ref, err)
		}
	}
}

func refs(models []agentsapi.Model) []string {
	var out []string
	for _, m := range models {
		text := m.Ref.String()
		if m.Default {
			text += " default"
		}
		out = append(out, text)
	}
	return out
}

func TestAProviderWithoutModelsHasThoseThatLysKnows(t *testing.T) {
	p := config.LauncherAIProvider{Name: "a", Type: config.ProviderAnthropic}
	m := over(config.LauncherAIConfig{Providers: config.AIProviderList{p}}, "", nil)
	got := m.List()
	known := catalogue.Usual(p)
	if len(got) != len(known) || len(got) == 0 || !got[0].Default || got[0].Ref.Model != known[0].ID || got[0].Window != known[0].Window {
		t.Errorf("it has %q, and lys knows %d", refs(got), len(known))
	}
	if m.Refresh(t.Context()) {
		t.Error("it was asked for its models")
	}
}

func TestAServerIsAskedForItsModels(t *testing.T) {
	answer, status := `{"data":[{"id":"small"},{"id":"large"}]}`, http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	p := config.LauncherAIProvider{Name: "a", Type: config.ProviderOpenAICompat, BaseURL: server.URL}
	cfg := config.LauncherAIConfig{Providers: config.AIProviderList{p}}
	m := New(func() Settings { return Settings{AI: cfg} }, func(config.LauncherAIProvider) model.CredentialSource { return nil })
	if got := m.List(); len(got) != 0 {
		t.Errorf("before it was asked it has %q", refs(got))
	}
	if !m.Refresh(t.Context()) || m.Refresh(t.Context()) {
		t.Error("it has something new twice, or not at all")
	}
	if got := refs(m.List()); !slices.Equal(got, []string{"a/small default", "a/large"}) {
		t.Errorf("it has %q", got)
	}
	status = http.StatusInternalServerError
	if !m.Refresh(t.Context()) || m.Fault(p) == nil {
		t.Error("nobody is told that it does not answer")
	}
	if got := refs(m.List()); len(got) != 2 {
		t.Errorf("once it does not answer it has %q", got)
	}
	status = http.StatusOK
	p.Models, p.DiscoverModels = []config.LauncherAIModel{{ID: "mine"}, {ID: "large"}}, true
	cfg.Providers = config.AIProviderList{p}
	if got := refs(m.List()); !slices.Equal(got, []string{"a/mine default", "a/large"}) || m.Fault(p) != nil {
		t.Errorf("set up otherwise it has %q", got)
	}
	m.Refresh(t.Context())
	if got := refs(m.List()); !slices.Equal(got, []string{"a/mine default", "a/large", "a/small"}) {
		t.Errorf("with models of the config it has %q", got)
	}
	cfg.Providers = nil
	if !m.Refresh(t.Context()) || len(m.List()) != 0 {
		t.Error("it is still there once it was removed")
	}
}
