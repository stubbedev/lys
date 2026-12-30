package accountsapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// ReportMethod is the one method that is told without waiting for an answer.
const ReportMethod = "Report"

// Client asks lys-accounts, which the first call starts.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

func NewClient(conn *dbus.Conn) Client {
	return Client{conn: conn, remote: dbusx.NewRemote(conn, ServiceAddress)}
}

func ask[T any](ctx context.Context, c Client, what, method string, args ...any) (T, error) {
	out, err := dbusx.Ask[T](ctx, c.remote, method, args...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

func (c Client) tell(ctx context.Context, what, method string, args ...any) error {
	if err := c.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// Accounts lists the accounts, none while there is no accounts file.
func (c Client) Accounts(ctx context.Context) ([]Account, error) {
	all, err := c.accountsOfFile(ctx)
	if errors.Is(err, ErrNoFile) {
		return nil, nil
	}
	return all, err
}

// accountsOfFile is Accounts that fails with ErrNoFile where there is no file
// that says so.
func (c Client) accountsOfFile(ctx context.Context) ([]Account, error) {
	return ask[[]Account](ctx, c, "list the accounts", "Accounts")
}

// Status is how each service in use of each account does.
func (c Client) Status(ctx context.Context) ([]Status, error) {
	return ask[[]Status](ctx, c, "read how the accounts do", "Status")
}

// Discover finds the servers of an address without its password.
func (c Client) Discover(ctx context.Context, address string) (Found, error) {
	return ask[Found](ctx, c, "find the servers of "+address, "Discover", address)
}

// Save adds a, or replaces the account of its id. An empty password leaves
// the stored one as it is.
func (c Client) Save(ctx context.Context, a Account, password []byte) error {
	return c.tell(ctx, "save account "+string(a.ID), "Save", a, password)
}

// Remove forgets the account with its passwords and its sign-in.
func (c Client) Remove(ctx context.Context, id ID) error {
	return c.tell(ctx, "remove account "+string(id), "Remove", id)
}

// SetPassword stores the account's password, or, with a service, the one
// that service has of its own.
func (c Client) SetPassword(ctx context.Context, id ID, own Service, password []byte) error {
	return c.tell(ctx, "store the password of account "+string(id), "SetPassword", id, own, password)
}

// Password is what the account logs in to the server of p with. It waits for
// the user to unlock the keyring.
func (c Client) Password(ctx context.Context, id ID, p Protocol) ([]byte, error) {
	return ask[[]byte](ctx, c, fmt.Sprintf("read the %s password of account %s", p, id), "Password", id, p)
}

// SignIn begins to sign the account in and answers with the page to open.
func (c Client) SignIn(ctx context.Context, id ID) (string, error) {
	return ask[string](ctx, c, "sign in account "+string(id), "SignIn", id)
}

// Sync has every service of the account look at its server now. Status says how
// that goes.
func (c Client) Sync(ctx context.Context, id ID) error {
	return c.tell(ctx, "sync account "+string(id), "Sync", id)
}

// Token is a token that s may use now.
func (c Client) Token(ctx context.Context, id ID, s Service) (Token, error) {
	return ask[Token](ctx, c, fmt.Sprintf("get a %s token of account %s", s, id), "Token", id, s)
}

// RefreshToken is Token once a server refused one before its time.
func (c Client) RefreshToken(ctx context.Context, id ID, s Service, refused string) (Token, error) {
	return ask[Token](ctx, c, fmt.Sprintf("refresh the %s token of account %s", s, id), "RefreshToken", id, s, refused)
}

func (c Client) OAuthClients(ctx context.Context) ([]OAuthClient, error) {
	return ask[[]OAuthClient](ctx, c, "list the OAuth clients", "OAuthClients")
}

// SetOAuthClient sets the client the accounts of a provider sign in through.
func (c Client) SetOAuthClient(ctx context.Context, provider, id, secret string) error {
	return c.tell(ctx, "set the OAuth client of "+provider, "SetOAuthClient", provider, id, secret)
}

// Report says how a service does. It is for the program that runs the
// service, waits for no answer, and holds until that program leaves the bus.
func (c Client) Report(ctx context.Context, s Status) error {
	if err := c.remote.Tell(ctx, ReportMethod, s); err != nil {
		return fmt.Errorf("report account %s: %w", s.Account, err)
	}
	return nil
}

// Changes ticks whenever the accounts change or do otherwise than before, until
// ctx ends or stop is called.
func (c Client) Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error) {
	return dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), "the accounts", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(AccountsChanged, ServiceAddress.Path, func(struct{}, dbus.Sequence) error { tick(); return nil }),
			dbusx.On(StatusChanged, ServiceAddress.Path, func(StatusEvent, dbus.Sequence) error { tick(); return nil }),
			dbusx.OnOwnerChange(ServiceAddress.Name, func(_, owner string, _ dbus.Sequence) error {
				if owner != "" {
					tick()
				}
				return nil
			}),
		}
	})
}

// Follower is what Follow tells of. Credentials and Sync may run beside
// Accounts.
type Follower struct {
	// Accounts takes every account, at the start, after each change and when
	// lys-accounts was started again.
	Accounts func([]Account)
	// Credentials is told of an account that signed in or got a new password.
	Credentials func(ID)
	// Sync is told of an account that is to be synced now.
	Sync func(ID)
	// Failed is told why the accounts could not be read; the last ones stand.
	// A file that is not there is such a failure: only one that is read says
	// that an account was removed.
	Failed func(error)
}

// Follow keeps f told until ctx ends or the bus is gone.
func (c Client) Follow(ctx context.Context, f Follower) error {
	ticks, stop, err := dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), "the accounts", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(AccountsChanged, ServiceAddress.Path, func(struct{}, dbus.Sequence) error { tick(); return nil }),
			dbusx.On(CredentialsChanged, ServiceAddress.Path, func(e CredentialsEvent, _ dbus.Sequence) error { f.Credentials(e.Account); return nil }),
			dbusx.On(SyncAsked, ServiceAddress.Path, func(e SyncEvent, _ dbus.Sequence) error { f.Sync(e.Account); return nil }),
			dbusx.OnOwnerChange(ServiceAddress.Name, func(_, owner string, _ dbus.Sequence) error {
				if owner != "" {
					tick()
				}
				return nil
			}),
		}
	})
	if err != nil {
		return fmt.Errorf("follow the accounts: %w", err)
	}
	for {
		all, err := c.accountsOfFile(ctx)
		switch {
		case ctx.Err() != nil:
		case err != nil:
			f.Failed(err)
		default:
			f.Accounts(all)
		}
		if _, ok := <-ticks; ok {
			continue
		}
		if err := stop(); err != nil && ctx.Err() == nil {
			return fmt.Errorf("follow the accounts: %w", err)
		}
		return nil
	}
}
