package main

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/mailapi"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestParseDefaultsToTheXDGDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv(xdg.DataHomeEnv, filepath.Join(home, "data"))
	t.Setenv(xdg.CacheHomeEnv, filepath.Join(home, "cache"))
	o, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.store != filepath.Join(home, "data", mailapi.Program, "mail.db") || o.cache != filepath.Join(home, "cache", mailapi.Program, "messages") || o.parser != "" {
		t.Fatalf("defaults %+v", o)
	}
	o, err = parse([]string{"-store", "/m.db", "-cache", "/c", "-body-parser", "/x/lys-mail-body"}, io.Discard)
	if err != nil || o != (options{store: "/m.db", cache: "/c", parser: "/x/lys-mail-body"}) {
		t.Fatalf("flags %+v %v", o, err)
	}
	if _, err := parse([]string{"extra"}, io.Discard); err == nil || !strings.Contains(err.Error(), `"extra"`) {
		t.Fatalf("an extra argument: %v", err)
	}
	if _, err := parse([]string{"-bogus"}, io.Discard); err == nil {
		t.Fatal("an unknown flag was parsed")
	}
}

func TestASecondServiceStaysOffOnlyWhileTheFirstServes(t *testing.T) {
	bus := dbustest.Start(t)
	ctx := context.Background()
	first, second := bus.Conn(t), bus.Conn(t)
	release := dbusxtest.Own(t, first, mailapi.ServiceAddress.Name)
	var logs strings.Builder
	logger := log.New(&logs, "", 0)
	if err := stayOff(ctx, second, logger); err != nil || !strings.Contains(logs.String(), "already served by "+first.Names()[0]) {
		t.Fatalf("beside a running service: %v, logged %q", err, logs.String())
	}
	logs.Reset()
	release()
	if err := stayOff(ctx, second, logger); !dbusx.Unowned(err) || logs.Len() != 0 {
		t.Fatalf("once the service let go of its name: %v, logged %q", err, logs.String())
	}
}

func TestTheServiceEndsQuietlyWhileItConnects(t *testing.T) {
	dbusxtest.EndsWhileItConnects(t, serving(t))
}

func TestTheServiceEndsWithTheSessionBus(t *testing.T) {
	dbusxtest.EndsWithTheBus(t, mailapi.ServiceAddress.Name, serving(t))
}

func serving(t *testing.T) func() error {
	t.Helper()
	dir := t.TempDir()
	parser := filepath.Join(dir, body.Program)
	if err := os.Symlink(posixsh.Path, parser); err != nil {
		t.Fatal(err)
	}
	return func() error {
		return run(options{store: filepath.Join(dir, "mail.db"), cache: filepath.Join(dir, "messages"), parser: parser})
	}
}
