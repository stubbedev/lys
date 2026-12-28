package smtptest

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"slices"
	"sync"
	"testing"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/stubbedev/lys/mail/bearer/bearertest"
	"github.com/stubbedev/lys/mail/mailtest"
)

type Delivery struct {
	From string
	To   []string
	Data []byte
}

type Server struct {
	t         testing.TB
	ln        net.Listener
	mu        sync.Mutex
	delivered []Delivery
	refuse    map[string]bool
	tokens    func(user, token string) bool
	logins    int
}

func Start(t testing.TB, maxBytes int64) *Server {
	t.Helper()
	s := &Server{t: t, refuse: map[string]bool{}}
	srv := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return &session{s: s}, nil }))
	srv.Domain = "smtp.example.org"
	srv.AllowInsecureAuth = true
	srv.MaxMessageBytes = maxBytes
	srv.ErrorLog = log.New(io.Discard, "", 0)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.ln = ln
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s
}

func (s *Server) Addr() string { return s.ln.Addr().String() }

func (s *Server) Dial(ctx context.Context) (*smtp.Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.Addr())
	if err != nil {
		return nil, err
	}
	return smtp.NewClient(conn), nil
}

func (s *Server) Refuse(rcpt string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse[rcpt] = true
}

func (s *Server) AcceptTokens(valid func(user, token string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = valid
}

func (s *Server) Delivered() []Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.delivered)
}

func (s *Server) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

func (s *Server) acceptsToken(user, token string) bool {
	s.mu.Lock()
	valid := s.tokens
	s.mu.Unlock()
	ok := valid != nil && user == mailtest.User && valid(user, token)
	if ok {
		s.login()
	}
	return ok
}

func (s *Server) login() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logins++
}

type session struct {
	s      *Server
	authed bool
	from   string
	to     []string
}

func (ss *session) AuthMechanisms() []string {
	return append([]string{sasl.Plain}, bearertest.Mechanisms...)
}

func (ss *session) Auth(mech string) (sasl.Server, error) {
	if mech == sasl.Plain {
		return sasl.NewPlainServer(func(identity, username, password string) error {
			if identity != "" || username != mailtest.User || password != mailtest.Password {
				return smtp.ErrAuthFailed
			}
			ss.authed = true
			ss.s.login()
			return nil
		}), nil
	}
	srv, ok := bearertest.SASLServer(mech, func(user, token string) bool {
		ss.authed = ss.s.acceptsToken(user, token)
		return ss.authed
	}, smtp.ErrAuthFailed)
	if !ok {
		return nil, smtp.ErrAuthUnknownMechanism
	}
	return srv, nil
}

func (ss *session) Mail(from string, _ *smtp.MailOptions) error {
	if !ss.authed {
		return smtp.ErrAuthRequired
	}
	ss.from = from
	return nil
}

func (ss *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	ss.s.mu.Lock()
	refused := ss.s.refuse[to]
	ss.s.mu.Unlock()
	if refused {
		return &smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 1, 1}, Message: "no such mailbox"}
	}
	ss.to = append(ss.to, to)
	return nil
}

func (ss *session) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if len(ss.to) == 0 {
		return errors.New("a message to nobody")
	}
	ss.s.mu.Lock()
	defer ss.s.mu.Unlock()
	ss.s.delivered = append(ss.s.delivered, Delivery{From: ss.from, To: ss.to, Data: data})
	return nil
}

func (ss *session) Reset() { ss.from, ss.to = "", nil }

func (ss *session) Logout() error { return nil }
