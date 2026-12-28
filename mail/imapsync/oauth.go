package imapsync

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/mail/bearer"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapclient"
)

type OAuth bearer.SASL

func refused(err error) bool {
	_, ok := errors.AsType[*imap.Error](err)
	return ok
}

func (o OAuth) Login(ctx context.Context, c *imapclient.Client, username string) error {
	return bearer.SASL(o).Authenticate(ctx, username, c.Authenticate, refused)
}
