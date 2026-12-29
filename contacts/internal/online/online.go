// Package online is the user's accounts as the contacts know them: the server
// that the address books of each are on.
package online

import (
	"cmp"
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davsync"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/msgraph"
)

// Accounts finds the address books of accounts.
type Accounts struct {
	Login davlogin.Login
	NewID func() string
	// Graph is msgraph.Root, or a server that stands in for it.
	Graph *url.URL
	Now   func() time.Time
}

// Of are those of all that have address books lys can read.
func (f Accounts) Of(all []accountsapi.Account) []service.Account {
	var out []service.Account
	for _, a := range all {
		switch {
		case !a.Uses(accountsapi.ServiceContacts):
		case a.Provider == provider.Microsoft:
			out = append(out, service.Account{ID: string(a.ID), Server: newMicrosoft(f.Graph, cmp.Or(a.Name, a.Identity.Address), f.graph(a))})
		case a.CardDAV.URL != "":
			out = append(out, service.Account{ID: string(a.ID), Server: server{davsync.NewHome(dav.AddressBooks, f.Login.AddressBooks(a), f.NewID)}})
		}
	}
	return out
}

// graph is the contacts of a at Microsoft, which has no CardDAV. They have no
// times, so the zone that they are read in is any.
func (f Accounts) graph(a accountsapi.Account) func() (*msgraph.Client, error) {
	return sync.OnceValues(func() (*msgraph.Client, error) {
		client, err := f.Login.Service(a, accountsapi.ServiceContacts, f.Graph)
		if err != nil {
			return nil, err
		}
		return msgraph.New(msgraph.Config{HTTP: client, Root: f.Graph, Reader: time.UTC, Now: f.Now})
	})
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

// Groups implements service.Server.
func (s server) Groups() bool { return true }
