// Package providers sets up the AI providers of the user for the clients of the
// agents' service.
package providers

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Service implements agentsapi.Providers.
type Service struct{}

var _ agentsapi.Providers = Service{}

var errUnsupported = agentsapi.Errorf(agentsapi.CodeInternal, "not supported yet")

// ReadyProviders implements agentsapi.Providers.
func (Service) ReadyProviders(context.Context, agentsapi.None) ([]agentsapi.ReadyProvider, error) {
	return nil, errUnsupported
}

// ConfiguredProviders implements agentsapi.Providers.
func (Service) ConfiguredProviders(context.Context, agentsapi.None) ([]agentsapi.Provider, error) {
	return nil, errUnsupported
}

// ProviderSettings implements agentsapi.Providers.
func (Service) ProviderSettings(context.Context, string) (agentsapi.ProviderSettings, error) {
	return agentsapi.ProviderSettings{}, errUnsupported
}

// SaveProvider implements agentsapi.Providers.
func (Service) SaveProvider(context.Context, agentsapi.SaveProvider) (agentsapi.ProviderSettings, error) {
	return agentsapi.ProviderSettings{}, errUnsupported
}

// RemoveProvider implements agentsapi.Providers.
func (Service) RemoveProvider(context.Context, string) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}

// TestProvider implements agentsapi.Providers.
func (Service) TestProvider(context.Context, agentsapi.SaveProvider) (agentsapi.TestedProvider, error) {
	return agentsapi.TestedProvider{}, errUnsupported
}

// StartSignIn implements agentsapi.Providers.
func (Service) StartSignIn(context.Context, agentsapi.StartSignIn) (agentsapi.SignIn, error) {
	return agentsapi.SignIn{}, errUnsupported
}

// AwaitSignIn implements agentsapi.Providers.
func (Service) AwaitSignIn(context.Context, agentsapi.SignInID) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}

// ImportCopilot implements agentsapi.Providers.
func (Service) ImportCopilot(context.Context, string) (agentsapi.None, error) {
	return agentsapi.None{}, errUnsupported
}
