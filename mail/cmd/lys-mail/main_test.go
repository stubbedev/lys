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
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestParseDefaultsToTheXDGDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, filepath.Join(home, "config"))
	t.Setenv(xdg.DataHomeEnv, filepath.Join(home, "data"))
	t.Setenv(xdg.CacheHomeEnv, filepath.Join(home, "cache"))
	o, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.config != filepath.Join(home, "config", mailapi.Program, "accounts.yaml") || o.store != filepath.Join(home, "data", mailapi.Program, "mail.db") || o.cache != filepath.Join(home, "cache", mailapi.Program, "messages") || o.parser != "" {
		t.Fatalf("defaults %+v", o)
	}
	o, err = parse([]string{"-config", "/a.yaml", "-store", "/m.db", "-cache", "/c", "-body-parser", "/x/lys-mail-body"}, io.Discard)
	if err != nil || o != (options{config: "/a.yaml", store: "/m.db", cache: "/c", parser: "/x/lys-mail-body"}) {
		t.Fatalf("flags %+v %v", o, err)
	}
	if _, err := parse([]string{"extra"}, io.Discard); err == nil || !strings.Contains(err.Error(), `"extra"`) {
		t.Fatalf("an extra argument: %v", err)
	}
	if _, err := parse([]string{"-bogus"}, io.Discard); err == nil {
		t.Fatal("an unknown flag was parsed")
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
	if _, err := account.Password(ctx, keyring, "work", account.SMTP); !errors.Is(err, client.ErrNoPassword) {
		t.Fatalf("a password never stored: %v", err)
	}
	if _, err := account.Password(ctx, keyring, "home", account.IMAP); !errors.Is(err, client.ErrNoPassword) {
		t.Fatalf("another account's password: %v", err)
	}
}
