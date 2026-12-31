package servicetest

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Providing is what the service tells of the AI providers, and what the client
// asked to be done with them.
type Providing struct {
	Ready      []agentsapi.ReadyProvider
	Configured []agentsapi.ProviderSettings
	// Lists is what a test of a provider brings, and Untested its error, nil for
	// none.
	Lists    []agentsapi.Model
	Untested error
	// Asks is the sign-in that begins, and Signs what it ends with, once it is
	// there.
	Asks  agentsapi.SignIn
	Signs chan error
	// Unimported fails to import, nil for not.
	Unimported error

	Saved    []agentsapi.SaveProvider
	Removed  []string
	Tested   []agentsapi.SaveProvider
	Started  []agentsapi.StartSignIn
	Imported []string
	// signing is the provider that the sign-in is for.
	signing string
}

func (p *Providing) at(id string) int {
	return slices.IndexFunc(p.Configured, func(c agentsapi.ProviderSettings) bool { return c.Provider.ID == id })
}

// signIn is that the provider with id was signed in to by kind.
func (p *Providing) signIn(id string, kind agentsapi.SignInKind) {
	if i := p.at(id); i >= 0 {
		p.Configured[i].Provider.SignedIn, p.Configured[i].Provider.State = kind, agentsapi.ProviderReady
	}
}

// tellOfProviders tells that they changed. The caller holds Mu.
func (s *Service) tellOfProviders() {
	s.Doing.Apply(s.publish(agentsapi.AllSessions, "", agentsapi.ProvidersChanged{}))
}

// ReadyProviders implements agentsapi.Service.
func (s *Service) ReadyProviders(context.Context, agentsapi.None) ([]agentsapi.ReadyProvider, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Providing.Ready), s.Refused
}

// ConfiguredProviders implements agentsapi.Service.
func (s *Service) ConfiguredProviders(context.Context, agentsapi.None) ([]agentsapi.Provider, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	var out []agentsapi.Provider
	for _, c := range s.Providing.Configured {
		out = append(out, c.Provider)
	}
	return out, s.Refused
}

// ProviderSettings implements agentsapi.Service.
func (s *Service) ProviderSettings(_ context.Context, id string) (agentsapi.ProviderSettings, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	i := s.Providing.at(id)
	switch {
	case s.Refused != nil:
		return agentsapi.ProviderSettings{}, s.Refused
	case i < 0:
		return agentsapi.ProviderSettings{}, agentsapi.ErrNotFound
	}
	return s.Providing.Configured[i], nil
}

// SaveProvider implements agentsapi.Service. It keeps the settings whole,
// whichever fields were to be saved.
func (s *Service) SaveProvider(_ context.Context, req agentsapi.SaveProvider) (agentsapi.ProviderSettings, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.Refused != nil {
		return agentsapi.ProviderSettings{}, s.Refused
	}
	p := &s.Providing
	p.Saved = append(p.Saved, req)
	i := p.at(req.ID)
	if i < 0 {
		i = len(p.Configured)
		p.Configured = append(p.Configured, agentsapi.ProviderSettings{Provider: agentsapi.Provider{ID: req.ID, Name: req.ID, State: agentsapi.ProviderSignedOut}})
	}
	p.Configured[i].Settings = req.Settings
	p.Configured[i].Settings.Name = req.ID
	switch {
	case req.Key == nil:
	case *req.Key == "":
		p.Configured[i].Provider.SignedIn, p.Configured[i].Provider.State = "", agentsapi.ProviderSignedOut
	default:
		p.signIn(req.ID, agentsapi.SignInKey)
	}
	s.tellOfProviders()
	return p.Configured[i], nil
}

// RemoveProvider implements agentsapi.Service.
func (s *Service) RemoveProvider(_ context.Context, id string) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	i := s.Providing.at(id)
	switch {
	case s.Refused != nil:
		return agentsapi.None{}, s.Refused
	case i < 0:
		return agentsapi.None{}, agentsapi.ErrNotFound
	}
	s.Providing.Removed = append(s.Providing.Removed, id)
	s.Providing.Configured = slices.Delete(s.Providing.Configured, i, i+1)
	s.tellOfProviders()
	return agentsapi.None{}, nil
}

// TestProvider implements agentsapi.Service.
func (s *Service) TestProvider(_ context.Context, req agentsapi.SaveProvider) (agentsapi.TestedProvider, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Providing.Tested = append(s.Providing.Tested, req)
	switch {
	case s.Refused != nil:
		return agentsapi.TestedProvider{}, s.Refused
	case s.Providing.Untested != nil:
		return agentsapi.TestedProvider{}, s.Providing.Untested
	}
	return agentsapi.TestedProvider{Models: slices.Clone(s.Providing.Lists)}, nil
}

// StartSignIn implements agentsapi.Service.
func (s *Service) StartSignIn(_ context.Context, req agentsapi.StartSignIn) (agentsapi.SignIn, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.Refused != nil {
		return agentsapi.SignIn{}, s.Refused
	}
	s.Providing.Started = append(s.Providing.Started, req)
	s.Providing.signing = req.Provider
	return s.Providing.Asks, nil
}

// AwaitSignIn implements agentsapi.Service.
func (s *Service) AwaitSignIn(ctx context.Context, id agentsapi.SignInID) (agentsapi.None, error) {
	s.Mu.Lock()
	refused, signs, known := s.Refused, s.Providing.Signs, id == s.Providing.Asks.ID
	s.Mu.Unlock()
	switch {
	case refused != nil:
		return agentsapi.None{}, refused
	case !known:
		return agentsapi.None{}, agentsapi.ErrNotFound
	}
	select {
	case <-ctx.Done():
		return agentsapi.None{}, ctx.Err()
	case err := <-signs:
		if err != nil {
			return agentsapi.None{}, err
		}
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Providing.signIn(s.Providing.signing, agentsapi.SignInDevice)
	s.tellOfProviders()
	return agentsapi.None{}, nil
}

// ImportCopilot implements agentsapi.Service.
func (s *Service) ImportCopilot(_ context.Context, id string) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	switch {
	case s.Refused != nil:
		return agentsapi.None{}, s.Refused
	case s.Providing.Unimported != nil:
		return agentsapi.None{}, s.Providing.Unimported
	}
	s.Providing.Imported = append(s.Providing.Imported, id)
	s.Providing.signIn(id, agentsapi.SignInCopilot)
	s.tellOfProviders()
	return agentsapi.None{}, nil
}
