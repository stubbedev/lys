package agentsock

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
)

var (
	readyProviders      = call[agentsapi.None, []agentsapi.ReadyProvider]{"ready-providers", agentsapi.Service.ReadyProviders}
	configuredProviders = call[agentsapi.None, []agentsapi.Provider]{"configured-providers", agentsapi.Service.ConfiguredProviders}
	providerSettings    = call[string, agentsapi.ProviderSettings]{"provider-settings", agentsapi.Service.ProviderSettings}
	saveProvider        = call[agentsapi.SaveProvider, agentsapi.ProviderSettings]{"save-provider", agentsapi.Service.SaveProvider}
	removeProvider      = call[string, agentsapi.None]{"remove-provider", agentsapi.Service.RemoveProvider}
	testProvider        = call[agentsapi.SaveProvider, agentsapi.TestedProvider]{"test-provider", agentsapi.Service.TestProvider}
	startSignIn         = call[agentsapi.StartSignIn, agentsapi.SignIn]{"start-sign-in", agentsapi.Service.StartSignIn}
	awaitSignIn         = call[agentsapi.SignInID, agentsapi.None]{"await-sign-in", agentsapi.Service.AwaitSignIn}
	importCopilot       = call[string, agentsapi.None]{"import-copilot", agentsapi.Service.ImportCopilot}
)

func providerCalls() []server {
	return []server{readyProviders, configuredProviders, providerSettings, saveProvider, removeProvider, testProvider, startSignIn, awaitSignIn, importCopilot}
}

// ReadyProviders implements agentsapi.Providers.
func (c *Client) ReadyProviders(ctx context.Context, req agentsapi.None) ([]agentsapi.ReadyProvider, error) {
	return ask(ctx, c, readyProviders, req)
}

// ConfiguredProviders implements agentsapi.Providers.
func (c *Client) ConfiguredProviders(ctx context.Context, req agentsapi.None) ([]agentsapi.Provider, error) {
	return ask(ctx, c, configuredProviders, req)
}

// ProviderSettings implements agentsapi.Providers.
func (c *Client) ProviderSettings(ctx context.Context, id string) (agentsapi.ProviderSettings, error) {
	return ask(ctx, c, providerSettings, id)
}

// SaveProvider implements agentsapi.Providers.
func (c *Client) SaveProvider(ctx context.Context, req agentsapi.SaveProvider) (agentsapi.ProviderSettings, error) {
	return ask(ctx, c, saveProvider, req)
}

// RemoveProvider implements agentsapi.Providers.
func (c *Client) RemoveProvider(ctx context.Context, id string) (agentsapi.None, error) {
	return ask(ctx, c, removeProvider, id)
}

// TestProvider implements agentsapi.Providers.
func (c *Client) TestProvider(ctx context.Context, req agentsapi.SaveProvider) (agentsapi.TestedProvider, error) {
	return ask(ctx, c, testProvider, req)
}

// StartSignIn implements agentsapi.Providers.
func (c *Client) StartSignIn(ctx context.Context, req agentsapi.StartSignIn) (agentsapi.SignIn, error) {
	return ask(ctx, c, startSignIn, req)
}

// AwaitSignIn implements agentsapi.Providers.
func (c *Client) AwaitSignIn(ctx context.Context, id agentsapi.SignInID) (agentsapi.None, error) {
	return ask(ctx, c, awaitSignIn, id)
}

// ImportCopilot implements agentsapi.Providers.
func (c *Client) ImportCopilot(ctx context.Context, id string) (agentsapi.None, error) {
	return ask(ctx, c, importCopilot, id)
}
