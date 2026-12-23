package energy

import (
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

var (
	address = dbusx.Address{Name: ServiceName, Path: ServicePath, Interface: Interface}
	report  = dbusx.Property[Report, wireReport]{Name: Property, Encode: toWire, Decode: fromWire}
)

type Server struct {
	report *dbusx.Published[Report, wireReport]
}

func Serve(conn *dbus.Conn, watch func()) (*Server, func(), error) {
	s := newServer()
	release, err := dbusx.Serve(conn, s.service(watch))
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer() *Server {
	return &Server{report: dbusx.NewPublished(report, Report{Source: SourceNone})}
}

func (s *Server) service(watch func()) dbusx.Service {
	return dbusx.Service{
		Name:      ServiceName,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{watch},
		Published: []dbusx.PublishedProperty{s.report},
	}
}

func (s *Server) Publish(r Report) error {
	if _, err := ParseSource(r.Source.String()); err != nil {
		return fmt.Errorf("publish %s: %w", Property, err)
	}
	for _, p := range r.Panels {
		if _, err := ParseSelfRefresh(p.Mode.String()); err != nil {
			return fmt.Errorf("publish %s: panel %s: %w", Property, p.Device, err)
		}
	}
	s.report.Set(r)
	return nil
}

type methods struct{ watch func() }

func (m methods) Watch() *dbus.Error {
	m.watch()
	return nil
}
