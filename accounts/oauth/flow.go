package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/urischeme"
)

const (
	SignInTimeout = 10 * time.Minute
	headerTimeout = 10 * time.Second
	stopTimeout   = 5 * time.Second
)

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Pages are what the browser shows once it is back from the provider.
type Pages struct {
	Done    string
	Refused string
	Stale   string
}

type pending struct {
	grant    Grant
	asking   []asked
	fx       Effects
	listener net.Listener
	redirect string
	state    string
	verifier string
	url      string
}

func text(r io.Reader, words int) (string, error) {
	b := make([]byte, 16*words)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

func (g Grant) noClient() error {
	p := g.Provider
	return accountsapi.ErrNoClient.Errorf("sign in with %s: no client id: register an OAuth client with %s and set it; %s says how", p.Name, p.Title, p.Guide)
}

func begin(g Grant, services []accountsapi.Service, loginHint string, fx Effects) (*pending, error) {
	p, c := g.Provider, g.Client
	if c.ID == "" {
		return nil, g.noClient()
	}
	asking := g.asking(services)
	if len(asking) == 0 {
		return nil, fmt.Errorf("sign in with %s: the account is used for nothing it offers", p.Name)
	}
	var scopes []string
	for _, a := range asking {
		scopes = append(scopes, a.scopes...)
	}
	state, err := text(fx.Random, 1)
	if err != nil {
		return nil, fmt.Errorf("sign in with %s: draw its state: %w", p.Name, err)
	}
	verifier, err := text(fx.Random, 2)
	if err != nil {
		return nil, fmt.Errorf("sign in with %s: draw its verifier: %w", p.Name, err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("sign in with %s: listen for the redirect: %w", p.Name, err)
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, fmt.Errorf("sign in with %s: the redirect listener is on %v, not TCP", p.Name, ln.Addr())
	}
	f := &pending{
		grant: g, asking: asking, fx: fx, listener: ln, state: state, verifier: verifier,
		redirect: urischeme.HTTP + net.JoinHostPort(p.OAuth.RedirectHost, strconv.Itoa(addr.Port)) + "/",
	}
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {c.ID},
		"redirect_uri":          {f.redirect},
		"scope":                 {strings.Join(append(scopes, p.OAuth.Always...), " ")},
		"state":                 {f.state},
		"code_challenge":        {challenge(f.verifier)},
		"code_challenge_method": {"S256"},
	}
	if loginHint != "" {
		q.Set("login_hint", loginHint)
	}
	for _, kv := range p.OAuth.Params {
		q.Set(kv[0], kv[1])
	}
	f.url = p.OAuth.AuthURL + "?" + q.Encode()
	return f, nil
}

func (p *pending) URL() string { return p.url }

type callback struct {
	code string
	err  error
}

func (p *pending) serveHTTP(results chan<- callback) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		q := r.URL.Query()
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(p.state)) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, p.fx.Pages.Stale)
			return
		}
		var cb callback
		switch {
		case q.Get("error") != "":
			cb.err = fmt.Errorf("sign in with %s: the provider refused: %s %s", p.grant.Provider.Name, q.Get("error"), q.Get("error_description"))
		case q.Get("code") == "":
			cb.err = fmt.Errorf("sign in with %s: the redirect carries no code", p.grant.Provider.Name)
		default:
			cb.code = q.Get("code")
		}
		if cb.err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, p.fx.Pages.Refused)
		} else {
			_, _ = fmt.Fprintln(w, p.fx.Pages.Done)
		}
		select {
		case results <- cb:
		default:
		}
	})
}

func (p *pending) Wait(ctx context.Context) (tok Token, err error) {
	results := make(chan callback, 1)
	srv := &http.Server{Handler: p.serveHTTP(results), ReadHeaderTimeout: headerTimeout}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(p.listener) }()
	defer func() {
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
		defer cancel()
		if serr := errors.Join(srv.Shutdown(stop), <-served); serr != nil && !errors.Is(serr, http.ErrServerClosed) {
			err = errors.Join(err, fmt.Errorf("sign in with %s: serve the redirect: %w", p.grant.Provider.Name, serr))
		}
	}()
	var cb callback
	select {
	case <-ctx.Done():
		return Token{}, fmt.Errorf("sign in with %s: no redirect came back: %w", p.grant.Provider.Name, ctx.Err())
	case cb = <-results:
	}
	if cb.err != nil {
		return Token{}, cb.err
	}
	return p.exchange(ctx, cb.code)
}

func (p *pending) exchange(ctx context.Context, code string) (Token, error) {
	name := p.grant.Provider.Name
	first := p.asking[0]
	got, err := p.grant.request(ctx, p.fx.HTTP, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {p.redirect},
		"code_verifier": {p.verifier},
	}, first, p.fx.Now())
	if err != nil {
		return Token{}, fmt.Errorf("sign in with %s: exchange the code: %w", name, err)
	}
	if got.refresh == "" {
		return Token{}, fmt.Errorf("sign in with %s: the provider gave no refresh token", name)
	}
	tok := p.grant.with(Token{Refresh: got.refresh, Scopes: slices.Clone(got.scopes)}, first.audience, got.access)
	for _, a := range p.asking[1:] {
		more, err := p.grant.refresh(ctx, p.fx, tok.Refresh, a)
		if errors.Is(err, errNotConsented) {
			continue
		}
		if err != nil {
			return Token{}, fmt.Errorf("sign in with %s: get the token for %s: %w", name, a.audience, err)
		}
		if more.refresh != "" {
			tok.Refresh = more.refresh
		}
		tok = p.grant.with(tok, a.audience, more.access)
		tok.Scopes = append(tok.Scopes, more.scopes...)
	}
	if len(tok.Scopes) == 0 {
		return Token{}, accountsapi.ErrNotAllowed.Errorf("sign in with %s: nothing was allowed", name)
	}
	return tok, nil
}

// SignIn begins a sign-in for everything services need, allowed already or
// not, since a new sign-in holds only what it asked for.
// It answers with the page to open; done gets the outcome once the browser is
// back or ctx ended. Until then the sign-in there was stands.
func (t *Tokens) SignIn(ctx context.Context, services []accountsapi.Service, loginHint string) (page string, done <-chan error, err error) {
	id := t.grant.Account
	f, err := begin(t.grant, services, loginHint, t.fx)
	if err != nil {
		return "", nil, fmt.Errorf("account %s: %w", id, err)
	}
	outcome := make(chan error, 1)
	go func() {
		tok, err := f.Wait(ctx)
		if err == nil {
			err = t.keep(ctx, tok)
		}
		if err != nil {
			err = fmt.Errorf("account %s: %w", id, err)
		}
		outcome <- err
	}()
	return f.URL(), outcome, nil
}

func (t *Tokens) keep(ctx context.Context, tok Token) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Save(ctx, t.fx.Keyring, t.grant, tok)
}
