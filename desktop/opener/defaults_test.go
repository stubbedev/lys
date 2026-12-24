package opener

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/portal/permissions/permstoretest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/mediatype"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
)

// defaultsRig is a user configuration directory, a resolver whose
// mimetype database makes application/x-pdf an alias of
// application/pdf, and xdg-permission-store on a private bus.
func defaultsRig(t *testing.T) (config string, r Resolver, store permissions.Store, conn *dbus.Conn) {
	t.Helper()
	config = t.TempDir()
	t.Setenv(xdg.ConfigHomeEnv, config)
	t.Setenv(xdg.CurrentDesktopEnv, "")
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, "mime"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "mime", "aliases"), []byte("application/x-pdf application/pdf\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bus := dbustest.Start(t)
	permstoretest.Start(t, bus, t.TempDir())
	conn = bus.Conn(t)
	return config, NewResolver(xdg.OS, mime.Load([]string{data}), nil), permissions.Store{Conn: conn}, conn
}

func portalChoices(t *testing.T, conn *dbus.Conn, contentType string) map[string][]string {
	t.Helper()
	perms, _, _ := permstoretest.Lookup(t, conn, permissions.UsedApps, contentType)
	return perms
}

// Setting a default writes the user's mimeapps.list and the portal's
// remembered choice, under the app's app id, for the requester and the
// host; setting another, through an alias of the type, replaces the
// portal's choice for the canonical type, and a reset clears both.
func TestADefaultIsTheListsAndThePortalsChoice(t *testing.T) {
	config, r, store, conn := defaultsRig(t)
	ctx := context.Background()
	if err := r.SetDefaults(ctx, store, "org.a.App.desktop", []string{mediatype.PDF}, "org.asker.App"); err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(filepath.Join(config, "mimeapps.list"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(list), "[Default Applications]\napplication/pdf=org.a.App.desktop;\n") {
		t.Errorf("mimeapps.list reads %q", list)
	}
	want := map[string][]string{"org.asker.App": {"org.a.App", "3", "3"}, permissions.HostApp: {"org.a.App", "3", "3"}}
	if got := portalChoices(t, conn, mediatype.PDF); !reflect.DeepEqual(got, want) {
		t.Errorf("the portal remembers %v, want %v", got, want)
	}

	if err := r.SetDefaults(ctx, store, "org.b.App.desktop", []string{"application/x-pdf"}, permissions.HostApp); err != nil {
		t.Fatal(err)
	}
	list, _ = os.ReadFile(filepath.Join(config, "mimeapps.list"))
	if !strings.Contains(string(list), "application/x-pdf=org.b.App.desktop;\n") {
		t.Errorf("after the change mimeapps.list reads %q", list)
	}
	want = map[string][]string{"org.asker.App": {"org.b.App", "3", "3"}, permissions.HostApp: {"org.b.App", "3", "3"}}
	if got := portalChoices(t, conn, mediatype.PDF); !reflect.DeepEqual(got, want) {
		t.Errorf("after the change the portal remembers %v, want %v", got, want)
	}

	if err := r.ResetDefaults(ctx, store, []string{mediatype.PDF, "application/x-pdf"}); err != nil {
		t.Fatal(err)
	}
	list, _ = os.ReadFile(filepath.Join(config, "mimeapps.list"))
	if strings.Contains(string(list), "pdf") {
		t.Errorf("after the reset mimeapps.list reads %q", list)
	}
	if got := portalChoices(t, conn, mediatype.PDF); len(got) != 0 {
		t.Errorf("after the reset the portal remembers %v", got)
	}
}

// A default the list cannot take is not told to the portal.
func TestADefaultTheListRefusesLeavesThePortalAlone(t *testing.T) {
	_, r, store, conn := defaultsRig(t)
	t.Setenv("HOME", "")
	t.Setenv(xdg.ConfigHomeEnv, "")
	err := r.SetDefaults(context.Background(), store, "org.a.App.desktop", []string{mediatype.PDF}, permissions.HostApp)
	if err == nil || !strings.Contains(err.Error(), "org.a.App.desktop") {
		t.Errorf("SetDefaults without a config home: %v, want an error naming the app", err)
	}
	if got := portalChoices(t, conn, mediatype.PDF); got != nil {
		t.Errorf("the portal remembers %v for a default never set", got)
	}
}
