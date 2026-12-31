package agentsock

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
)

// provided is a service of which a test asks nothing that servicetest lacks.
type provided struct {
	rest
	*servicetest.Service
}

type rest struct{ agentsapi.Service }

func TestAProviderIsSavedAsItWasSent(t *testing.T) {
	s := servicetest.New()
	c := NewClient(serve(t, provided{Service: s}))
	key := agentsapi.Password("sk-1")
	want := agentsapi.SaveProvider{ID: "mine", Fields: []string{"base-url"}, Key: &key, Settings: config.LauncherAIProvider{
		Type: config.ProviderOpenAICompat, BaseURL: "https://llm.example/v1", Headers: map[string]string{"X-Team": agentsapi.MaskedHeader},
		Models: []config.LauncherAIModel{{ID: "a", ContextLimit: 9, Price: &config.LauncherAIModelPrice{Input: 1, CacheRead: new(0.5)}}}, HTTP1Only: true,
	}}
	saved, err := c.SaveProvider(t.Context(), want)
	if err != nil || len(s.Providing.Saved) != 1 || !reflect.DeepEqual(s.Providing.Saved[0], want) {
		t.Fatalf("it came as %+v, %v, want %+v", s.Providing.Saved, err, want)
	}
	told, err := c.ProviderSettings(t.Context(), "mine")
	if err != nil || !reflect.DeepEqual(told, saved) || told.Provider.SignedIn != agentsapi.SignInKey {
		t.Errorf("it is %+v, %v, want %+v", told, err, saved)
	}
	if _, err := c.RemoveProvider(t.Context(), "nobody"); !errors.Is(err, agentsapi.ErrNotFound) {
		t.Errorf("one that is not there is removed: %v", err)
	}
}

func TestASignInIsAwaited(t *testing.T) {
	s := servicetest.New()
	s.Providing.Asks = agentsapi.SignIn{ID: "1", Code: "AB-CD", Address: "https://one.example/device", Expires: time.Unix(1800000000, 0).UTC()}
	s.Providing.Signs = make(chan error, 1)
	s.Providing.Configured = []agentsapi.ProviderSettings{{Provider: agentsapi.Provider{ID: "one", State: agentsapi.ProviderSignedOut}}}
	c := NewClient(serve(t, provided{Service: s}))
	begun, err := c.StartSignIn(t.Context(), agentsapi.StartSignIn{Provider: "one"})
	if err != nil || begun != s.Providing.Asks {
		t.Fatalf("it begins as %+v, %v", begun, err)
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	if _, err := c.AwaitSignIn(gone, begun.ID); err == nil {
		t.Error("nobody waited, and it ended")
	}
	s.Providing.Signs <- nil
	if _, err := c.AwaitSignIn(t.Context(), begun.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := c.ConfiguredProviders(t.Context(), agentsapi.None{}); err != nil || len(got) != 1 || got[0].State != agentsapi.ProviderReady || got[0].SignedIn != agentsapi.SignInDevice {
		t.Errorf("after it they are %+v, %v", got, err)
	}
}
