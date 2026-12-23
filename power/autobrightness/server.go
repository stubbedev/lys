package autobrightness

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const resumeTimeout = 10 * time.Second

var (
	address = dbusx.Address{Name: ServiceName, Path: ServicePath, Interface: Interface}
	state   = dbusx.Property[State, string]{Name: Property, Encode: State.String, Decode: ParseState}
	room    = dbusx.Property[Room, string]{Name: RoomProperty, Encode: Room.String, Decode: ParseRoom}
)

type Server struct {
	resume func(context.Context) error
	state  *dbusx.Published[State, string]
	room   *dbusx.Published[Room, string]
}

func Serve(conn *dbus.Conn, initial State, resume func(context.Context) error) (*Server, func(), error) {
	if _, err := ParseState(initial.String()); err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	s := newServer(initial, resume)
	release, err := dbusx.Serve(conn, s.service())
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer(initial State, resume func(context.Context) error) *Server {
	return &Server{resume: resume, state: dbusx.NewPublished(state, initial), room: dbusx.NewPublished(room, RoomUnknown)}
}

func (s *Server) service() dbusx.Service {
	return dbusx.Service{
		Name:      ServiceName,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{s},
		Published: []dbusx.PublishedProperty{s.state, s.room},
	}
}

func (s *Server) Publish(state State) error {
	if _, err := ParseState(state.String()); err != nil {
		return fmt.Errorf("publish %s: %w", Property, err)
	}
	s.state.Set(state)
	return nil
}

type methods struct{ s *Server }

func (m methods) Resume() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), resumeTimeout)
	defer cancel()
	return dbusx.Refuse(m.s.resume(ctx))
}
