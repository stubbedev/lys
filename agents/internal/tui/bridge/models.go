package bridge

import (
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/csync"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

func chosen(m config.SelectedModel) (agentsapi.ModelRef, agentsapi.Effort) {
	return agentsapi.ModelRef{Provider: string(m.Provider), Model: m.Model}, agentsapi.Effort(m.ReasoningEffort)
}

func selected(ref agentsapi.ModelRef, effort agentsapi.Effort) config.SelectedModel {
	return config.SelectedModel{Provider: catalog.InferenceProvider(ref.Provider), Model: ref.Model, ReasoningEffort: string(effort)}
}

// perMillion is how many tokens a price is told for.
const perMillion = 1_000_000

func toldModel(m agentsapi.Model) catalog.Model {
	out := catalog.Model{
		ID: m.Ref.Model, Name: m.Ref.Model, ContextWindow: int64(m.Window), DefaultMaxTokens: int64(m.MaxOutput),
		CanReason: len(m.Efforts) > 0, SupportsImages: !m.Blind,
	}
	for _, e := range m.Efforts {
		out.ReasoningLevels = append(out.ReasoningLevels, string(e))
	}
	if m.Price != nil {
		normal := &agentsapi.Price{Rates: m.Price.Rates}
		cost := func(u agentsapi.Usage) float64 { return normal.Of(u).Cost.Dollars() }
		out.CostPer1MIn, out.CostPer1MOut = cost(agentsapi.Usage{Input: perMillion}), cost(agentsapi.Usage{Output: perMillion})
		out.CostPer1MInCached, out.CostPer1MOutCached = cost(agentsapi.Usage{CacheWrite: perMillion}), cost(agentsapi.Usage{CacheRead: perMillion})
	}
	return out
}

func (w *Workspace) rereadModels(ctx context.Context) error {
	models, err := w.service.Models(ctx, agentsapi.None{})
	if err != nil {
		return err
	}
	configured, err := w.service.ConfiguredProviders(ctx, agentsapi.None{})
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.models, w.providers = models, configured
	w.config = w.assemble()
	close(w.renewed)
	w.renewed = make(chan struct{})
	return nil
}

// patience is how long a provider that was just set up has to list its models,
// somewhat longer than the service gives it.
const patience = 20 * time.Second

// awaitModels reads the models again, and waits for those of a provider that
// is asked for them. It is over when there are some, when the service tells
// why there are none, and when patience ends.
func (w *Workspace) awaitModels(ctx context.Context, id string) error {
	ctx, stop := context.WithTimeout(ctx, patience)
	defer stop()
	if err := w.rereadModels(ctx); err != nil {
		return err
	}
	for {
		w.mu.Lock()
		renewed, waits := w.renewed, slices.ContainsFunc(w.providers, func(p agentsapi.Provider) bool {
			return p.ID == id && p.State == agentsapi.ProviderReady && p.Problem == "" && len(p.Models) == 0
		})
		w.mu.Unlock()
		if !waits {
			return nil
		}
		select {
		case <-renewed:
		case <-ctx.Done():
			return nil
		}
	}
}

// assemble is the config as the client reads it: its own settings, the models
// of the service, and which of them the session that shows asks.
func (w *Workspace) assemble() *config.Config {
	out := &config.Config{
		Models: map[config.SelectedModelType]config.SelectedModel{}, RecentModels: w.kept.RecentModels, ReasoningEfforts: w.kept.ReasoningEfforts,
		Options: w.kept.Options, Providers: csync.NewMap[catalog.InferenceProvider, config.ProviderConfig](),
		Agents: map[string]config.Agent{
			config.AgentCoder: {ID: config.AgentCoder, Name: "Coder", Model: config.SelectedModelTypeLarge},
			config.AgentTask:  {ID: config.AgentTask, Name: "Task", Model: config.SelectedModelTypeLarge},
		},
	}
	providers := map[string]config.ProviderConfig{}
	for _, p := range w.providers {
		providers[p.ID] = config.ProviderConfig{ID: catalog.InferenceProvider(p.ID), Name: p.Name, Problem: p.Problem}
	}
	for _, m := range w.models {
		p := providers[m.Ref.Provider]
		if p.ID == "" {
			p.ID, p.Name = catalog.InferenceProvider(m.Ref.Provider), m.Ref.Provider
		}
		p.Models = append(p.Models, toldModel(m))
		providers[m.Ref.Provider] = p
		if m.Default {
			out.Models[config.SelectedModelTypeLarge] = selected(m.Ref, agentsapi.EffortDefault)
		}
		if m.Small {
			out.Models[config.SelectedModelTypeSmall] = selected(m.Ref, agentsapi.EffortDefault)
		}
	}
	for id, p := range providers {
		out.Providers.Set(catalog.InferenceProvider(id), p)
	}
	for kind, m := range w.kept.Models {
		if out.IsModelAvailable(m.Provider, m.Model) {
			out.Models[kind] = m
		}
	}
	if s, ok := w.sessions[w.viewed]; ok {
		out.Models[config.SelectedModelTypeLarge] = selected(s.Model, s.Effort)
		if s.Small.Model != "" {
			out.Models[config.SelectedModelTypeSmall] = selected(s.Small, agentsapi.EffortDefault)
		}
	}
	return out
}

// Config implements workspace.Workspace.
func (w *Workspace) Config() *config.Config {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.config
}

// AgentModel implements workspace.Workspace.
func (w *Workspace) AgentModel(context.Context) (workspace.AgentModel, error) {
	cfg := w.Config()
	m, ok := cfg.Models[config.SelectedModelTypeLarge]
	if !ok {
		return workspace.AgentModel{}, workspace.ErrAgentNotInitialized
	}
	out := workspace.AgentModel{ModelCfg: m, CatalogCfg: catalog.Model{ID: m.Model, Name: m.Model}}
	if known := cfg.GetModelByType(config.SelectedModelTypeLarge); known != nil {
		out.CatalogCfg = *known
	}
	if s, ok := w.known(string(w.shown())); ok && s.Window > 0 {
		out.CatalogCfg.ContextWindow = s.Window
	}
	return out, nil
}

// UpdatePreferredModel implements workspace.Workspace. The session that shows
// asks the model from now on, and so do those begun later.
func (w *Workspace) UpdatePreferredModel(scope config.Scope, kind config.SelectedModelType, m config.SelectedModel) error {
	if id := w.shown(); id != "" {
		ref, effort := chosen(m)
		change := agentsapi.ChangeSession{Session: id}
		if kind == config.SelectedModelTypeSmall {
			change.Small = &ref
		} else {
			change.Model, change.Effort = &ref, &effort
		}
		s, err := w.service.ChangeSession(w.ctx, change)
		if err != nil {
			return err
		}
		w.put(s)
	}
	return w.SetConfigField(scope, "models."+string(kind), m)
}

// UpdateAgentModel implements workspace.Workspace.
func (w *Workspace) UpdateAgentModel(ctx context.Context) error { return w.rereadModels(ctx) }

// InitCoderAgent implements workspace.Workspace.
func (w *Workspace) InitCoderAgent(ctx context.Context) error { return w.rereadModels(ctx) }

// GetDefaultSmallModel implements workspace.Workspace.
func (w *Workspace) GetDefaultSmallModel(provider catalog.InferenceProvider) (config.SelectedModel, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	of := slices.DeleteFunc(slices.Clone(w.models), func(m agentsapi.Model) bool { return m.Ref.Provider != string(provider) })
	if i := slices.IndexFunc(of, func(m agentsapi.Model) bool { return m.Small }); i >= 0 {
		return selected(of[i].Ref, agentsapi.EffortDefault), nil
	}
	return w.config.Models[config.SelectedModelTypeLarge], nil
}
