// Package oauth signs accounts in with their providers and keeps their
// tokens in the Secret Service. It is lys-accounts' alone: every other
// program asks it for a token.
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/authcode"
)

const (
	// Schema is what the sign-ins made while Mail kept them are under.
	Schema = "dev.stubbe.lys.Mail.OAuth"
	Margin = 5 * time.Minute

	consentRequired = "consent_required"
)

var (
	// ErrEnded is a sign-in there was and that the provider takes no more. It
	// comes with accountsapi.ErrSignIn.
	ErrEnded = errors.New("the provider ended the sign-in")

	errNotConsented = errors.New("the user did not allow it")
)

type access struct {
	Access string    `json:"access_token"`
	Expiry time.Time `json:"expiry"`
}

// Token is a sign-in: the access token of the audience Mail uses, the refresh
// token and what the user allowed. Others are the access tokens of further
// audiences. One without scopes is from when Mail alone signed in.
type Token struct {
	Access  string            `json:"access_token"`
	Refresh string            `json:"refresh_token"`
	Expiry  time.Time         `json:"expiry"`
	Scopes  []string          `json:"scopes,omitempty"`
	Others  map[string]access `json:"others,omitempty"`
}

type Effects struct {
	Keyring credential.Keyring
	HTTP    *http.Client
	Now     func() time.Time
	Random  io.Reader
	Pages   authcode.Pages
}

// Grant is one account's sign-in with its provider, which has an OAuth.
type Grant struct {
	Provider provider.Provider
	Client   provider.Client
	Account  accountsapi.ID
}

// mainAudience is the one the token's own access token is for.
func (g Grant) mainAudience() string {
	return g.Provider.OAuth.Grants[accountsapi.ServiceMail].Audience
}

func (g Grant) audience(s accountsapi.Service) string { return g.Provider.OAuth.Grants[s].Audience }

// severalAudiences reports whether a token request has to say which scopes
// the access token is for.
func (g Grant) severalAudiences() bool {
	for _, grant := range g.Provider.OAuth.Grants {
		if grant.Audience != g.mainAudience() {
			return true
		}
	}
	return false
}

type asked struct {
	audience string
	scopes   []string
}

// asking is what services need, by audience.
func (g Grant) asking(services []accountsapi.Service) []asked {
	var out []asked
	for _, s := range accountsapi.Services() {
		grant, ok := g.Provider.OAuth.Grants[s]
		if !ok || !slices.Contains(services, s) {
			continue
		}
		at := slices.IndexFunc(out, func(a asked) bool { return a.audience == grant.Audience })
		if at < 0 {
			out = append(out, asked{audience: grant.Audience, scopes: slices.Clone(grant.Scopes)})
			continue
		}
		out[at].scopes = append(out[at].scopes, grant.Scopes...)
	}
	return out
}

func (g Grant) attributes() map[string]string { return Attributes(g.Account, g.Provider.Name) }

func Attributes(id accountsapi.ID, name string) map[string]string {
	return credential.Attributes(Schema, id, map[string]string{"provider": name})
}

func covered(granted []string, a asked) []string {
	return slices.DeleteFunc(slices.Clone(a.scopes), func(scope string) bool {
		short := strings.TrimPrefix(scope, a.audience)
		return !slices.ContainsFunc(granted, func(g string) bool { return strings.EqualFold(g, scope) || strings.EqualFold(g, short) })
	})
}

func (g Grant) allows(t Token, s accountsapi.Service) bool {
	for _, scope := range g.Provider.OAuth.Grants[s].Scopes {
		if !slices.Contains(t.Scopes, scope) {
			return false
		}
	}
	return true
}

func (g Grant) access(t Token, audience string) access {
	if audience == g.mainAudience() {
		return access{Access: t.Access, Expiry: t.Expiry}
	}
	return t.Others[audience]
}

func (g Grant) with(t Token, audience string, a access) Token {
	if audience == g.mainAudience() {
		t.Access, t.Expiry = a.Access, a.Expiry
		return t
	}
	t.Others = maps.Clone(t.Others)
	if t.Others == nil {
		t.Others = map[string]access{}
	}
	t.Others[audience] = a
	return t
}

func Load(ctx context.Context, k credential.Keyring, g Grant) (Token, error) {
	account, p := g.Account, g.Provider
	value, found, err := k.Lookup(ctx, g.attributes())
	if err != nil {
		return Token{}, fmt.Errorf("account %s: read the %s token: %w", account, p.Name, err)
	}
	if !found {
		return Token{}, fmt.Errorf("account %s: no %s token in the Secret Service: %w", account, p.Name, accountsapi.ErrSignIn)
	}
	defer clear(value)
	var t Token
	if err := json.Unmarshal(value, &t); err != nil || t.Access == "" && t.Refresh == "" {
		return Token{}, fmt.Errorf("account %s: the stored %s token is damaged: %w", account, p.Name, accountsapi.ErrSignIn)
	}
	if len(t.Scopes) == 0 {
		t.Scopes = slices.Clone(p.OAuth.Grants[accountsapi.ServiceMail].Scopes)
	}
	return t, nil
}

func Save(ctx context.Context, k credential.Keyring, g Grant, t Token) error {
	account, p := g.Account, g.Provider
	value, err := json.Marshal(t) //nolint:gosec // the token goes to the Secret Service, the one place it is kept
	if err != nil {
		return fmt.Errorf("account %s: encode the %s token: %w", account, p.Name, err)
	}
	defer clear(value)
	if err := k.Store(ctx, fmt.Sprintf("lys account %s, %s sign-in", account, p.Name), g.attributes(), value); err != nil {
		return fmt.Errorf("account %s: store the %s token: %w", account, p.Name, err)
	}
	return nil
}

// answer is what a token request brought: an access token for what was asked,
// the refresh token when there is a new one, and which scopes were allowed.
type answer struct {
	access  access
	refresh string
	scopes  []string
}

func (g Grant) request(ctx context.Context, hc *http.Client, form url.Values, a asked, now time.Time) (answer, error) {
	p, c := g.Provider, g.Client
	if g.severalAudiences() {
		form.Set("scope", strings.Join(append(slices.Clone(a.scopes), p.OAuth.Always...), " "))
	}
	got, err := authcode.Request(ctx, hc, p.OAuth.TokenURL, authcode.Client{ID: c.ID, Secret: c.Secret}, form)
	if no, ok := errors.AsType[*authcode.Refusal](err); ok {
		switch {
		case no.Suberror == consentRequired || no.Code == consentRequired:
			err = fmt.Errorf("%s: %w", no.Description, errNotConsented)
		case no.Code == authcode.CodeInvalidGrant:
			err = fmt.Errorf("%s: %w", no.Description, accountsapi.ErrSignIn)
		}
	}
	if err == nil && got.Lifetime == 0 {
		err = errors.New("an access token without its lifetime")
	}
	if err != nil {
		return answer{}, fmt.Errorf("%s token endpoint: %w", p.Name, err)
	}
	allowed := a.scopes
	if len(got.Scopes) > 0 {
		allowed = covered(got.Scopes, a)
	}
	return answer{
		access:  access{Access: got.Access, Expiry: now.Add(got.Lifetime).UTC()},
		refresh: got.Refresh,
		scopes:  allowed,
	}, nil
}

func (g Grant) refresh(ctx context.Context, fx Effects, refresh string, a asked) (answer, error) {
	return g.request(ctx, fx.HTTP, authcode.Refresh(refresh), a, fx.Now())
}

// Tokens is the sign-in of one account. One thing is done with it at a time,
// so callers that find a token expired together refresh it once.
type Tokens struct {
	grant Grant
	fx    Effects
	mu    sync.Mutex
}

func NewTokens(g Grant, fx Effects) *Tokens { return &Tokens{grant: g, fx: fx} }

func (t *Tokens) Grant() Grant { return t.grant }

// Access is a token s may use for Margin at least.
func (t *Tokens) Access(ctx context.Context, s accountsapi.Service) (accountsapi.Token, error) {
	return t.Refresh(ctx, s, "")
}

// Refresh is Access once a server refused the token given. When another
// caller had it refreshed already, that one is the answer.
func (t *Tokens) Refresh(ctx context.Context, s accountsapi.Service, refused string) (accountsapi.Token, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tok, err := Load(ctx, t.fx.Keyring, t.grant)
	if err != nil {
		return accountsapi.Token{}, err
	}
	if !t.grant.allows(tok, s) {
		return accountsapi.Token{}, accountsapi.ErrNotAllowed.Errorf("account %s: %s was not allowed to be used for %s: sign in again and allow it", t.grant.Account, t.grant.Provider.Title, s)
	}
	audience := t.grant.audience(s)
	held := t.grant.access(tok, audience)
	if held.Access == "" || held.Access == refused || !t.fx.Now().Add(Margin).Before(held.Expiry) {
		if held, err = t.refresh(ctx, tok, audience); err != nil {
			return accountsapi.Token{}, err
		}
	}
	return accountsapi.Token{Access: held.Access, Expiry: held.Expiry.Unix()}, nil
}

func (t *Tokens) refresh(ctx context.Context, tok Token, audience string) (access, error) {
	id, p := t.grant.Account, t.grant.Provider
	if tok.Refresh == "" {
		return access{}, t.end(ctx, fmt.Errorf("account %s: the %s token expired and there is no refresh token: %w", id, p.Name, accountsapi.ErrSignIn))
	}
	if t.grant.Client.ID == "" {
		return access{}, t.grant.noClient()
	}
	want := asked{audience: audience}
	for _, a := range t.grant.asking(accountsapi.Services()) {
		if a.audience == audience {
			want.scopes = covered(tok.Scopes, a)
		}
	}
	next, err := t.grant.refresh(ctx, t.fx, tok.Refresh, want)
	if errors.Is(err, accountsapi.ErrSignIn) {
		return access{}, t.end(ctx, fmt.Errorf("account %s: refresh the %s token: %w", id, p.Name, err))
	}
	if errors.Is(err, errNotConsented) {
		tok.Scopes = slices.DeleteFunc(slices.Clone(tok.Scopes), func(s string) bool { return slices.Contains(want.scopes, s) })
		if serr := Save(ctx, t.fx.Keyring, t.grant, tok); serr != nil {
			return access{}, serr
		}
		return access{}, accountsapi.ErrNotAllowed.Errorf("account %s: refresh the %s token: %v", id, p.Name, err)
	}
	if err != nil {
		return access{}, fmt.Errorf("account %s: refresh the %s token: %w", id, p.Name, err)
	}
	if next.refresh != "" {
		tok.Refresh = next.refresh
	}
	return next.access, Save(ctx, t.fx.Keyring, t.grant, t.grant.with(tok, audience, next.access))
}

func (t *Tokens) forget(ctx context.Context) error {
	if err := t.fx.Keyring.Delete(ctx, t.grant.attributes()); err != nil {
		return fmt.Errorf("account %s: forget the %s token: %w", t.grant.Account, t.grant.Provider.Name, err)
	}
	return nil
}

func (t *Tokens) end(ctx context.Context, cause error) error {
	return errors.Join(fmt.Errorf("%w: %w", cause, ErrEnded), t.forget(ctx))
}

// Forget deletes the sign-in.
func (t *Tokens) Forget(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.forget(ctx)
}
