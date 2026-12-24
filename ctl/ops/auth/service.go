package auth

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/polkit/retained"
)

type agent interface {
	Retained(context.Context) ([]Authorization, error)
	RevokeAll(context.Context) error
	Revoke(ctx context.Context, id string) error
}

func onPolkit1(c *dial.Connections) op.Service[agent] {
	return dial.Session(c, dial.Identity{Name: locale.Key("auth-service"), Provider: retained.Program},
		func(conn *dbus.Conn) agent { return service{retained.NewClient(conn)} })
}

type service struct{ *retained.Client }

func (s service) Retained(ctx context.Context) ([]Authorization, error) {
	held, err := s.Authorizations(ctx)
	if err != nil {
		return nil, err
	}
	authorizations := make([]Authorization, len(held))
	for i, a := range held {
		authorizations[i] = Authorization{ID: a.ID, Action: a.ActionID, Obtained: a.Obtained, Expires: a.Expires}
	}
	return authorizations, nil
}
