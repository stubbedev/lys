// Package signin signs the user in with the servers of MCP that want it, and
// keeps what that gives in the Secret Service. A token belongs to the address
// of one server and is given out for that address alone.
package signin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/secrets/client"
)

const (
	schema          = "dev.stubbe.lys.Agents.MCP"
	serverAttribute = "address"

	// Patience is how long the user has for the page in their browser.
	Patience = 10 * time.Minute
	// margin is how long a token must still be good for.
	margin = 10 * time.Second

	redirectHost = "127.0.0.1"
	// offline is the scope that some want to be asked for before they give a
	// token to refresh with.
	offline = "offline_access"
	// insufficient is the error of a token that does not allow enough.
	insufficient = "insufficient_scope"
	bearer       = "Bearer"
)

// ErrSecure is an address that no token is sent to.
var ErrSecure = errors.New("a sign-in needs an address with https")

// Effects are what a Signer works with.
type Effects struct {
	Keyring credential.Keyring
	Over    http.RoundTripper
	Now     func() time.Time
	Random  io.Reader
	Pages   func() authcode.Pages
}

// Configured is a client that the user registered themselves, none with an
// empty ID.
type Configured struct {
	ID     string
	Secret string
	// Issuer is who it is registered with, "" for whoever the server names
	// first.
	Issuer string
	// Port is the one its redirect has, 0 for any.
	Port int
}

// Server is a server to sign in with.
type Server struct {
	Address *url.URL
	Client  Configured
}

// key is the address in one form, without what does not tell servers apart.
func (s Server) key() string {
	u := *s.Address
	u.Scheme, u.Host, u.Fragment, u.RawFragment = strings.ToLower(u.Scheme), strings.ToLower(u.Host), "", ""
	return u.String()
}

func (s Server) attributes() map[string]string {
	sum := sha256.Sum256([]byte(s.key()))
	return map[string]string{client.SchemaAttribute: schema, serverAttribute: hex.EncodeToString(sum[:])}
}

// Challenge is what a server said as it turned a request down.
type Challenge struct {
	// Refused is the token that it was sent, "" for none.
	Refused string
	// Metadata is where the server says who signs its users in, "" when it
	// does not tell.
	Metadata string
	Scopes   []string
	// More is a token that is good but does not allow enough.
	More bool
}

// Read is the challenge in an answer to a request with the token refused, and
// whether it asks for a sign-in.
func Read(resp *http.Response, refused string) (Challenge, bool) {
	c := Challenge{Refused: refused}
	var code string
	for _, one := range authchallenge.Parse(resp.Header.Values(authchallenge.Header)) {
		if strings.EqualFold(one.Scheme, bearer) {
			c.Metadata, c.Scopes, code = one.Params["resource_metadata"], strings.Fields(one.Params["scope"]), one.Params["error"]
			break
		}
	}
	c.More = resp.StatusCode == http.StatusForbidden && code == insufficient
	return c, c.More || resp.StatusCode == http.StatusUnauthorized
}

// held is a sign-in as it is kept.
type held struct {
	// Server is the address that it is for, whatever it is found by.
	Server       string    `json:"server"`
	Resource     string    `json:"resource"`
	Issuer       string    `json:"issuer"`
	Endpoint     string    `json:"token_endpoint"`
	Client       string    `json:"client_id"`
	ClientSecret string    `json:"client_secret,omitempty"`
	InHeader     bool      `json:"client_secret_basic,omitempty"`
	Access       string    `json:"access_token"`
	Refresh      string    `json:"refresh_token,omitempty"`
	Expiry       time.Time `json:"expiry,omitzero"`
	Scopes       []string  `json:"scopes,omitempty"`
}

func (h held) good(now time.Time) bool {
	return h.Access != "" && (h.Expiry.IsZero() || now.Add(margin).Before(h.Expiry))
}

// with is h with what a request for tokens brought.
func (h held) with(got authcode.Tokens, now time.Time) held {
	h.Access, h.Expiry = got.Access, time.Time{}
	if got.Lifetime > 0 {
		h.Expiry = now.Add(got.Lifetime).UTC()
	}
	if got.Refresh != "" {
		h.Refresh = got.Refresh
	}
	if len(got.Scopes) > 0 {
		h.Scopes = got.Scopes
	}
	return h
}

func (h held) client() authcode.Client {
	return authcode.Client{ID: h.Client, Secret: h.ClientSecret, InHeader: h.InHeader}
}

// Signer signs in with servers. One thing is done with a server at a time, so
// that whoever finds it wants a sign-in while another signs in gets theirs.
type Signer struct {
	fx   Effects
	http *http.Client

	mu    sync.Mutex
	gates map[string]chan struct{}
}

// New makes a Signer.
func New(fx Effects) *Signer {
	return &Signer{fx: fx, gates: map[string]chan struct{}{}, http: &http.Client{
		Transport: fx.Over, Timeout: authcode.RequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// enter waits until nobody else does something with server.
func (s *Signer) enter(ctx context.Context, server Server) (leave func(), err error) {
	s.mu.Lock()
	gate, ok := s.gates[server.key()]
	if !ok {
		gate = make(chan struct{}, 1)
		s.gates[server.key()] = gate
	}
	s.mu.Unlock()
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// load is the sign-in with server, which has no Access when there is none.
func (s *Signer) load(ctx context.Context, server Server) (held, error) {
	value, found, err := s.fx.Keyring.Lookup(ctx, server.attributes())
	if err != nil {
		return held{}, fmt.Errorf("read the sign-in: %w", err)
	}
	if !found {
		return held{}, nil
	}
	defer clear(value)
	var h held
	if err := json.Unmarshal(value, &h); err != nil || h.Server != server.key() {
		return held{}, nil
	}
	if c := server.Client; c.ID != "" && c.ID != h.Client || c.Issuer != "" && c.Issuer != h.Issuer {
		return held{}, nil
	}
	return h, nil
}

func (s *Signer) keep(ctx context.Context, server Server, h held) error {
	value, err := json.Marshal(h) //nolint:gosec // the tokens go to the Secret Service, the one place they are kept
	if err != nil {
		return fmt.Errorf("keep the sign-in: %w", err)
	}
	defer clear(value)
	if err := s.fx.Keyring.Store(ctx, "lys agents, sign-in with "+server.Address.Host, server.attributes(), value); err != nil {
		return fmt.Errorf("keep the sign-in: %w", err)
	}
	return nil
}

// Token is a token for server that is not refused, one it no longer takes. It
// is "" when the user has to sign in.
func (s *Signer) Token(ctx context.Context, server Server, refused string) (string, error) {
	if !secure(server.Address, server) {
		return "", nil
	}
	leave, err := s.enter(ctx, server)
	if err != nil {
		return "", err
	}
	defer leave()
	h, err := s.load(ctx, server)
	if err != nil {
		return "", err
	}
	if h.Access != refused && h.good(s.fx.Now()) {
		return h.Access, nil
	}
	if h.Refresh == "" {
		return "", nil
	}
	form := authcode.Refresh(h.Refresh)
	form.Set(resourceParam, h.Resource)
	got, err := authcode.Request(ctx, s.http, h.Endpoint, h.client(), form)
	if no, ok := errors.AsType[*authcode.Refusal](err); ok && (no.Status == http.StatusBadRequest || no.Status == http.StatusUnauthorized) {
		h.Access, h.Refresh = "", ""
		return "", s.keep(ctx, server, h)
	}
	if err != nil {
		return "", fmt.Errorf("refresh the sign-in: %w", bare(err))
	}
	h = h.with(got, s.fx.Now())
	return h.Access, s.keep(ctx, server, h)
}

// Page is what the user signs in on.
type Page struct {
	// Host is whose page it is.
	Host    string
	Address string
}

// Show puts the page before the user. When it fails the sign-in ends, and
// when ctx does, the page is not needed any more.
type Show func(ctx context.Context, p Page) error

// SignIn has the user sign in with server, which said c, and is the token
// that this gives.
func (s *Signer) SignIn(ctx context.Context, server Server, c Challenge, show Show) (string, error) {
	if !secure(server.Address, server) {
		return "", ErrSecure
	}
	leave, err := s.enter(ctx, server)
	if err != nil {
		return "", err
	}
	defer leave()
	had, err := s.load(ctx, server)
	if err != nil {
		return "", err
	}
	if had.Access != c.Refused && had.good(s.fx.Now()) {
		return had.Access, nil
	}
	who, err := s.discover(ctx, server, c)
	if err != nil {
		return "", err
	}
	if server.Client.ID != "" && server.Client.Issuer == "" && had.Issuer != "" && had.Issuer != who.issuer.Issuer {
		return "", fmt.Errorf("the server now has its users sign in at %s, and the client in its configuration is for %s; name the issuer there", who.issuer.Issuer, had.Issuer)
	}
	h, err := s.browse(ctx, server, who, who.scopes(c, had), show)
	if err != nil {
		return "", err
	}
	return h.Access, s.keep(ctx, server, h)
}

// browse signs in with a browser.
func (s *Signer) browse(ctx context.Context, server Server, who found, scopes []string, show Show) (held, error) {
	flow, err := authcode.Listen(s.fx.Random, redirectHost, server.Client.Port, s.fx.Pages())
	if err != nil {
		return held{}, err
	}
	defer func() { _ = flow.Close() }()
	h := held{Server: server.key(), Resource: who.resource, Issuer: who.issuer.Issuer, Endpoint: who.issuer.Token, Scopes: scopes}
	known, err := s.client(ctx, server, who.issuer, flow.Redirect)
	if err != nil {
		return held{}, err
	}
	h.Client, h.ClientSecret, h.InHeader = known.ID, known.Secret, known.InHeader
	address, err := flow.Page(who.issuer.Authorization, known.ID, scopes, url.Values{resourceParam: {who.resource}})
	if err != nil {
		return held{}, err
	}
	at, err := url.Parse(address)
	if err != nil {
		return held{}, fmt.Errorf("read the address of the page: %w", err)
	}
	code, err := s.wait(ctx, flow, who.issuer, Page{Host: at.Host, Address: address}, show)
	if err != nil {
		return held{}, err
	}
	form := flow.Exchange(code)
	form.Set(resourceParam, who.resource)
	got, err := authcode.Request(ctx, s.http, h.Endpoint, known, form)
	if err != nil {
		return held{}, fmt.Errorf("exchange the code of the sign-in: %w", bare(err))
	}
	return h.with(got, s.fx.Now()), nil
}

// wait shows page until the browser is back with a code of i.
func (s *Signer) wait(ctx context.Context, flow *authcode.Flow, i issuer, page Page, show Show) (string, error) {
	ctx, stop := context.WithTimeoutCause(ctx, Patience, fmt.Errorf("nobody signed in within %v", Patience))
	defer stop()
	ctx, end := context.WithCancelCause(ctx)
	shown := make(chan struct{})
	go func() {
		defer close(shown)
		if err := show(ctx, page); err != nil {
			end(err)
		}
	}()
	defer func() { end(nil); <-shown }()
	return flow.Wait(ctx, i.sent)
}

// bare is err without the address that a request was for.
func bare(err error) error {
	if inner, ok := errors.AsType[*url.Error](err); ok {
		return inner.Err
	}
	return err
}
