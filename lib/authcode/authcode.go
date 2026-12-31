// Package authcode signs a user in with OAuth the way a program on their own
// machine does: a page in their browser gives a code to a redirect on the
// loopback device, and the code is worth tokens only to who has the verifier
// that the page was asked for with.
package authcode

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

const (
	// Method is how the challenge is made of the verifier.
	Method = "S256"
	// RequestTimeout is how long a request for tokens may take.
	RequestTimeout = 30 * time.Second

	headerTimeout = 10 * time.Second
	stopTimeout   = 5 * time.Second
	maxResponse   = 1 << 20
)

// Pages are what the browser shows once it is back.
type Pages struct {
	Done    string
	Refused string
	Stale   string
}

// Flow is a sign-in that waits for the browser.
type Flow struct {
	// Redirect is where the browser comes back to.
	Redirect string

	listener net.Listener
	pages    Pages
	state    string
	verifier string
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func text(r io.Reader, words int) (string, error) {
	b := make([]byte, 16*words)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// Listen makes a Flow that comes back to host, a name of the loopback device,
// at port, or at any port for 0. Wait or Close ends it.
func Listen(random io.Reader, host string, port int, pages Pages) (*Flow, error) {
	state, err := text(random, 1)
	if err != nil {
		return nil, fmt.Errorf("draw its state: %w", err)
	}
	verifier, err := text(random, 2)
	if err != nil {
		return nil, fmt.Errorf("draw its verifier: %w", err)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("listen for the redirect: %w", err)
	}
	_, at, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return nil, errors.Join(fmt.Errorf("listen for the redirect: %w", err), ln.Close())
	}
	return &Flow{Redirect: urischeme.HTTP + net.JoinHostPort(host, at) + "/", listener: ln, pages: pages, state: state, verifier: verifier}, nil
}

// Close ends a Flow that nobody waits for.
func (f *Flow) Close() error { return f.listener.Close() }

// Page is the address of the page at endpoint where the user allows client
// scopes, with more parameters.
func (f *Flow) Page(endpoint, client string, scopes []string, more url.Values) (string, error) {
	at, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("the address of the page to sign in on: %w", err)
	}
	q := at.Query()
	maps.Copy(q, more)
	for name, value := range map[string]string{
		"response_type": "code", "client_id": client, "redirect_uri": f.Redirect, "state": f.state,
		"code_challenge": challenge(f.verifier), "code_challenge_method": Method,
	} {
		q.Set(name, value)
	}
	if len(scopes) > 0 {
		q.Set("scope", strings.Join(scopes, " "))
	}
	at.RawQuery = q.Encode()
	return at.String(), nil
}

// Check judges what the browser brought before anything in it is believed.
type Check func(came url.Values) error

type outcome struct {
	code string
	err  error
}

func (f *Flow) judge(came url.Values, check Check) outcome {
	if check != nil {
		if err := check(came); err != nil {
			return outcome{err: err}
		}
	}
	switch {
	case came.Get("error") != "":
		return outcome{err: fmt.Errorf("the provider refused: %s %s", came.Get("error"), came.Get("error_description"))}
	case came.Get("code") == "":
		return outcome{err: errors.New("the redirect carries no code")}
	}
	return outcome{code: came.Get("code")}
}

func (f *Flow) handler(check Check, came chan<- outcome) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		q := r.URL.Query()
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.state)) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, f.pages.Stale)
			return
		}
		got := f.judge(q, check)
		if got.err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, f.pages.Refused)
		} else {
			_, _ = fmt.Fprintln(w, f.pages.Done)
		}
		select {
		case came <- got:
		default:
		}
	})
}

// Wait is the code that the browser brings back, which check, unless it is
// nil, has let through.
func (f *Flow) Wait(ctx context.Context, check Check) (code string, err error) {
	came := make(chan outcome, 1)
	srv := &http.Server{Handler: f.handler(check, came), ReadHeaderTimeout: headerTimeout}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(f.listener) }()
	defer func() {
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
		defer cancel()
		if serr := errors.Join(srv.Shutdown(stop), <-served); serr != nil && !errors.Is(serr, http.ErrServerClosed) {
			err = errors.Join(err, fmt.Errorf("serve the redirect: %w", serr))
		}
	}()
	select {
	case <-ctx.Done():
		return "", fmt.Errorf("no redirect came back: %w", context.Cause(ctx))
	case got := <-came:
		return got.code, got.err
	}
}

// Exchange is what asks for the tokens that code is worth.
func (f *Flow) Exchange(code string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {f.Redirect}, "code_verifier": {f.verifier}}
}

// Refresh is what asks for new tokens with the refresh token token.
func Refresh(token string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}}
}

// Client is what a program is known as where its users sign in, the zero one for
// a request that tells so itself.
type Client struct {
	ID     string
	Secret string
	// InHeader sends the secret in a header and not with the rest.
	InHeader bool
}

// Tokens are what a request brought. Refresh is "" when there is no new one,
// Lifetime 0 when it was not told, and Scopes are nil when they are those that
// were asked for.
type Tokens struct {
	Access   string
	Refresh  string
	Lifetime time.Duration
	Scopes   []string
}

// Refusal is a request for tokens that was turned down.
type Refusal struct {
	Status      int
	Code        string
	Suberror    string
	Description string
}

// CodeInvalidGrant is the code of a Refusal that no longer takes what the
// sign-in gave.
const CodeInvalidGrant = "invalid_grant"

func (r *Refusal) Error() string {
	return strings.TrimSpace(fmt.Sprintf("HTTP %d: %s %s", r.Status, r.Code, r.Description))
}

// Request asks endpoint for tokens with form. Its error has no secret of the
// form.
func Request(ctx context.Context, hc *http.Client, endpoint string, c Client, form url.Values) (Tokens, error) {
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	switch {
	case c.InHeader:
	case c.Secret != "":
		form.Set("client_secret", c.Secret)
		fallthrough
	case c.ID != "":
		form.Set("client_id", c.ID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	if c.InHeader {
		req.SetBasicAuth(url.QueryEscape(c.ID), url.QueryEscape(c.Secret))
	}
	req.Header.Set("Content-Type", mediatype.Form)
	req.Header.Set("Accept", mediatype.JSON)
	resp, err := hc.Do(req)
	if err != nil {
		return Tokens{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return Tokens{}, fmt.Errorf("read the answer: %w", err)
	}
	return answer(resp.StatusCode, data)
}

func answer(status int, data []byte) (Tokens, error) {
	var got struct {
		Access      string `json:"access_token"`
		Refresh     string `json:"refresh_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Type        string `json:"token_type"`
		Scope       string `json:"scope"`
		Error       string `json:"error"`
		Suberror    string `json:"suberror"`
		Description string `json:"error_description"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		return Tokens{}, fmt.Errorf("HTTP %d with an answer that is not JSON: %w", status, err)
	}
	const longest = int64(1<<63-1) / int64(time.Second)
	switch {
	case status != http.StatusOK || got.Error != "":
		return Tokens{}, &Refusal{Status: status, Code: got.Error, Suberror: got.Suberror, Description: got.Description}
	case got.Access == "" || got.ExpiresIn < 0 || got.ExpiresIn > longest || !strings.EqualFold(got.Type, "bearer"):
		return Tokens{}, errors.New("an answer without a bearer token and its lifetime")
	}
	return Tokens{Access: got.Access, Refresh: got.Refresh, Lifetime: time.Duration(got.ExpiresIn) * time.Second, Scopes: strings.Fields(got.Scope)}, nil
}
