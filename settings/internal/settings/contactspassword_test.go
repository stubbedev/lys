package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"
	"github.com/stubbedev/lys/shell/service/contacts"

	"github.com/stubbedev/lys/settings/internal/locale"
)

const (
	carddavTestURL  = "https://dav.example.org/ada/"
	carddavTestYAML = "launcher:\n  search:\n    contacts:\n      carddav-url: " + carddavTestURL + "\n      carddav-username: ada\n"
)

// carddavPasswordKit is a kit whose keyring is lys-secrets' Secret
// Service on a private bus, and that bus.
func carddavPasswordKit(t *testing.T) (*kit, *loop, *dbus.Conn) {
	t.Helper()
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "login-pw")
	k := testKit(t, carddavTestYAML)
	k.keyring = func(ctx context.Context) (*client.Client, func(), error) {
		conn, err := dbus.Connect(bus.Address)
		if err != nil {
			return nil, nil, err
		}
		c, err := client.OpenEncrypted(ctx, conn)
		if err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
		return c, func() { c.Close(); _ = conn.Close() }, nil
	}
	l := &loop{t: t, queue: make(chan func(), 64)}
	k.invoke = func(fn func()) { l.queue <- fn }
	return k, l, bus.Conn(t)
}

// The password typed is kept in the Secret Service under the address
// book and user name in force, where lys-shell reads it, and the entry
// is emptied.
func TestTheCardDAVPasswordIsKeptInTheSecretService(t *testing.T) {
	k, l, conn := carddavPasswordKit(t)
	c := newCarddavPassword(k)
	c.password.SetText("hunter2")
	c.button.OnClick()
	done := locale.T().Get(carddavPasswordKey + "-done")
	l.until("the password kept", func() bool { return c.outcome.Text() == done })
	got, err := client.Password(context.Background(), client.NewKeychain(conn), contacts.Attributes(carddavTestURL, "ada"))
	if err != nil || string(got) != "hunter2" {
		t.Fatalf("the kept password: %q %v", got, err)
	}
	if c.password.Text() != "" {
		t.Fatalf("the entry still holds %q", c.password.Text())
	}
	if _, err := client.Password(context.Background(), client.NewKeychain(conn), contacts.Attributes(carddavTestURL, "grace")); !errors.Is(err, client.ErrNoPassword) {
		t.Fatalf("another user name's password: %v", err)
	}
}

// An empty password keeps nothing and says so; a keyring that cannot be
// opened says the password was not kept.
func TestTheCardDAVPasswordIsRefusedWhenEmptyOrUnkept(t *testing.T) {
	k, l, conn := carddavPasswordKit(t)
	c := newCarddavPassword(k)
	c.button.OnClick()
	if want := locale.T().Get(carddavPasswordKey + "-empty"); c.outcome.Text() != want {
		t.Fatalf("an empty password: %q, want %q", c.outcome.Text(), want)
	}
	if _, err := client.Password(context.Background(), client.NewKeychain(conn), contacts.Attributes(carddavTestURL, "ada")); !errors.Is(err, client.ErrNoPassword) {
		t.Fatalf("an empty password was kept: %v", err)
	}
	k.keyring = func(context.Context) (*client.Client, func(), error) {
		return nil, nil, errors.New("no Secret Service")
	}
	c.password.SetText("hunter2")
	c.button.OnClick()
	failed := locale.T().Get(carddavPasswordKey + "-failed")
	l.until("the failure", func() bool { return c.outcome.Text() == failed })
	if c.password.Text() != "hunter2" {
		t.Fatal("a password that was not kept was cleared from the entry")
	}
}
