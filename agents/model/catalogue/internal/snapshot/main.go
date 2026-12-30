// Command snapshot reads the catalogue of models.dev, its api.json, from the
// standard input and writes of it what the catalogue of the agents holds.
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

// addresses are those that models.dev leaves out, or knows no more though they
// answer.
var addresses = map[string][]string{
	"anthropic":      {config.ProviderAnthropic.DefaultBaseURL()},
	"google":         {config.ProviderGemini.DefaultBaseURL()},
	"amazon-bedrock": ofBedrock(),
	"openai":         {config.ProviderOpenAI.DefaultBaseURL()},
	"mistral":        {"https://api.mistral.ai/v1"},
	"groq":           {"https://api.groq.com/openai/v1"},
	"xai":            {"https://api.x.ai/v1"},
	"togetherai":     {"https://api.together.xyz/v1"},
	"cerebras":       {"https://api.cerebras.ai/v1"},
	"deepinfra":      {"https://api.deepinfra.com/v1/openai"},
	"openrouter":     {"https://openrouter.ai/api/v1"},
	"opencode":       {"https://opencode.ai/zen/v1"},
	"opencode-go":    {"https://opencode.ai/zen/go/v1"},
}

func ofBedrock() []string {
	regions := config.BedrockRegions()
	out := make([]string, len(regions))
	for i, r := range regions {
		out[i] = r.RuntimeURL()
	}
	return out
}

type rates struct {
	Input      float64  `json:"input"`
	Output     float64  `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
	Reasoning  *float64 `json:"reasoning"`
}

type tier struct {
	rates
	Tier struct {
		Type string `json:"type"`
		Size int64  `json:"size"`
	} `json:"tier"`
}

type model struct {
	Reasoning bool `json:"reasoning"`
	Options   []struct {
		Type   string    `json:"type"`
		Values []*string `json:"values"`
	} `json:"reasoning_options"`
	ToolCall   bool `json:"tool_call"`
	Modalities struct {
		Input  []string `json:"input"`
		Output []string `json:"output"`
	} `json:"modalities"`
	Limit struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
	Provider struct {
		API string `json:"api"`
	} `json:"provider"`
	Cost *struct {
		rates
		Tiers []tier `json:"tiers"`
	} `json:"cost"`
}

type provider struct {
	API    string           `json:"api"`
	Models map[string]model `json:"models"`
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "snapshot:", err)
		os.Exit(1)
	}
}

func run(in io.Reader, to io.Writer) error {
	var all map[string]provider
	if err := json.NewDecoder(in).Decode(&all); err != nil {
		return fmt.Errorf("read the catalogue: %w", err)
	}
	for name := range addresses {
		if _, ok := all[name]; !ok {
			return fmt.Errorf("the catalogue has no provider %q any more", name)
		}
	}
	out := bufio.NewWriter(to)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		p := all[name]
		at := map[string]bool{}
		for _, address := range append(slices.Clone(addresses[name]), p.API) {
			at[normal(address)] = true
		}
		var lines []string
		for _, id := range slices.Sorted(maps.Keys(p.Models)) {
			m := p.Models[id]
			if !slices.Contains(m.Modalities.Output, "text") || onlyKnownToUser(m.Provider.API) {
				continue
			}
			known, err := m.known(id)
			if err != nil {
				return fmt.Errorf("%s of %s: %w", id, name, err)
			}
			lines = append(lines, known.Line())
			at[normal(m.Provider.API)] = true
		}
		delete(at, "")
		if len(at) == 0 || len(lines) == 0 {
			continue
		}
		fmt.Fprintf(out, "%s%s\n%s\n", catalogue.AddressMark, strings.Join(slices.Sorted(maps.Keys(at)), " "), strings.Join(lines, "\n"))
	}
	return out.Flush()
}

// onlyKnownToUser reports whether an address has a part for its user to fill in.
func onlyKnownToUser(address string) bool { return strings.Contains(address, "${") }

// normal is an address as it is looked up, "" for one that nobody can look up.
func normal(address string) string {
	if onlyKnownToUser(address) {
		return ""
	}
	return catalogue.Address(address)
}

// known is what the catalogue of the agents has of m.
func (m model) known(id string) (catalogue.Model, error) {
	if id == "" || strings.HasPrefix(id, catalogue.AddressMark) || strings.ContainsAny(id, "\t\n") {
		return catalogue.Model{}, fmt.Errorf("the id %q cannot be written", id)
	}
	out := catalogue.Model{
		ID: id, Window: m.Limit.Context, MaxOutput: m.Limit.Output,
		Sees: slices.Contains(m.Modalities.Input, "image"), Calls: m.ToolCall, Thinks: m.Reasoning,
	}
	for _, o := range m.Options {
		for _, v := range o.Values {
			if m.Reasoning && o.Type == "effort" && v != nil && slices.Contains(agentsapi.Efforts(), agentsapi.Effort(*v)) {
				out.Efforts = append(out.Efforts, agentsapi.Effort(*v))
			}
		}
	}
	c := m.Cost
	// Usage does not tell a price of its own for thoughts apart, so what such a
	// model costs is unknown.
	if c == nil || c.Reasoning != nil && *c.Reasoning != c.Output {
		return out, nil
	}
	out.Price = &agentsapi.Price{Rates: c.known()}
	slices.SortFunc(c.Tiers, func(a, b tier) int { return cmp.Compare(a.Tier.Size, b.Tier.Size) })
	for _, t := range c.Tiers {
		if t.Tier.Type != "context" {
			return catalogue.Model{}, fmt.Errorf("unknown tier %q", t.Tier.Type)
		}
		out.Price.Above = append(out.Price.Above, agentsapi.RatesAbove{Tokens: t.Tier.Size, Rates: t.known()})
	}
	return out, nil
}

// known are r with cached tokens at the price of others where nothing else is
// said of them.
func (r rates) known() agentsapi.Rates {
	return agentsapi.Rates{
		Input: agentsapi.Dollars(r.Input), Output: agentsapi.Dollars(r.Output),
		CacheRead: agentsapi.Dollars(*cmp.Or(r.CacheRead, &r.Input)), CacheWrite: agentsapi.Dollars(*cmp.Or(r.CacheWrite, &r.Input)),
	}
}
