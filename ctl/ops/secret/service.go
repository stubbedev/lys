package secret

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretbus"
)

type keyring interface {
	Collections(context.Context) ([]Collection, error)
	Items(ctx context.Context, query string) ([]Item, error)
	Unlock(ctx context.Context, collection string) error
	Read(ctx context.Context, path string) (string, error)
	Store(ctx context.Context, as Stored, value string) error
	Remove(ctx context.Context, path string) error
}

func onKeyring(c *dial.Connections) op.Service[keyring] {
	return dial.Session(c, dial.Identity{Name: locale.Key("secret-service"), Provider: secretbus.Program},
		func(conn *dbus.Conn) keyring { return service{conn} })
}

type service struct{ conn *dbus.Conn }

func (s service) session(ctx context.Context, do func(*client.Client) error) error {
	c, err := client.OpenEncrypted(ctx, s.conn)
	if err != nil {
		return err
	}
	defer c.Close()
	err = do(c)
	if errors.Is(err, client.ErrDismissed) {
		return op.Kinded(op.Refused, err)
	}
	return err
}

func (s service) Collections(ctx context.Context) (collections []Collection, err error) {
	err = s.session(ctx, func(c *client.Client) error {
		held, err := c.Collections(ctx)
		if err != nil {
			return err
		}
		collections = make([]Collection, len(held))
		for i, h := range held {
			collections[i] = Collection{Path: string(h.Path), Label: h.Label, Locked: h.Locked, Items: h.Items}
		}
		return nil
	})
	return collections, err
}

func (s service) Items(ctx context.Context, query string) (items []Item, err error) {
	err = s.session(ctx, func(c *client.Client) error {
		browsed, err := c.Browse(ctx)
		if err != nil {
			return err
		}
		for _, contents := range browsed {
			for _, held := range contents.Items {
				if held.Match(query) {
					items = append(items, itemIn(contents.Collection, held))
				}
			}
		}
		return nil
	})
	return items, err
}

func itemIn(collection client.Collection, held client.Item) Item {
	return Item{
		Path: string(held.Path), Collection: string(collection.Path), Label: held.Label,
		Attributes: held.Attributes, Locked: held.Locked,
		Created: moment(held.Created), Modified: moment(held.Modified),
	}
}

func moment(seconds uint64) time.Time {
	if seconds == 0 || seconds > math.MaxInt64 {
		return time.Time{}
	}
	return time.Unix(int64(seconds), 0).UTC()
}

func (s service) Unlock(ctx context.Context, collection string) error {
	return s.on(ctx, collection, func(c *client.Client, path dbus.ObjectPath) error {
		return c.Unlock(ctx, []dbus.ObjectPath{path})
	})
}

func (s service) Read(ctx context.Context, path string) (value string, err error) {
	err = s.on(ctx, path, func(c *client.Client, item dbus.ObjectPath) error {
		secret, err := c.Secret(ctx, item)
		defer clear(secret)
		value = string(secret)
		return err
	})
	return value, err
}

func (s service) Store(ctx context.Context, as Stored, value string) error {
	return s.session(ctx, func(c *client.Client) error { return c.Store(ctx, as.Label, as.Attributes, []byte(value)) })
}

func (s service) Remove(ctx context.Context, path string) error {
	return s.on(ctx, path, func(c *client.Client, item dbus.ObjectPath) error { return c.DeleteItem(ctx, item) })
}

func (s service) on(ctx context.Context, path string, do func(*client.Client, dbus.ObjectPath) error) error {
	object := dbus.ObjectPath(path)
	if !object.IsValid() {
		return locale.Fail("secret-error-not-path", locale.Str("name", strconv.Quote(path)))
	}
	return s.session(ctx, func(c *client.Client) error { return do(c, object) })
}
