package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/authcode"
)

const SignInTimeout = 10 * time.Minute

type pending struct {
	grant  Grant
	asking []asked
	fx     Effects
	flow   *authcode.Flow
	url    string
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
	flow, err := authcode.Listen(fx.Random, p.OAuth.RedirectHost, 0, fx.Pages)
	if err != nil {
		return nil, fmt.Errorf("sign in with %s: %w", p.Name, err)
	}
	more := url.Values{}
	if loginHint != "" {
		more.Set("login_hint", loginHint)
	}
	for _, kv := range p.OAuth.Params {
		more.Set(kv[0], kv[1])
	}
	page, err := flow.Page(p.OAuth.AuthURL, c.ID, append(scopes, p.OAuth.Always...), more)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("sign in with %s: %w", p.Name, err), flow.Close())
	}
	return &pending{grant: g, asking: asking, fx: fx, flow: flow, url: page}, nil
}

func (p *pending) URL() string { return p.url }

func (p *pending) Wait(ctx context.Context) (Token, error) {
	code, err := p.flow.Wait(ctx, nil)
	if err != nil {
		return Token{}, fmt.Errorf("sign in with %s: %w", p.grant.Provider.Name, err)
	}
	return p.exchange(ctx, code)
}

func (p *pending) exchange(ctx context.Context, code string) (Token, error) {
	name := p.grant.Provider.Name
	first := p.asking[0]
	got, err := p.grant.request(ctx, p.fx.HTTP, p.flow.Exchange(code), first, p.fx.Now())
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
