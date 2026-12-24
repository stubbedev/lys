package session

import (
	"context"
	"errors"
	"os"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/service/sessionctl"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

type locker interface {
	// Lock returns once the session is locked, or with why it is not.
	Lock(context.Context) error
}

type machine interface {
	Suspend(ctx context.Context, how logind.PowerAction) error
	Reboot(context.Context) error
	PowerOff(context.Context) error
}

type leaver interface {
	Logout(context.Context) error
}

func onShell(c *dial.Connections) op.Service[locker] {
	return dial.Session(c, dial.Identity{Name: locale.Key("ctl-service-shell"), Provider: identity.Name},
		func(conn *dbus.Conn) locker { return shellipc.NewClient(conn) })
}

func onLogind(c *dial.Connections) op.Service[machine] {
	return dial.System(c, dial.Identity{Name: locale.Key("session-service-login-manager"), Provider: "systemd-logind"},
		func(conn *dbus.Conn) machine { return sessionctl.Session{System: sessionctl.On(conn)} })
}

// onSession is whatever ends the session: lys-wm, or without one logind,
// whose bus is connected to only then.
func onSession(c *dial.Connections) op.Service[leaver] {
	return op.Service[leaver]{
		Name: locale.Key("session-service"), Provider: "lys-wm or systemd-logind", Kind: dial.KindOf,
		Dial: func(context.Context) (leaver, error) {
			path, err := wmclient.Find(os.Getenv)
			if err != nil && !errors.Is(err, wmclient.ErrNotRunning) {
				return nil, &op.Error{Kind: dial.KindOf(err), Err: err}
			}
			return sessionctl.Session{System: c.SystemBus, WM: wmclient.New(path)}, nil
		},
	}
}
