// Package profile is lys-power's power profile as others see it: the
// three profiles, and the system-bus contract that publishes the active
// one as the Active property of dev.stubbe.lys.Profile1, with the method
// that switches it.
package profile

import (
	"context"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/busauth"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
)

const (
	ServicePath     = dbus.ObjectPath("/dev/stubbe/lys/Profile")
	Interface       = "dev.stubbe.lys.Profile1"
	Property        = "Active"
	SetActiveMethod = "SetActive"
)

// Profile is how the machine trades speed for battery life.
type Profile string

const (
	PowerSaver  Profile = "power-saver"
	Balanced    Profile = "balanced"
	Performance Profile = "performance"
)

var profiles = []Profile{PowerSaver, Balanced, Performance}

// All are the profiles, the most frugal first.
func All() []Profile { return slices.Clone(profiles) }

// Parse is the profile named name, an error for any other name.
func Parse(name string) (Profile, error) {
	p := Profile(name)
	if !slices.Contains(profiles, p) {
		return "", fmt.Errorf("a power profile is one of %v, not %q", profiles, name)
	}
	return p, nil
}

// Next is the profile a step away from p, the most frugal again after
// the fastest.
func (p Profile) Next() Profile {
	return profiles[(slices.Index(profiles, p)+1)%len(profiles)]
}

var (
	address = dbusx.Address{Name: powerbus.Name, Path: ServicePath, Interface: Interface}
	active  = dbusx.Property[Profile, string]{Name: Property, Encode: toWire, Decode: Parse}
)

func toWire(p Profile) string { return string(p) }

type (
	Caller  = busauth.Caller
	Refusal = busauth.Refusal
)

// Handler switches the profile for an authenticated caller.
type Handler interface {
	SetActive(ctx context.Context, caller Caller, p Profile) error
}

// Server publishes the Active property.
type Server struct {
	active *dbusx.Published[Profile, string]
}

// Export puts the interface on conn, answering SetActive through h.
func Export(conn *dbus.Conn, h Handler, initial Profile) (*Server, func(), error) {
	s := newServer(initial)
	unexport, err := s.service(conn, h).Export(conn)
	if err != nil {
		return nil, nil, err
	}
	return s, unexport, nil
}

func newServer(initial Profile) *Server {
	return &Server{active: dbusx.NewPublished(active, initial)}
}

func (s *Server) service(conn *dbus.Conn, h Handler) dbusx.Service {
	return dbusx.Service{
		Name:      powerbus.Name,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{conn: conn, h: h},
		Published: []dbusx.PublishedProperty{s.active},
	}
}

// Publish replaces the active profile and announces it when it changed.
func (s *Server) Publish(p Profile) { s.active.Set(p) }

// Announce announces the active profile to those who followed lys-power
// before the interface was there.
func (s *Server) Announce() { s.active.Announce() }

type methods struct {
	conn *dbus.Conn
	h    Handler
}

// SetActive switches to the profile named name.
func (m methods) SetActive(sender dbus.Sender, name string) *dbus.Error {
	p, err := Parse(name)
	if err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return busauth.Answer(m.conn, sender, busauth.AuthTimeout, func(ctx context.Context, c Caller) error { return m.h.SetActive(ctx, c, p) })
}

// Client calls the service.
type Client struct{ remote dbusx.Remote }

// NewClient calls the service over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

// Active reads the active profile.
func (c *Client) Active(ctx context.Context) (Profile, error) {
	return dbusx.Read(ctx, c.remote, active)
}

// Follow has handle take the active profile now and each new one, and
// failed told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(Profile), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, active, handle, failed)
}

// SetActive switches the profile.
func (c *Client) SetActive(ctx context.Context, p Profile) error {
	if err := c.remote.Call(ctx, SetActiveMethod, nil, string(p)); err != nil {
		return fmt.Errorf("switch the power profile to %s: %w", p, err)
	}
	return nil
}
