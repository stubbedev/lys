package retained

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type Revoker interface {
	RevokeAll(ctx context.Context) error
	Revoke(ctx context.Context, id string) error
}

const revokeTimeout = 10 * time.Second

type Server struct {
	changes *dbusx.PropertyChanges
	revoker Revoker

	mu   sync.Mutex
	list []wire
}

func Serve(conn *dbus.Conn, revoker Revoker) (*Server, func(), error) {
	s := newServer(conn, revoker)
	release, err := dbusx.Serve(conn, s.service())
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer(conn *dbus.Conn, revoker Revoker) *Server {
	return &Server{changes: dbusx.OrderPropertyChanges(conn), revoker: revoker, list: []wire{}}
}

func (s *Server) service() dbusx.Service {
	return dbusx.Service{
		Name:       ServiceName,
		Path:       ServicePath,
		Interface:  Interface,
		Methods:    methods{s},
		Properties: dbusx.Getters{Property: func() any { return s.snapshot() }},
	}
}

func (s *Server) snapshot() []wire {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list
}

func (s *Server) Publish(list []Authorization) error {
	next, err := toWire(list)
	if err != nil {
		return fmt.Errorf("publish %s: %w", Property, err)
	}
	if err := s.changes.Announce(ServicePath, Interface, func() map[string]any {
		s.mu.Lock()
		defer s.mu.Unlock()
		if slices.Equal(s.list, next) {
			return nil
		}
		s.list = next
		return map[string]any{Property: next}
	}); err != nil {
		return fmt.Errorf("announce %s change: %w", Property, err)
	}
	return nil
}

type methods struct{ s *Server }

func (m methods) RevokeAll() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), revokeTimeout)
	defer cancel()
	if err := m.s.revoker.RevokeAll(ctx); err != nil {
		return dbusx.Failed(err.Error())
	}
	return nil
}

func (m methods) Revoke(id string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), revokeTimeout)
	defer cancel()
	if err := m.s.revoker.Revoke(ctx, id); err != nil {
		return dbusx.Failed(err.Error())
	}
	return nil
}
