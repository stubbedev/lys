package bridge

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/oauth"
	desktop "github.com/stubbedev/lys/desktop/config"
)

// keptKey stands for a key that the service has and does not tell.
const keptKey = desktop.MaskedSecret

var providerTypes = map[desktop.LauncherProviderType]catalog.Type{
	desktop.ProviderAnthropic:    catalog.TypeAnthropic,
	desktop.ProviderOpenAI:       catalog.TypeOpenAI,
	desktop.ProviderGemini:       catalog.TypeGoogle,
	desktop.ProviderBedrock:      catalog.TypeBedrock,
	desktop.ProviderAzure:        catalog.TypeAzure,
	desktop.ProviderVertex:       catalog.TypeVertexAI,
	desktop.ProviderOpenAICompat: catalog.TypeOpenAICompat,
}

func toldType(t desktop.LauncherProviderType) catalog.Type {
	if known, ok := providerTypes[t]; ok {
		return known
	}
	return catalog.TypeOpenAICompat
}

// typeOf is the type that the settings of a provider have for t, was when that
// is told as t already.
func typeOf(t catalog.Type, was desktop.LauncherProviderType) desktop.LauncherProviderType {
	if was != "" && toldType(was) == t {
		return was
	}
	for own, known := range providerTypes {
		if known == t {
			return own
		}
	}
	return desktop.ProviderOpenAICompat
}

// savedFields are the keys of the settings that a field of the form is kept
// in. The key is not among the settings.
var savedFields = map[config.ProviderField]string{
	config.ProviderFieldType:         "type",
	config.ProviderFieldBaseURL:      "base-url",
	config.ProviderFieldExtraHeaders: "headers",
	config.ProviderFieldAPIVersion:   "api-version",
	config.ProviderFieldProject:      "project",
	config.ProviderFieldLocation:     "location",
	config.ProviderFieldRegion:       "region",
	config.ProviderFieldModels:       "models",
	config.ProviderFieldDiscover:     "discover-models",
}

func toldModels(models []agentsapi.Model) []catalog.Model {
	out := make([]catalog.Model, len(models))
	for i, m := range models {
		out[i] = toldModel(m)
	}
	return out
}

// Providers implements workspace.Workspace.
func (w *Workspace) Providers() ([]catalog.Provider, error) {
	ready, err := w.service.ReadyProviders(w.ctx, agentsapi.None{})
	if err != nil {
		return nil, err
	}
	out := make([]catalog.Provider, len(ready))
	for i, p := range ready {
		out[i] = catalog.Provider{
			ID: catalog.InferenceProvider(p.ID), Name: p.Name, APIEndpoint: p.Settings.BaseURL, Type: toldType(p.Settings.Type), Models: toldModels(p.Models),
			DefaultLargeModelID: p.Settings.DefaultModel,
		}
		if len(p.Models) > 0 && p.Settings.DefaultModel == "" {
			out[i].DefaultLargeModelID = p.Models[0].Ref.Model
		}
	}
	return out, nil
}

// before is what a provider is set up with now, or would be with nothing
// filled in, and whether the user has set it up.
func (w *Workspace) before(ctx context.Context, id string) (agentsapi.ProviderSettings, bool, error) {
	now, err := w.service.ProviderSettings(ctx, id)
	if err == nil || !errors.Is(err, agentsapi.ErrNotFound) {
		return now, err == nil, err
	}
	ready, err := w.ready(ctx, id)
	return agentsapi.ProviderSettings{Settings: ready.Settings}, false, err
}

func (w *Workspace) ready(ctx context.Context, id string) (agentsapi.ReadyProvider, error) {
	all, err := w.service.ReadyProviders(ctx, agentsapi.None{})
	if err != nil {
		return agentsapi.ReadyProvider{}, err
	}
	if i := slices.IndexFunc(all, func(p agentsapi.ReadyProvider) bool { return p.ID == id }); i >= 0 {
		return all[i], nil
	}
	return agentsapi.ReadyProvider{}, nil
}

func toldSettings(id string, now agentsapi.ProviderSettings) config.ProviderConfig {
	s := now.Settings
	out := config.ProviderConfig{
		ID: catalog.InferenceProvider(id), Name: now.Provider.Name, BaseURL: s.BaseURL, Type: toldType(s.Type), ExtraHeaders: s.Headers, DisableHTTP2: s.HTTP1Only,
		APIVersion: s.APIVersion, Project: s.Project, Location: s.Location, Region: string(s.Region), AutoDiscoverModels: &s.DiscoverModels,
	}
	if now.Provider.SignedIn == agentsapi.SignInKey {
		out.APIKey = keptKey
	}
	for _, m := range s.Models {
		out.Models = append(out.Models, catalog.Model{ID: m.ID, Name: m.ID})
	}
	return out
}

// ProviderSettings implements workspace.Workspace.
func (w *Workspace) ProviderSettings(id catalog.InferenceProvider) (config.ProviderConfig, bool, error) {
	now, set, err := w.before(w.ctx, string(id))
	if err != nil {
		return config.ProviderConfig{}, false, err
	}
	return toldSettings(string(id), now), set, nil
}

// asked is what the service is asked to save for a provider to be as p says.
func (w *Workspace) asked(ctx context.Context, p config.ProviderConfig) (agentsapi.SaveProvider, bool, error) {
	now, set, err := w.before(ctx, string(p.ID))
	if err != nil {
		return agentsapi.SaveProvider{}, false, err
	}
	s := now.Settings
	s.Type, s.BaseURL, s.Headers = typeOf(p.Type, s.Type), p.BaseURL, p.ExtraHeaders
	s.APIVersion, s.Project, s.Location, s.Region = p.APIVersion, p.Project, p.Location, desktop.BedrockRegion(p.Region)
	if p.AutoDiscoverModels != nil {
		s.DiscoverModels = *p.AutoDiscoverModels
	}
	had := s.Models
	s.Models = nil
	for _, m := range p.Models {
		model := desktop.LauncherAIModel{ID: m.ID}
		if i := slices.IndexFunc(had, func(h desktop.LauncherAIModel) bool { return h.ID == m.ID }); i >= 0 {
			model = had[i]
		}
		s.Models = append(s.Models, model)
	}
	if !set && len(s.Models) == 0 {
		s.DiscoverModels = true
	}
	req := agentsapi.SaveProvider{ID: string(p.ID), Settings: s}
	if p.APIKey != keptKey {
		key := agentsapi.Password(p.APIKey)
		req.Key = &key
	}
	return req, set, nil
}

// TestProvider implements workspace.Workspace.
func (w *Workspace) TestProvider(ctx context.Context, p config.ProviderConfig) error {
	req, _, err := w.asked(ctx, p)
	if err != nil {
		return err
	}
	_, err = w.service.TestProvider(ctx, req)
	return err
}

// UpdateProvider implements workspace.Workspace.
func (w *Workspace) UpdateProvider(ctx context.Context, _ config.Scope, id catalog.InferenceProvider, update config.ProviderUpdate) error {
	now, _, err := w.ProviderSettings(id)
	if err != nil {
		return err
	}
	next, err := update.ApplyTo(now)
	if err != nil {
		return err
	}
	req, set, err := w.asked(ctx, next)
	if err != nil {
		return err
	}
	if !slices.Contains(update.Unset, config.ProviderFieldAPIKey) && update.Set[config.ProviderFieldAPIKey] == nil {
		req.Key = nil
	}
	if set {
		for field, saved := range savedFields {
			if _, changed := update.Set[field]; changed || slices.Contains(update.Unset, field) {
				req.Fields = append(req.Fields, saved)
			}
		}
		slices.Sort(req.Fields)
		if len(req.Fields) == 0 {
			req.Fields = []string{savedFields[config.ProviderFieldType]}
		}
	}
	if _, err := w.service.SaveProvider(ctx, req); err != nil {
		return err
	}
	return w.awaitModels(ctx, req.ID)
}

// RemoveProvider implements workspace.Workspace.
func (w *Workspace) RemoveProvider(ctx context.Context, _ config.Scope, id catalog.InferenceProvider) error {
	if _, err := w.service.RemoveProvider(ctx, string(id)); err != nil {
		return err
	}
	return w.rereadModels(ctx)
}

// signIn is how the service signs in to a provider. What that brings stays
// with the service.
type signIn struct {
	w        *Workspace
	provider string
}

// RequestDeviceCode implements oauth.DeviceFlow.
func (s signIn) RequestDeviceCode(ctx context.Context) (*oauth.DeviceCode, error) {
	now, set, err := s.w.before(ctx, s.provider)
	if err != nil {
		return nil, err
	}
	req := agentsapi.StartSignIn{Provider: s.provider}
	if !set {
		req.Settings = &now.Settings
	}
	began, err := s.w.service.StartSignIn(ctx, req)
	if err != nil {
		return nil, err
	}
	return &oauth.DeviceCode{DeviceCode: string(began.ID), UserCode: began.Code, VerificationURI: began.Address, ExpiresIn: int(time.Until(began.Expires).Seconds())}, nil
}

// PollForToken implements oauth.DeviceFlow.
func (s signIn) PollForToken(ctx context.Context, code *oauth.DeviceCode) (*oauth.Token, error) {
	_, err := s.w.service.AwaitSignIn(ctx, agentsapi.SignInID(code.DeviceCode))
	return &oauth.Token{}, err
}

// SignInFlow implements workspace.Workspace.
func (w *Workspace) SignInFlow(id catalog.InferenceProvider) (oauth.DeviceFlow, bool) {
	ways := []agentsapi.SignInKind(nil)
	if ready, err := w.ready(w.ctx, string(id)); err == nil {
		ways = ready.SignIns
	}
	if now, err := w.service.ProviderSettings(w.ctx, string(id)); err == nil {
		ways = now.Provider.SignIns
	}
	return signIn{w: w, provider: string(id)}, slices.Contains(ways, agentsapi.SignInDevice)
}

// SignedIn implements workspace.Workspace.
func (w *Workspace) SignedIn(ctx context.Context) error { return w.rereadModels(ctx) }

// ImportCopilot implements workspace.Workspace.
func (w *Workspace) ImportCopilot() bool {
	_, err := w.service.ImportCopilot(w.ctx, string(catalog.InferenceProviderCopilot))
	if err != nil && !errors.Is(err, agentsapi.ErrNotFound) {
		w.failed("The sign-in to Copilot was not taken over", err)
	}
	return err == nil && w.rereadModels(w.ctx) == nil
}
