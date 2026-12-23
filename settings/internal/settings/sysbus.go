package settings

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const sysCallTimeout = 25 * time.Second

type sysProps map[string]dbus.Variant

func (p sysProps) str(key string) string {
	s, _ := p[key].Value().(string)
	return s
}

func (p sysProps) flag(key string) bool {
	b, _ := p[key].Value().(bool)
	return b
}

func (p sysProps) strs(key string) []string {
	s, _ := p[key].Value().([]string)
	return s
}

type sysService struct {
	conn        *dbus.Conn
	name, iface string
	path        dbus.ObjectPath
}

func (s sysService) obj() dbus.BusObject { return s.conn.Object(s.name, s.path) }

func (s sysService) props(ctx context.Context) (sysProps, error) {
	return dbusx.GetAll(ctx, s.obj(), s.iface)
}

func (s sysService) call(ctx context.Context, method string, args ...any) error {
	if err := s.obj().CallWithContext(ctx, s.iface+"."+method, 0, args...).Err; err != nil {
		return fmt.Errorf("%s.%s: %w", s.iface, method, err)
	}
	return nil
}

func (s sysService) store(ctx context.Context, method string, out any, args ...any) error {
	if err := s.obj().CallWithContext(ctx, s.iface+"."+method, 0, args...).Store(out); err != nil {
		return fmt.Errorf("%s.%s: %w", s.iface, method, err)
	}
	return nil
}

func (s sysService) watch(changed func(sysProps), failed func(error)) (*dbusx.Watch, error) {
	w, err := dbusx.WatchSignals(context.Background(), s.conn, dbusx.FromOwner(s.name), failed,
		dbusx.On(dbusx.PropertiesChanged, s.path, func(c dbusx.ChangedProperties, _ dbus.Sequence) error {
			changed(c.Changed)
			return nil
		}).WithArg0(s.iface))
	if err != nil {
		return nil, fmt.Errorf("follow %s's properties: %w", s.name, err)
	}
	return w, nil
}

// ticks ticks whenever the service announces a change of its interface's
// properties or comes onto the bus, until ctx ends; what names it in the
// errors.
func (s sysService) ticks(ctx context.Context, what string) (<-chan struct{}, error) {
	ticks := make(chan struct{}, 1)
	tick := func() {
		select {
		case ticks <- struct{}{}:
		default:
		}
	}
	w, err := dbusx.WatchSignals(ctx, s.conn, dbusx.FromOwner(s.name),
		logutil.Logged("settings: follow "+what),
		dbusx.On(dbusx.PropertiesChanged, s.path, func(changed dbusx.ChangedProperties, _ dbus.Sequence) error {
			if changed.Interface == s.iface {
				tick()
			}
			return nil
		}),
		dbusx.OnOwnerChange(s.name, func(_, owner string, _ dbus.Sequence) error {
			if owner != "" {
				tick()
			}
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("follow %s in %s: %w", what, s.name, err)
	}
	go func() {
		<-w.Done()
		close(ticks)
	}()
	return mergeTicks(what, w.Stop, ticks), nil
}

func dialShell(dial func() (*dbus.Conn, error)) (*dbus.Conn, error) {
	conn, err := dial()
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return conn, nil
}

// askShell runs ask against the shell on a connection of its own.
func askShell(dial func() (*dbus.Conn, error), ask func(context.Context, *dbus.Conn) error) error {
	conn, err := dialShell(dial)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), sysCallTimeout)
	defer cancel()
	return ask(ctx, conn)
}

// shellService is one of lys-shell's interfaces, watched for what it
// announces over a connection of its own.
type shellService struct{ sysService }

func openShellService(dial func() (*dbus.Conn, error), at dbusx.Address) (shellService, error) {
	conn, err := dialShell(dial)
	if err != nil {
		return shellService{}, err
	}
	return shellService{sysService{conn: conn, name: at.Name, iface: at.Interface, path: at.Path}}, nil
}

func (s shellService) close() error { return s.conn.Close() }

func withTimeout[T any](fn func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), sysCallTimeout)
	defer cancel()
	return fn(ctx)
}

func dialSystemBus() (*dbus.Conn, error) {
	return dbusx.DialSystem(context.Background(), sysCallTimeout)
}
