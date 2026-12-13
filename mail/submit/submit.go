package submit

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/oauth"
)

const (
	dialTimeout    = 30 * time.Second
	commandTimeout = 2 * time.Minute
	submitTimeout  = 10 * time.Minute
)

var (
	ErrAuth     = errors.New("the server refused the login")
	ErrRefused  = errors.New("the server refused the recipient")
	ErrTooLarge = errors.New("the message is larger than the server takes")
)

type Dialer func(ctx context.Context) (*smtp.Client, error)

func ServerDialer(s account.Server) Dialer {
	return func(ctx context.Context) (*smtp.Client, error) {
		d := net.Dialer{Timeout: dialTimeout}
		conn, err := d.DialContext(ctx, "tcp", s.Address())
		if err != nil {
			return nil, fmt.Errorf("connect to %s: %w", s.Address(), err)
		}
		tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
		if s.Security == account.StartTLS {
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer stop()
			c, err := smtp.NewClientStartTLS(conn, tlsConfig)
			if err != nil {
				_ = conn.Close()
				return nil, fmt.Errorf("STARTTLS with %s: %w", s.Address(), err)
			}
			return c, nil
		}
		tc := tls.Client(conn, tlsConfig)
		hctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		if err := tc.HandshakeContext(hctx); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("TLS with %s: %w", s.Address(), err)
		}
		return smtp.NewClient(tc), nil
	}
}

type Credentials interface {
	Auth(ctx context.Context, c *smtp.Client, username string) error
}

type Password func(ctx context.Context) ([]byte, error)

func (p Password) Auth(ctx context.Context, c *smtp.Client, username string) error {
	password, err := p(ctx)
	if err != nil {
		return err
	}
	defer clear(password)
	if !c.SupportsAuth(sasl.Plain) && c.SupportsAuth(sasl.Login) {
		return c.Auth(sasl.NewLoginClient(username, string(password)))
	}
	return c.Auth(sasl.NewPlainClient("", username, string(password)))
}

type OAuth oauth.SASL

func (o OAuth) Auth(ctx context.Context, c *smtp.Client, username string) error {
	return oauth.SASL(o).Authenticate(ctx, username, c.Auth, refused)
}

func refused(err error) bool {
	se, ok := errors.AsType[*smtp.SMTPError](err)
	return ok && se.Code == 535
}

type Sender struct {
	Dial        Dialer
	Credentials Credentials
	Username    string
}

type Envelope struct {
	From string
	To   []string
}

func (s Sender) Send(ctx context.Context, env Envelope, msg []byte) error {
	if len(env.To) == 0 {
		return fmt.Errorf("send from %s: no recipient", env.From)
	}
	c, err := s.Dial(ctx)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	defer func() { _ = c.Close() }()
	c.CommandTimeout, c.SubmissionTimeout = commandTimeout, submitTimeout
	if err := s.Credentials.Auth(ctx, c, s.Username); err != nil {
		if _, ok := errors.AsType[*smtp.SMTPError](err); ok {
			return fmt.Errorf("log in as %s: %w: %w", s.Username, ErrAuth, err)
		}
		return fmt.Errorf("log in as %s: %w", s.Username, err)
	}
	if limit, ok := c.MaxMessageSize(); ok && limit > 0 && len(msg) > limit {
		return fmt.Errorf("send from %s: %w: %d bytes, past its %d", env.From, ErrTooLarge, len(msg), limit)
	}
	if err := c.Mail(env.From, &smtp.MailOptions{Size: int64(len(msg))}); err != nil {
		return fmt.Errorf("send from %s: %w", env.From, err)
	}
	for _, to := range env.To {
		if err := c.Rcpt(to, nil); err != nil {
			return fmt.Errorf("send from %s to %s: %w: %w", env.From, to, ErrRefused, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("send from %s: start the message: %w", env.From, err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("send from %s: write the message: %w", env.From, err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("send from %s: the server refused the message: %w", env.From, err)
	}
	_ = c.Quit()
	return nil
}
