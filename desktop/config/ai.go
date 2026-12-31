package config

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/jsontype"
	"github.com/stubbedev/lys/secrets/client"
)

// LauncherAIConfig is a [launcher] schema type.
//
// AI providers, saved AI commands and tool calling. Nothing is sent until a
// provider is configured and the user asks.
type LauncherAIConfig struct {
	// Provider asked by default, by its id; empty asks the first configured
	// provider. An id of a configured backend selects that backend too when
	// `backend` is empty.
	Provider string `cfg:"provider"`
	// External chat backend asked by default, by its id; empty uses
	// `provider`.
	Backend string `cfg:"backend"`
	// Default model: `provider/model`, or a model id of the default
	// provider. Empty asks the provider's default model.
	DefaultModel string `cfg:"default-model"`
	// Recently used models, newest first, each as `provider/model`.
	RecentModels []string `cfg:"recent-models"`
	// Providers the launcher can ask, keyed by id.
	Providers AIProviderList `cfg:"providers"`
	// External chat backends the launcher can chat through, keyed by id.
	Backends AIBackendList `cfg:"backends"`
	// Saved AI commands, each a prompt with placeholders.
	Commands []LauncherAICommand `cfg:"commands"`
	// How many seconds a provider may send nothing before a request to it
	// fails; zero uses 60. An answer still being written has no limit.
	TimeoutSeconds uint32 `cfg:"timeout-seconds"`
}

// LauncherAIProvider is a [launcher] schema type.
//
// One AI provider to ask, under its id in `launcher.search.ai.providers`.
// Its API key is kept in the Secret Service, not here.
type LauncherAIProvider struct {
	// Type: `anthropic`, `openai`, Google's `gemini`, Amazon Bedrock
	// (`bedrock`), Azure OpenAI (`azure`), Google's Vertex AI (`vertex`), an
	// OpenAI-compatible endpoint (`openai-compat`), or a server of models:
	// `ollama`, `lmstudio`, `llamacpp`, `litellm` or `omlx`.
	Type LauncherProviderType `cfg:"type"`
	// Base URL of the endpoint; empty uses the type's default, that of the
	// `region` for `bedrock` and of the `location` for `vertex`. `azure` and
	// `openai-compat` have none and need one.
	BaseURL string `cfg:"base-url"`
	// AWS region that Amazon Bedrock is asked in; `bedrock` needs one, and no
	// other type has any.
	Region BedrockRegion `cfg:"region"`
	// Version of Azure's API, as `2025-04-01-preview`; empty asks the one that
	// has no versions. Only `azure` has any.
	APIVersion string `cfg:"api-version"`
	// Google Cloud project that Vertex AI is asked in; `vertex` needs one, and
	// no other type has any.
	Project string `cfg:"project"`
	// Location that Vertex AI is asked in, as `global` or `europe-west1`;
	// `vertex` needs one, and no other type has any.
	Location string `cfg:"location"`
	// Extra HTTP headers sent with every request. `${NAME}` in a
	// value is a variable of the environment or of a `.env` file.
	Headers map[string]string `cfg:"headers,secret"`
	// Discover the provider's models when models are listed.
	DiscoverModels bool `cfg:"discover-models"`
	// Models known for this provider.
	Models []LauncherAIModel `cfg:"models"`
	// Default model id for this provider; empty uses the first.
	DefaultModel string `cfg:"default-model"`
	// Recently used model ids for this provider, newest first.
	RecentModels []string `cfg:"recent-models"`
	// How many seconds this provider may send nothing before a request to
	// it fails; zero uses the shared timeout.
	TimeoutSeconds uint32 `cfg:"timeout-seconds"`
	// Speak HTTP/1.1 with this provider and never HTTP/2, for a gateway that
	// refuses long requests over HTTP/2.
	HTTP1Only bool `cfg:"http1-only"`

	// Name is the provider id, the key in `launcher.search.ai.providers`. It
	// is not a config file key.
	Name string `cfg:"-"`
}

// AIProviderList is a [launcher] schema type.
//
// The AI provider registry, keyed by provider id in the config and exposed
// as a slice, each provider's Name holding its key.
type AIProviderList []LauncherAIProvider

// UnmarshalConfig implements Unmarshaler, accepting the registry keyed by id.
func (l *AIProviderList) UnmarshalConfig(v any) error {
	var out AIProviderList
	keys, get, ok := tableEntries(v)
	if !ok {
		return invalidType(v, "a map of providers keyed by id")
	}
	slices.Sort(keys)
	out = make(AIProviderList, 0, len(keys))
	for _, id := range keys {
		var p LauncherAIProvider
		if err := decodeInto(reflect.ValueOf(&p).Elem(), get(id)); err != nil {
			return &fieldError{Key: id, Err: err}
		}
		p.Name = id
		out = append(out, p)
	}
	*l = out
	return nil
}

// MarshalConfig implements Marshaler, serializing the registry keyed by id.
func (l AIProviderList) MarshalConfig() any {
	out := make(map[string]any, len(l))
	for _, p := range l {
		if p.Name == "" {
			continue
		}
		out[p.Name] = p.MarshalConfig()
	}
	return out
}

// configSchema documents the registry as an object keyed by provider id.
func (AIProviderList) configSchema(g *schemaGen) Schema {
	return Schema{Type: jsontype.Object, AdditionalProperties: new(g.subschema(reflect.TypeFor[LauncherAIProvider]()))}
}

// MarshalConfig implements Marshaler, writing the
// configured fields of a provider.
func (p LauncherAIProvider) MarshalConfig() any {
	out := map[string]any{"type": string(p.Type)}
	if p.BaseURL != "" {
		out[ProviderBaseURLKey] = p.BaseURL
	}
	for _, field := range p.typeFields() {
		if field.value != "" {
			out[field.key] = field.value
		}
	}
	if len(p.Headers) > 0 {
		headers := make(map[string]any, len(p.Headers))
		for k, v := range p.Headers {
			headers[k] = v
		}
		out["headers"] = headers
	}
	if p.DiscoverModels {
		out["discover-models"] = true
	}
	if len(p.Models) > 0 {
		models := make([]any, len(p.Models))
		for i, m := range p.Models {
			mc := map[string]any{"id": m.ID}
			if m.ContextLimit > 0 {
				mc["context-limit"] = int64(m.ContextLimit)
			}
			if len(m.Capabilities) > 0 {
				caps := make([]any, len(m.Capabilities))
				for j, c := range m.Capabilities {
					caps[j] = c
				}
				mc["capabilities"] = caps
			}
			if p := m.Price; p != nil {
				price := map[string]any{"input": p.Input, "output": p.Output}
				if p.CacheRead != nil {
					price["cache-read"] = *p.CacheRead
				}
				if p.CacheWrite != nil {
					price["cache-write"] = *p.CacheWrite
				}
				mc["price"] = price
			}
			models[i] = mc
		}
		out["models"] = models
	}
	if p.DefaultModel != "" {
		out["default-model"] = p.DefaultModel
	}
	if len(p.RecentModels) > 0 {
		recent := make([]any, len(p.RecentModels))
		for i, r := range p.RecentModels {
			recent[i] = r
		}
		out["recent-models"] = recent
	}
	if p.TimeoutSeconds > 0 {
		out["timeout-seconds"] = int64(p.TimeoutSeconds)
	}
	if p.HTTP1Only {
		out["http1-only"] = true
	}
	return out
}

// UnsetHeaderError is a header of a provider whose environment variable is
// not set.
type UnsetHeaderError struct {
	Header   string
	Variable UnsetVariable
}

func (e *UnsetHeaderError) Error() string {
	return fmt.Sprintf("header %s: the environment variable %s is not set", e.Header, e.Variable)
}

// RequestHeaders are the headers to send, each "${NAME}" resolved as
// ResolveSecret does. One that cannot be is an *UnsetHeaderError.
func (p LauncherAIProvider) RequestHeaders() (map[string]string, error) {
	headers := make(map[string]string, len(p.Headers))
	for _, name := range slices.Sorted(maps.Keys(p.Headers)) {
		value, unset := ResolveSecret(p.Headers[name])
		if unset != "" {
			return nil, &UnsetHeaderError{Header: name, Variable: unset}
		}
		headers[name] = value
	}
	return headers, nil
}

// Masked is p to show where nobody asked for a secret: MaskedSecret stands for
// one that is written into a header, and not for the name of a variable.
func (p LauncherAIProvider) Masked() LauncherAIProvider {
	headers := maps.Clone(p.Headers)
	for name, value := range headers {
		headers[name] = maskedText(value)
	}
	p.Headers = headers
	return p
}

// Unmasked is p, which was Masked of was before it was changed, with the secrets
// of was.
func (p LauncherAIProvider) Unmasked(was LauncherAIProvider) (LauncherAIProvider, error) {
	headers := maps.Clone(p.Headers)
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		if headers[name] != MaskedSecret {
			continue
		}
		secret, had := was.Headers[name]
		if !had {
			return p, fmt.Errorf("header %s: %w, and there is none", name, errMaskedSecret)
		}
		headers[name] = secret
	}
	p.Headers = headers
	return p, nil
}

// With is p with the fields that keys name as they are in from.
func (p LauncherAIProvider) With(keys []string, from LauncherAIProvider) (LauncherAIProvider, error) {
	to, of := reflect.ValueOf(&p).Elem(), reflect.ValueOf(from)
	for _, key := range keys {
		f, ok := fieldByKey(to.Type(), key)
		if !ok {
			return p, fmt.Errorf("an AI provider has no setting %q", key)
		}
		to.FieldByIndex(f.index).Set(of.FieldByIndex(f.index))
	}
	return p, nil
}

// Protocol is the provider's type as the constants spell it.
func (p LauncherAIProvider) Protocol() LauncherProviderType { return p.Type.Normalized() }

// LauncherProviderType is a [launcher] schema type.
//
// The protocol an AI provider speaks.
type LauncherProviderType string

// LauncherProviderType values.
const (
	// Anthropic's Messages API.
	ProviderAnthropic LauncherProviderType = "anthropic"
	// OpenAI's Responses API; its Chat Completions API at a base-url of
	// your own.
	ProviderOpenAI LauncherProviderType = "openai"
	// An OpenAI-compatible Chat Completions endpoint.
	ProviderOpenAICompat LauncherProviderType = "openai-compat"
	// Google's Gemini Interactions API.
	ProviderGemini LauncherProviderType = "gemini"
	// Amazon Bedrock's Converse API.
	ProviderBedrock LauncherProviderType = "bedrock"
	// A local Ollama server.
	ProviderOllama LauncherProviderType = "ollama"
	// Azure OpenAI: the Responses API, and Chat Completions for the models
	// that have no other.
	ProviderAzure LauncherProviderType = "azure"
	// Google's Vertex AI: Gemini, and the Claude models it offers. It is asked
	// with the application default credentials of Google Cloud.
	ProviderVertex LauncherProviderType = "vertex"
	// A local LM Studio server.
	ProviderLMStudio LauncherProviderType = "lmstudio"
	// A local llama.cpp server.
	ProviderLlamaCpp LauncherProviderType = "llamacpp"
	// A LiteLLM proxy.
	ProviderLiteLLM LauncherProviderType = "litellm"
	// A local oMLX server.
	ProviderOMLX LauncherProviderType = "omlx"
)

// Normalized is the type as the constants spell it: in lower case, with no
// space around it.
func (t LauncherProviderType) Normalized() LauncherProviderType {
	return LauncherProviderType(strings.ToLower(strings.TrimSpace(string(t))))
}

func (LauncherProviderType) variants() []string {
	return names(LauncherProviderTypes()...)
}

// KeyUse is whether requests to a provider carry an API key.
type KeyUse int

const (
	// KeyNone is a provider that is never sent a key.
	KeyNone KeyUse = iota
	// KeyAmbient is one that is sent what the user signed in with elsewhere, as
	// with the command line of Google Cloud, and for which no key is kept.
	KeyAmbient
	// KeyOptional is one that is sent the key kept for it, if there is one.
	KeyOptional
	// KeyRequired is one that is not asked without a key.
	KeyRequired
)

// openAIMaxTools is how many tools OpenAI's protocol takes.
const openAIMaxTools = 128

// providerTypes are what sets the protocols apart, in schema order.
var providerTypes = []struct {
	kind     LauncherProviderType
	base     string
	key      KeyUse
	maxTools int
}{
	{kind: ProviderAnthropic, base: "https://api.anthropic.com", key: KeyRequired},
	{kind: ProviderOpenAI, base: "https://api.openai.com/v1", key: KeyRequired, maxTools: openAIMaxTools},
	{kind: ProviderGemini, base: "https://generativelanguage.googleapis.com/v1", key: KeyRequired},
	{kind: ProviderBedrock, key: KeyRequired},
	{kind: ProviderAzure, key: KeyRequired, maxTools: openAIMaxTools},
	{kind: ProviderVertex, key: KeyAmbient},
	{kind: ProviderOpenAICompat, key: KeyRequired, maxTools: openAIMaxTools},
	{kind: ProviderOllama, base: "http://127.0.0.1:11434"},
	{kind: ProviderLMStudio, base: "http://127.0.0.1:1234/v1", key: KeyOptional, maxTools: openAIMaxTools},
	{kind: ProviderLlamaCpp, base: "http://127.0.0.1:8080/v1", key: KeyOptional, maxTools: openAIMaxTools},
	{kind: ProviderLiteLLM, base: "http://127.0.0.1:4000/v1", key: KeyOptional, maxTools: openAIMaxTools},
	{kind: ProviderOMLX, base: "http://127.0.0.1:8000/v1", key: KeyOptional, maxTools: openAIMaxTools},
}

// LauncherProviderTypes are every protocol, in schema order.
func LauncherProviderTypes() []LauncherProviderType {
	kinds := make([]LauncherProviderType, len(providerTypes))
	for i, t := range providerTypes {
		kinds[i] = t.kind
	}
	return kinds
}

// DefaultBaseURL is where the protocol's own service answers, "" for one
// with no service of its own, or with one in each region.
func (t LauncherProviderType) DefaultBaseURL() string {
	for _, known := range providerTypes {
		if known.kind == t {
			return known.base
		}
	}
	return ""
}

// MaxTools is how many tools a request in the protocol may offer, 0 for no
// known limit. What speaks OpenAI's protocol is taken to have its limit.
func (t LauncherProviderType) MaxTools() int {
	for _, known := range providerTypes {
		if known.kind == t {
			return known.maxTools
		}
	}
	return 0
}

// KeyUse is whether requests to the provider carry an API key. An
// OpenAI-compatible server of this machine may do without.
func (p LauncherAIProvider) KeyUse() KeyUse {
	kind := p.Protocol()
	if kind == ProviderOpenAICompat {
		if at, err := ParseServiceURL(p.BaseURL); err == nil && at.URL() != nil && isLocalHost(at.URL().Hostname()) {
			return KeyOptional
		}
	}
	for _, known := range providerTypes {
		if known.kind == kind {
			return known.key
		}
	}
	return KeyNone
}

// OwnServer reports a server of models that the user runs, and which has those
// that they gave it.
func (p LauncherAIProvider) OwnServer() bool {
	use := p.KeyUse()
	return use == KeyNone || use == KeyOptional
}

// typeField is a field that only the providers of one type have.
type typeField struct {
	key, value string
	of         LauncherProviderType
	needed     bool
}

// ProviderBaseURLKey is the setting with the address of a provider.
const ProviderBaseURLKey = "base-url"

// Missing are the settings that p has to have and has not, by their keys.
func (p LauncherAIProvider) Missing() []string {
	var out []string
	for _, field := range p.typeFields() {
		if p.Type == field.of && field.needed && field.value == "" {
			out = append(out, field.key)
		}
	}
	if strings.TrimSpace(p.BaseURL) == "" && p.needsBaseURL() {
		out = append(out, ProviderBaseURLKey)
	}
	return out
}

func (p LauncherAIProvider) needsBaseURL() bool {
	return p.Type == ProviderOpenAICompat || p.Type == ProviderAzure
}

func (p LauncherAIProvider) typeFields() []typeField {
	return []typeField{
		{key: "region", value: string(p.Region), of: ProviderBedrock, needed: true},
		{key: "api-version", value: p.APIVersion, of: ProviderAzure},
		{key: "project", value: p.Project, of: ProviderVertex, needed: true},
		{key: "location", value: p.Location, of: ProviderVertex, needed: true},
	}
}

// LauncherAIModel is a [launcher] schema type.
//
// One model an AI provider offers.
type LauncherAIModel struct {
	// Model id sent in each request.
	ID string `cfg:"id"`
	// Context window in tokens; zero has Anthropic asked for it, and leaves
	// it unknown with other providers.
	ContextLimit uint32 `cfg:"context-limit"`
	// What the model can do (for example `tools`, `vision`, `reasoning`).
	// A list without `vision` has chats refuse pictures; an empty one leaves
	// it unknown, and they are sent.
	Capabilities []string `cfg:"capabilities"`
	// What it costs; left out, the price that lys knows of the model at the
	// address of this provider.
	Price *LauncherAIModelPrice `cfg:"price"`
}

// LauncherAIModelPrice is a [launcher] schema type.
//
// What a million tokens of a model cost, in US dollars; zero for one that is
// not charged for by the token.
type LauncherAIModelPrice struct {
	// Tokens it reads.
	Input float64 `cfg:"input,required"`
	// Tokens it writes.
	Output float64 `cfg:"output,required"`
	// Tokens it reads again from its cache; as `input` when left out.
	CacheRead *float64 `cfg:"cache-read"`
	// Tokens it puts in its cache; as `input` when left out.
	CacheWrite *float64 `cfg:"cache-write"`
}

// Valid reports a price whose rates are between nothing and maxTokenRate.
func (p LauncherAIModelPrice) Valid() bool {
	read, write := p.Cached()
	for _, rate := range []float64{p.Input, p.Output, read, write} {
		if !(rate >= 0 && rate <= maxTokenRate) {
			return false
		}
	}
	return true
}

// Cached is what it costs to read tokens from the cache and to put them there.
func (p LauncherAIModelPrice) Cached() (read, write float64) {
	return *cmp.Or(p.CacheRead, &p.Input), *cmp.Or(p.CacheWrite, &p.Input)
}

// maxTokenRate bounds what a million tokens cost, in US dollars.
const maxTokenRate = 1000

// CapabilityVision is a model reading pictures.
const CapabilityVision = "vision"

// Lacks reports a model known not to have capability.
func (m LauncherAIModel) Lacks(capability string) bool {
	return len(m.Capabilities) > 0 && !slices.Contains(m.Capabilities, capability)
}

// LauncherAICommand is a [launcher] schema type.
//
// A saved AI prompt. `{selection}`, `{clipboard}` and `{argument}` (or
// `{argument:name}`) are filled when it runs.
type LauncherAICommand struct {
	// Name shown and searched.
	Name string `cfg:"name"`
	// Prompt sent to the provider.
	Prompt string `cfg:"prompt"`
	// Extra word it is found by.
	Keyword string `cfg:"keyword"`
}

// AIProviderKeySchema is the Secret Service schema AI API keys are kept under.
const AIProviderKeySchema = "dev.stubbe.lys.Launcher.AI"

// AIProviderKeyAttributes are the Secret Service attributes the API key of
// the provider with id is kept under. The key itself is never stored in the
// config.
func AIProviderKeyAttributes(id string) map[string]string {
	return map[string]string{client.SchemaAttribute: AIProviderKeySchema, "provider": id}
}

// AIProviderKeyLabel is the label Settings stores a provider's key under.
func AIProviderKeyLabel(id string) string { return "lys-shell AI: " + id }

// LookupAIProviderKey reads the API key of the provider with id from
// keyring, trimmed. The returned value is empty when the keyring holds none,
// with client.ErrNoPassword wrapped in the error.
func LookupAIProviderKey(ctx context.Context, keyring client.Keyring, id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", errors.New("AI provider id is empty")
	}
	if keyring == nil {
		return "", fmt.Errorf("no Secret Service to read the API key of provider %q from", id)
	}
	value, err := client.Password(ctx, keyring, AIProviderKeyAttributes(id))
	if err != nil {
		return "", fmt.Errorf("AI provider %q: %w", id, err)
	}
	key := strings.TrimSpace(string(value))
	clear(value)
	if key == "" {
		return "", fmt.Errorf("AI provider %q: %w", id, client.ErrNoPassword)
	}
	return key, nil
}

// ProviderMap is the provider registry keyed by provider id.
func (c LauncherAIConfig) ProviderMap() map[string]LauncherAIProvider {
	out := make(map[string]LauncherAIProvider, len(c.Providers))
	for _, p := range c.Providers {
		if p.Name != "" {
			out[p.Name] = p
		}
	}
	return out
}

// ProviderIDs are the configured provider ids, sorted.
func (c LauncherAIConfig) ProviderIDs() []string {
	ids := make([]string, 0, len(c.Providers))
	for id := range c.ProviderMap() {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// ProviderByID looks up the provider with id.
func (c LauncherAIConfig) ProviderByID(id string) (LauncherAIProvider, bool) {
	p, ok := c.ProviderMap()[id]
	return p, ok
}

// DefaultProviderID is the configured default provider's id, else the
// first provider by id.
func (c LauncherAIConfig) DefaultProviderID() string {
	providers := c.ProviderMap()
	if id := strings.TrimSpace(c.Provider); id != "" {
		if _, ok := providers[id]; ok {
			return id
		}
	}
	for _, id := range c.ProviderIDs() {
		return id
	}
	return ""
}

// DefaultProvider is the default provider and its id.
func (c LauncherAIConfig) DefaultProvider() (string, LauncherAIProvider, bool) {
	id := c.DefaultProviderID()
	if id == "" {
		return "", LauncherAIProvider{}, false
	}
	p, ok := c.ProviderByID(id)
	return id, p, ok
}

// ModelByID looks up a model of the provider.
func (p LauncherAIProvider) ModelByID(id string) (LauncherAIModel, bool) {
	for _, m := range p.Models {
		if m.ID == id {
			return m, true
		}
	}
	return LauncherAIModel{}, false
}

// DefaultModelID is the provider's selected model id: its default model,
// else the first of its recently used models that is known, else its first
// model.
func (p LauncherAIProvider) DefaultModelID() string {
	if id := strings.TrimSpace(p.DefaultModel); id != "" {
		return id
	}
	for _, id := range p.RecentModels {
		if id = strings.TrimSpace(id); id != "" {
			if len(p.Models) == 0 {
				return id
			}
			if _, ok := p.ModelByID(id); ok {
				return id
			}
		}
	}
	if len(p.Models) > 0 {
		return p.Models[0].ID
	}
	return ""
}

// BaseURLOrDefault is the provider's base URL, else that of its region or its
// type's default, "" when it has none.
func (p LauncherAIProvider) BaseURLOrDefault() string {
	if base := strings.TrimSpace(p.BaseURL); base != "" {
		return base
	}
	kind := p.Protocol()
	switch {
	case kind == ProviderBedrock && p.Region != "":
		return p.Region.RuntimeURL()
	case kind == ProviderVertex && p.Location != "":
		return vertexURL(p.Location)
	}
	return kind.DefaultBaseURL()
}

// AIModelRef joins a provider id and a model id into the `provider/model`
// form `launcher.search.ai.default-model` and `recent-models` use. The
// model id may itself contain slashes.
func AIModelRef(providerID, modelID string) string {
	if providerID == "" || modelID == "" {
		return ""
	}
	return providerID + "/" + modelID
}

// SplitAIModelRef splits a `provider/model` reference at its first slash.
func SplitAIModelRef(ref string) (providerID, modelID string, ok bool) {
	providerID, modelID, ok = strings.Cut(strings.TrimSpace(ref), "/")
	return providerID, modelID, ok && providerID != "" && modelID != ""
}

// SelectedModel is the model the config selects: the global default model
// when set, else the default provider's default model. A model reference
// without a slash is a model id of the default provider.
func (c LauncherAIConfig) SelectedModel() (providerID, modelID string, ok bool) {
	defID, defProvider, hasDefault := c.DefaultProvider()
	if ref := strings.TrimSpace(c.DefaultModel); ref != "" {
		if pid, mid, split := SplitAIModelRef(ref); split {
			if _, found := c.ProviderByID(pid); found {
				return pid, mid, true
			}
		} else if hasDefault {
			return defID, ref, true
		}
	}
	if !hasDefault {
		return "", "", false
	}
	modelID = defProvider.DefaultModelID()
	if modelID == "" {
		return "", "", false
	}
	return defID, modelID, true
}

// Validate checks the provider with id: its type, base URL, headers, models
// and model selections.
func (p LauncherAIProvider) Validate(id string) error {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	rawID := id
	id = strings.TrimSpace(id)
	switch {
	case id == "":
		add("provider id is empty")
	case id != rawID:
		add("provider id %q has surrounding whitespace", rawID)
	case strings.ContainsAny(id, "/\r\n\t"):
		add("provider id %q holds a slash or control character", id)
	}
	switch {
	case slices.Contains(LauncherProviderTypes(), p.Type):
	case p.Type == "":
		add("provider %q: type is missing", id)
	default:
		add("provider %q: unknown type %q, %s", id, p.Type, expectedOneOf(p.Type.variants()))
	}
	for _, field := range p.typeFields() {
		switch {
		case p.Type != field.of && field.value != "":
			add("provider %q: type `%s` has no %s", id, p.Type, field.key)
		case p.Type == field.of && field.needed && field.value == "":
			add("provider %q: type `%s` needs a %s", id, p.Type, field.key)
		case p.Type == field.of && !urlName.Get().MatchString(field.value) && field.value != "":
			add("provider %q: invalid %s %q", id, field.key, field.value)
		}
	}
	if p.Type == ProviderBedrock && p.Region != "" && !slices.Contains(BedrockRegions(), p.Region) {
		add("provider %q: unknown region %q, %s", id, p.Region, expectedOneOf(names(BedrockRegions()...)))
	}
	if base := strings.TrimSpace(p.BaseURL); base != "" {
		if _, err := ParseServiceURL(base); err != nil {
			add("provider %q: base URL %w", id, err)
		}
	} else if p.needsBaseURL() {
		add("provider %q: type `%s` needs a base URL", id, p.Type)
	}
	for name, value := range p.Headers {
		if strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, " \t\r\n:") {
			add("provider %q: invalid header name %q", id, name)
		}
		if strings.ContainsAny(value, "\r\n") {
			add("provider %q: header %q has a newline", id, name)
		}
	}
	seen := map[string]bool{}
	for _, m := range p.Models {
		mid := strings.TrimSpace(m.ID)
		switch {
		case mid == "":
			add("provider %q: a model id is empty", id)
		case mid != m.ID || strings.ContainsAny(mid, "\r\n\t"):
			add("provider %q: invalid model id %q", id, m.ID)
		case seen[mid]:
			add("provider %q: model id %q is listed twice", id, mid)
		}
		seen[mid] = true
		if m.Price != nil && !m.Price.Valid() {
			add("provider %q: model %q: a price is negative or too high", id, mid)
		}
		for _, c := range m.Capabilities {
			if strings.TrimSpace(c) == "" || c != strings.TrimSpace(c) {
				add("provider %q: model %q: invalid capability %q", id, mid, c)
			}
		}
	}
	if def := strings.TrimSpace(p.DefaultModel); def != "" {
		if len(p.Models) > 0 && !seen[def] {
			add("provider %q: default model %q is not one of its models", id, def)
		}
	}
	for _, recent := range p.RecentModels {
		r := strings.TrimSpace(recent)
		if r == "" || r != recent {
			add("provider %q: invalid recently used model %q", id, recent)
		} else if len(p.Models) > 0 && !seen[r] {
			add("provider %q: recently used model %q is not one of its models", id, recent)
		}
	}
	return joinErrors(problems)
}

// Validate checks every provider and the default provider/model selection.
func (c LauncherAIConfig) Validate() error {
	providers := c.ProviderMap()
	var problems []error
	for _, id := range c.ProviderIDs() {
		p := providers[id]
		if err := p.Validate(id); err != nil {
			problems = append(problems, err)
		}
	}
	backends := c.BackendMap()
	for _, id := range c.BackendIDs() {
		b := backends[id]
		if err := b.Validate(id); err != nil {
			problems = append(problems, err)
		}
	}
	if def := strings.TrimSpace(c.Provider); def != "" {
		if _, ok := providers[def]; !ok {
			if _, isBackend := backends[def]; !isBackend || strings.TrimSpace(c.Backend) != "" {
				problems = append(problems, fmt.Errorf("default provider %q is not configured", def))
			}
		}
	}
	if def := strings.TrimSpace(c.Backend); def != "" {
		if _, ok := backends[def]; !ok {
			problems = append(problems, fmt.Errorf("default backend %q is not configured", def))
		}
	}
	if ref := strings.TrimSpace(c.DefaultModel); ref != "" {
		pid, mid, split := SplitAIModelRef(ref)
		if !split {
			defID := c.DefaultProviderID()
			p, ok := providers[defID]
			if ok && len(p.Models) > 0 {
				if _, found := p.ModelByID(ref); !found {
					problems = append(problems, fmt.Errorf("default model %q is not offered by provider %q", ref, defID))
				}
			}
		} else if p, ok := providers[pid]; !ok {
			problems = append(problems, fmt.Errorf("default model %q names provider %q, which is not configured", ref, pid))
		} else if len(p.Models) > 0 {
			if _, found := p.ModelByID(mid); !found {
				problems = append(problems, fmt.Errorf("default model %q is not offered by provider %q", ref, pid))
			}
		}
	}
	for _, recent := range c.RecentModels {
		pid, mid, split := SplitAIModelRef(recent)
		if !split {
			problems = append(problems, fmt.Errorf("recently used model %q is not in provider/model form", recent))
			continue
		}
		p, ok := providers[pid]
		if !ok {
			problems = append(problems, fmt.Errorf("recently used model %q names provider %q, which is not configured", recent, pid))
			continue
		}
		if len(p.Models) > 0 {
			if _, found := p.ModelByID(mid); !found {
				problems = append(problems, fmt.Errorf("recently used model %q is not offered by provider %q", recent, pid))
			}
		}
	}
	return joinErrors(problems)
}

// joinErrors joins problems without pulling in errors.Join's wrapping when
// there are none.
func joinErrors(problems []error) error {
	if len(problems) == 0 {
		return nil
	}
	if len(problems) == 1 {
		return problems[0]
	}
	out := problems[0]
	for _, p := range problems[1:] {
		out = fmt.Errorf("%w; %w", out, p)
	}
	return out
}

// NeedsKey reports whether a request in the protocol carries an API key.
func (t LauncherProviderType) NeedsKey() bool {
	return LauncherAIProvider{Type: t}.KeyUse() == KeyRequired
}
