package signin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	// OfResource and OfIssuer are where the metadata of a server and of whoever
	// signs in for it are, before the path of its address.
	OfResource = wellKnown + "oauth-protected-resource"
	OfIssuer   = wellKnown + "oauth-authorization-server"

	resourceParam = "resource"
	wellKnown     = "/.well-known/"
	ofOpenID      = wellKnown + "openid-configuration"

	maxDocument = 1 << 20
	// maxIssuers is how many issuers of a server are tried.
	maxIssuers = 4
	maxReason  = 200

	authNone  = "none"
	authPost  = "client_secret_post"
	authBasic = "client_secret_basic"
)

// issuer is who signs users in, by its own metadata.
type issuer struct {
	Issuer        string   `json:"issuer"`
	Authorization string   `json:"authorization_endpoint"`
	Token         string   `json:"token_endpoint"`
	Registration  string   `json:"registration_endpoint"`
	Scopes        []string `json:"scopes_supported"`
	Challenges    []string `json:"code_challenge_methods_supported"`
	Auth          []string `json:"token_endpoint_auth_methods_supported"`
	// SaysIssuer is one that names itself in what the browser brings back.
	SaysIssuer bool `json:"authorization_response_iss_parameter_supported"`
}

// sent checks that what the browser brought is from i. When it is not, nothing
// that it says is told.
func (i issuer) sent(came url.Values) error {
	said, ok := came["iss"]
	switch {
	case !ok && i.SaysIssuer:
		return fmt.Errorf("the browser came back without a word that it was %s who sent it", i.Issuer)
	case ok && !slices.Equal(said, []string{i.Issuer}):
		return fmt.Errorf("the browser came back from somebody else than %s", i.Issuer)
	}
	return nil
}

// found is how to sign in with a server.
type found struct {
	resource string
	// offered are the scopes that the server has.
	offered []string
	issuer  issuer
}

// scopes are what the user is asked to allow: what the server wants now, with
// what they allowed before when that is not enough, or all it has when it does
// not say.
func (f found) scopes(c Challenge, had held) []string {
	wanted := c.Scopes
	if len(wanted) == 0 {
		wanted = f.offered
	}
	out := []string{}
	add := func(scopes []string) {
		for _, scope := range scopes {
			if !slices.Contains(out, scope) {
				out = append(out, scope)
			}
		}
	}
	if c.More {
		add(had.Scopes)
	}
	add(wanted)
	if slices.Contains(f.issuer.Scopes, offline) && len(out) > 0 {
		add([]string{offline})
	}
	return out
}

// loopback reports a host that is this machine without looking it up.
func loopback(u *url.URL) bool {
	host := u.Hostname()
	at, err := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || err == nil && at.Unmap().IsLoopback()
}

// secure reports whether a sign-in with server may go to u: over TLS, or on
// this machine when the server is on it too.
func secure(u *url.URL, server Server) bool {
	if u.Host == "" || u.User != nil {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && loopback(u) && loopback(server.Address)
}

// endpoint reads an address that somebody named for a sign-in with server.
func endpoint(what, text string, server Server) (*url.URL, error) {
	u, err := url.Parse(text)
	if err != nil || text == "" {
		return nil, fmt.Errorf("%s has no address", what)
	}
	if !secure(u, server) {
		return nil, fmt.Errorf("%s: %w", what, ErrSecure)
	}
	return u, nil
}

// at is the address at name on the host of u.
func at(u *url.URL, name string) *url.URL {
	return &url.URL{Scheme: u.Scheme, Host: u.Host, Path: name}
}

func (s *Signer) discover(ctx context.Context, server Server, c Challenge) (found, error) {
	var out found
	var tell struct {
		Resource string   `json:"resource"`
		Issuers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}
	places := []*url.URL{at(server.Address, OfResource)}
	if p := strings.TrimSuffix(server.Address.Path, "/"); p != "" {
		places = append([]*url.URL{at(server.Address, OfResource+p)}, places...)
	}
	if c.Metadata != "" {
		u, err := endpoint("what the server says of its sign-in", c.Metadata, server)
		if err != nil {
			return found{}, err
		}
		places = []*url.URL{u}
	}
	if err := s.first(ctx, places, &tell); err != nil {
		return found{}, fmt.Errorf("find out who signs in for the server: %w", err)
	}
	if !stands(tell.Resource, server.Address) {
		return found{}, errors.New("what the server says of its sign-in is for another server")
	}
	out.resource, out.offered = tell.Resource, tell.Scopes
	issuers := tell.Issuers[:min(len(tell.Issuers), maxIssuers)]
	if want := server.Client.Issuer; want != "" {
		if !slices.Contains(tell.Issuers, want) {
			return found{}, fmt.Errorf("the server does not have its users sign in at %s, which its configuration names", want)
		}
		issuers = []string{want}
	}
	if len(issuers) == 0 {
		return found{}, errors.New("the server does not say who signs its users in")
	}
	var errs []error
	for _, name := range issuers {
		i, err := s.issuer(ctx, server, name)
		if err == nil {
			out.issuer = i
			return out, nil
		}
		errs = append(errs, err)
	}
	return found{}, errors.Join(errs...)
}

// stands reports whether resource is the server at address, or a part of its
// host that holds it.
func stands(resource string, address *url.URL) bool {
	u, err := url.Parse(resource)
	if err != nil || !strings.EqualFold(u.Scheme, address.Scheme) || !strings.EqualFold(u.Host, address.Host) || u.Host == "" || u.User != nil || strings.Contains(resource, "#") {
		return false
	}
	if u.RawQuery != "" && u.RawQuery != address.RawQuery {
		return false
	}
	part, whole := strings.TrimSuffix(u.EscapedPath(), "/"), strings.TrimSuffix(address.EscapedPath(), "/")
	return part == whole || strings.HasPrefix(whole, part+"/") && path.Clean("/"+whole) == "/"+strings.TrimPrefix(whole, "/")
}

// issuer is what the issuer called name says of itself.
func (s *Signer) issuer(ctx context.Context, server Server, name string) (issuer, error) {
	u, err := endpoint("who signs in for the server", name, server)
	if err != nil {
		return issuer{}, err
	}
	places := []*url.URL{at(u, OfIssuer), at(u, ofOpenID)}
	if p := strings.TrimSuffix(u.Path, "/"); p != "" {
		places = []*url.URL{at(u, OfIssuer+p), at(u, ofOpenID+p), at(u, p+ofOpenID)}
	}
	var i issuer
	if err := s.first(ctx, places, &i); err != nil {
		return issuer{}, fmt.Errorf("ask %s how it signs in: %w", u.Host, err)
	}
	if i.Issuer != name {
		return issuer{}, fmt.Errorf("%s says that it is another", u.Host)
	}
	if !slices.Contains(i.Challenges, authcode.Method) {
		return issuer{}, fmt.Errorf("%s does not say that it holds a sign-in to its challenge (%s), so it is not safe to sign in there", u.Host, authcode.Method)
	}
	for what, address := range map[string]string{"the page to sign in on": i.Authorization, "where tokens are given": i.Token} {
		if _, err := endpoint(what+" of "+u.Host, address, server); err != nil {
			return issuer{}, err
		}
	}
	return i, nil
}

// first reads the first document there is at places.
func (s *Signer) first(ctx context.Context, places []*url.URL, into any) error {
	var errs []error
	for _, u := range places {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", mediatype.JSON)
		status, data, err := s.ask(req)
		switch {
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case err == nil && status != http.StatusOK:
			err = fmt.Errorf("HTTP %d", status)
		case err == nil:
			err = json.Unmarshal(data, into)
		}
		if err == nil {
			return nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", u.Host+u.Path, err))
	}
	return errors.Join(errs...)
}

func (s *Signer) ask(req *http.Request) (status int, data []byte, err error) {
	resp, err := s.http.Do(req)
	if err != nil {
		return 0, nil, bare(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxDocument+1))
	if err == nil && len(data) > maxDocument {
		err = fmt.Errorf("an answer longer than %d bytes", maxDocument)
	}
	return resp.StatusCode, data, err
}

// client is what lys is known as to i: the client of the configuration, or one
// that is registered for this sign-in and used with i alone.
func (s *Signer) client(ctx context.Context, server Server, i issuer, redirect string) (authcode.Client, error) {
	if c := server.Client; c.ID != "" {
		return authcode.Client{ID: c.ID, Secret: c.Secret, InHeader: c.Secret != "" && !slices.Contains(i.Auth, authPost)}, nil
	}
	if i.Registration == "" {
		return authcode.Client{}, fmt.Errorf("%s does not let programs register themselves; register one there and name it in the configuration of the server", i.Issuer)
	}
	if _, err := endpoint("where programs register", i.Registration, server); err != nil {
		return authcode.Client{}, err
	}
	auth := authNone
	if len(i.Auth) > 0 && !slices.Contains(i.Auth, authNone) {
		auth = authBasic
		if slices.Contains(i.Auth, authPost) {
			auth = authPost
		}
	}
	body, err := json.Marshal(map[string]any{
		"client_name": "lys", "redirect_uris": []string{redirect}, "application_type": "native",
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": auth,
	})
	if err != nil {
		return authcode.Client{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.Registration, bytes.NewReader(body))
	if err != nil {
		return authcode.Client{}, errors.New("make the request to register")
	}
	req.Header.Set("Content-Type", mediatype.JSON)
	req.Header.Set("Accept", mediatype.JSON)
	status, data, err := s.ask(req)
	if err != nil {
		return authcode.Client{}, fmt.Errorf("register with %s: %w", i.Issuer, err)
	}
	var got struct {
		ID          string `json:"client_id"`
		Secret      string `json:"client_secret"`
		Auth        string `json:"token_endpoint_auth_method"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	err = json.Unmarshal(data, &got)
	if status != http.StatusCreated && status != http.StatusOK || err != nil || got.ID == "" {
		return authcode.Client{}, fmt.Errorf("%s did not register this program: HTTP %d %s", i.Issuer, status, short(got.Error+" "+got.Description))
	}
	return authcode.Client{ID: got.ID, Secret: got.Secret, InHeader: got.Secret != "" && got.Auth != authPost}, nil
}

// short is the beginning of what somebody said.
func short(text string) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	if len(text) > maxReason {
		return strings.ToValidUTF8(text[:maxReason], "") + "…"
	}
	return text
}
