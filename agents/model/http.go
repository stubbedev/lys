package model

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	// DefaultSilence is how long a provider may send nothing.
	DefaultSilence = time.Minute

	infoTimeout  = 10 * time.Second
	maxErrorBody = 8 << 10
	maxInfoBody  = 1 << 20
	pingAfter    = 15 * time.Second
)

// Options are what New needs beside the provider's config.
type Options struct {
	// Key reads the API key, for each request. It may be nil for a provider
	// that needs none.
	Key func(context.Context) (string, error)
	// Silence is how long the provider may send nothing before a request
	// fails, 0 for DefaultSilence.
	Silence time.Duration
	// Transport carries the requests, nil for one of the client's own.
	Transport http.RoundTripper
}

// wire is a format of requests and of the streams that answer them.
type wire interface {
	// path is where requests go, under the provider's base URL.
	path() string
	// headers are those the format needs, key being "" for a provider
	// without one.
	headers(key string) map[string]string
	// request is the body that asks req.
	request(req Request) (any, error)
	// read gathers the answer in stream into a, and returns what of it goes
	// back to the provider, nil for its parts.
	read(stream io.Reader, a *answer) (*Sent, error)
}

// teller is a wire with a request that tells of the model.
type teller interface {
	infoPath() string
	readInfo(body []byte) (Info, error)
}

// HTTP is a model behind a provider's HTTP interface.
type HTTP struct {
	kind config.LauncherProviderType
	base string
	wire wire
	// configured are the headers the config adds, read for each request.
	configured func() (map[string]string, error)
	listed     config.LauncherAIModel
	http       *http.Client
	silence    time.Duration
	key        func(context.Context) (string, error)
}

var _ Client = (*HTTP)(nil)

func newTransport() *http.Transport {
	t := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second}
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: pingAfter, PingTimeout: pingAfter}
	return t
}

// New asks model of the provider that cfg describes.
func New(cfg config.LauncherAIProvider, model string, o Options) (*HTTP, error) {
	kind := cfg.Protocol()
	if model == "" {
		return nil, errors.New("no model configured")
	}
	if !slices.Contains(config.LauncherProviderTypes(), kind) {
		return nil, fmt.Errorf("unknown provider kind %q", cfg.Kind)
	}
	address := strings.TrimSpace(cfg.BaseURL)
	if address == "" {
		address = strings.TrimSpace(cfg.URL)
	}
	if address == "" {
		address = kind.DefaultBaseURL()
	}
	if address == "" {
		return nil, fmt.Errorf("%s needs a base URL", kind)
	}
	if kind.NeedsKey() && o.Key == nil {
		return nil, fmt.Errorf("%w: no Secret Service to read it from", ErrKeyMissing)
	}
	base, err := endpoint.Parse(address)
	if err != nil {
		return nil, err
	}
	if o.Silence <= 0 {
		o.Silence = DefaultSilence
	}
	if o.Transport == nil {
		o.Transport = newTransport()
	}
	listed, _ := cfg.ModelByID(model)
	h := &HTTP{
		kind: kind, base: strings.TrimRight(base.String(), "/"), configured: cfg.RequestHeaders, listed: listed,
		http: &http.Client{Transport: o.Transport}, silence: o.Silence, key: o.Key,
	}
	origin := string(kind) + " " + base.Host
	own := h.base == kind.DefaultBaseURL()
	switch kind {
	case config.ProviderAnthropic:
		h.wire = anthropic{model: model, origin: origin, own: own}
	case config.ProviderOllama:
		h.wire = ollama{model: model, origin: origin + " " + model, window: int(listed.ContextLimit)}
	case config.ProviderOpenAI, config.ProviderOpenAICompat:
		if own {
			h.wire = responses{model: model, origin: origin + " " + model}
		} else {
			h.wire = chat{model: model, origin: origin + " " + model}
		}
	}
	return h, nil
}

// Stream implements Client.
func (h *HTTP) Stream(ctx context.Context, req Request, sink Sink) (Reply, error) {
	body, err := h.wire.request(req)
	if err != nil {
		return Reply{}, err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return Reply{}, err
	}
	resp, err := h.do(ctx, http.MethodPost, h.wire.path(), data, req.Session)
	if err != nil {
		return Reply{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	a := &answer{sink: sink}
	sent, err := h.wire.read(resp.Body, a)
	if err != nil {
		if e, ok := errors.AsType[*Error](err); ok {
			e.Provider = string(h.kind)
		}
		return Reply{}, err
	}
	return a.reply(sent), nil
}

// Info implements Client. What the config says of the model wins.
func (h *HTTP) Info(ctx context.Context) (Info, error) {
	var info Info
	if t, ok := h.wire.(teller); ok {
		ctx, cancel := context.WithTimeout(ctx, infoTimeout)
		defer cancel()
		resp, err := h.do(ctx, http.MethodGet, t.infoPath(), nil, "")
		if err != nil {
			return Info{}, err
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxInfoBody))
		if err != nil {
			return Info{}, err
		}
		if info, err = t.readInfo(body); err != nil {
			return Info{}, fmt.Errorf("read what %s tells of its model: %w", h.kind, err)
		}
	}
	return h.Configured(info), nil
}

// Configured is info with what the config says of the model.
func (h *HTTP) Configured(info Info) Info {
	if h.listed.ContextLimit > 0 {
		info.Window = int(h.listed.ContextLimit)
	}
	info.Blind = info.Blind || h.listed.Lacks(config.CapabilityVision)
	return info
}

func (h *HTTP) do(ctx context.Context, method, path string, body []byte, session string) (*http.Response, error) {
	key, err := h.apiKey(ctx)
	if err != nil {
		return nil, err
	}
	configured, err := h.configured()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, h.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", mediatype.JSON)
	}
	for k, v := range h.wire.headers(key) {
		req.Header.Set(k, v)
	}
	if session != "" {
		for _, name := range sessionHeaders {
			req.Header.Set(name, sessionKey(session))
		}
	}
	for k, v := range configured {
		req.Header.Set(k, v)
	}
	resp, err := doHeard(h.http, req, h.silence)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		_ = resp.Body.Close()
		return nil, refusal(string(h.kind), resp, data)
	}
	return resp, nil
}

// sessionHeaders name a conversation to the providers that route or cache
// by it; OpenCode Go refuses a chat completion without its own.
var sessionHeaders = []string{"x-session-id", "x-session-affinity", "x-opencode-session"}

func sessionKey(session string) string {
	sum := sha256.Sum256([]byte(session))
	return hex.EncodeToString(sum[:16])
}

func (h *HTTP) apiKey(ctx context.Context) (string, error) {
	if !h.kind.NeedsKey() {
		return "", nil
	}
	key, err := h.key(ctx)
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", fmt.Errorf("%w: no key in the Secret Service", ErrKeyMissing)
	}
	return key, nil
}

func bearer(key string) map[string]string { return map[string]string{"Authorization": "Bearer " + key} }

// spread is a user message taken apart: what the formats place apart.
type spread struct {
	text     string
	pictures []agentsapi.File
	results  []agentsapi.Result
}

// spreadOf takes m apart. A file that is no picture is text of its own.
func spreadOf(m Message) spread {
	var s spread
	var texts []string
	for _, p := range m.Parts {
		switch p := p.(type) {
		case agentsapi.Text:
			texts = append(texts, p.Text)
		case agentsapi.File:
			if IsPicture(p) {
				s.pictures = append(s.pictures, p)
			} else {
				texts = append(texts, "File "+p.Name+":\n\n"+string(p.Data))
			}
		case agentsapi.Result:
			s.results = append(s.results, p)
		}
	}
	s.text = strings.Join(texts, "\n\n")
	return s
}

// IsPicture reports a file that is sent as a picture.
func IsPicture(f agentsapi.File) bool { return slices.Contains(pictureTypes, f.MIME) }

// pictureTypes are the types of picture that every provider reads.
var pictureTypes = []string{mediatype.PNG, mediatype.JPEG, mediatype.GIF, mediatype.WebP}

// callNames are the tools that the calls in messages named, by their calls.
func callNames(messages []Message) map[agentsapi.CallID]string {
	names := map[agentsapi.CallID]string{}
	for _, m := range messages {
		for _, p := range m.Parts {
			if c, ok := p.(agentsapi.Call); ok {
				names[c.ID] = c.Tool
			}
		}
	}
	return names
}

// sentBack is what m goes back as when it was origin that wrote it.
func (m Message) sentBack(origin string) (json.RawMessage, bool) {
	if m.Sent == nil || m.Sent.Origin != origin {
		return nil, false
	}
	return m.Sent.Content, true
}

// calls are the calls of an answer.
func (m Message) calls() []agentsapi.Call {
	var out []agentsapi.Call
	for _, p := range m.Parts {
		if c, ok := p.(agentsapi.Call); ok {
			out = append(out, c)
		}
	}
	return out
}

func newSent(origin string, content any) (*Sent, error) {
	data, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("keep the answer as it was written: %w", err)
	}
	return &Sent{Origin: origin, Content: data}, nil
}
