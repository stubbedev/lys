package portal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const responded = portalrequest.Interface + ".Response"

// fakeChooser answers OpenFile with uri through a Response signal on the
// spec's request path, recording the filters; cancel makes the user
// dismiss it.
type fakeChooser struct {
	conn    *dbus.Conn
	uri     string
	cancel  bool
	filters dbustest.Var[[]filterEntry]
	title   dbustest.Var[string]
	// legacy answers on a path of the portal's own choosing, as one that
	// ignores handle_token does.
	legacy bool
	// impostor, when set, is another peer that announces the request
	// cancelled before the portal answers it.
	impostor *dbus.Conn
}

func (f *fakeChooser) OpenFile(sender dbus.Sender, _ string, title string, options map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	f.title.Store(title)
	var entries []filterEntry
	if v, ok := options["filters"]; ok {
		_ = v.Store(&entries)
	}
	f.filters.Store(entries)
	handle, _ := options["handle_token"].Value().(string)
	path := portalrequest.HandleOf(string(sender), handle)
	if f.legacy {
		path = portalrequest.Handles + "legacy/1"
	}
	if f.impostor != nil {
		if err := f.impostor.Emit(path, responded, portalrequest.ResponseCancelled, map[string]dbus.Variant{}); err != nil {
			return "", dbus.MakeFailedError(err)
		}
		if err := dbustest.RoundTrip(f.impostor); err != nil {
			return "", dbus.MakeFailedError(err)
		}
	}
	code := portalrequest.ResponseSuccess
	if f.cancel {
		code = portalrequest.ResponseCancelled
	}
	results := map[string]dbus.Variant{"uris": dbus.MakeVariant([]string{f.uri})}
	go func() {
		time.Sleep(5 * time.Millisecond)
		_ = f.conn.Emit(path, responded, code, results)
	}()
	return path, nil
}

func serveChooser(t *testing.T, bus *dbustest.Bus, uri string, cancel bool) *fakeChooser {
	t.Helper()
	return serveChooserAs(t, bus, &fakeChooser{uri: uri, cancel: cancel})
}

// serveChooserAs puts f, set up as the test wants it, on bus as the
// portal.
func serveChooserAs(t *testing.T, bus *dbustest.Bus, f *fakeChooser) *fakeChooser {
	t.Helper()
	conn := bus.Conn(t)
	f.conn = conn
	if err := conn.Export(f, portalrequest.Path, FileChooserIface); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(portalrequest.Name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own: %v %v", reply, err)
	}
	return f
}

func TestOpenFile(t *testing.T) {
	bus := dbustest.Start(t)
	f := serveChooser(t, bus, "file:///home/u/wg%200.conf", false)
	path, err := OpenFile(context.Background(), bus.Conn(t), "Import", FileFilter{Name: "WireGuard", Patterns: []string{"*.conf"}})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/home/u/wg 0.conf" {
		t.Errorf("path = %q", path)
	}
	if got := f.filters.Load(); len(got) != 1 || got[0].Name != "WireGuard" || len(got[0].Rules) != 1 || got[0].Rules[0].Pattern != "*.conf" {
		t.Errorf("filters = %+v", got)
	}
	if f.title.Load() != "Import" {
		t.Errorf("title = %q", f.title.Load())
	}
}

func TestOpenFileCancelledAndRemote(t *testing.T) {
	bus := dbustest.Start(t)
	serveChooser(t, bus, "file:///x", true)
	if _, err := OpenFile(context.Background(), bus.Conn(t), "Import"); !errors.Is(err, portalrequest.ErrCancelled) {
		t.Errorf("cancelled = %v", err)
	}
	for _, uri := range []string{"https://example.com/x.conf", "file://otherhost/etc/wg0.conf"} {
		bus := dbustest.Start(t)
		serveChooser(t, bus, uri, false)
		if path, err := OpenFile(context.Background(), bus.Conn(t), "Import"); err == nil {
			t.Errorf("remote uri %s was accepted as %q", uri, path)
		}
	}
}

// A portal that ignores handle_token answers on a path of its own, which
// the call follows once the portal names it.
func TestOpenFileFollowsAnOldPortalsRequestPath(t *testing.T) {
	bus := dbustest.Start(t)
	serveChooserAs(t, bus, &fakeChooser{uri: "file:///home/u/old.conf", legacy: true})
	path, err := OpenFile(context.Background(), bus.Conn(t), "Import")
	if err != nil || path != "/home/u/old.conf" {
		t.Fatalf("OpenFile = %q, %v; want the old portal's answer", path, err)
	}
}

// Only the portal answers a request: another peer announcing it
// cancelled on the request's path does not end the call, and the call
// leaves no match rule on the caller's connection.
func TestOpenFileTakesItsResponseFromThePortalOnly(t *testing.T) {
	bus := dbustest.Start(t)
	serveChooserAs(t, bus, &fakeChooser{uri: "file:///home/u/real.conf", impostor: bus.Conn(t)})
	conn := bus.Conn(t)
	path, err := OpenFile(context.Background(), conn, "Import")
	if err != nil || path != "/home/u/real.conf" {
		t.Fatalf("OpenFile = %q, %v; want the portal's answer, not the impostor's cancellation", path, err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Fatalf("the call left the match rules %q", rules)
	}
}
