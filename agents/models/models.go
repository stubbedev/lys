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

// Settings is what the user chose of the models.
type Settings struct {
	AI     config.LauncherAIConfig
	Agents config.AgentsConfig
}

// usual is the model of a new session, the launcher's where the agents have
// none of their own.
func (s Settings) usual() agentsapi.ModelRef {
	if s.Agents.Model != "" {
		return refOf(s.Agents.Model)
	}
	provider, id, _ := s.AI.SelectedModel()
	return agentsapi.ModelRef{Provider: provider, Model: id}
}

func refOf(text string) agentsapi.ModelRef {
	provider, id, _ := config.SplitAIModelRef(text)
	return agentsapi.ModelRef{Provider: provider, Model: id}
}

// Models are those of the settings as they are at each call.
type Models struct {
	settings func() Settings
	key      func(ctx context.Context, provider string) (string, error)
}

// New reads the API key of a provider with key, whose error is
// client.ErrNoPassword when there is none.
func New(settings func() Settings, key func(ctx context.Context, provider string) (string, error)) *Models {
	return &Models{settings: settings, key: key}
}

// List is the models of every provider, those of each in its order.
func (m *Models) List() []agentsapi.Model {
	settings := m.settings()
	cfg, usual, small := settings.AI, settings.usual(), refOf(settings.Agents.SmallModel)
	var out []agentsapi.Model
	add := func(ref agentsapi.ModelRef) {
		if ref.Model == "" || slices.ContainsFunc(out, func(o agentsapi.Model) bool { return o.Ref == ref }) {
			return
		}
		one := agentsapi.Model{Ref: ref, Default: ref == usual, Small: ref == small}
		if p, ok := cfg.ProviderByID(ref.Provider); ok {
			known := model.Known(p, ref.Model)
			one.Efforts, one.Window, one.MaxOutput, one.Blind, one.Price = known.Efforts, known.Window, known.MaxOutput, known.Blind, known.Price
		}
		out = append(out, one)
	}
	for _, id := range cfg.ProviderIDs() {
		p, _ := cfg.ProviderByID(id)
		for _, listed := range p.Models {
			add(agentsapi.ModelRef{Provider: id, Model: listed.ID})
		}
		add(agentsapi.ModelRef{Provider: id, Model: p.DefaultModelID()})
	}
	add(usual)
	add(small)
	return out
}

// Open is the client of a model.
func (m *Models) Open(ref agentsapi.ModelRef) (model.Client, error) {
	cfg := m.settings().AI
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
