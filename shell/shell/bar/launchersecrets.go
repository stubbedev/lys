package bar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/vault"

	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// busNameRunning reports whether name has an owner on conn, asking
// nothing of it: a source the panel reads as it opens never starts a
// service the bus could activate.
func busNameRunning(ctx context.Context, conn *dbus.Conn, name string) (bool, error) {
	var running bool
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, name).Store(&running); err != nil {
		return false, fmt.Errorf("is %s running: %w", name, err)
	}
	return running, nil
}

// launcherSecrets copies the launcher's secrets through the vault host,
// on the UI loop that owns the clipboard: marked, and cleared after the
// vault's clipboard-clear, as the vault's own copies are.
type launcherSecrets struct {
	host   *bitwardenHost
	invoke func(func())
}

// CopySecret implements search.SecretClipboard.
func (s launcherSecrets) CopySecret(ctx context.Context, text string, expires time.Duration) (time.Duration, error) {
	type copied struct {
		ttl time.Duration
		err error
	}
	done := make(chan copied, 1)
	s.invoke(func() {
		ttl, err := s.host.copyText(text, true, expires)
		done <- copied{ttl, err}
	})
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case c := <-done:
		return c.ttl, c.err
	}
}

// launcherVault is lys-secrets' vault for the launcher's vault sources:
// a vault not running lists nothing and is not started.
type launcherVault struct {
	host *bitwardenHost
	conn *dbus.Conn
}

// Items implements search.Vault.
func (v launcherVault) Items(ctx context.Context) ([]vault.Item, error) {
	running, err := busNameRunning(ctx, v.conn, vault.ServiceName)
	if err != nil || !running {
		return nil, err
	}
	c, err := v.host.client()
	if err != nil {
		return nil, err
	}
	return c.Items(ctx)
}

// Field implements search.Vault.
func (v launcherVault) Field(ctx context.Context, id string, f vault.Field, password string) (vault.Value, error) {
	c, err := v.host.client()
	if err != nil {
		return vault.Value{}, err
	}
	return c.Field(ctx, id, f, password)
}

// CreateTextSend implements search.Vault.
func (v launcherVault) CreateTextSend(ctx context.Context, s vault.NewTextSend) (vault.CreatedSend, error) {
	c, err := v.host.client()
	if err != nil {
		return vault.CreatedSend{}, err
	}
	return c.CreateTextSend(ctx, s)
}

// CreateFileSend implements search.FileVault.
func (v launcherVault) CreateFileSend(ctx context.Context, s vault.NewFileSend) (vault.CreatedSend, error) {
	c, err := v.host.client()
	if err != nil {
		return vault.CreatedSend{}, err
	}
	return c.CreateFileSend(ctx, s)
}

// launcherPresets are the generator's presets as the launcher offers
// them, drawing from the host's randomness.
func launcherPresets(host *bitwardenHost) func() []search.PasswordPreset {
	return func() []search.PasswordPreset {
		presets := bwPresets(host.config())
		out := make([]search.PasswordPreset, len(presets))
		for i, p := range presets {
			out[i] = search.PasswordPreset{Name: p.name, Caption: p.caption, Icon: p.icon, Generate: func() (string, error) { return p.rules.Generate(host.random) }}
		}
		return out
	}
}

// The attributes a keyring login names its account and its service by,
// the first one an item has winning.
var (
	keyringAccountAttributes = []string{"username", "user"}
	keyringServiceAttributes = []string{"service", "server"}
)

// launcherKeyring is the Secret Service's login collection, over an
// encrypted session opened for each read: a provider not running lists
// nothing and is not started.
type launcherKeyring struct{ conn *dbus.Conn }

// session runs do in an encrypted session with the provider.
func (k launcherKeyring) session(ctx context.Context, do func(c *client.Client) error) error {
	c, err := client.OpenEncrypted(ctx, k.conn)
	if err != nil {
		return err
	}
	defer c.Close()
	return do(c)
}

// Items implements search.Keyring.
func (k launcherKeyring) Items(ctx context.Context) ([]search.KeyringItem, error) {
	running, err := busNameRunning(ctx, k.conn, secretbus.BusName)
	if err != nil || !running {
		return nil, err
	}
	var out []search.KeyringItem
	err = k.session(ctx, func(c *client.Client) error {
		paths, err := c.Search(ctx, client.LoginCollection)
		if err != nil {
			return err
		}
		items, err := c.Describe(ctx, paths)
		if err != nil {
			return err
		}
		out = make([]search.KeyringItem, len(items))
		for i, it := range items {
			out[i] = search.KeyringItem{ID: string(it.Path), Label: it.Label, Account: firstAttribute(it.Attributes, keyringAccountAttributes), Service: firstAttribute(it.Attributes, keyringServiceAttributes)}
		}
		return nil
	})
	if isNoSuchObject(err) {
		return nil, nil
	}
	return out, err
}

// Secret implements search.Keyring.
func (k launcherKeyring) Secret(ctx context.Context, id string) ([]byte, error) {
	var secret []byte
	err := k.session(ctx, func(c *client.Client) error {
		var err error
		secret, err = c.Secret(ctx, dbus.ObjectPath(id))
		return err
	})
	if isNoSuchObject(err) {
		return nil, fmt.Errorf("%w: %w", search.ErrKeyringItemGone, err)
	}
	return secret, err
}

// isNoSuchObject reports an object the provider no longer serves: an
// item deleted, or the login collection never made, as lys-secrets'
// godbus and gnome-keyring's GDBus say it.
func isNoSuchObject(err error) bool {
	var derr dbus.Error
	return errors.As(err, &derr) && slices.Contains(goneObjectErrors, derr.Name)
}

var goneObjectErrors = []string{
	secretbus.ErrNoSuchObject, dbus.ErrMsgNoObject.Name, dbus.ErrMsgUnknownInterface.Name, "org.freedesktop.DBus.Error.UnknownObject",
}

// firstAttribute is the value of the first of names attrs holds.
func firstAttribute(attrs map[string]string, names []string) string {
	for _, name := range names {
		if v, ok := attrs[name]; ok {
			return v
		}
	}
	return ""
}
