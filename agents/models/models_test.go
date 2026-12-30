package models

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/secrets/client"
)

func over(cfg config.LauncherAIConfig, key string, err error) *Models {
	return New(func() Settings { return Settings{AI: cfg} }, func(context.Context, string) (string, error) { return key, err })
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
	cfg := config.LauncherAIConfig{Providers: config.AIProviderList{{Name: "a", Type: config.ProviderOpenAICompat, BaseURL: server.URL}}}
	ref := agentsapi.ModelRef{Provider: "a", Model: "m"}
	bus := errors.New("no bus")
	for name, tc := range map[string]struct {
		key  string
		err  error
		want error
		sent string
	}{
		"a key":  {"secret", nil, nil, "Bearer secret"},
		"no key": {"", client.ErrNoPassword, model.ErrKeyMissing, ""},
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
