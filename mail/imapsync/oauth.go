package imapsync

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type OAuth oauth.SASL

func refused(err error) bool {
	_, ok := errors.AsType[*imap.Error](err)
	return ok
}

func (o OAuth) Login(ctx context.Context, c *imapclient.Client, username string) error {
	return oauth.SASL(o).Authenticate(ctx, username, c.Authenticate, refused)
}
