package models

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/endpoint"
)

// servers are the servers of models that the catalogue has no offer of.
var servers = []catalogue.Offer{
	{ID: "litellm", Name: "LiteLLM", Type: config.ProviderLiteLLM},
	{ID: "llamacpp", Name: "llama.cpp", Type: config.ProviderLlamaCpp},
	{ID: "ollama", Name: "Ollama", Type: config.ProviderOllama},
	{ID: "omlx", Name: "oMLX", Type: config.ProviderOMLX},
}

// Ready are the providers that lys knows, for the user to set up, by their
// names.
var Ready = sync.OnceValue(func() []agentsapi.ReadyProvider {
	offers := append(catalogue.Offers(), servers...)
	out := make([]agentsapi.ReadyProvider, len(offers))
	for i, o := range offers {
		out[i] = readyOf(o)
	}
	slices.SortStableFunc(out, func(a, b agentsapi.ReadyProvider) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
})

func readyOf(o catalogue.Offer) agentsapi.ReadyProvider {
	settings := config.LauncherAIProvider{Name: o.ID, Type: o.Type, BaseURL: o.Base}
	out := agentsapi.ReadyProvider{ID: o.ID, Name: o.Name, Fields: missing(settings), Headers: model.Headers(settings), SignIns: access.Ways(settings)}
	for _, m := range o.Models {
		if m.Useful() && !settings.OwnServer() {
			out.Models = append(out.Models, Told(o.ID, m.ID, model.KnownAs(settings, m)))
		}
	}
	settings.DiscoverModels = len(out.Models) == 0
	out.Settings = settings
	return out
}

// missing are the keys of the settings that a provider of the type of p needs
// and has not.
func missing(p config.LauncherAIProvider) []string {
	out := p.Missing()
	if unfilled(p.BaseURL) {
		out = append(out, config.ProviderBaseURLKey)
	}
	return out
}

// unfilled reports an address with a part for the user to fill in.
func unfilled(address string) bool { return strings.Contains(address, "${") }

// NameOf is what a provider that the user set up as p is called.
func NameOf(p config.LauncherAIProvider) string {
	for _, r := range Ready() {
		s := r.Settings
		if s.Type != p.Protocol() {
			continue
		}
		at := s.BaseURLOrDefault()
		if at == "" || catalogue.Address(at) == catalogue.Address(p.BaseURLOrDefault()) {
			return r.Name
		}
	}
	return p.Name
}

// Usable is why nobody can be asked with the settings p, nil when they can.
func Usable(p config.LauncherAIProvider) error {
	if err := p.Validate(p.Name); err != nil {
		return err
	}
	if unfilled(p.BaseURL) {
		return fmt.Errorf("provider %q: the address %s has a part to fill in", p.Name, p.BaseURL)
	}
	if _, err := endpoint.Parse(p.BaseURLOrDefault()); err != nil {
		return fmt.Errorf("provider %q: %w", p.Name, err)
	}
	return nil
}
