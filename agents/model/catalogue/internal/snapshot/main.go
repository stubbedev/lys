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
	"net/url"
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
	"vercel":         {"https://ai-gateway.vercel.sh/v1"},
	"cohere":         {"https://api.cohere.ai/compatibility/v1"},
	"perplexity":     {"https://api.perplexity.ai"},
	"venice":         {"https://api.venice.ai/api/v1"},
	"aihubmix":       {"https://aihubmix.com/v1"},
	"azure":          {string(config.ProviderAzure)},
	"google-vertex":  {string(config.ProviderVertex)},
	"opencode":       {"https://opencode.ai/zen/v1"},
	"opencode-go":    {"https://opencode.ai/zen/go/v1"},
}

// types are the providers that are set up as what they are and not as a server
// that speaks as another does.
var types = map[string]config.LauncherProviderType{
	"anthropic":      config.ProviderAnthropic,
	"openai":         config.ProviderOpenAI,
	"google":         config.ProviderGemini,
	"amazon-bedrock": config.ProviderBedrock,
	"azure":          config.ProviderAzure,
	"google-vertex":  config.ProviderVertex,
	"lmstudio":       config.ProviderLMStudio,
}

// formats are what the packages that models.dev names speak.
var formats = map[string]catalogue.Wire{
	"@ai-sdk/openai-compatible": catalogue.WireChat,
	"@ai-sdk/openai":            catalogue.WireResponses,
	"@ai-sdk/anthropic":         catalogue.WireMessages,
	"@ai-sdk/google":            catalogue.WireGenerate,
}

// shapes are the formats that models.dev names apart from the package.
var shapes = map[string]catalogue.Wire{
	"completions": catalogue.WireChat,
	"responses":   catalogue.WireResponses,
}

// usual is the format that the models of a type are asked in, "" for one that
// has a format of its own.
func usual(kind config.LauncherProviderType) catalogue.Wire {
	switch kind {
	case config.ProviderOpenAICompat:
		return catalogue.WireChat
	case config.ProviderAzure:
		return catalogue.WireResponses
	case config.ProviderAnthropic:
		return catalogue.WireMessages
	}
	return ""
}

// baseOf is the address that a format is asked under, which the Messages API
// has without its version.
func baseOf(wire catalogue.Wire, address string) string {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	if wire == catalogue.WireMessages {
		return strings.TrimSuffix(address, catalogue.V1)
	}
	return address
}

// offer is p as the user sets it up, without an ID when it is not known how.
func (p provider) offer(id string) catalogue.Offer {
	o := catalogue.Offer{ID: id, Name: p.Name, Type: types[id]}
	if o.Type != "" {
		return o
	}
	switch wire := formats[p.NPM]; {
	case wire == catalogue.WireMessages && p.API != "":
		o.Type, o.Base = config.ProviderAnthropic, baseOf(wire, p.API)
	case wire != "" && p.API != "":
		o.Type, o.Base = config.ProviderOpenAICompat, baseOf(wire, p.API)
	case len(addresses[id]) > 0:
		o.Type, o.Base = config.ProviderOpenAICompat, addresses[id][0]
	default:
		return catalogue.Offer{}
	}
	return o
}

// route is how m is asked within the offer o of p, empty for as the type of o
// is. One at another host is not followed: the key is for the host of the offer.
func (p provider) route(o catalogue.Offer, m model) catalogue.Route {
	own := formats[p.NPM]
	if o.Type == config.ProviderAzure {
		own = usual(o.Type)
	}
	if own == "" || usual(o.Type) == "" {
		return catalogue.Route{}
	}
	wire := cmp.Or(shapes[m.Provider.Shape], formats[m.Provider.NPM], own)
	base := ""
	if m.Provider.API != "" {
		if base = baseOf(wire, m.Provider.API); host(base) != host(o.Base) {
			return catalogue.Route{}
		}
	}
	if wire == catalogue.WireMessages && base == "" {
		base = baseOf(wire, o.Base)
	}
	if base == o.Base {
		base = ""
	}
	if base == "" && wire == usual(o.Type) {
		return catalogue.Route{}
	}
	return catalogue.Route{Wire: wire, Base: base}
}

func host(address string) string {
	at, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return at.Host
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
		NPM   string `json:"npm"`
		API   string `json:"api"`
		Shape string `json:"shape"`
	} `json:"provider"`
	Status   string `json:"status"`
	Released string `json:"release_date"`
	Cost     *struct {
		rates
		Tiers []tier `json:"tiers"`
	} `json:"cost"`
}

type provider struct {
	Name   string           `json:"name"`
	NPM    string           `json:"npm"`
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
		offer := p.offer(name)
		var lines []string
		for _, id := range slices.SortedFunc(maps.Keys(p.Models), p.newer) {
			m := p.Models[id]
			if !slices.Contains(m.Modalities.Output, "text") || onlyKnownToUser(m.Provider.API) {
				continue
			}
			known, err := m.known(id)
			if err != nil {
				return fmt.Errorf("%s of %s: %w", id, name, err)
			}
			known.Route = p.route(offer, m)
			lines = append(lines, known.Line())
			at[normal(m.Provider.API)] = true
		}
		delete(at, "")
		if len(at) == 0 && offer.ID == "" || len(lines) == 0 {
			continue
		}
		if strings.ContainsAny(offer.Name, "\t\n") {
			return fmt.Errorf("the name %q of %s cannot be written", offer.Name, name)
		}
		fmt.Fprintf(out, "%s\n%s\n", offer.Header(slices.Sorted(maps.Keys(at))), strings.Join(lines, "\n"))
	}
	return out.Flush()
}

// newer orders the models of p: the newest first, and of those that came
// together the dearest.
func (p provider) newer(a, b string) int {
	return cmp.Or(strings.Compare(p.Models[b].Released, p.Models[a].Released), cmp.Compare(p.Models[b].answers(), p.Models[a].answers()), strings.Compare(a, b))
}

// answers is what the answers of m cost, 0 when that is unknown.
func (m model) answers() float64 {
	if m.Cost == nil {
		return 0
	}
	return m.Cost.Output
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
		Ended: m.Status == "deprecated",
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
