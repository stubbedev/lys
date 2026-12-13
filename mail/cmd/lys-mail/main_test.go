package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/store"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestParseDefaultsToTheXDGDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	o, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.config != filepath.Join(home, "config", "lys-mail", "accounts.yaml") || o.store != filepath.Join(home, "data", "lys-mail", "mail.db") || o.parser != "" {
		t.Fatalf("defaults %+v", o)
	}
	o, err = parse([]string{"-config", "/a.yaml", "-store", "/m.db", "-body-parser", "/x/lys-mail-body"}, io.Discard)
	if err != nil || o != (options{config: "/a.yaml", store: "/m.db", parser: "/x/lys-mail-body"}) {
		t.Fatalf("flags %+v %v", o, err)
	}
	if _, err := parse([]string{"extra"}, io.Discard); err == nil || !strings.Contains(err.Error(), `"extra"`) {
		t.Fatalf("an extra argument: %v", err)
	}
	if _, err := parse([]string{"-bogus"}, io.Discard); err == nil {
		t.Fatal("an unknown flag was parsed")
	}
}

func TestAccountsGoneFromTheConfigAreDropped(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, name := range []string{"work", "old"} {
		if _, err := st.EnsureAccount(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := dropRemoved(ctx, st, account.Config{Accounts: []account.Account{{ID: "work"}}}); err != nil {
		t.Fatal(err)
	}
	accounts, err := st.Accounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Name != "work" {
		t.Fatalf("accounts after dropping %+v", accounts)
	}
}

func TestThePasswordComesFromTheSecretService(t *testing.T) {
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "login")
	conn := bus.Conn(t)
	ctx := context.Background()
	c, err := client.Open(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.StoreLogin(ctx, "lys-mail work", account.Attributes("work", account.IMAP), []byte("hunter2")); err != nil {
		t.Fatal(err)
	}
	keyring := client.NewKeychain(conn)
	got, err := account.Password(ctx, keyring, "work", account.IMAP)
	if err != nil || string(got) != "hunter2" {
		t.Fatalf("the stored password: %q %v", got, err)
	}
	if _, err := account.Password(ctx, keyring, "work", account.SMTP); !errors.Is(err, account.ErrNoPassword) {
		t.Fatalf("a password never stored: %v", err)
	}
	if _, err := account.Password(ctx, keyring, "home", account.IMAP); !errors.Is(err, account.ErrNoPassword) {
		t.Fatalf("another account's password: %v", err)
	}
}
