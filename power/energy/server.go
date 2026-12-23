package energy

import (
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/powerbus"
)

var (
	address = dbusx.Address{Name: powerbus.Name, Path: ServicePath, Interface: Interface}
	report  = dbusx.Property[Report, wireReport]{Name: Property, Encode: toWire, Decode: fromWire}
)

type Server struct {
	report *dbusx.Published[Report, wireReport]
}

func Export(conn *dbus.Conn, watch func()) (*Server, func(), error) {
	s := newServer()
	unexport, err := s.service(watch).Export(conn)
	if err != nil {
		return nil, nil, err
	}
	return s, unexport, nil
}

func newServer() *Server {
	return &Server{report: dbusx.NewPublished(report, Report{Source: SourceNone})}
}

func (s *Server) service(watch func()) dbusx.Service {
	return dbusx.Service{
		Name:      powerbus.Name,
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
