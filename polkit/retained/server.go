package retained

import (
	"context"
	"fmt"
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
	revoker        Revoker
	authorizations *dbusx.Published[[]Authorization, []wire]
}

func Serve(conn *dbus.Conn, revoker Revoker) (*Server, func(), error) {
	s := newServer(revoker)
	release, err := dbusx.Serve(conn, s.service())
	if err != nil {
		return nil, nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return s, release, nil
}

func newServer(revoker Revoker) *Server {
	return &Server{revoker: revoker, authorizations: dbusx.NewPublished(authorizations, nil)}
}

func (s *Server) service() dbusx.Service {
	return dbusx.Service{
		Name:      ServiceName,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{s.revoker},
		Published: []dbusx.PublishedProperty{s.authorizations},
	}
}

func (s *Server) Publish(list []Authorization) { s.authorizations.Set(list) }

type methods struct{ revoker Revoker }

func (m methods) RevokeAll() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), revokeTimeout)
	defer cancel()
	return dbusx.Refuse(m.revoker.RevokeAll(ctx))
}

func (m methods) Revoke(id string) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), revokeTimeout)
	defer cancel()
	return dbusx.Refuse(m.revoker.Revoke(ctx, id))
}
