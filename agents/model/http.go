package model

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	// DefaultSilence is how long a provider may send nothing.
	DefaultSilence = time.Minute

	infoTimeout  = 10 * time.Second
	maxErrorBody = 8 << 10
	maxInfoBody  = 1 << 20
	maxListBody  = 16 << 20
	pingAfter    = 15 * time.Second
)

// Options are what New needs beside the provider's config.
type Options struct {
	// Credential is what each request is authorized with. It may be nil for a
	// provider that needs none.
	Credential CredentialSource
	// Key reads an API key, for a caller that has no Credential.
	Key func(context.Context) (string, error)
	// Silence is how long the provider may send nothing before a request
	// fails, 0 for DefaultSilence.
	Silence time.Duration
	// Transport carries the requests, nil for one of the client's own.
	Transport http.RoundTripper
}

// Credential is what a request is authorized with.
type Credential struct {
	// Key is an API key or a token.
	Key string
	// Headers go with it.
	Headers map[string]string
}

// CredentialSource reads the credential for a request. Refused is the key that
// the provider has just refused, "" for none: a source that can renew it does.
// Its error is ErrKeyMissing when there is none.
type CredentialSource func(ctx context.Context, refused string) (Credential, error)

// wire is a format of requests and of the streams that answer them.
type wire interface {
	// path is where requests go, under the provider's base URL.
	path() string
	// authorize adds the headers that the format needs to r, which has all others
	// and keeps those of the config. Key is "" for a provider without one.
	authorize(r *http.Request, body []byte, key string) error
	// request is the body that asks req.
	request(req Request) (any, error)
	// read gathers the answer in stream into a, and returns what of it goes
	// back to the provider, nil for its parts.
	read(stream io.Reader, a *answer) (*Sent, error)
	// models are the ids of what the provider offers.
	models(get getter) ([]string, error)
}

// getter asks for what is at a path under where a provider lists its models.
type getter func(path string) ([]byte, error)

// teller is a wire with a request that tells of the model.
type teller interface {
	infoPath() string
	readInfo(body []byte) (Info, error)
}

// HTTP is a model behind a provider's HTTP interface.
type HTTP struct {
	kind config.LauncherProviderType
	base string
	// lists is the base of the addresses where the models are listed.
	lists string
	wire  wire
	// configured are the headers the config adds, read for each request.
	configured func() (map[string]string, error)
	known      Info
	listed     config.LauncherAIModel
	http       *http.Client
	silence    time.Duration
	credential CredentialSource
	keyUse     config.KeyUse
	vendor     vendor
	model      string
	// tells is nil for a model that none of its own is asked about.
	tells teller
}

var _ Client = (*HTTP)(nil)

func newTransport(protocols *http.Protocols) *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
		Protocols: protocols, HTTP2: &http.HTTP2Config{SendPingTimeout: pingAfter, PingTimeout: pingAfter},
	}
}

// protocols are those that the provider of cfg is spoken with.
func protocols(cfg config.LauncherAIProvider) *http.Protocols {
	p := &http.Protocols{}
	p.SetHTTP1(true)
	p.SetHTTP2(!cfg.HTTP1Only)
	return p
}

// New asks model of the provider that cfg describes.
func New(cfg config.LauncherAIProvider, model string, o Options) (*HTTP, error) {
	if model == "" {
		return nil, errors.New("no model configured")
	}
	return open(cfg, model, o)
}

// open is the client of a provider, whose model may be "" to ask for no answer.
func open(cfg config.LauncherAIProvider, model string, o Options) (*HTTP, error) {
	if o.Credential == nil && o.Key != nil {
		o.Credential = func(ctx context.Context, _ string) (Credential, error) {
			key, err := o.Key(ctx)
			return Credential{Key: key}, err
		}
	}
	kind := cfg.Protocol()
	if !slices.Contains(config.LauncherProviderTypes(), kind) {
		return nil, fmt.Errorf("unknown provider type %q", cfg.Type)
	}
	address := cfg.BaseURLOrDefault()
	if address == "" {
		return nil, fmt.Errorf("%s needs a base URL", kind)
	}
	if use := cfg.KeyUse(); (use == config.KeyRequired || use == config.KeyAmbient) && o.Credential == nil {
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
		o.Transport = newTransport(protocols(cfg))
	}
	listed, _ := cfg.ModelByID(model)
	h := &HTTP{
		kind: kind, model: model, base: strings.TrimRight(base.String(), "/"), configured: cfg.RequestHeaders, known: Known(cfg, model), listed: listed,
		http: &http.Client{Transport: o.Transport}, silence: o.Silence,
		credential: o.Credential, keyUse: cfg.KeyUse(), vendor: vendorAt(base.Hostname()),
	}
	h.lists = h.base
	origin := string(kind) + " " + base.Host
	own := h.base == kind.DefaultBaseURL()
	switch kind {
	case config.ProviderAnthropic:
		h.wire = anthropic{model: model, origin: origin, own: own, bearer: h.vendor.bearer}
	case config.ProviderOllama:
		h.wire = ollama{model: model, origin: origin + " " + model, window: int(listed.ContextLimit)}
	case config.ProviderAzure:
		h.wire, h.base = newAzure(h.base, cfg, model, origin+" "+model)
		h.lists = h.base
	case config.ProviderVertex:
		h.base += "/v1/projects/" + url.PathEscape(cfg.Project) + "/locations/" + url.PathEscape(cfg.Location)
		h.lists = h.base
		h.wire = newVertex(model, origin)
	case config.ProviderGemini:
		h.wire = gemini{model: model, origin: origin}
	case config.ProviderBedrock:
		if h.base == cfg.Region.RuntimeURL() {
			h.lists = cfg.Region.ControlURL()
		}
		h.wire = bedrock{model: model, origin: origin + " " + model, region: cfg.Region, family: familyOf(model), now: time.Now}
	default:
		if own && kind == config.ProviderOpenAI {
			h.wire = responses{model: model, origin: origin + " " + model}
		} else {
			h.wire = chat{model: model, origin: origin + " " + model, vendor: h.vendor}
		}
	}
	if route := catalogue.RouteOf(cfg, model); route.Wire != "" && kind != config.ProviderAzure {
		h.base = cmp.Or(route.Base, h.base)
		h.wire = h.routed(route.Wire, model, origin+" "+string(route.Wire)+" "+model)
		return h, nil
	}
	h.tells, _ = h.wire.(teller)
	if h.vendor.lists != nil {
		h.lists = h.vendor.lists(h.lists)
	}
	return h, nil
}

// routed is the format that a model is asked in otherwise than the rest of its
// provider's.
func (h *HTTP) routed(to catalogue.Wire, model, origin string) wire {
	switch to {
	case catalogue.WireResponses:
		return responses{model: model, origin: origin}
	case catalogue.WireMessages:
		return anthropic{model: model, origin: origin, bearer: h.vendor.bearer}
	case catalogue.WireGenerate:
		return generate{model: model, origin: origin}
	}
	return chat{model: model, origin: origin, vendor: h.vendor}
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
	var turn map[string]string
	if h.vendor.turn != nil {
		turn = h.vendor.turn(req)
	}
	resp, err := h.do(ctx, call{method: http.MethodPost, address: h.base + h.wire.path(), body: data, session: req.Session, headers: turn})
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

// Info implements Client. A provider that tells nothing of the model leaves what
// is known of it.
func (h *HTTP) Info(ctx context.Context) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, infoTimeout)
	defer cancel()
	if h.tells == nil {
		told, err := h.details(ctx, []string{h.model})
		return h.known.detailed(told[h.model]).configured(h.listed), err
	}
	body, err := h.get(ctx, h.base+h.tells.infoPath(), maxInfoBody)
	if refused, ok := errors.AsType[*Error](err); ok && refused.Status == http.StatusNotFound {
		return h.known, nil
	}
	if err != nil {
		return Info{}, err
	}
	told, err := h.tells.readInfo(body)
	if err != nil {
		return Info{}, fmt.Errorf("read what %s tells of its model: %w", h.kind, err)
	}
	return h.known.told(told).configured(h.listed), nil
}

// Models are the ids of the models that the provider of cfg lists, each once.
func Models(ctx context.Context, cfg config.LauncherAIProvider, o Options) ([]string, error) {
	h, err := open(cfg, "", o)
	if err != nil {
		return nil, err
	}
	return h.ids(ctx)
}

func (h *HTTP) ids(ctx context.Context) ([]string, error) {
	ids, err := h.wire.models(func(path string) ([]byte, error) { return h.get(ctx, h.lists+path, maxListBody) })
	if err != nil {
		return nil, fmt.Errorf("list the models of %s: %w", h.kind, err)
	}
	var out []string
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

func (h *HTTP) get(ctx context.Context, address string, most int64) ([]byte, error) {
	return h.fetch(ctx, call{method: http.MethodGet, address: address}, most)
}

// fetch is the whole answer to c, of most bytes at most.
func (h *HTTP) fetch(ctx context.Context, c call, most int64) ([]byte, error) {
	resp, err := h.do(ctx, c)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > most {
		return nil, fmt.Errorf("%s answered more than %d bytes", h.kind, most)
	}
	return body, nil
}

const (
	openAIModels = "/models"
	// maxPages bounds a list of models that never ends.
	maxPages = 50
)

// dataIDs are the ids in the list at path as OpenAI and Anthropic write it.
func dataIDs(path string, get getter) ([]string, error) {
	body, err := get(path)
	if err != nil {
		return nil, err
	}
	var listed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}
	out := make([]string, len(listed.Data))
	for i, m := range listed.Data {
		out[i] = m.ID
	}
	return out, nil
}

// eachPage hands read every page of the list at path, which has a query, until
// one names no next. The name of the next goes with the parameter token.
func eachPage(path, token string, get getter, read func(body []byte) (next string, err error)) error {
	at := path
	for range maxPages {
		body, err := get(at)
		if err != nil {
			return err
		}
		next, err := read(body)
		if err != nil || next == "" {
			return err
		}
		at = path + "&" + token + "=" + url.QueryEscape(next)
	}
	return fmt.Errorf("the list has more than %d pages", maxPages)
}

// call is a request to a provider before it is authorized.
type call struct {
	method, address string
	body            []byte
	session         string
	headers         map[string]string
}

// do sends c, and once more when its credential was refused and there is
// another.
func (h *HTTP) do(ctx context.Context, c call) (*http.Response, error) {
	with, err := h.authorization(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := h.send(ctx, c, with)
	if refused, ok := errors.AsType[*Error](err); !ok || refused.Status != http.StatusUnauthorized || with.Key == "" {
		return resp, err
	}
	renewed, failed := h.authorization(ctx, with.Key)
	if failed != nil {
		return nil, errors.Join(err, failed)
	}
	if renewed.Key == with.Key {
		return nil, err
	}
	return h.send(ctx, c, renewed)
}

func (h *HTTP) send(ctx context.Context, c call, with Credential) (*http.Response, error) {
	configured, err := h.configured()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, c.method, c.address, bytes.NewReader(c.body))
	if err != nil {
		return nil, err
	}
	if c.body != nil {
		req.Header.Set("Content-Type", mediatype.JSON)
	}
	if c.session != "" {
		for _, name := range sessionHeaders {
			req.Header.Set(name, sessionKey(c.session))
		}
	}
	for _, headers := range []map[string]string{h.vendor.headers, c.headers, with.Headers, configured} {
		for k, v := range headers {
			req.Header.Set(k, v)
		}
	}
	if err := h.wire.authorize(req, c.body, with.Key); err != nil {
		return nil, err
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

// authorization is the credential of a request, empty for a provider that does
// without.
func (h *HTTP) authorization(ctx context.Context, refused string) (Credential, error) {
	if h.keyUse == config.KeyNone || h.credential == nil {
		return Credential{}, nil
	}
	with, err := h.credential(ctx, refused)
	if h.keyUse == config.KeyOptional && errors.Is(err, ErrKeyMissing) {
		return Credential{}, nil
	}
	if err != nil {
		return Credential{}, err
	}
	if with.Key == "" && h.keyUse != config.KeyOptional {
		return Credential{}, fmt.Errorf("%w: no key in the Secret Service", ErrKeyMissing)
	}
	return with, nil
}

// bearer authorizes r with key, if there is one.
func bearer(r *http.Request, key string) error {
	if key != "" {
		addHeader(r, authchallenge.Answer, authchallenge.Bearer+key)
	}
	return nil
}

// authorized reports whether the config authorizes r itself.
func authorized(r *http.Request) bool {
	_, set := r.Header[authchallenge.Answer]
	return set
}

// addHeader sets a header that the config does not.
func addHeader(r *http.Request, name, value string) {
	if _, set := r.Header[http.CanonicalHeaderKey(name)]; !set {
		r.Header.Set(name, value)
	}
}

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
			if p.IsPicture() {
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

// elements are those of the array raw, to go among others.
func elements(raw json.RawMessage) ([]any, error) {
	var all []json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("read an answer as it was written: %w", err)
	}
	out := make([]any, len(all))
	for i, one := range all {
		out[i] = one
	}
	return out, nil
}
