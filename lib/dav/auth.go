package dav

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/authchallenge"
)

// Authorizer signs requests in to a server.
type Authorizer interface {
	// Authorize adds the credentials to req.
	Authorize(req *http.Request) error
	// Refused is told that the server refused a request with 401 and
	// the challenges it sent, and reports whether the request may be
	// taken when it is authorized again. It is asked once per request.
	Refused(ctx context.Context, challenges []string) (again bool, err error)
}

// Secret reads a password from where it is kept. Its bytes are cleared
// once used.
type Secret func(ctx context.Context) ([]byte, error)

// Basic signs in with a user name and a password, sent with every
// request.
type Basic struct {
	Username string
	Password Secret
}

// Authorize implements Authorizer.
func (b *Basic) Authorize(req *http.Request) error {
	password, err := b.Password(req.Context())
	if err != nil {
		return fmt.Errorf("the password of %s: %w", b.Username, err)
	}
	defer clear(password)
	req.SetBasicAuth(b.Username, string(password))
	return nil
}

// Refused implements Authorizer: the password was sent, and is wrong.
func (*Basic) Refused(context.Context, []string) (bool, error) { return false, nil }

// Tokens are the access tokens of an OAuth sign-in.
type Tokens interface {
	// Access is a token that has not expired.
	Access(ctx context.Context) (string, error)
	// Refresh is a new token, for a server that refused the last.
	Refresh(ctx context.Context) (string, error)
}

// Bearer signs in with the access token of an OAuth sign-in.
type Bearer struct{ Tokens Tokens }

// Authorize implements Authorizer.
func (b *Bearer) Authorize(req *http.Request) error {
	token, err := b.Tokens.Access(req.Context())
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

// Refused implements Authorizer: a token can be revoked before it
// expires, so it is refreshed.
func (b *Bearer) Refused(ctx context.Context, _ []string) (bool, error) {
	_, err := b.Tokens.Refresh(ctx)
	return err == nil, err
}

// Password signs in with a user name and a password the way the server
// asks: Basic, until it offers Digest alone.
type Password struct {
	basic  Basic
	digest *Digest

	mu       sync.Mutex
	digested bool
}

// NewPassword signs username in with password; random is where Digest
// takes its nonces from.
func NewPassword(username string, password Secret, random io.Reader) *Password {
	return &Password{basic: Basic{Username: username, Password: password}, digest: NewDigest(username, password, random)}
}

// current is the way to sign in that the server asked for.
func (p *Password) current() Authorizer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.digested {
		return p.digest
	}
	return &p.basic
}

// Authorize implements Authorizer.
func (p *Password) Authorize(req *http.Request) error { return p.current().Authorize(req) }

// Refused implements Authorizer.
func (p *Password) Refused(ctx context.Context, challenges []string) (bool, error) {
	for _, c := range authchallenge.Parse(challenges) {
		if strings.EqualFold(c.Scheme, schemeBasic) {
			return p.current().Refused(ctx, challenges)
		}
	}
	again, err := p.digest.Refused(ctx, challenges)
	if again {
		p.mu.Lock()
		p.digested = true
		p.mu.Unlock()
	}
	return again, err
}
