package dial

import (
	"context"
	"errors"
	"os"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// Compositor is the lys-wm that wmclient.Find finds, spoken to through
// what client makes of its client. No connection stays open: each request
// has its own.
func Compositor[S any](client func(*wmclient.Client) S) op.Service[S] {
	return op.Service[S]{
		Name: locale.Key("ctl-service-compositor"), Provider: wmipc.Program, Kind: compositorKindOf,
		Dial: func(context.Context) (S, error) {
			path, err := wmclient.Find(os.Getenv)
			if err != nil {
				var none S
				return none, &op.Error{Kind: compositorKindOf(err), Err: err}
			}
			return client(wmclient.New(path)), nil
		},
	}
}

// compositorErrors is what the errors of wmclient mean; any other means
// that the operation failed.
var compositorErrors = [...]meaning{
	{func(err error) bool { return errors.Is(err, wmclient.ErrNotRunning) }, op.NotRunning},
	{func(err error) bool { _, other := errors.AsType[*wmclient.VersionError](err); return other }, op.OtherVersion},
	{func(err error) bool { return errors.Is(err, wmipc.ErrRefused) || errors.Is(err, wmipc.ErrNoOutputLit) }, op.Refused},
	{func(err error) bool { return errors.Is(err, wmipc.ErrInvalid) }, op.Misused},
}

func compositorKindOf(err error) op.Kind { return kindAmong(compositorErrors[:], err) }
