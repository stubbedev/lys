package tlsdial

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/transport"
)

type Client[C any] struct {
	StartTLS func(ctx context.Context, conn net.Conn, cfg *tls.Config) (C, error)
	TLS      func(conn net.Conn) C
}

func Dial[C any](ctx context.Context, s account.Server, d net.Dialer, client Client[C]) (C, error) {
	var zero C
	conn, err := d.DialContext(ctx, "tcp", s.Address())
	if err != nil {
		return zero, fmt.Errorf("connect to %s: %w", s.Address(), err)
	}
	cfg := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.Security == transport.StartTLS {
		c, err := client.StartTLS(ctx, conn, cfg)
		if err != nil {
			_ = conn.Close()
			return zero, fmt.Errorf("STARTTLS with %s: %w", s.Address(), err)
		}
		return c, nil
	}
	tc := tls.Client(conn, cfg)
	hctx, cancel := context.WithTimeout(ctx, d.Timeout)
	defer cancel()
	if err := tc.HandshakeContext(hctx); err != nil {
		_ = conn.Close()
		return zero, fmt.Errorf("TLS with %s: %w", s.Address(), err)
	}
	return client.TLS(tc), nil
}
