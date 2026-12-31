// Package models is the models of the AI providers that the user has set up
// for lys, which the launcher asks too.
package models

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

// Settings is what the user chose of the models.
type Settings struct {
	AI     config.LauncherAIConfig
	Agents config.AgentsConfig
}

func refOf(text string) agentsapi.ModelRef {
	provider, id, _ := config.SplitAIModelRef(text)
	return agentsapi.ModelRef{Provider: provider, Model: id}
}

// Source is what the requests to a provider are authorized with, nil for one
// that is asked as it is.
type Source func(config.LauncherAIProvider) model.CredentialSource

// Models are those of the settings as they are at each call.
type Models struct {
	settings func() Settings
	source   Source

	mu    sync.Mutex
	found map[string]found
}

// found is what a provider listed when it was asked.
type found struct {
	by     config.LauncherAIProvider
	models []model.Offered
	err    error
}

// New makes Models of settings.
func New(settings func() Settings, source Source) *Models {
	return &Models{settings: settings, source: source, found: map[string]found{}}
}

// List is the models of every provider, those of each in its order.
func (m *Models) List() []agentsapi.Model {
	settings := m.settings()
	cfg, usual, small := settings.AI, m.usual(settings), refOf(settings.Agents.SmallModel)
	var out []agentsapi.Model
	add := func(one agentsapi.Model) {
		one.Default, one.Small = one.Ref == usual, one.Ref == small
		out = append(out, one)
	}
	for _, id := range cfg.ProviderIDs() {
		p, _ := cfg.ProviderByID(id)
		for _, one := range m.of(p) {
			add(one)
		}
	}
	for _, ref := range []agentsapi.ModelRef{usual, small} {
		if ref.Model != "" && !slices.ContainsFunc(out, func(o agentsapi.Model) bool { return o.Ref == ref }) {
			p, ok := cfg.ProviderByID(ref.Provider)
			if !ok {
				add(agentsapi.Model{Ref: ref})
				continue
			}
			add(Told(ref.Provider, ref.Model, model.Known(p, ref.Model)))
		}
	}
	return out
}

// usual is the model of a new session, the launcher's where the agents have
// none of their own, and the first of the usual provider where neither has.
func (m *Models) usual(s Settings) agentsapi.ModelRef {
	if s.Agents.Model != "" {
		return refOf(s.Agents.Model)
	}
	if provider, id, ok := s.AI.SelectedModel(); ok {
		return agentsapi.ModelRef{Provider: provider, Model: id}
	}
	if _, p, ok := s.AI.DefaultProvider(); ok {
		if all := m.of(p); len(all) > 0 {
			return all[0].Ref
		}
	}
	return agentsapi.ModelRef{}
}

// Of is the models of the provider p: those that the config names, else those
// that lys knows it to have. One that is to be asked has those that it listed.
func (m *Models) Of(p config.LauncherAIProvider) []agentsapi.Model {
	settings := m.settings()
	usual, small := m.usual(settings), refOf(settings.Agents.SmallModel)
	out := m.of(p)
	for i := range out {
		out[i].Default, out[i].Small = out[i].Ref == usual, out[i].Ref == small
	}
	return out
}

func (m *Models) of(p config.LauncherAIProvider) []agentsapi.Model {
	var out []agentsapi.Model
	seen := map[string]bool{"": true}
	add := func(id string, info func() model.Info) {
		if !seen[id] {
			seen[id] = true
			out = append(out, Told(p.Name, id, info()))
		}
	}
	listed := m.listed(p)
	known := func(id string) func() model.Info {
		return func() model.Info {
			if i := slices.IndexFunc(listed, func(o model.Offered) bool { return o.ID == id }); i >= 0 {
				return listed[i].Info
			}
			return model.Known(p, id)
		}
	}
	for _, one := range p.Models {
		add(one.ID, known(one.ID))
	}
	add(p.DefaultModelID(), known(p.DefaultModelID()))
	if len(p.Models) > 0 && !p.DiscoverModels {
		return out
	}
	for _, one := range listed {
		add(one.ID, func() model.Info { return one.Info })
	}
	if len(p.Models) > 0 || len(listed) > 0 {
		return out
	}
	for _, one := range catalogue.Usual(p) {
		add(one.ID, func() model.Info { return model.KnownAs(p, one) })
	}
	return out
}

// Told is a model of a provider with what is known of it.
func Told(provider, id string, info model.Info) agentsapi.Model {
	return agentsapi.Model{
		Ref: agentsapi.ModelRef{Provider: provider, Model: id}, Efforts: info.Efforts, Window: info.Window, MaxOutput: info.MaxOutput, Blind: info.Blind, Price: info.Price,
	}
}

// listed is what p listed when it was asked as it is set up now, without the
// models that a session has no use for.
func (m *Models) listed(p config.LauncherAIProvider) []model.Offered {
	m.mu.Lock()
	had := m.found[p.Name]
	m.mu.Unlock()
	if !asked(p) || !same(had.by, p) {
		return nil
	}
	address := catalogue.AddressOf(p)
	return slices.DeleteFunc(slices.Clone(had.models), func(o model.Offered) bool {
		known, ok := catalogue.Find(address, o.ID)
		return ok && !known.Useful()
	})
}

// asked is whether p is asked for its models: when the user wants that, and when
// nobody else knows of any.
func asked(p config.LauncherAIProvider) bool {
	return p.DiscoverModels || len(p.Models) == 0 && len(catalogue.Usual(p)) == 0
}

// same is whether a and b list the same.
func same(a, b config.LauncherAIProvider) bool {
	a.RecentModels, b.RecentModels = nil, nil
	return reflect.DeepEqual(a, b)
}

// Fault is why the provider p did not list its models when it was asked, nil
// when it did or was not.
func (m *Models) Fault(p config.LauncherAIProvider) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if had := m.found[p.Name]; asked(p) && same(had.by, p) {
		return had.err
	}
	return nil
}

// patience is how long a provider has to list its models.
const patience = 15 * time.Second

// Refresh asks the providers that are to be asked for their models, and is
// whether one answers otherwise than before. What one listed stays when it does
// not answer.
func (m *Models) Refresh(ctx context.Context) (changed bool) {
	cfg := m.settings().AI
	next := map[string]found{}
	var mu sync.Mutex
	var all sync.WaitGroup
	for _, id := range cfg.ProviderIDs() {
		p, _ := cfg.ProviderByID(id)
		if !asked(p) || p.Validate(id) != nil {
			continue
		}
		all.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, patience)
			defer cancel()
			now := found{by: p}
			now.models, now.err = model.Discover(ctx, p, m.options(p))
			mu.Lock()
			defer mu.Unlock()
			next[id] = now
		})
	}
	all.Wait()
	if ctx.Err() != nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, now := range next {
		had := m.found[id]
		if now.err != nil && same(had.by, now.by) {
			now.models = had.models
			next[id] = now
		}
		changed = changed || !reflect.DeepEqual(had.models, now.models) || (had.err == nil) != (now.err == nil)
	}
	changed = changed || len(m.found) != len(next)
	m.found = next
	return changed
}

func (m *Models) options(p config.LauncherAIProvider) model.Options {
	return model.Options{Silence: Silence(m.settings().AI, p), Credential: m.source(p)}
}

// Silence is how long the provider p of cfg may send nothing, 0 for as long as
// any.
func Silence(cfg config.LauncherAIConfig, p config.LauncherAIProvider) time.Duration {
	seconds := cfg.TimeoutSeconds
	if p.TimeoutSeconds > 0 {
		seconds = p.TimeoutSeconds
	}
	return time.Duration(seconds) * time.Second
}

// Open is the client of a model.
func (m *Models) Open(ref agentsapi.ModelRef) (model.Client, error) {
	provider, ok := m.settings().AI.ProviderByID(ref.Provider)
	if !ok {
		return nil, agentsapi.Errorf(agentsapi.CodeNoModel, "no AI provider %q is set up", ref.Provider)
	}
	opened, err := model.New(provider, ref.Model, m.options(provider))
	if err != nil {
		return nil, agentsapi.Errorf(agentsapi.CodeNoModel, "%s: %v", ref, err)
	}
	return opened, nil
}
