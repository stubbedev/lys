package access

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/secrets/client"
)

const (
	signInSchema = "dev.stubbe.lys.Launcher.AI.SignIn"

	// margin is how long a token must still be good for, as an answer may take
	// a while to begin.
	margin = time.Minute

	maxAnswer = 1 << 20

	// What RFC 8628 has a device wait between two questions, how much longer when
	// it is told to slow down, and what it asks with.
	usualPause  = 5 * time.Second
	slowerBy    = 5 * time.Second
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"

	codePending = "authorization_pending"
	codeSlower  = "slow_down"
	codeDenied  = "access_denied"
	codeExpired = "expired_token"
)

var (
	// ErrNoSignIn is a provider that nobody signs in to with a code.
	ErrNoSignIn = errors.New("this AI provider has no sign-in with a code")
	// ErrRefused is a sign-in that the user turned down.
	ErrRefused = errors.New("the sign-in was refused")
	// ErrLate is a sign-in whose code was not entered in time.
	ErrLate = errors.New("the code of the sign-in has expired")
	// errEnded is a sign-in that its service takes no longer.
	errEnded = errors.New("the sign-in has ended")
)

// service signs users in with a code that they enter on a page.
type service interface {
	// of is whether it does for the provider at an address, with https.
	of(at *url.URL) bool
	ways() []agentsapi.SignInKind
	// begin asks for a code.
	begin(ctx context.Context, a asker) (grant, error)
	// claim is what the user signed in with, or an authcode.Refusal until then.
	claim(ctx context.Context, a asker, at *url.URL, device string) (held, error)
	// renew is h with a new Access, or errEnded.
	renew(ctx context.Context, a asker, h held) (held, error)
}

var services = []service{github{}, openCode{}}

// grant is what a service gives a device to sign in with.
type grant struct {
	// Device is what the device asks with, and User what the user enters at
	// Address.
	Device, User, Address string
	Lifetime, Pause       time.Duration
}

// grant asks with r for a code to sign in with. The address of the page may be
// relative to base.
func (a asker) grant(r *http.Request, base string) (grant, error) {
	var got struct {
		Device   string `json:"device_code"`
		User     string `json:"user_code"`
		Address  string `json:"verification_uri"`
		Complete string `json:"verification_uri_complete"`
		Expires  int64  `json:"expires_in"`
		Pause    int64  `json:"interval"`
	}
	status, err := a.ask(r, &got)
	if err != nil {
		return grant{}, bare(err)
	}
	const most = int64(24 * time.Hour / time.Second)
	switch {
	case status != http.StatusOK:
		return grant{}, fmt.Errorf("%s answers HTTP %d", r.URL.Host, status)
	case got.Device == "" || got.User == "" || got.Expires <= 0 || got.Expires > most || got.Pause < 0 || got.Pause > got.Expires:
		return grant{}, errors.New("the answer has no code to sign in with")
	}
	from, err := url.Parse(base)
	if err != nil {
		return grant{}, err
	}
	page, err := from.Parse(cmp.Or(got.Complete, got.Address))
	if err == nil {
		err = endpoint.Check(page)
	}
	if err != nil {
		return grant{}, fmt.Errorf("the page of the sign-in: %w", err)
	}
	return grant{
		Device: got.Device, User: got.User, Address: page.String(), Lifetime: seconds(got.Expires), Pause: cmp.Or(seconds(got.Pause), usualPause),
	}, nil
}

func seconds(n int64) time.Duration { return time.Duration(n) * time.Second }

// asker asks those who sign users in.
type asker struct {
	http *http.Client
	now  func() time.Time
}

// expiry is when what lasts for a while, 0 for ever, ends.
func (a asker) expiry(lifetime time.Duration) time.Time {
	if lifetime <= 0 {
		return time.Time{}
	}
	return a.now().Add(lifetime).UTC()
}

// held is a sign-in as it is kept.
type held struct {
	// Host is that of the provider that it is for.
	Host string               `json:"host"`
	Way  agentsapi.SignInKind `json:"way"`
	// Lasting is what Access is renewed with.
	Lasting string            `json:"lasting"`
	Access  string            `json:"access,omitempty"`
	Expiry  time.Time         `json:"expiry,omitzero"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (h held) credential() model.Credential {
	return model.Credential{Key: h.Access, Headers: maps.Clone(h.Headers)}
}

func signInAttributes(id string) map[string]string {
	attrs := config.AIProviderKeyAttributes(id)
	attrs[client.SchemaAttribute] = signInSchema
	return attrs
}

func hostOf(p config.LauncherAIProvider) (*url.URL, error) {
	return endpoint.Parse(p.BaseURLOrDefault())
}

// load is the sign-in of the provider, the zero one when there is none for where
// it is now.
func (a *Access) load(ctx context.Context, p config.LauncherAIProvider) (held, error) {
	at, err := hostOf(p)
	if err != nil {
		return held{}, err
	}
	value, found, err := a.fx.Keyring.Lookup(ctx, signInAttributes(p.Name))
	if err != nil {
		return held{}, fmt.Errorf("read the sign-in to provider %q: %w", p.Name, err)
	}
	if !found {
		return held{}, nil
	}
	defer clear(value)
	var h held
	if err := json.Unmarshal(value, &h); err != nil || h.Host != at.Host {
		return held{}, nil
	}
	return h, nil
}

func (a *Access) keep(ctx context.Context, id string, h held) error {
	value, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("keep the sign-in to provider %q: %w", id, err)
	}
	defer clear(value)
	if err := a.fx.Keyring.Store(ctx, "lys, sign-in to the AI provider "+id, signInAttributes(id), value); err != nil {
		return fmt.Errorf("keep the sign-in to provider %q: %w", id, err)
	}
	return nil
}

// signedIn is the credential of a sign-in, renewed when it is about to expire or
// was refused.
func (a *Access) signedIn(ctx context.Context, p config.LauncherAIProvider, s service, refused string) (model.Credential, error) {
	good := func(h held) bool {
		return h.Access != "" && h.Access != refused && (h.Expiry.IsZero() || a.fx.Now().Add(margin).Before(h.Expiry))
	}
	h, err := a.load(ctx, p)
	if err != nil {
		return model.Credential{}, err
	}
	if good(h) {
		return h.credential(), nil
	}
	leave, err := a.gate.enter(ctx)
	if err != nil {
		return model.Credential{}, err
	}
	defer leave()
	missing := fmt.Errorf("%w: sign in to provider %q", model.ErrKeyMissing, p.Name)
	for tried := ""; ; {
		if h, err = a.load(ctx, p); err != nil {
			return model.Credential{}, err
		}
		switch {
		case good(h):
			return h.credential(), nil
		case h.Lasting == "":
			return model.Credential{}, missing
		case h.Lasting == tried:
			return model.Credential{}, fmt.Errorf("%w: %w", missing, errEnded)
		}
		// Another process of lys may have renewed it in the meantime, which leaves
		// what was read here worth nothing: then theirs is read.
		tried = h.Lasting
		renewed, err := s.renew(ctx, a.asker, h)
		if errors.Is(err, errEnded) {
			continue
		}
		if err != nil {
			return model.Credential{}, fmt.Errorf("renew the sign-in to provider %q: %w", p.Name, err)
		}
		if err := a.keep(ctx, p.Name, renewed); err != nil {
			return model.Credential{}, err
		}
		return renewed.credential(), nil
	}
}

// Pending is a sign-in that waits for the user to enter Code at Address.
type Pending struct {
	Code, Address string
	Expires       time.Time

	access  *Access
	service service
	id      string
	at      *url.URL
	device  string
	gate    gate
	pause   time.Duration
	// got is what it brought, and kept that this is in the Secret Service.
	got  held
	kept bool
}

// Begin has the user sign in to the provider with a code.
func (a *Access) Begin(ctx context.Context, p config.LauncherAIProvider) (*Pending, error) {
	s, ok := serviceOf(p)
	if !ok {
		return nil, ErrNoSignIn
	}
	at, err := hostOf(p)
	if err != nil {
		return nil, err
	}
	g, err := s.begin(ctx, a.asker)
	if err != nil {
		return nil, fmt.Errorf("begin to sign in to provider %q: %w", p.Name, err)
	}
	return &Pending{
		Code: g.User, Address: g.Address, Expires: a.fx.Now().Add(g.Lifetime).UTC(),
		access: a, service: s, id: p.Name, at: at, device: g.Device, gate: newGate(), pause: g.Pause,
	}, nil
}

// Wait returns once the user has signed in and that is kept. Whoever gives up
// may wait again.
func (s *Pending) Wait(ctx context.Context) error {
	leave, err := s.gate.enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	if s.kept {
		return nil
	}
	if s.got.Host == "" {
		if s.got, err = s.claim(ctx); err != nil {
			return err
		}
	}
	if err := s.access.replace(ctx, s.id, s.got); err != nil {
		return err
	}
	s.kept = true
	return nil
}

// replace keeps h in the place of what gave access before.
func (a *Access) replace(ctx context.Context, id string, h held) error {
	if err := a.keep(ctx, id, h); err != nil {
		return err
	}
	return a.drop(ctx, id, config.AIProviderKeyAttributes(id))
}

// claim asks until the user has answered. A question that gets no answer is
// asked again, later.
func (s *Pending) claim(ctx context.Context) (held, error) {
	var unanswered error
	for {
		left := s.Expires.Sub(s.access.fx.Now())
		if left <= 0 {
			return held{}, errors.Join(ErrLate, unanswered)
		}
		wait := time.NewTimer(min(s.pause, left))
		select {
		case <-ctx.Done():
			wait.Stop()
			return held{}, context.Cause(ctx)
		case <-wait.C:
		}
		h, err := s.service.claim(ctx, s.access.asker, s.at, s.device)
		if err == nil {
			h.Host, h.Way = s.at.Host, agentsapi.SignInDevice
			return h, nil
		}
		if ctx.Err() != nil {
			return held{}, context.Cause(ctx)
		}
		no, answered := errors.AsType[*authcode.Refusal](err)
		if _, broken := errors.AsType[*url.Error](err); broken {
			unanswered, s.pause = bare(err), s.pause+slowerBy
			continue
		}
		if !answered {
			return held{}, fmt.Errorf("sign in to provider %q: %w", s.id, err)
		}
		switch no.Code {
		case codePending:
		case codeSlower:
			s.pause += slowerBy
		case codeDenied:
			return held{}, ErrRefused
		case codeExpired:
			return held{}, ErrLate
		default:
			return held{}, fmt.Errorf("sign in to provider %q: %w", s.id, no)
		}
	}
}

// bare is err without the address of the request, which may hold a secret.
func bare(err error) error {
	if u, ok := errors.AsType[*url.Error](err); ok {
		return u.Err
	}
	return err
}

// ended is err, or errEnded for a Refusal that takes the sign-in no longer.
func ended(err error) error {
	no, ok := errors.AsType[*authcode.Refusal](err)
	if ok && (no.Status == http.StatusBadRequest || no.Status == http.StatusUnauthorized) {
		return fmt.Errorf("%w: %w", errEnded, no)
	}
	return bare(err)
}

// ask sends r and reads the JSON of its answer into out, whatever its status is.
func (a asker) ask(r *http.Request, out any) (status int, err error) {
	resp, err := a.http.Do(r) //nolint:gosec // the address of a sign-in, which is lys's own or in the credentials of the user
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("read the answer: %w", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return resp.StatusCode, fmt.Errorf("HTTP %d with an answer that is not what was asked for", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// under is whether a host is domain or within it.
func under(host, domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }
