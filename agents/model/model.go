// Package model asks language models for answers: one streaming interface
// over Anthropic's Messages, OpenAI's Responses and Chat Completions, and
// Ollama. It knows nothing of sessions, tools or approvals, only of what a
// request holds and of what comes back.
package model

import (
	"context"
	"encoding/json"

	"github.com/stubbedev/lys/agents/agentsapi"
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
	// Info is what the provider tells of the model.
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
	Price agentsapi.Price
}
