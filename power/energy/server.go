package energy

import (
	"fmt"
	"sync"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type Server struct {
	changes *dbusx.PropertyChanges

	mu     sync.Mutex
	report wireReport
}

func Serve(conn *dbus.Conn, watch func()) (*Server, func(), error) {
	s := newServer(conn)
	release, err := dbusx.Serve(conn, s.service(watch))
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer(conn *dbus.Conn) *Server {
	return &Server{changes: dbusx.OrderPropertyChanges(conn), report: toWire(Report{Source: SourceNone})}
}

func (s *Server) service(watch func()) dbusx.Service {
	return dbusx.Service{
		Name:       ServiceName,
		Path:       ServicePath,
		Interface:  Interface,
		Methods:    methods{watch},
		Properties: dbusx.Getters{Property: func() any { return s.snapshot() }},
	}
}

func (s *Server) snapshot() wireReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report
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
	wire := toWire(r)
	if err := s.changes.Announce(ServicePath, Interface, func() map[string]any {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.report = wire
		return map[string]any{Property: wire}
	}); err != nil {
		return fmt.Errorf("announce %s covering %s: %w", Property, r.Covered, err)
	}
	return nil
}

type methods struct{ watch func() }

func (m methods) Watch() *dbus.Error {
	m.watch()
	return nil
}
