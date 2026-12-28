// Package bearer logs in to a mail server with an access token.
package bearer

import (
	"context"
	"fmt"
	"strings"

	"github.com/emersion/go-sasl"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
)

// Source gives the token to log in with, and another for one the server
// refused.
type Source interface {
	Token(ctx context.Context) (accountsapi.Token, error)
	Refresh(ctx context.Context, refused string) (accountsapi.Token, error)
}

type SASL struct {
	Mechanism provider.Mechanism
	Tokens    Source
}

func (s SASL) Authenticate(ctx context.Context, username string, authenticate func(sasl.Client) error, refused func(error) bool) error {
	token, err := s.Tokens.Token(ctx)
	if err != nil {
		return err
	}
	err = s.try(username, token.Access, authenticate)
	if err == nil || !refused(err) {
		return err
	}
	if token, err = s.Tokens.Refresh(ctx, token.Access); err != nil {
		return err
	}
	return s.try(username, token.Access, authenticate)
}

func (s SASL) try(username, token string, authenticate func(sasl.Client) error) error {
	sc, err := NewClient(s.Mechanism, username, token)
	if err != nil {
		return err
	}
	return authenticate(sc)
}

type client struct {
	mech     provider.Mechanism
	initial  []byte
	refusal  []byte
	answered bool
}

var saslName = strings.NewReplacer("=", "=3D", ",", "=2C")

func NewClient(m provider.Mechanism, username, token string) (sasl.Client, error) {
	if strings.ContainsAny(username, "\x00\x01") || strings.ContainsAny(token, "\x00\x01 ") {
		return nil, fmt.Errorf("%s for %q: the username or the token holds a separator", m, username)
	}
	switch m {
	case provider.XOAuth2:
		return &client{mech: m, initial: []byte("user=" + username + "\x01auth=Bearer " + token + "\x01\x01"), refusal: []byte{}}, nil
	case provider.OAuthBearer:
		return &client{mech: m, initial: []byte("n,a=" + saslName.Replace(username) + ",\x01auth=Bearer " + token + "\x01\x01"), refusal: []byte{0x01}}, nil
	default:
		return nil, fmt.Errorf("SASL mechanism %q: want %s or %s", m, provider.XOAuth2, provider.OAuthBearer)
	}
}

func (b *client) Start() (string, []byte, error) { return string(b.mech), b.initial, nil }

func (b *client) Next([]byte) ([]byte, error) {
	if b.answered {
		return nil, sasl.ErrUnexpectedServerChallenge
	}
	b.answered = true
	return b.refusal, nil
}
