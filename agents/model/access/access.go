// Package access is what lets lys ask an AI provider: the API key that the user
// typed, what a sign-in with a code gave, or what they signed in to Google Cloud
// with. Keys and sign-ins are kept in the Secret Service.
package access

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
)

// Effects are what an Access works with.
type Effects struct {
	Keyring credential.Keyring
	Over    http.RoundTripper
	Now     func() time.Time
	Env     xdg.Env
}

// Access gives out what the requests to a provider are authorized with. One
// sign-in is renewed at a time.
type Access struct {
	fx     Effects
	asker  asker
	google google
	gate   gate
}

// New makes an Access.
func New(fx Effects) *Access {
	asks := asker{now: fx.Now, http: &http.Client{
		Transport: fx.Over, Timeout: authcode.RequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	return &Access{fx: fx, asker: asks, gate: newGate(), google: google{env: fx.Env, asker: asks, gate: newGate()}}
}

// gate lets one at a time through, and those who gave up not at all.
type gate chan struct{}

func newGate() gate { return make(gate, 1) }

func (g gate) enter(ctx context.Context) (leave func(), err error) {
	select {
	case g <- struct{}{}:
		return func() { <-g }, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// Ways are how a provider is given access, the first of them the usual one.
func Ways(p config.LauncherAIProvider) []agentsapi.SignInKind {
	if s, ok := serviceOf(p); ok {
		return s.ways()
	}
	switch p.KeyUse() {
	case config.KeyRequired:
		return []agentsapi.SignInKind{agentsapi.SignInKey}
	case config.KeyOptional:
		return []agentsapi.SignInKind{agentsapi.SignInKeyMaybe}
	case config.KeyAmbient:
		return []agentsapi.SignInKind{agentsapi.SignInElsewhere}
	}
	return nil
}

// Takes is whether the provider is given access by way.
func Takes(p config.LauncherAIProvider, way agentsapi.SignInKind) bool {
	return slices.Contains(Ways(p), way)
}

// TakesKey is whether an API key is kept for the provider.
func TakesKey(p config.LauncherAIProvider) bool {
	return Takes(p, agentsapi.SignInKey) || Takes(p, agentsapi.SignInKeyMaybe)
}

// Source is what the requests to the provider are authorized with, nil for one
// that is asked as it is.
func (a *Access) Source(p config.LauncherAIProvider) model.CredentialSource {
	switch p.KeyUse() {
	case config.KeyNone:
		return nil
	case config.KeyAmbient:
		return a.google.credential
	}
	return func(ctx context.Context, refused string) (model.Credential, error) {
		if TakesKey(p) {
			key, err := a.key(ctx, p)
			if key != "" || err != nil {
				return model.Credential{Key: key}, err
			}
		}
		s, ok := serviceOf(p)
		if !ok {
			return model.Credential{}, fmt.Errorf("%w: %w for provider %q", model.ErrKeyMissing, client.ErrNoPassword, p.Name)
		}
		return a.signedIn(ctx, p, s, refused)
	}
}

// Typed is the source of a key that the user typed and that is not kept yet.
func Typed(key string) model.CredentialSource {
	return func(context.Context, string) (model.Credential, error) { return model.Credential{Key: key}, nil }
}

// key is the API key kept for the provider, "" for none.
func (a *Access) key(ctx context.Context, p config.LauncherAIProvider) (string, error) {
	key, err := config.LookupAIProviderKey(ctx, a.fx.Keyring, p.Name)
	if errors.Is(err, client.ErrNoPassword) {
		return "", nil
	}
	return key, err
}

// Given is the way that the provider was given access, "" for none yet.
func (a *Access) Given(ctx context.Context, p config.LauncherAIProvider) (agentsapi.SignInKind, error) {
	if Takes(p, agentsapi.SignInElsewhere) {
		if _, err := a.google.read(); err != nil {
			if errors.Is(err, model.ErrKeyMissing) {
				return "", nil
			}
			return "", err
		}
		return agentsapi.SignInElsewhere, nil
	}
	if TakesKey(p) {
		key, err := a.key(ctx, p)
		if err != nil {
			return "", err
		}
		if key != "" {
			return agentsapi.SignInKey, nil
		}
	}
	if _, ok := serviceOf(p); !ok {
		return "", nil
	}
	h, err := a.load(ctx, p)
	return h.Way, err
}

// KeepKey keeps the API key of the provider with id in the place of what gave it
// access before, "" for nothing.
func (a *Access) KeepKey(ctx context.Context, id, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return a.Forget(ctx, id)
	}
	if err := a.fx.Keyring.Store(ctx, config.AIProviderKeyLabel(id), config.AIProviderKeyAttributes(id), []byte(key)); err != nil {
		return fmt.Errorf("keep the API key of provider %q: %w", id, err)
	}
	return a.drop(ctx, id, signInAttributes(id))
}

// Forget drops the API key and the sign-in of the provider with id.
func (a *Access) Forget(ctx context.Context, id string) error {
	return errors.Join(a.drop(ctx, id, config.AIProviderKeyAttributes(id)), a.drop(ctx, id, signInAttributes(id)))
}

func (a *Access) drop(ctx context.Context, id string, attrs map[string]string) error {
	if err := a.fx.Keyring.Delete(ctx, attrs); err != nil {
		return fmt.Errorf("forget the access to provider %q: %w", id, err)
	}
	return nil
}

// serviceOf is who signs users in for the provider.
func serviceOf(p config.LauncherAIProvider) (service, bool) {
	at, err := url.Parse(p.BaseURLOrDefault())
	if err != nil || at.Scheme != "https" {
		return nil, false
	}
	for _, s := range services {
		if s.of(at) {
			return s, true
		}
	}
	return nil, false
}
