package opener

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/portal/permissions/permstoretest"
)

// defaultsRig is a user configuration directory and xdg-permission-store
// on a private bus.
func defaultsRig(t *testing.T) (config string, store permissions.Store, conn *dbus.Conn) {
	t.Helper()
	config = t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	bus := dbustest.Start(t)
	permstoretest.Start(t, bus, t.TempDir())
	conn = bus.Conn(t)
	return config, permissions.Store{Conn: conn}, conn
}

func portalChoices(t *testing.T, conn *dbus.Conn, contentType string) map[string][]string {
	t.Helper()
	perms, _, _ := permstoretest.Lookup(t, conn, permissions.UsedApps, contentType)
	return perms
}

// Setting a default writes the user's mimeapps.list and the portal's
// remembered choice, under the app's app id, for the requester and the
// host; setting another replaces both, and a reset clears both.
func TestADefaultIsTheListsAndThePortalsChoice(t *testing.T) {
	config, store, conn := defaultsRig(t)
	ctx := context.Background()
	if err := SetDefaults(ctx, store, "org.a.App.desktop", []string{"application/pdf"}, "org.asker.App"); err != nil {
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
	if got := portalChoices(t, conn, "application/pdf"); !reflect.DeepEqual(got, want) {
		t.Errorf("the portal remembers %v, want %v", got, want)
	}

	if err := SetDefaults(ctx, store, "org.b.App.desktop", []string{"application/pdf"}, permissions.HostApp); err != nil {
		t.Fatal(err)
	}
	list, _ = os.ReadFile(filepath.Join(config, "mimeapps.list"))
	if !strings.Contains(string(list), "application/pdf=org.b.App.desktop;\n") {
		t.Errorf("after the change mimeapps.list reads %q", list)
	}
	want = map[string][]string{"org.asker.App": {"org.b.App", "3", "3"}, permissions.HostApp: {"org.b.App", "3", "3"}}
	if got := portalChoices(t, conn, "application/pdf"); !reflect.DeepEqual(got, want) {
		t.Errorf("after the change the portal remembers %v, want %v", got, want)
	}

	if err := ResetDefaults(ctx, store, []string{"application/pdf"}); err != nil {
		t.Fatal(err)
	}
	list, _ = os.ReadFile(filepath.Join(config, "mimeapps.list"))
	if strings.Contains(string(list), "application/pdf") {
		t.Errorf("after the reset mimeapps.list reads %q", list)
	}
	if got := portalChoices(t, conn, "application/pdf"); len(got) != 0 {
		t.Errorf("after the reset the portal remembers %v", got)
	}
}

// A default the list cannot take is not told to the portal.
func TestADefaultTheListRefusesLeavesThePortalAlone(t *testing.T) {
	_, store, conn := defaultsRig(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	err := SetDefaults(context.Background(), store, "org.a.App.desktop", []string{"application/pdf"}, permissions.HostApp)
	if err == nil || !strings.Contains(err.Error(), "org.a.App.desktop") {
		t.Errorf("SetDefaults without a config home: %v, want an error naming the app", err)
	}
	if got := portalChoices(t, conn, "application/pdf"); got != nil {
		t.Errorf("the portal remembers %v for a default never set", got)
	}
}
