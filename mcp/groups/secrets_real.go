package groups

import (
	"context"
	"errors"
	"fmt"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/vault"
)

type RealSecrets struct {
	conn  *dbus.Conn
	vault *vault.Client
}

func NewRealSecrets(conn *dbus.Conn) *RealSecrets {
	r := &RealSecrets{conn: conn}
	if conn != nil {
		r.vault = vault.NewClient(conn)
	}
	return r
}

func (r *RealSecrets) keyring(ctx context.Context, fn func(*client.Client) error) error {
	if r.conn == nil {
		return errors.New("secrets: no session bus")
	}
	c, err := client.OpenEncrypted(ctx, r.conn)
	if err != nil {
		return err
	}
	defer c.Close()
	return fn(c)
}

func (r *RealSecrets) Collections(ctx context.Context) ([]SecretCollection, error) {
	var out []SecretCollection
	err := r.keyring(ctx, func(c *client.Client) error {
		collections, err := c.Collections(ctx)
		if err != nil {
			return err
		}
		out = make([]SecretCollection, len(collections))
		for i, coll := range collections {
			out[i] = SecretCollection{Path: string(coll.Path), Label: coll.Label, Locked: coll.Locked, Items: coll.Items}
		}
		return nil
	})
	return out, err
}

func (r *RealSecrets) Items(ctx context.Context) ([]SecretItem, error) {
	var out []SecretItem
	err := r.keyring(ctx, func(c *client.Client) error {
		collections, err := c.Collections(ctx)
		if err != nil {
			return err
		}
		for _, coll := range collections {
			paths, err := c.Search(ctx, coll.Path)
			if err != nil {
				return err
			}
			items, err := c.Describe(ctx, paths)
			if err != nil {
				return err
			}
			for _, it := range items {
				out = append(out, SecretItem{
					Path: string(it.Path), Collection: string(coll.Path), Label: it.Label,
					Attributes: it.Attributes, Locked: it.Locked, Created: it.Created, Modified: it.Modified,
				})
			}
		}
		return nil
	})
	return out, err
}

func (r *RealSecrets) Read(ctx context.Context, item string) (string, error) {
	if item == "" {
		return "", fmt.Errorf("secrets: no item path")
	}
	var value []byte
	err := r.keyring(ctx, func(c *client.Client) error {
		v, err := c.Secret(ctx, dbus.ObjectPath(item))
		if err != nil {
			return err
		}
		value = v
		return nil
	})
	defer clear(value)
	if err != nil {
		return "", err
	}
	return string(value), nil
}

func (r *RealSecrets) Store(ctx context.Context, label string, attrs map[string]string, value string) error {
	return r.keyring(ctx, func(c *client.Client) error {
		return c.Store(ctx, label, attrs, []byte(value))
	})
}

func (r *RealSecrets) Delete(ctx context.Context, item string) error {
	if item == "" {
		return fmt.Errorf("secrets: no item path")
	}
	return r.keyring(ctx, func(c *client.Client) error {
		return c.DeleteItem(ctx, dbus.ObjectPath(item))
	})
}

func (r *RealSecrets) vaultClient() (*vault.Client, error) {
	if r.vault == nil {
		return nil, errors.New("secrets: no vault")
	}
	return r.vault, nil
}

func (r *RealSecrets) Status(ctx context.Context) (vault.Status, error) {
	c, err := r.vaultClient()
	if err != nil {
		return vault.Status{}, err
	}
	return c.Status(ctx)
}

func (r *RealSecrets) VaultItems(ctx context.Context) ([]vault.Item, error) {
	c, err := r.vaultClient()
	if err != nil {
		return nil, err
	}
	return c.Items(ctx)
}

func (r *RealSecrets) Field(ctx context.Context, id string, field vault.Field, password string) (vault.Value, error) {
	c, err := r.vaultClient()
	if err != nil {
		return vault.Value{}, err
	}
	return c.Field(ctx, id, field, password)
}

func (r *RealSecrets) Lock(ctx context.Context) error {
	c, err := r.vaultClient()
	if err != nil {
		return err
	}
	return c.Lock(ctx)
}

func (r *RealSecrets) Sync(ctx context.Context) error {
	c, err := r.vaultClient()
	if err != nil {
		return err
	}
	return c.Sync(ctx)
}
