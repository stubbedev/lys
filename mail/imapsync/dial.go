package imapsync

import (
	"context"
	"crypto/tls"
	"net"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/internal/tlsdial"
)

type Dialer func(ctx context.Context, opts *imapclient.Options) (*imapclient.Client, error)

const (
	dialTimeout = 30 * time.Second
	keepAlive   = 30 * time.Second
)

func ServerDialer(s account.Server) Dialer {
	return func(ctx context.Context, opts *imapclient.Options) (*imapclient.Client, error) {
		return tlsdial.Dial(ctx, s, net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive}, tlsdial.Client[*imapclient.Client]{
			StartTLS: func(_ context.Context, conn net.Conn, cfg *tls.Config) (*imapclient.Client, error) {
				o := *opts
				o.TLSConfig = cfg
				return imapclient.NewStartTLS(conn, &o)
			},
			TLS: func(conn net.Conn) *imapclient.Client { return imapclient.New(conn, opts) },
		})
	}
}
