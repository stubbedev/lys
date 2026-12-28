package imaptest

import (
	"github.com/emersion/go-sasl"

	"github.com/stubbedev/lys/mail/bearer/bearertest"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver"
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

func (t *tokenSession) AuthenticateMechanisms() []string { return bearertest.Mechanisms }

var refused = &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeAuthenticationFailed, Text: "the token is not valid"}

func (t *tokenSession) login(user, token string) bool {
	return t.s.accepts(user, token) && t.Login(mailtest.User, mailtest.Password) == nil
}

func (t *tokenSession) Authenticate(mech string) (sasl.Server, error) {
	srv, ok := bearertest.SASLServer(mech, t.login, refused)
	if !ok {
		return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "SASL mechanism not supported"}
	}
	return srv, nil
}
