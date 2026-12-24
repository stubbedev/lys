// Package systemd hands the session's environment to D-Bus activation and
// the systemd user manager, runs lys-wm-session.target while lys-wm runs,
// and starts each command lys-wm launches in a scope of its own.
package systemd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
)

const (
	Target      = "lys-wm-session.target"
	callTimeout = 5 * time.Second
)

type Session struct {
	conn    *dbus.Conn
	absent  []string
	restore []string
}

func call(obj dbus.BusObject, method string, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	c := obj.CallWithContext(ctx, method, 0, args...)
	if c.Err != nil {
		c.Err = fmt.Errorf("systemd: %s: %w", method, c.Err)
	}
	return c
}

func (s *Session) manager() dbus.BusObject {
	return systemd1.Manager(s.conn)
}

func (s *Session) environment() (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	assignments, err := dbusx.Get[[]string](ctx, s.manager(), systemd1.ManagerInterface, "Environment")
	if err != nil {
		return nil, fmt.Errorf("systemd: read the user manager's environment: %w", err)
	}
	env := make(map[string]string, len(assignments))
	for _, a := range assignments {
		k, v, _ := strings.Cut(a, "=")
		env[k] = v
	}
	return env, nil
}

func (s *Session) setActivationEnvironment(env map[string]string) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := dbusx.UpdateActivationEnvironment(ctx, s.conn, env); err != nil {
		return fmt.Errorf("systemd: %w", err)
	}
	return nil
}

func (s *Session) undo() error {
	return call(s.manager(), systemd1.ManagerInterface+".UnsetAndSetEnvironment", s.absent, s.restore).Err
}

type Environment struct {
	Set   [][2]string
	Unset []string
}

func Start(address string, env Environment) (*Session, error) {
	if address == "" {
		return nil, errors.New("systemd: DBUS_SESSION_BUS_ADDRESS is not set")
	}
	conn, err := dbus.Connect(address)
	if err != nil {
		return nil, fmt.Errorf("systemd: connect to the session bus: %w", err)
	}
	s := &Session{conn: conn}
	prior, err := s.environment()
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	activation := make(map[string]string, len(env.Set)+len(env.Unset))
	assignments := make([]string, len(env.Set))
	for i, kv := range env.Set {
		activation[kv[0]] = kv[1]
		assignments[i] = kv[0] + "=" + kv[1]
		if v, ok := prior[kv[0]]; ok {
			s.restore = append(s.restore, kv[0]+"="+v)
		} else {
			s.absent = append(s.absent, kv[0])
		}
	}
	for _, name := range env.Unset {
		activation[name] = ""
		if v, ok := prior[name]; ok {
			s.restore = append(s.restore, name+"="+v)
		}
	}
	if err := errors.Join(
		s.setActivationEnvironment(activation),
		call(s.manager(), systemd1.ManagerInterface+".UnsetAndSetEnvironment", env.Unset, assignments).Err,
	); err != nil {
		return nil, errors.Join(err, s.undo(), conn.Close())
	}
	if err := call(s.manager(), systemd1.ManagerInterface+".StartUnit", Target, "replace").Err; err != nil {
		return nil, errors.Join(err, s.undo(), conn.Close())
	}
	return s, nil
}

func (s *Session) Close() error {
	return errors.Join(
		call(s.manager(), systemd1.ManagerInterface+".StopUnit", Target, "replace").Err,
		s.undo(),
		s.conn.Close(),
	)
}

func (s *Session) Scope(pid int, command string) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := spawn.StartScope(ctx, s.conn, spawn.Scope{Launcher: wmipc.Program, Name: spawn.Program(command), PID: pid, Slice: spawn.AppSlice}); err != nil {
		return fmt.Errorf("systemd: %w", err)
	}
	return nil
}
