package online

import (
	"context"
	"net/url"

	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
	"github.com/stubbedev/lys/lib/msgraph"
)

// folders is the folders of contacts of a Microsoft account, and the client that
// syncs them.
type folders struct {
	msgraph.Collections

	client *msgraph.Client
}

// Rename implements restsync.Shelf.
func (f folders) Rename(ctx context.Context, id, name string) error {
	if id == "" {
		return dbusx.ErrRefused.Errorf("the contacts that are in no folder of a Microsoft account are called as the account is")
	}
	return f.Collections.Rename(ctx, id, name)
}

// microsoft is the address books of a Microsoft account. It implements
// service.Server.
type microsoft struct {
	restsync.Home[folders]

	// name is what the contacts that are in no folder are called.
	name string
}

func newMicrosoft(root *url.URL, name string, client func() (*msgraph.Client, error)) microsoft {
	return microsoft{restsync.NewHome(root.JoinPath("me", "contactFolders"), func() (folders, error) {
		c, err := client()
		if err != nil {
			return folders{}, err
		}
		return folders{c.ContactFolders(), c}, nil
	}), name}
}

// Collections implements service.Server.
func (m microsoft) Collections(ctx context.Context) ([]service.Collection, error) {
	f, err := m.Shelf()
	if err != nil {
		return nil, err
	}
	all, err := f.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []service.Collection{{Place: m.Place(""), Name: m.name}}
	for _, c := range all {
		out = append(out, service.Collection{Place: m.Place(c.ID), Name: c.Name})
	}
	return out, nil
}

// Remote implements service.Server.
func (m microsoft) Remote(place string) itemsync.Remote {
	return m.Home.Remote(place, func(_ context.Context, f folders, id string) (itemsync.Remote, error) {
		return f.client.ContactFolder(msgraph.Collection{ID: id}), nil
	})
}

// Groups implements service.Server. Microsoft has categories, which a contact
// says itself.
func (m microsoft) Groups() bool { return false }
