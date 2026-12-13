package imapsync

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"

	"github.com/stubbedev/lys/mail/oauth"
)

type Tokens interface {
	Access(ctx context.Context) (string, error)
	Refresh(ctx context.Context) (string, error)
}

type OAuth struct {
	Mechanism oauth.Mechanism
	Tokens    Tokens
}

func (o OAuth) authenticate(c *imapclient.Client, username, token string) error {
	sc, err := saslClient(o.Mechanism, username, token)
	if err != nil {
		return err
	}
	return c.Authenticate(sc)
}

func (o OAuth) Login(ctx context.Context, c *imapclient.Client, username string) error {
	token, err := o.Tokens.Access(ctx)
	if err != nil {
		return err
	}
	err = o.authenticate(c, username, token)
	if _, refused := errors.AsType[*imap.Error](err); !refused {
		return err
	}
	if token, err = o.Tokens.Refresh(ctx); err != nil {
		return err
	}
	return o.authenticate(c, username, token)
}

type bearer struct {
	mech     oauth.Mechanism
	initial  []byte
	refusal  []byte
	answered bool
}

var saslName = strings.NewReplacer("=", "=3D", ",", "=2C")

func saslClient(m oauth.Mechanism, username, token string) (sasl.Client, error) {
	if strings.ContainsAny(username, "\x00\x01") || strings.ContainsAny(token, "\x00\x01 ") {
		return nil, fmt.Errorf("%s for %q: the username or the token holds a separator", m, username)
	}
	switch m {
	case oauth.XOAuth2:
		return &bearer{mech: m, initial: []byte("user=" + username + "\x01auth=Bearer " + token + "\x01\x01"), refusal: []byte{}}, nil
	case oauth.OAuthBearer:
		return &bearer{mech: m, initial: []byte("n,a=" + saslName.Replace(username) + ",\x01auth=Bearer " + token + "\x01\x01"), refusal: []byte{0x01}}, nil
	default:
		return nil, fmt.Errorf("SASL mechanism %q: want %s or %s", m, oauth.XOAuth2, oauth.OAuthBearer)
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
