// Package providers sets up the AI providers of the user for the clients of the
// agents' service.
package providers

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/agents/model/copilot"
	"github.com/stubbedev/lys/agents/models"
	"github.com/stubbedev/lys/desktop/config"
)

// Settings is the config that the providers are kept in.
type Settings interface {
	Config() *config.Config
	SaveChanges(changes []config.Change) (refused []error, err error)
	Subscribe(seen *config.Config, fn func(*config.Config)) (cancel func())
}

// Deps are what a Service works with.
type Deps struct {
	Settings Settings
	Access   *access.Access
	Models   *models.Models
	// Changed is told that the providers or their models are not as they were.
	Changed func()
	Now     func() time.Time
	NewID   func() string
}

// Service implements agentsapi.Providers.
type Service struct {
	deps Deps
	// stale has the providers asked for their models again.
	stale chan struct{}
	// given has it done at once, as one was given access.
	given chan struct{}

	mu      sync.Mutex
	pending map[agentsapi.SignInID]*access.Pending
}

var _ agentsapi.Providers = (*Service)(nil)

// New makes a Service.
func New(deps Deps) *Service {
	return &Service{deps: deps, stale: make(chan struct{}, 1), given: make(chan struct{}, 1), pending: map[agentsapi.SignInID]*access.Pending{}}
}

// lately is how long what a provider listed is taken for what it has.
const lately = time.Minute

// Run asks the providers for their models, when they are set up otherwise and
// when a client looks at them, and tells of what changes, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	changed := make(chan struct{}, 1)
	seen := s.deps.Settings.Config()
	was := seen.Launcher.Search.AI
	cancel := s.deps.Settings.Subscribe(seen, func(now *config.Config) {
		if !reflect.DeepEqual(was, now.Launcher.Search.AI) {
			was = now.Launcher.Search.AI
			poke(changed)
		}
	})
	defer cancel()
	for {
		if s.deps.Models.Refresh(ctx) {
			s.deps.Changed()
		}
		asked := s.deps.Now()
		for again := false; !again; {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				s.deps.Changed()
				again = true
			case <-s.given:
				again = true
			case <-s.stale:
				again = s.deps.Now().Sub(asked) >= lately
			}
		}
	}
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// ReadyProviders implements agentsapi.Providers.
func (s *Service) ReadyProviders(context.Context, agentsapi.None) ([]agentsapi.ReadyProvider, error) {
	return models.Ready(), nil
}

func (s *Service) config() config.LauncherAIConfig {
	return s.deps.Settings.Config().Launcher.Search.AI
}

// ConfiguredProviders implements agentsapi.Providers.
func (s *Service) ConfiguredProviders(ctx context.Context, _ agentsapi.None) ([]agentsapi.Provider, error) {
	poke(s.stale)
	cfg := s.config()
	ids := cfg.ProviderIDs()
	out := make([]agentsapi.Provider, len(ids))
	for i, id := range ids {
		p, _ := cfg.ProviderByID(id)
		out[i] = s.told(ctx, cfg, p)
	}
	return out, nil
}

// told is what the clients are told of the provider p of cfg.
func (s *Service) told(ctx context.Context, cfg config.LauncherAIConfig, p config.LauncherAIProvider) agentsapi.Provider {
	out := agentsapi.Provider{ID: p.Name, Name: models.NameOf(p), State: agentsapi.ProviderReady, SignIns: access.Ways(p), Default: p.Name == cfg.DefaultProviderID()}
	if err := models.Usable(p); err != nil {
		out.State, out.Problem = agentsapi.ProviderFaulty, err.Error()
		return out
	}
	out.Models = s.deps.Models.Of(p)
	if err := s.deps.Models.Fault(p); err != nil && !errors.Is(err, model.ErrKeyMissing) {
		out.Problem = err.Error()
	}
	given, err := s.deps.Access.Given(ctx, p)
	if err != nil {
		out.Problem = err.Error()
	}
	out.SignedIn = given
	if given == "" && len(out.SignIns) > 0 && !access.Takes(p, agentsapi.SignInKeyMaybe) {
		out.State = agentsapi.ProviderSignedOut
	}
	return out
}

func invalid(err error) error { return agentsapi.Errorf(agentsapi.CodeInvalid, "%v", err) }

func (s *Service) find(id string) (config.LauncherAIProvider, error) {
	p, ok := s.config().ProviderByID(id)
	if !ok {
		return p, agentsapi.Errorf(agentsapi.CodeNotFound, "no AI provider %q is set up", id)
	}
	return p, nil
}

// ProviderSettings implements agentsapi.Providers.
func (s *Service) ProviderSettings(ctx context.Context, id string) (agentsapi.ProviderSettings, error) {
	p, err := s.find(id)
	if err != nil {
		return agentsapi.ProviderSettings{}, err
	}
	return agentsapi.ProviderSettings{Provider: s.told(ctx, s.config(), p), Settings: p.Masked()}, nil
}

// merged is the provider that req makes of those of cfg.
func merged(cfg config.LauncherAIConfig, req agentsapi.SaveProvider) (config.LauncherAIProvider, error) {
	was, had := cfg.ProviderByID(req.ID)
	next, err := req.Settings.Unmasked(was)
	if err != nil {
		return next, invalid(err)
	}
	if had && len(req.Fields) > 0 {
		if next, err = was.With(req.Fields, next); err != nil {
			return next, invalid(err)
		}
	}
	next.Name = req.ID
	if err := models.Usable(next); err != nil {
		return next, invalid(err)
	}
	if req.Key != nil && *req.Key != "" && !access.TakesKey(next) {
		return next, agentsapi.Errorf(agentsapi.CodeInvalid, "provider %q takes no API key", req.ID)
	}
	return next, nil
}

// change makes the providers what do makes of them.
func (s *Service) change(do func(cfg config.LauncherAIConfig, all map[string]config.LauncherAIProvider) error) error {
	var failed error
	refused, err := s.deps.Settings.SaveChanges([]config.Change{{Path: config.AIProvidersPath, To: func(now *config.Config) (any, bool) {
		cfg := now.Launcher.Search.AI
		all := maps.Clone(cfg.ProviderMap())
		if failed = do(cfg, all); failed != nil {
			return nil, false
		}
		return config.Encode(all), true
	}}})
	if failed != nil {
		return failed
	}
	if err = errors.Join(append(refused, err)...); err != nil {
		return fmt.Errorf("save the AI providers: %w", err)
	}
	return nil
}

// SaveProvider implements agentsapi.Providers.
func (s *Service) SaveProvider(ctx context.Context, req agentsapi.SaveProvider) (agentsapi.ProviderSettings, error) {
	err := s.change(func(cfg config.LauncherAIConfig, all map[string]config.LauncherAIProvider) error {
		next, err := merged(cfg, req)
		all[req.ID] = next
		return err
	})
	if err != nil {
		return agentsapi.ProviderSettings{}, err
	}
	if req.Key != nil {
		if err := s.deps.Access.KeepKey(ctx, req.ID, string(*req.Key)); err != nil {
			return agentsapi.ProviderSettings{}, err
		}
		s.renewed()
	}
	return s.ProviderSettings(ctx, req.ID)
}

// renewed is that a provider is given access otherwise than before, and may list
// its models now.
func (s *Service) renewed() {
	s.deps.Changed()
	poke(s.given)
}

// RemoveProvider implements agentsapi.Providers.
func (s *Service) RemoveProvider(ctx context.Context, id string) (agentsapi.None, error) {
	err := s.change(func(_ config.LauncherAIConfig, all map[string]config.LauncherAIProvider) error {
		if _, ok := all[id]; !ok {
			return agentsapi.Errorf(agentsapi.CodeNotFound, "no AI provider %q is set up", id)
		}
		delete(all, id)
		return nil
	})
	if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, s.deps.Access.Forget(ctx, id)
}

// TestProvider implements agentsapi.Providers.
func (s *Service) TestProvider(ctx context.Context, req agentsapi.SaveProvider) (agentsapi.TestedProvider, error) {
	cfg := s.config()
	p, err := merged(cfg, req)
	if err != nil {
		return agentsapi.TestedProvider{}, err
	}
	source := s.deps.Access.Source(p)
	if req.Key != nil && source != nil {
		source = access.Typed(strings.TrimSpace(string(*req.Key)))
	}
	found, err := model.Try(ctx, p, model.Options{Credential: source, Silence: models.Silence(cfg, p)})
	if err != nil {
		coded := model.Coded(err)
		if coded.Code == agentsapi.CodeInternal {
			coded.Code = agentsapi.CodeModel
		}
		return agentsapi.TestedProvider{}, coded
	}
	out := make([]agentsapi.Model, len(found))
	for i, o := range found {
		out[i] = models.Told(p.Name, o.ID, o.Info)
	}
	return agentsapi.TestedProvider{Models: out}, nil
}

// StartSignIn implements agentsapi.Providers.
func (s *Service) StartSignIn(ctx context.Context, req agentsapi.StartSignIn) (agentsapi.SignIn, error) {
	var p config.LauncherAIProvider
	var err error
	if req.Settings == nil {
		p, err = s.find(req.Provider)
	} else {
		p, err = merged(s.config(), agentsapi.SaveProvider{ID: req.Provider, Settings: *req.Settings})
	}
	if err != nil {
		return agentsapi.SignIn{}, err
	}
	begun, err := s.deps.Access.Begin(ctx, p)
	switch {
	case errors.Is(err, access.ErrNoSignIn):
		return agentsapi.SignIn{}, invalid(err)
	case err != nil:
		return agentsapi.SignIn{}, agentsapi.Errorf(agentsapi.CodeModel, "%v", err)
	}
	id := agentsapi.SignInID(s.deps.NewID())
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.pending, func(_ agentsapi.SignInID, one *access.Pending) bool { return !s.deps.Now().Before(one.Expires) })
	s.pending[id] = begun
	return agentsapi.SignIn{ID: id, Code: begun.Code, Address: begun.Address, Expires: begun.Expires}, nil
}

// AwaitSignIn implements agentsapi.Providers.
func (s *Service) AwaitSignIn(ctx context.Context, id agentsapi.SignInID) (agentsapi.None, error) {
	s.mu.Lock()
	one, ok := s.pending[id]
	s.mu.Unlock()
	if !ok {
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeNotFound, "no such sign-in has begun")
	}
	if err := one.Wait(ctx); err != nil {
		if errors.Is(err, access.ErrRefused) || errors.Is(err, access.ErrLate) {
			return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeSignIn, "%v", err)
		}
		return agentsapi.None{}, err
	}
	s.renewed()
	return agentsapi.None{}, nil
}

// ImportCopilot implements agentsapi.Providers.
func (s *Service) ImportCopilot(ctx context.Context, id string) (agentsapi.None, error) {
	p, ok := s.config().ProviderByID(id)
	if !ok {
		all := models.Ready()
		p = all[slices.IndexFunc(all, func(r agentsapi.ReadyProvider) bool { return slices.Contains(r.SignIns, agentsapi.SignInCopilot) })].Settings
		p.Name = id
	}
	err := s.deps.Access.ImportCopilot(ctx, p)
	switch {
	case errors.Is(err, access.ErrNoImport):
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeNotFound, "%v", err)
	case errors.Is(err, access.ErrNotCopilot):
		return agentsapi.None{}, invalid(err)
	case errors.Is(err, copilot.ErrUnavailable):
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeSignIn, "%v", err)
	case err != nil:
		return agentsapi.None{}, err
	}
	s.renewed()
	return agentsapi.None{}, nil
}
