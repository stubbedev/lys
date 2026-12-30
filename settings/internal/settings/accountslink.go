package settings

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// accountsLink is a connection to the session bus, and lys-accounts on it, for a
// page of what the accounts have.
type accountsLink struct {
	accounts accountsapi.Client
	conn     *dbus.Conn
}

func dialSession() (*dbus.Conn, error) {
	conn, err := dbusx.DialSession(context.Background(), dbusx.AnswerTimeout)
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return conn, nil
}

func linkAccounts() (accountsLink, error) {
	conn, err := dialSession()
	if err != nil {
		return accountsLink{}, err
	}
	return accountsLink{accountsapi.NewClient(conn), conn}, nil
}

func (l accountsLink) Accounts(ctx context.Context) ([]accountsapi.Account, error) {
	return l.accounts.Accounts(ctx)
}

func (l accountsLink) Close() error { return l.conn.Close() }

// accountCalled is what the account of an id is called, "" for one there is not.
func accountCalled(accounts []accountsapi.Account, id string) string {
	at := slices.IndexFunc(accounts, func(a accountsapi.Account) bool { return string(a.ID) == id })
	if at < 0 {
		return ""
	}
	return cmp.Or(accounts[at].Name, accounts[at].Identity.Address)
}
