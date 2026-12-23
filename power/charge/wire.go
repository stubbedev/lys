package charge

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/busauth"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
)

type (
	Caller  = busauth.Caller
	Refusal = busauth.Refusal
)

type wireState struct {
	Limit  byte
	Reason string
	FullBy int64
	Dock   string
}

func toWire(s State) wireState {
	w := wireState{Limit: byte(s.Limit), Reason: s.Reason.String(), Dock: s.Dock.String()}
	if !s.FullBy.IsZero() {
		w.FullBy = s.FullBy.Unix()
	}
	return w
}

func fromWire(w wireState) (State, error) {
	limit, err := ParseLimit(uint64(w.Limit))
	if err != nil {
		return State{}, err
	}
	reason, err := ParseReason(w.Reason)
	if err != nil {
		return State{}, err
	}
	dock, err := ParseDock(w.Dock)
	if err != nil {
		return State{}, err
	}
	return State{Limit: limit, Reason: reason, FullBy: unixTime(w.FullBy), Dock: dock}, nil
}

func unixTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

type wireHealth struct {
	Full, Design uint64
	Unit         string
	Cycles       uint64
}

func healthToWire(h Health) wireHealth {
	return wireHealth{Full: h.Capacity.Full, Design: h.Capacity.Design, Unit: h.Capacity.Unit.String(), Cycles: h.Cycles}
}

func healthFromWire(w wireHealth) (Health, error) {
	unit, err := ParseCapacityUnit(w.Unit)
	if err != nil {
		return Health{}, err
	}
	capacity := Capacity{Full: w.Full, Design: w.Design, Unit: unit}
	if capacity.Reported() && capacity.Design == 0 {
		return Health{}, fmt.Errorf("a battery holds %d of a design of 0", w.Full)
	}
	return Health{Capacity: capacity, Cycles: w.Cycles}, nil
}

var (
	address = dbusx.Address{Name: powerbus.Name, Path: ServicePath, Interface: Interface}
	state   = dbusx.Property[State, wireState]{Name: Property, Encode: toWire, Decode: fromWire}
	unplug  = dbusx.Moment(NextUnplugProperty)
	health  = dbusx.Property[Health, wireHealth]{Name: HealthProperty, Encode: healthToWire, Decode: healthFromWire}
)

// Handler carries out the methods for an authenticated caller.
type Handler interface {
	SetLimit(ctx context.Context, caller Caller, limit Limit) error
	ChargeFull(ctx context.Context, caller Caller) error
	// SetDeparture is when the caller next leaves the desk, the zero
	// time when nothing is ahead.
	SetDeparture(ctx context.Context, caller Caller, at time.Time) error
}

// Server publishes the properties.
type Server struct {
	state  *dbusx.Published[State, wireState]
	unplug *dbusx.Published[time.Time, int64]
	health *dbusx.Published[Health, wireHealth]
}

// Export puts the interface on conn, answering methods through h. No
// unplug is predicted and no health is known until they are published.
func Export(conn *dbus.Conn, h Handler, initial State) (*Server, func(), error) {
	s := newServer(initial)
	unexport, err := s.service(conn, h).Export(conn)
	if err != nil {
		return nil, nil, err
	}
	return s, unexport, nil
}

func newServer(initial State) *Server {
	return &Server{
		state:  dbusx.NewPublished(state, initial),
		unplug: dbusx.NewPublished(unplug, time.Time{}),
		health: dbusx.NewPublished(health, Health{}),
	}
}

func (s *Server) service(conn *dbus.Conn, h Handler) dbusx.Service {
	return dbusx.Service{
		Name:      powerbus.Name,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{conn: conn, h: h},
		Published: []dbusx.PublishedProperty{s.state, s.unplug, s.health},
	}
}

// Publish replaces the State and announces it when it changed.
func (s *Server) Publish(st State) { s.state.Set(st) }

// PublishNextUnplug replaces when the machine is predicted to be unplugged
// next, the zero time for no prediction, and announces it when it changed.
func (s *Server) PublishNextUnplug(at time.Time) { s.unplug.Set(at) }

// PublishHealth replaces the battery's health and announces it when it
// changed.
func (s *Server) PublishHealth(h Health) { s.health.Set(h) }

type methods struct {
	conn *dbus.Conn
	h    Handler
}

func (m methods) call(sender dbus.Sender, do func(context.Context, Caller) error) *dbus.Error {
	return busauth.Answer(m.conn, sender, busauth.AuthTimeout, do)
}

func (m methods) SetLimit(sender dbus.Sender, percent byte) *dbus.Error {
	limit, err := ParseLimit(uint64(percent))
	if err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return m.call(sender, func(ctx context.Context, c Caller) error { return m.h.SetLimit(ctx, c, limit) })
}

func (m methods) ChargeFull(sender dbus.Sender) *dbus.Error {
	return m.call(sender, m.h.ChargeFull)
}

func (m methods) SetDeparture(sender dbus.Sender, unix int64) *dbus.Error {
	if unix < 0 {
		return dbusx.InvalidArgs(fmt.Sprintf("a departure is seconds since the epoch, or 0 for none, not %d", unix))
	}
	return m.call(sender, func(ctx context.Context, c Caller) error { return m.h.SetDeparture(ctx, c, unixTime(unix)) })
}

// Client calls the service.
type Client struct{ remote dbusx.Remote }

// NewClient calls the service over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

// State reads the State property.
func (c *Client) State(ctx context.Context) (State, error) { return dbusx.Read(ctx, c.remote, state) }

// NextUnplug is when the unplugs recorded predict the next one today, the
// zero time when they predict none.
func (c *Client) NextUnplug(ctx context.Context) (time.Time, error) {
	return dbusx.Read(ctx, c.remote, unplug)
}

// Health is how worn the battery is.
func (c *Client) Health(ctx context.Context) (Health, error) {
	return dbusx.Read(ctx, c.remote, health)
}

// Follow has handle take the State now and each new one, and failed
// told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(State), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, state, handle, failed)
}

// SetLimit chooses the charge limit.
func (c *Client) SetLimit(ctx context.Context, limit Limit) error {
	if err := c.remote.Call(ctx, SetLimitMethod, nil, byte(limit)); err != nil {
		return fmt.Errorf("set the charge limit to %d%%: %w", limit, err)
	}
	return nil
}

// ChargeFull asks for a full charge until the next unplug.
func (c *Client) ChargeFull(ctx context.Context) error {
	if err := c.remote.Call(ctx, ChargeFullMethod, nil); err != nil {
		return fmt.Errorf("charge to full: %w", err)
	}
	return nil
}

// SetDeparture passes when the user next leaves the desk, the zero time
// for none.
func (c *Client) SetDeparture(ctx context.Context, at time.Time) error {
	var unix int64
	if !at.IsZero() {
		unix = at.Unix()
	}
	if err := c.remote.Call(ctx, SetDepartureMethod, nil, unix); err != nil {
		return fmt.Errorf("pass the next departure %v: %w", at, err)
	}
	return nil
}
