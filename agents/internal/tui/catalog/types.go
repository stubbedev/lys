// Package catalog provides the provider and model catalog used to
// configure LLM providers. The struct shape is intentionally identical to
// the former charm.land/catwalk dependency so existing callers keep
// working, but the data is sourced live from models.dev (supplemented
// with OpenRouter's model API) and cached in the local SQLite database
// instead of a vendor catalog service.
package catalog

import desktop "github.com/stubbedev/lys/desktop/config"

// Type represents the type of AI provider.
type (
	Type string
)

// All the supported AI provider types.
const (
	TypeOpenAI       Type = Type(desktop.ProviderOpenAI)
	TypeOpenAICompat Type = Type(desktop.ProviderOpenAICompat)
	TypeAnthropic    Type = Type(desktop.ProviderAnthropic)
	TypeGoogle       Type = "google"
	TypeAzure        Type = Type(desktop.ProviderAzure)
	TypeBedrock      Type = Type(desktop.ProviderBedrock)
	TypeVertexAI     Type = "google-vertex"
)

// InferenceProvider represents the inference provider identifier.
type (
	InferenceProvider string
)

// All the inference providers supported by the system. The values are
// models.dev catalog ids: an id that models.dev does not publish cannot
// be adopted, so a constant here that has no entry upstream is dead
// weight. See known.go for the ids that changed spelling when the
// catalog moved off catwalk.
const (
	InferenceProviderOpenAI      InferenceProvider = InferenceProvider(desktop.ProviderOpenAI)
	InferenceProviderCopilot     InferenceProvider = "github-copilot"
	InferenceProviderOpenCodeZen InferenceProvider = "opencode"
	InferenceProviderOpenCodeGo  InferenceProvider = "opencode-go"
)

// Provider represents an AI provider configuration.
type (
	Provider struct {
		Name                string            `json:"name"`
		ID                  InferenceProvider `json:"id"`
		APIKey              string            `json:"api_key,omitempty"`
		APIEndpoint         string            `json:"api_endpoint,omitempty"`
		Type                Type              `json:"type,omitempty"`
		DefaultLargeModelID string            `json:"default_large_model_id,omitempty"`
		Models              []Model           `json:"models,omitempty"`
		DefaultHeaders      map[string]string `json:"default_headers,omitempty"`
	}
)

// ModelOptions stores extra options for models.
type (
	ModelOptions struct {
		Temperature      *float64       `json:"temperature,omitempty"`
		TopP             *float64       `json:"top_p,omitempty"`
		TopK             *int64         `json:"top_k,omitempty"`
		FrequencyPenalty *float64       `json:"frequency_penalty,omitempty"`
		PresencePenalty  *float64       `json:"presence_penalty,omitempty"`
		ProviderOptions  map[string]any `json:"provider_options,omitempty"`
	}
)

// Model represents an AI model configuration.
type (
	Model struct {
		ID                 string       `json:"id"`
		Name               string       `json:"name"`
		CostPer1MIn        float64      `json:"cost_per_1m_in"`
		CostPer1MOut       float64      `json:"cost_per_1m_out"`
		CostPer1MInCached  float64      `json:"cost_per_1m_in_cached"`
		CostPer1MOutCached float64      `json:"cost_per_1m_out_cached"`
		ContextWindow      int64        `json:"context_window"`
		DefaultMaxTokens   int64        `json:"default_max_tokens"`
		CanReason          bool         `json:"can_reason"`
		ReasoningLevels    []string     `json:"reasoning_levels,omitempty"`
		SupportsImages     bool         `json:"supports_attachments"`
		Options            ModelOptions `json:"options,omitzero"`
		APIEndpoint        string       `json:"api_endpoint,omitempty"`
	}
)

// SignsIn tells whether a provider is signed in to in the browser instead of
// being given a key.
func SignsIn(id InferenceProvider) bool {
	return id == InferenceProviderCopilot || id == InferenceProviderOpenCodeGo || id == InferenceProviderOpenCodeZen
}
