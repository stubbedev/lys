package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	Schema         = "dev.stubbe.lys.Mail.OAuth"
	Margin         = 5 * time.Minute
	RequestTimeout = 30 * time.Second
	maxResponse    = 1 << 20
)

var (
	ErrSignIn = errors.New("the account needs to sign in")
	ErrState  = errors.New("the redirect carries another sign-in's state")
)

type Token struct {
	Access  string    `json:"access_token"`
	Refresh string    `json:"refresh_token"`
	Expiry  time.Time `json:"expiry"`
}

type Effects struct {
	Keyring Keyring
	HTTP    *http.Client
	Now     func() time.Time
	Random  io.Reader
}

type Grant struct {
	Provider Provider
	Client   Client
	Account  string
}

type Keyring interface {
	Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error)
	Store(ctx context.Context, label string, attrs map[string]string, value []byte) error
	Delete(ctx context.Context, attrs map[string]string) error
}

func Attributes(account string, p Provider) map[string]string {
	return map[string]string{"xdg:schema": Schema, "account": account, "provider": p.Name}
}

func Load(ctx context.Context, k Keyring, g Grant) (Token, error) {
	account, p := g.Account, g.Provider
	value, found, err := k.Lookup(ctx, Attributes(account, p))
	if err != nil {
		return Token{}, fmt.Errorf("account %s: read the %s token: %w", account, p.Name, err)
	}
	if !found {
		return Token{}, fmt.Errorf("account %s: no %s token in the Secret Service: %w", account, p.Name, ErrSignIn)
	}
	defer clear(value)
	var t Token
	if err := json.Unmarshal(value, &t); err != nil || t.Access == "" {
		return Token{}, fmt.Errorf("account %s: the stored %s token is damaged: %w", account, p.Name, ErrSignIn)
	}
	return t, nil
}

func Save(ctx context.Context, k Keyring, g Grant, t Token) error {
	account, p := g.Account, g.Provider
	value, err := json.Marshal(t) //nolint:gosec // the token goes to the Secret Service, the one place it is kept
	if err != nil {
		return fmt.Errorf("account %s: encode the %s token: %w", account, p.Name, err)
	}
	defer clear(value)
	if err := k.Store(ctx, fmt.Sprintf("lys-mail %s %s sign-in", account, p.Name), Attributes(account, p), value); err != nil {
		return fmt.Errorf("account %s: store the %s token: %w", account, p.Name, err)
	}
	return nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
}

func (g Grant) request(ctx context.Context, hc *http.Client, form url.Values, now time.Time) (Token, error) {
	p, c := g.Provider, g.Client
	form.Set("client_id", c.ID)
	if c.Secret != "" {
		form.Set("client_secret", c.Secret)
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, fmt.Errorf("%s token endpoint %s: %w", p.Name, p.TokenURL, err)
	}
	req.Header.Set("Content-Type", mediatype.Form)
	req.Header.Set("Accept", mediatype.JSON)
	resp, err := hc.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("%s token endpoint: %w", p.Name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return Token{}, fmt.Errorf("%s token endpoint: read the answer: %w", p.Name, err)
	}
	var tr tokenResponse
	if err := json.Unmarshal(data, &tr); err != nil {
		return Token{}, fmt.Errorf("%s token endpoint: HTTP %d with an answer that is not JSON: %w", p.Name, resp.StatusCode, err)
	}
	if tr.Error == "invalid_grant" {
		return Token{}, fmt.Errorf("%s token endpoint: %s: %w", p.Name, tr.Description, ErrSignIn)
	}
	if resp.StatusCode != http.StatusOK || tr.Error != "" {
		return Token{}, fmt.Errorf("%s token endpoint: HTTP %d: %s %s", p.Name, resp.StatusCode, tr.Error, tr.Description)
	}
	if tr.AccessToken == "" || tr.ExpiresIn <= 0 || !strings.EqualFold(tr.TokenType, "bearer") {
		return Token{}, fmt.Errorf("%s token endpoint: an answer without a bearer token and its lifetime", p.Name)
	}
	return Token{Access: tr.AccessToken, Refresh: tr.RefreshToken, Expiry: now.Add(time.Duration(tr.ExpiresIn) * time.Second).UTC()}, nil
}

type Tokens struct {
	grant Grant
	fx    Effects
	mu    sync.Mutex
}

func NewTokens(g Grant, fx Effects) *Tokens {
	return &Tokens{grant: g, fx: fx}
}

func (t *Tokens) Access(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tok, err := Load(ctx, t.fx.Keyring, t.grant)
	if err != nil {
		return "", err
	}
	if t.fx.Now().Add(Margin).Before(tok.Expiry) {
		return tok.Access, nil
	}
	return t.refresh(ctx, tok)
}

func (t *Tokens) Refresh(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tok, err := Load(ctx, t.fx.Keyring, t.grant)
	if err != nil {
		return "", err
	}
	return t.refresh(ctx, tok)
}

func (t *Tokens) refresh(ctx context.Context, tok Token) (string, error) {
	if tok.Refresh == "" {
		return "", t.forget(ctx, fmt.Errorf("account %s: the %s token expired and there is no refresh token: %w", t.grant.Account, t.grant.Provider.Name, ErrSignIn))
	}
	next, err := t.grant.request(ctx, t.fx.HTTP, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tok.Refresh}}, t.fx.Now())
	if errors.Is(err, ErrSignIn) {
		return "", t.forget(ctx, fmt.Errorf("account %s: refresh the %s token: %w", t.grant.Account, t.grant.Provider.Name, err))
	}
	if err != nil {
		return "", fmt.Errorf("account %s: refresh the %s token: %w", t.grant.Account, t.grant.Provider.Name, err)
	}
	if next.Refresh == "" {
		next.Refresh = tok.Refresh
	}
	if err := Save(ctx, t.fx.Keyring, t.grant, next); err != nil {
		return "", err
	}
	return next.Access, nil
}

func (t *Tokens) forget(ctx context.Context, cause error) error {
	if err := t.fx.Keyring.Delete(ctx, Attributes(t.grant.Account, t.grant.Provider)); err != nil {
		return errors.Join(cause, fmt.Errorf("account %s: forget the %s token: %w", t.grant.Account, t.grant.Provider.Name, err))
	}
	return cause
}
