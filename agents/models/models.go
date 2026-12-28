// Package models is the models of the AI providers that the user has set up
// for lys, which the launcher asks too.
package models

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/secrets/client"
)

// Models are those of the config as it is at each call.
type Models struct {
	config func() config.LauncherAIConfig
	key    func(ctx context.Context, provider string) (string, error)
}

// New reads the API key of a provider with key, whose error is
// client.ErrNoPassword when there is none.
func New(cfg func() config.LauncherAIConfig, key func(ctx context.Context, provider string) (string, error)) *Models {
	return &Models{config: cfg, key: key}
}

// List is the models of every provider, those of each in its order.
func (m *Models) List() []agentsapi.Model {
	cfg := m.config()
	provider, id, _ := cfg.SelectedModel()
	selected := agentsapi.ModelRef{Provider: provider, Model: id}
	var out []agentsapi.Model
	add := func(ref agentsapi.ModelRef) {
		if ref.Model != "" && !slices.ContainsFunc(out, func(o agentsapi.Model) bool { return o.Ref == ref }) {
			out = append(out, agentsapi.Model{Ref: ref, Default: ref == selected})
		}
	}
	for _, id := range cfg.ProviderIDs() {
		p, _ := cfg.ProviderByID(id)
		for _, listed := range p.Models {
			add(agentsapi.ModelRef{Provider: id, Model: listed.ID})
		}
		add(agentsapi.ModelRef{Provider: id, Model: p.DefaultModelID()})
	}
	if provider != "" {
		add(selected)
	}
	return out
}

// Open is the client of a model.
func (m *Models) Open(ref agentsapi.ModelRef) (model.Client, error) {
	cfg := m.config()
	provider, ok := cfg.ProviderByID(ref.Provider)
	if !ok {
		return nil, agentsapi.Errorf(agentsapi.CodeNoModel, "no AI provider %q is set up", ref.Provider)
	}
	options := model.Options{Silence: time.Duration(cfg.TimeoutSeconds) * time.Second}
	if provider.TimeoutSeconds > 0 {
		options.Silence = time.Duration(provider.TimeoutSeconds) * time.Second
	}
	if provider.Protocol().NeedsKey() {
		options.Key = func(ctx context.Context) (string, error) {
			key, err := m.key(ctx, ref.Provider)
			if errors.Is(err, client.ErrNoPassword) {
				return "", fmt.Errorf("%w: %w", model.ErrKeyMissing, err)
			}
			return key, err
		}
	}
	opened, err := model.New(provider, ref.Model, options)
	if err != nil {
		return nil, agentsapi.Errorf(agentsapi.CodeNoModel, "%s: %v", ref, err)
	}
	return opened, nil
}
