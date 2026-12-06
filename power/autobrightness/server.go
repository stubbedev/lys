package autobrightness

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const resumeTimeout = 10 * time.Second

type Server struct {
	changes *dbusx.PropertyChanges
	resume  func(context.Context) error

	mu    sync.Mutex
	state State
	room  Room
}

func Serve(conn *dbus.Conn, initial State, resume func(context.Context) error) (*Server, func(), error) {
	if _, err := ParseState(initial.String()); err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	s := newServer(conn, initial, resume)
	release, err := dbusx.Serve(conn, s.service())
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer(conn *dbus.Conn, initial State, resume func(context.Context) error) *Server {
	return &Server{changes: dbusx.OrderPropertyChanges(conn), resume: resume, state: initial, room: RoomUnknown}
}

func (s *Server) service() dbusx.Service {
	return dbusx.Service{
		Name:      ServiceName,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{s},
		Properties: dbusx.Getters{
			Property:     func() any { return s.snapshot().String() },
			RoomProperty: func() any { return s.roomSnapshot().String() },
		},
	}
}

func (s *Server) snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Server) Publish(state State) error {
	if _, err := ParseState(state.String()); err != nil {
		return fmt.Errorf("publish %s: %w", Property, err)
	}
	if err := s.changes.Announce(ServicePath, Interface, func() map[string]any {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state == state {
			return nil
		}
		s.state = state
		return map[string]any{Property: state.String()}
	}); err != nil {
		return fmt.Errorf("announce %s change to %s: %w", Property, state, err)
	}
	return nil
}

type methods struct{ s *Server }

func (m methods) Resume() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), resumeTimeout)
	defer cancel()
	if err := m.s.resume(ctx); err != nil {
		return dbusx.Failed(err.Error())
	}
	return nil
}
