// Package online is the user's accounts as the contacts know them: the server
// that the address books of each are on.
package online

import (
	"context"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davsync"
	"github.com/stubbedev/lys/lib/itemsync"
)

// Accounts finds the address books of accounts.
type Accounts struct {
	Login davlogin.Login
	NewID func() string
}

// Of are those of all that have address books lys can read.
func (f Accounts) Of(all []accountsapi.Account) []service.Account {
	var out []service.Account
	for _, a := range all {
		if a.Uses(accountsapi.ServiceContacts) && a.CardDAV.URL != "" {
			out = append(out, service.Account{ID: string(a.ID), Server: server{davsync.NewHome(dav.AddressBooks, f.Login.AddressBooks(a), f.NewID)}})
		}
	}
	return out
}

// server is the address books of an account on a CardDAV server. It implements
// service.Server.
type server struct{ home *davsync.Home }

// Collections implements service.Server.
func (s server) Collections(ctx context.Context) ([]service.Collection, error) {
	cols, err := s.home.Collections(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]service.Collection, len(cols))
	for i, c := range cols {
		out[i] = service.Collection{Place: c.URL.String(), Name: c.Name, ReadOnly: c.ReadOnly}
	}
	return out, nil
}

// Remote implements service.Server.
func (s server) Remote(place string) itemsync.Remote { return s.home.Remote(place) }

// Rename implements service.Server.
func (s server) Rename(ctx context.Context, place, name string) error {
	return s.home.Restyle(ctx, place, dav.Look{Name: &name})
}
