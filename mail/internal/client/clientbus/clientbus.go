package clientbus

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

const lookupTimeout = 30 * time.Second

type Host interface {
	Envelope(ctx context.Context, id int64) (mailapi.Envelope, error)
	Show(env mailapi.Envelope, token string)
	Compose(to []mailapi.Address, token string)
}

type methods struct{ host Host }

func Serve(conn *dbus.Conn, host Host) (func(), error) {
	release, err := dbusx.Serve(conn, dbusx.Service{Name: mailapi.AppBusName, Path: mailapi.AppPath, Interface: mailapi.AppInterface, Methods: methods{host: host}})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", mailapi.AppBusName, err)
	}
	return release, nil
}

func (m methods) Compose(to []string, token string) *dbus.Error {
	if len(to) > mailto.MaxAddrs {
		return dbusx.InvalidArgs(fmt.Sprintf("%d addresses: want at most %d", len(to), mailto.MaxAddrs))
	}
	list := make([]mailapi.Address, 0, len(to))
	for _, s := range to {
		addrs, err := mailto.Addresses(s)
		if err != nil || len(addrs) != 1 {
			return dbusx.InvalidArgs(fmt.Sprintf("compose to %q: want one address", s))
		}
		list = append(list, addrs[0])
	}
	m.host.Compose(list, token)
	return nil
}

func (m methods) Open(id int64, token string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	env, err := m.host.Envelope(ctx, id)
	if de, ok := errors.AsType[dbus.Error](err); ok && de.Name == mailapi.ErrNoSuchMessage {
		return dbus.NewError(mailapi.ErrNoSuchMessage, []any{fmt.Sprintf("message %d is no longer there", id)})
	}
	if err != nil {
		return dbusx.Failed(fmt.Sprintf("open message %d: %v", id, err))
	}
	m.host.Show(env, token)
	return nil
}
