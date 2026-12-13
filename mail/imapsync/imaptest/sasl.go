package imaptest

import (
	"bytes"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-sasl"
)

const (
	XOAuth2     = "XOAUTH2"
	OAuthBearer = "OAUTHBEARER"
)

func (s *Server) AcceptTokens(valid func(user, token string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = valid
}

func (s *Server) accepts(user, token string) bool {
	s.mu.Lock()
	valid := s.tokens
	s.mu.Unlock()
	return valid != nil && valid(user, token)
}

type tokenSession struct {
	imapserver.SessionIMAP4rev2
	s *Server
}

func (t *tokenSession) AuthenticateMechanisms() []string { return []string{XOAuth2, OAuthBearer} }

var refused = &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeAuthenticationFailed, Text: "the token is not valid"}

func (t *tokenSession) login(user, token string) error {
	if !t.s.accepts(user, token) {
		return refused
	}
	return t.Login(User, Password)
}

func (t *tokenSession) Authenticate(mech string) (sasl.Server, error) {
	switch mech {
	case XOAuth2:
		return &xoauth2Server{login: t.login}, nil
	case OAuthBearer:
		return refusing{sasl.NewOAuthBearerServer(func(o sasl.OAuthBearerOptions) *sasl.OAuthBearerError {
			if t.login(o.Username, o.Token) != nil {
				return &sasl.OAuthBearerError{Status: "invalid_token", Schemes: "bearer"}
			}
			return nil
		})}, nil
	default:
		return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "SASL mechanism not supported"}
	}
}

type refusing struct{ sasl.Server }

func (r refusing) Next(response []byte) ([]byte, bool, error) {
	challenge, done, err := r.Server.Next(response)
	if err != nil {
		return nil, true, refused
	}
	return challenge, done, nil
}

type xoauth2Server struct {
	login  func(user, token string) error
	failed bool
}

func (x *xoauth2Server) Next(response []byte) ([]byte, bool, error) {
	if x.failed {
		return nil, true, refused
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
	if user == "" || token == "" || x.login(user, token) != nil {
		x.failed = true
		return []byte(`{"status":"400","schemes":"Bearer","scope":"mail"}`), false, nil
	}
	return nil, true, nil
}
