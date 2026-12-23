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
	"strconv"
	"strings"
	"time"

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

type pending struct {
	grant    Grant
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

func begin(g Grant, loginHint string, fx Effects) (*pending, error) {
	p, c := g.Provider, g.Client
	if c.ID == "" {
		return nil, fmt.Errorf("sign in with %s: no client id", p.Name)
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
		grant: g, fx: fx, listener: ln, state: state, verifier: verifier,
		redirect: urischeme.HTTP + net.JoinHostPort(p.RedirectHost, strconv.Itoa(addr.Port)) + "/",
	}
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {c.ID},
		"redirect_uri":          {f.redirect},
		"scope":                 {strings.Join(p.Scopes, " ")},
		"state":                 {f.state},
		"code_challenge":        {challenge(f.verifier)},
		"code_challenge_method": {"S256"},
	}
	if loginHint != "" {
		q.Set("login_hint", loginHint)
	}
	for _, kv := range p.Params {
		q.Set(kv[0], kv[1])
	}
	f.url = p.AuthURL + "?" + q.Encode()
	return f, nil
}

func (p *pending) URL() string { return p.url }

type callback struct {
	code string
	err  error
}

const (
	pageDone    = "lys-mail is finishing the sign-in. You can close this tab."
	pageRefused = "The sign-in was refused. You can close this tab and try again from Settings."
	pageStale   = "This sign-in is not the one lys-mail is waiting for. Start it again from Settings."
)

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
			_, _ = fmt.Fprintln(w, pageStale)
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
			_, _ = fmt.Fprintln(w, pageRefused)
		} else {
			_, _ = fmt.Fprintln(w, pageDone)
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
	tok, err = p.grant.request(ctx, p.fx.HTTP, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {cb.code},
		"redirect_uri":  {p.redirect},
		"code_verifier": {p.verifier},
	}, p.fx.Now())
	if err != nil {
		return Token{}, fmt.Errorf("sign in with %s: exchange the code: %w", p.grant.Provider.Name, err)
	}
	if tok.Refresh == "" {
		return Token{}, fmt.Errorf("sign in with %s: the provider gave no refresh token", p.grant.Provider.Name)
	}
	return tok, nil
}

func SignIn(ctx context.Context, g Grant, loginHint string, fx Effects) (string, <-chan error, error) {
	account := g.Account
	f, err := begin(g, loginHint, fx)
	if err != nil {
		return "", nil, fmt.Errorf("account %s: %w", account, err)
	}
	done := make(chan error, 1)
	go func() {
		tok, err := f.Wait(ctx)
		if err == nil {
			err = Save(ctx, fx.Keyring, g, tok)
		}
		if err != nil {
			err = fmt.Errorf("account %s: %w", account, err)
		}
		done <- err
	}()
	return f.URL(), done, nil
}
