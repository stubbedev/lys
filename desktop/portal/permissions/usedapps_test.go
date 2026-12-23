package permissions_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/portal/permissions/permstoretest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/mediatype"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// usedAppsRig is xdg-permission-store on a private bus whose OpenURI
// table remembers, for PDFs, org.flat.App's two picks of org.a.App
// under a threshold of 5 and the user's always-ask off, and for PNGs
// the host's one pick of org.a.App.
func usedAppsRig(t *testing.T) (permissions.Store, *dbus.Conn) {
	t.Helper()
	bus := dbustest.Start(t)
	permstoretest.Start(t, bus, t.TempDir())
	conn := bus.Conn(t)
	permstoretest.Set(t, conn, permissions.UsedApps, mediatype.PDF, map[string][]string{"org.flat.App": {"org.a.App", "2", "5"}}, map[string]dbus.Variant{"always-ask": dbus.MakeVariant(false)})
	permstoretest.Set(t, conn, permissions.UsedApps, mediatype.PNG, map[string][]string{permissions.HostApp: {"org.a.App", "1", "3"}}, map[string]dbus.Variant{})
	return permissions.Store{Conn: conn}, conn
}

func usedApps(t *testing.T, conn *dbus.Conn, contentType string) (map[string][]string, dbus.Variant) {
	t.Helper()
	perms, data, ok := permstoretest.Lookup(t, conn, permissions.UsedApps, contentType)
	if !ok {
		t.Fatalf("no %s entry for %s", permissions.UsedApps, contentType)
	}
	return perms, data
}

// Remembering a handler settles it, as the frontend's repeated picks
// do, for the requester, the host and every requester already
// remembered, each at its own threshold, keeping the entry's data; a
// type without an entry gets one.
func TestRememberHandlerSettlesEveryRequestersChoice(t *testing.T) {
	s, conn := usedAppsRig(t)
	if err := s.RememberHandler(context.Background(), "org.b.App", []string{mediatype.PDF, mediatype.PNG, mediatype.Text}, "org.asker.App"); err != nil {
		t.Fatal(err)
	}
	perms, data := usedApps(t, conn, mediatype.PDF)
	want := map[string][]string{
		"org.flat.App":      {"org.b.App", "5", "5"},
		"org.asker.App":     {"org.b.App", "3", "3"},
		permissions.HostApp: {"org.b.App", "3", "3"},
	}
	if !reflect.DeepEqual(perms, want) {
		t.Errorf("PDF choices %v, want %v", perms, want)
	}
	if ask, ok := data.Value().(map[string]dbus.Variant)["always-ask"]; !ok || ask.Value() != false {
		t.Errorf("the PDF entry's data became %v", data)
	}
	for _, contentType := range []string{mediatype.PNG, mediatype.Text} {
		perms, _ := usedApps(t, conn, contentType)
		want := map[string][]string{"org.asker.App": {"org.b.App", "3", "3"}, permissions.HostApp: {"org.b.App", "3", "3"}}
		if !reflect.DeepEqual(perms, want) {
			t.Errorf("%s choices %v, want %v", contentType, perms, want)
		}
	}
}

// Forgetting drops every requester's choice for the types and keeps
// the user's always-ask; other types and a type without an entry are
// left as they were.
func TestForgetHandlersDropsTheTypesChoicesAlone(t *testing.T) {
	s, conn := usedAppsRig(t)
	if err := s.ForgetHandlers(context.Background(), []string{mediatype.PDF, mediatype.Text}); err != nil {
		t.Fatal(err)
	}
	perms, data := usedApps(t, conn, mediatype.PDF)
	if len(perms) != 0 {
		t.Errorf("PDF choices %v after forgetting them", perms)
	}
	if ask, ok := data.Value().(map[string]dbus.Variant)["always-ask"]; !ok || ask.Value() != false {
		t.Errorf("the PDF entry's data became %v", data)
	}
	if perms, _ := usedApps(t, conn, mediatype.PNG); !reflect.DeepEqual(perms, map[string][]string{permissions.HostApp: {"org.a.App", "1", "3"}}) {
		t.Errorf("forgetting PDFs changed the PNG choices: %v", perms)
	}
	if _, _, ok := permstoretest.Lookup(t, conn, permissions.UsedApps, mediatype.Text); ok {
		t.Error("forgetting a type without an entry made one")
	}
}

// Without a permission store on the bus no frontend remembers choices:
// there is nothing to remember or forget, and no error.
func TestWithoutAStoreThereIsNothingToRemember(t *testing.T) {
	s := permissions.Store{Conn: dbustest.Start(t).Conn(t)}
	if err := s.RememberHandler(context.Background(), "org.b.App", []string{mediatype.PDF}, permissions.HostApp); err != nil {
		t.Errorf("remember without a store: %v", err)
	}
	if err := s.ForgetHandlers(context.Background(), []string{mediatype.PDF}); err != nil {
		t.Errorf("forget without a store: %v", err)
	}
}

// A store that fails says which type it was looking up.
func TestAFailingStoreIsSaid(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	if _, err := conn.RequestName(permissions.StoreName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	s := permissions.Store{Conn: bus.Conn(t)}
	err := s.RememberHandler(context.Background(), "org.b.App", []string{mediatype.PDF}, permissions.HostApp)
	if err == nil || !strings.Contains(err.Error(), mediatype.PDF) {
		t.Errorf("remember against a store serving nothing: %v, want an error naming %s", err, mediatype.PDF)
	}
}
