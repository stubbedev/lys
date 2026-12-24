package vault

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/vault"
)

type bitwarden interface {
	Status(context.Context) (Status, error)
	Items(ctx context.Context, query string) ([]Item, error)
	Value(ctx context.Context, id string, field Field, password string) (Value, error)
	Lock(context.Context) error
	Sync(context.Context) error
}

func onVault1(c *dial.Connections) op.Service[bitwarden] {
	return dial.Session(c, dial.Identity{Name: locale.Key("vault-service"), Provider: secretbus.Program},
		func(conn *dbus.Conn) bitwarden { return service{vault.NewClient(conn)} })
}

type service struct{ client *vault.Client }

func (s service) Status(ctx context.Context) (Status, error) {
	st, err := s.client.Status(ctx)
	if err != nil {
		return Status{}, explained(err)
	}
	status := Status{State: st.State.String(), Email: st.Email, Items: st.Items, Syncing: st.Syncing, LastSync: st.LastSync}
	if st.Err != nil {
		status.Error = st.Err.Error()
	}
	return status, nil
}

func (s service) Items(ctx context.Context, query string) ([]Item, error) {
	held, err := s.client.Items(ctx)
	if err != nil {
		return nil, explained(err)
	}
	items := make([]Item, 0, len(held))
	for _, h := range held {
		if !h.Match(query) {
			continue
		}
		items = append(items, itemOf(h))
	}
	return items, nil
}

func itemOf(h vault.Item) Item {
	fields := make([]string, len(h.Fields))
	for i, f := range h.Fields {
		fields[i] = f.String()
	}
	return Item{
		ID: h.ID, Type: h.Type.String(), Name: h.Name, Folder: h.Folder, Organization: h.Organization,
		Favorite: h.Favorite, Reprompt: h.Reprompt, Undecryptable: h.Undecryptable,
		Username: h.Username, URIs: h.URIs, CardBrand: h.CardBrand, Fields: fields,
	}
}

func (s service) Value(ctx context.Context, id string, field Field, password string) (Value, error) {
	of, err := vault.ParseField(string(field))
	if err != nil {
		return Value{}, err
	}
	v, err := s.client.Field(ctx, id, of, password)
	if err != nil {
		return Value{}, explained(err)
	}
	return Value{Item: id, Field: field, Value: v.Text, Expires: v.Expires}, nil
}

func (s service) Lock(ctx context.Context) error { return explained(s.client.Lock(ctx)) }

func (s service) Sync(ctx context.Context) error { return explained(s.client.Sync(ctx)) }

func explained(err error) error {
	switch {
	case errors.Is(err, vault.ErrRepromptRequired):
		return op.Kinded(op.Refused, locale.Wrap(err, "vault-error-reprompt"))
	case errors.Is(err, vault.ErrWrongPassword), errors.Is(err, vault.ErrAccessDenied):
		return op.Kinded(op.Refused, err)
	default:
		return err
	}
}
