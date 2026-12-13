package imapsync

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/stubbedev/lys/mail/account"
)

type Dialer func(ctx context.Context, opts *imapclient.Options) (*imapclient.Client, error)

const (
	dialTimeout = 30 * time.Second
	keepAlive   = 30 * time.Second
)

func ServerDialer(s account.Server) Dialer {
	return func(ctx context.Context, opts *imapclient.Options) (*imapclient.Client, error) {
		d := net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive}
		conn, err := d.DialContext(ctx, "tcp", s.Address())
		if err != nil {
			return nil, fmt.Errorf("connect to %s: %w", s.Address(), err)
		}
		tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
		if s.Security == account.StartTLS {
			o := *opts
			o.TLSConfig = tlsConfig
			c, err := imapclient.NewStartTLS(conn, &o)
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
		return imapclient.New(tc, opts), nil
	}
}
