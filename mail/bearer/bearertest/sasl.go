package bearertest

import (
	"bytes"
	"strings"

	"github.com/emersion/go-sasl"

	"github.com/stubbedev/lys/accounts/provider"
)

var Mechanisms = []string{string(provider.XOAuth2), string(provider.OAuthBearer)}

func SASLServer(mech string, login func(user, token string) bool, refusal error) (sasl.Server, bool) {
	switch provider.Mechanism(mech) {
	case provider.XOAuth2:
		return &xoauth2Server{login: login, refusal: refusal}, true
	case provider.OAuthBearer:
		return refusing{Server: sasl.NewOAuthBearerServer(func(o sasl.OAuthBearerOptions) *sasl.OAuthBearerError {
			if !login(o.Username, o.Token) {
				return &sasl.OAuthBearerError{Status: "invalid_token", Schemes: "bearer"}
			}
			return nil
		}), refusal: refusal}, true
	default:
		return nil, false
	}
}

type refusing struct {
	sasl.Server
	refusal error
}

func (r refusing) Next(response []byte) ([]byte, bool, error) {
	challenge, done, err := r.Server.Next(response)
	if err != nil {
		return nil, true, r.refusal
	}
	return challenge, done, nil
}

type xoauth2Server struct {
	login   func(user, token string) bool
	refusal error
	failed  bool
}

func (x *xoauth2Server) Next(response []byte) ([]byte, bool, error) {
	if x.failed {
		return nil, true, x.refusal
	}
	if response == nil {
		return []byte{}, false, nil
	}
	var user, token string
	for field := range bytes.SplitSeq(response, []byte{0x01}) {
		switch f := string(field); {
		case strings.HasPrefix(f, "user="):
			user = strings.TrimPrefix(f, "user=")
		case strings.HasPrefix(f, "auth=Bearer "):
			token = strings.TrimPrefix(f, "auth=Bearer ")
		}
	}
	if user == "" || token == "" || !x.login(user, token) {
		x.failed = true
		return []byte(`{"status":"400","schemes":"Bearer","scope":"mail"}`), false, nil
	}
	return nil, true, nil
}
