package sleep

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
)

var (
	address = dbusx.Address{Name: powerbus.Name, Path: ServicePath, Interface: Interface}
	sleeps  = dbusx.Property[[]Report, []Wire]{Name: Property, Encode: toWires, Decode: fromWires}
)

// Server publishes the reports.
type Server struct {
	sleeps *dbusx.Published[[]Report, []Wire]
}

// Export puts the interface on conn, serving reports, oldest first.
func Export(conn *dbus.Conn, reports []Report) (*Server, func(), error) {
	s := newServer(reports)
	unexport, err := s.service().Export(conn)
	if err != nil {
		return nil, nil, err
	}
	return s, unexport, nil
}

func newServer(reports []Report) *Server {
	return &Server{sleeps: dbusx.NewPublished(sleeps, reports)}
}

func (s *Server) service() dbusx.Service {
	return dbusx.Service{
		Name:      powerbus.Name,
		Path:      ServicePath,
		Interface: Interface,
		Published: []dbusx.PublishedProperty{s.sleeps},
	}
}

// Publish replaces the reports, oldest first, and announces them when
// they changed.
func (s *Server) Publish(reports []Report) { s.sleeps.Set(reports) }

// Client reads the reports.
type Client struct{ remote dbusx.Remote }

// NewClient reads the reports lys-power serves on conn.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

// Sleeps is the reports, oldest first.
func (c *Client) Sleeps(ctx context.Context) ([]Report, error) {
	return dbusx.Read(ctx, c.remote, sleeps)
}

// Follow has handle take the reports now and each new list, and failed
// told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func([]Report), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, sleeps, handle, failed)
}
