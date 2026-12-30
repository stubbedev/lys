// Package model asks language models for answers: one streaming interface
// over Anthropic's Messages, OpenAI's Responses and Chat Completions, Google's
// Interactions, the Converse of Amazon Bedrock, and Ollama. It knows nothing of sessions, tools or approvals, only of what a
// request holds and of what comes back.
package model

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

// DefaultMaxOutput bounds an answer and the thinking before it, where a
// provider must be told a bound and the request has none.
const DefaultMaxOutput = 32_000

// Client asks one model.
type Client interface {
	// Stream asks for the next answer, tells sink of it as it is written and
	// returns it whole. An answer that stopped early is no error: its Stop
	// says so. After an error nothing of the answer counts.
	Stream(ctx context.Context, req Request, sink Sink) (Reply, error)
	// Info is what the config, the provider and the catalogue tell of the
	// model.
	Info(ctx context.Context) (Info, error)
}

// Sink hears of an answer while it is written.
type Sink interface {
	// Set is the part at index, new or whole.
	Set(index int, part agentsapi.Part)
	// Grow is text that the part at index gained at its end.
	Grow(index int, text string)
}

// Discard is a Sink that ignores what it hears.
type Discard struct{}

// Set implements Sink.
func (Discard) Set(int, agentsapi.Part) {}

// Grow implements Sink.
func (Discard) Grow(int, string) {}

// Role is who a message is from.
type Role string

// The roles.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one message of the conversation. The results of the calls of
// an answer are parts of the one user message after it.
type Message struct {
	Role  Role
	Parts agentsapi.Parts
	// Sent is an answer as its provider wrote it, which goes back to that
	// provider in place of Parts.
	Sent *Sent
	// Introduced names, by its call, the tools that a result is the first
	// to offer.
	Introduced map[agentsapi.CallID][]string
}

// Sent is an answer as its provider wrote it, with the reasoning that only
// the provider can read. Origin says which client can send it back.
type Sent struct {
	Origin  string          `json:"origin"`
	Content json.RawMessage `json:"content"`
}

// Tool is a tool offered to the model.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema"`
}

// Thinking is how a model is told to think.
type Thinking string

// The ways. ThinkingDefault says nothing, which leaves it to the model.
const (
	ThinkingDefault  Thinking = ""
	ThinkingAdaptive Thinking = "adaptive"
	ThinkingBudget   Thinking = "budget"
)

// Request is what the model is asked. Providers cache it by its beginning:
// a request that repeats the one before it and only adds messages costs a
// tenth of one that changes anything.
type Request struct {
	System   []string
	Messages []Message
	Tools    []Tool
	// MaxOutput bounds the answer, 0 for the provider's own bound.
	MaxOutput int
	Effort    agentsapi.Effort
	Thinking  Thinking
	// Session names the conversation, for providers that route or cache by
	// it, which are sent a digest of it. It may be empty.
	Session string
}

// Reply is an answer.
type Reply struct {
	Parts agentsapi.Parts
	// Stop is StopDone, StopTools, StopLength or StopDeclined. The calls of
	// an answer that did not stop for them are incomplete.
	Stop  agentsapi.StopReason
	Usage agentsapi.Usage
	Sent  *Sent
}

// Known is what is known of a model of the provider cfg without asking it: what
// the config says, else the catalogue.
func Known(cfg config.LauncherAIProvider, id string) Info {
	var info Info
	thinks := false
	if m, ok := catalogue.Find(cfg.BaseURLOrDefault(), id); ok {
		info = Info{Window: m.Window, MaxOutput: m.MaxOutput, Efforts: m.Efforts, Blind: !m.Sees, Price: m.Price}
		thinks = m.Thinks
	}
	switch cfg.Protocol() {
	case config.ProviderOllama:
		if info.Price == nil {
			info.Price = &agentsapi.Price{}
		}
	case config.ProviderGemini:
		info.Efforts = among(info.Efforts, geminiEfforts)
		if thinks {
			info.Thinking = ThinkingAdaptive
		}
	case config.ProviderBedrock:
		of := familyOf(id)
		info.Efforts, info.Thinking = among(info.Efforts, of.efforts), of.thinking
	}
	listed, _ := cfg.ModelByID(id)
	return info.configured(listed)
}

// among are the efforts that the API takes too, all of those when the model's are
// unknown.
func among(known, api []agentsapi.Effort) []agentsapi.Effort {
	if known == nil {
		return api
	}
	return slices.DeleteFunc(slices.Clone(known), func(e agentsapi.Effort) bool { return !slices.Contains(api, e) })
}

// configured is info with what the config says of the model, which wins.
func (info Info) configured(listed config.LauncherAIModel) Info {
	if listed.ContextLimit > 0 {
		info.Window = int(listed.ContextLimit)
	}
	if len(listed.Capabilities) > 0 {
		info.Blind = listed.Lacks(config.CapabilityVision)
	}
	if p := listed.Price; p != nil {
		read, write := p.Cached()
		info.Price = &agentsapi.Price{
			Input: agentsapi.Dollars(p.Input), Output: agentsapi.Dollars(p.Output),
			CacheRead: agentsapi.Dollars(read), CacheWrite: agentsapi.Dollars(write),
		}
	}
	return info
}

// told is info with what the provider told of the model itself.
func (info Info) told(by Info) Info {
	info.Window, info.MaxOutput = cmp.Or(by.Window, info.Window), cmp.Or(by.MaxOutput, info.MaxOutput)
	info.Thinking = cmp.Or(by.Thinking, info.Thinking)
	if by.Efforts != nil {
		info.Efforts, info.Thinking, info.Blind = by.Efforts, by.Thinking, by.Blind
	}
	return info
}

// Info is what is known of a model; zero is unknown.
type Info struct {
	// Window is how many tokens a request and its answer may hold together.
	Window    int
	MaxOutput int
	// Efforts are the efforts it takes, nil when unknown.
	Efforts  []agentsapi.Effort
	Thinking Thinking
	// Blind is a model known not to read pictures.
	Blind bool
	// Price is nil when it is unknown.
	Price *agentsapi.Price
}
