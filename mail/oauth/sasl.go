package oauth

import (
	"context"
	"fmt"
	"strings"

	"github.com/emersion/go-sasl"
)

type Source interface {
	Access(ctx context.Context) (string, error)
	Refresh(ctx context.Context) (string, error)
}

type SASL struct {
	Mechanism Mechanism
	Tokens    Source
}

func (s SASL) Authenticate(ctx context.Context, username string, authenticate func(sasl.Client) error, refused func(error) bool) error {
	token, err := s.Tokens.Access(ctx)
	if err != nil {
		return err
	}
	err = s.try(username, token, authenticate)
	if err == nil || !refused(err) {
		return err
	}
	if token, err = s.Tokens.Refresh(ctx); err != nil {
		return err
	}
	return s.try(username, token, authenticate)
}

func (s SASL) try(username, token string, authenticate func(sasl.Client) error) error {
	sc, err := NewSASLClient(s.Mechanism, username, token)
	if err != nil {
		return err
	}
	return authenticate(sc)
}

type bearer struct {
	mech     Mechanism
	initial  []byte
	refusal  []byte
	answered bool
}

var saslName = strings.NewReplacer("=", "=3D", ",", "=2C")

func NewSASLClient(m Mechanism, username, token string) (sasl.Client, error) {
	if strings.ContainsAny(username, "\x00\x01") || strings.ContainsAny(token, "\x00\x01 ") {
		return nil, fmt.Errorf("%s for %q: the username or the token holds a separator", m, username)
	}
	switch m {
	case XOAuth2:
		return &bearer{mech: m, initial: []byte("user=" + username + "\x01auth=Bearer " + token + "\x01\x01"), refusal: []byte{}}, nil
	case OAuthBearer:
		return &bearer{mech: m, initial: []byte("n,a=" + saslName.Replace(username) + ",\x01auth=Bearer " + token + "\x01\x01"), refusal: []byte{0x01}}, nil
	default:
		return nil, fmt.Errorf("SASL mechanism %q: want %s or %s", m, XOAuth2, OAuthBearer)
	}
}

func (b *bearer) Start() (string, []byte, error) { return string(b.mech), b.initial, nil }

func (b *bearer) Next([]byte) ([]byte, error) {
	if b.answered {
		return nil, sasl.ErrUnexpectedServerChallenge
	}
	b.answered = true
	return b.refusal, nil
}
