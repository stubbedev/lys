package pause

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/busauth"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ServiceName      = "dev.stubbe.lys.Pause1"
	ServicePath      = dbus.ObjectPath("/dev/stubbe/lys/Pause")
	Interface        = "dev.stubbe.lys.Pause1"
	Property         = "State"
	PickSystemMethod = "PickSystem"
	PickUserMethod   = "PickUser"
	ResumeMethod     = "Resume"
)

const (
	AuthTimeout = busauth.AuthTimeout
	callTimeout = 5 * time.Second
)

type wireEntry struct {
	Unit   string
	Status string
	Err    string
}

type wireState struct {
	Picks   []string
	Entries []wireEntry
	Resumed bool
}

func toWire(s State) wireState {
	w := wireState{Picks: make([]string, len(s.Picks)), Entries: make([]wireEntry, len(s.Entries)), Resumed: s.Resumed}
	for i, u := range s.Picks {
		w.Picks[i] = u.String()
	}
	for i, e := range s.Entries {
		w.Entries[i] = wireEntry{e.Unit.String(), e.Status.String(), e.Err}
	}
	return w
}

func fromWire(w wireState) (State, error) {
	s := State{Picks: make([]Unit, len(w.Picks)), Entries: make([]Entry, len(w.Entries)), Resumed: w.Resumed}
	for i, p := range w.Picks {
		u, err := Parse(p)
		if err != nil {
			return State{}, err
		}
		s.Picks[i] = u
	}
	for i, e := range w.Entries {
		u, err := Parse(e.Unit)
		if err != nil {
			return State{}, err
		}
		status, err := ParseStatus(e.Status)
		if err != nil {
			return State{}, fmt.Errorf("unit %s: %w", u, err)
		}
		s.Entries[i] = Entry{Unit: u, Status: status, Err: e.Err}
	}
	return s, nil
}

var (
	address = dbusx.Address{Name: ServiceName, Path: ServicePath, Interface: Interface}
	state   = dbusx.Property[State, wireState]{Name: Property, Encode: toWire, Decode: fromWire}
)

type (
	Caller  = busauth.Caller
	Refusal = busauth.Refusal
)

type Handler interface {
	PickSystem(ctx context.Context, caller Caller, units []Unit) error
	PickUser(ctx context.Context, caller Caller, units []Unit) error
	Resume(ctx context.Context, caller Caller) error
}

type Server struct {
	state *dbusx.Published[State, wireState]
}

func Serve(conn *dbus.Conn, h Handler, initial State) (*Server, func(), error) {
	s := newServer(initial)
	release, err := dbusx.Serve(conn, s.service(conn, h))
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer(initial State) *Server {
	return &Server{state: dbusx.NewPublished(state, initial)}
}

func (s *Server) service(conn *dbus.Conn, h Handler) dbusx.Service {
	return dbusx.Service{
		Name:      ServiceName,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{conn: conn, h: h},
		Published: []dbusx.PublishedProperty{s.state},
	}
}

func (s *Server) Publish(st State) { s.state.Set(st) }

type methods struct {
	conn *dbus.Conn
	h    Handler
}

func units(names []string, parse func(string) (Unit, error)) ([]Unit, error) {
	out := make([]Unit, 0, len(names))
	for _, n := range names {
		u, err := parse(n)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", dbusx.ErrInvalidArgs, err)
		}
		out = append(out, u)
	}
	return Sorted(out), nil
}

func (m methods) PickSystem(sender dbus.Sender, names []string) *dbus.Error {
	return busauth.Answer(m.conn, sender, AuthTimeout, func(ctx context.Context, c Caller) error {
		picked, err := units(names, System)
		if err != nil {
			return err
		}
		return m.h.PickSystem(ctx, c, picked)
	})
}

func (m methods) PickUser(sender dbus.Sender, names []string) *dbus.Error {
	return busauth.Answer(m.conn, sender, callTimeout, func(ctx context.Context, c Caller) error {
		picked, err := units(names, func(n string) (Unit, error) { return User(c.UID, n) })
		if err != nil {
			return err
		}
		return m.h.PickUser(ctx, c, picked)
	})
}

func (m methods) Resume(sender dbus.Sender) *dbus.Error {
	return busauth.Answer(m.conn, sender, callTimeout, m.h.Resume)
}

type Client struct{ remote dbusx.Remote }

func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

func (c *Client) State(ctx context.Context) (State, error) { return dbusx.Read(ctx, c.remote, state) }

func (c *Client) Follow(ctx context.Context, handle func(State), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, state, handle, failed)
}

func (c *Client) PickSystem(ctx context.Context, names []string) error {
	if err := c.remote.Call(ctx, PickSystemMethod, nil, names); err != nil {
		return fmt.Errorf("pause the system units %q on battery: %w", names, err)
	}
	return nil
}

func (c *Client) PickUser(ctx context.Context, names []string) error {
	if err := c.remote.Call(ctx, PickUserMethod, nil, names); err != nil {
		return fmt.Errorf("pause your units %q on battery: %w", names, err)
	}
	return nil
}

func (c *Client) Resume(ctx context.Context) error {
	if err := c.remote.Call(ctx, ResumeMethod, nil); err != nil {
		return fmt.Errorf("resume the paused units: %w", err)
	}
	return nil
}
