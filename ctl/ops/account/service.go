package account

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type keeper interface {
	Changes(ctx context.Context) (<-chan struct{}, func() error, error)
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
	Status(ctx context.Context) ([]accountsapi.Status, error)
	Discover(ctx context.Context, address string) (accountsapi.Found, error)
	Save(ctx context.Context, a accountsapi.Account, password []byte) error
	Remove(ctx context.Context, id accountsapi.ID) error
	SetPassword(ctx context.Context, id accountsapi.ID, own accountsapi.Service, password []byte) error
	SignIn(ctx context.Context, id accountsapi.ID) (page string, err error)
	Sync(ctx context.Context, id accountsapi.ID) error
	OAuthClients(ctx context.Context) ([]accountsapi.OAuthClient, error)
	SetOAuthClient(ctx context.Context, provider, id, secret string) error
}

func onAccounts1(c *dial.Connections) op.Service[keeper] {
	return dial.Session(c, dial.Identity{Name: locale.Key("account-service"), Provider: accountsapi.Program},
		func(conn *dbus.Conn) keeper { return accountsapi.NewClient(conn) })
}

// follow is the accounts, now and whenever they are others, until ctx ends.
func follow(ctx context.Context, k keeper) iter.Seq2[[]Account, error] {
	return distinct.Read(ctx, k.Changes, func(ctx context.Context) ([]Account, error) { return accounts(ctx, k) })
}
