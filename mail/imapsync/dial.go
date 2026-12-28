package imapsync

import (
	"context"
	"crypto/tls"
	"net"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/mail/imapsync/greeting"
	"github.com/stubbedev/lys/mail/internal/tlsdial"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type Dialer func(ctx context.Context, opts *imapclient.Options) (*imapclient.Client, *greeting.Conn, error)

type dialed struct {
	client *imapclient.Client
	conn   *greeting.Conn
}

const (
	dialTimeout = 30 * time.Second
	keepAlive   = 30 * time.Second
)

func ServerDialer(s accountsapi.Server) Dialer {
	return func(ctx context.Context, opts *imapclient.Options) (*imapclient.Client, *greeting.Conn, error) {
		d, err := tlsdial.Dial(ctx, s, net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive}, tlsdial.Client[dialed]{
			StartTLS: func(_ context.Context, conn net.Conn, cfg *tls.Config) (dialed, error) {
				o := *opts
				o.TLSConfig = cfg
				g := greeting.Watch(conn)
				c, err := imapclient.NewStartTLS(g, &o)
				return dialed{client: c, conn: g}, err
			},
			TLS: func(conn net.Conn) dialed {
				g := greeting.Watch(conn)
				return dialed{client: imapclient.New(g, opts), conn: g}
			},
		})
		return d.client, d.conn, err
	}
}
