package main

import (
	"io"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/portal"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// fakePicker is the shell's dev.stubbe.lys.SharePicker1 answering with a
// fixed selection.
type fakePicker struct {
	selection string
	got       *dbustest.Var[[]any]
}

func (f fakePicker) Pick(_ portaldialogs.Caller, r sharepickeripc.Request) (string, *dbus.Error) {
	f.got.Store([]any{r})
	return f.selection, nil
}

func servePicker(t *testing.T, shell *dbus.Conn, selection string) *dbustest.Var[[]any] {
	t.Helper()
	got := &dbustest.Var[[]any]{}
	shellbustest.Serve(t, shell, func(conn *dbus.Conn) (func(), error) {
		return dbusx.Export(conn, sharepickeripc.Address.Path, dbusx.Interface{Name: sharepickeripc.Interface, Methods: fakePicker{selection, got}})
	})
	return got
}

func TestSharePickerPrintsOnlyTheSelection(t *testing.T) {
	dbustest.Session(t)
	t.Setenv("XDPH_WINDOW_SHARING_LIST", "1[HC>]kitty[HT>]~[HE>]")
	got := servePicker(t, dbustest.SessionConn(t), "window:1")
	stdout, stderr, code := runCaptured("portal", "share-picker", "--allow-token")
	if code != 0 || stdout != "[SELECTION]window:1\n" || stderr != "" {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
	want := sharepickeripc.Request{WindowList: "1[HC>]kitty[HT>]~[HE>]", Sources: sharepickeripc.AllSources, AllowToken: true}
	if args := got.Load(); len(args) != 1 || args[0] != want {
		t.Errorf("Pick args = %v: the window list, every source, the token flag, never multiple", args)
	}
}

func TestSharePickerCancelAndNoShell(t *testing.T) {
	dbustest.Session(t)
	stdout, stderr, code := runCaptured("portal", "share-picker")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "lys-shell: portal share-picker: ") || !strings.Contains(stderr, shellbus.Name) {
		t.Errorf("no shell: code %d stdout %q stderr %q", code, stdout, stderr)
	}
	servePicker(t, dbustest.SessionConn(t), "")
	stdout, stderr, code = runCaptured("portal", "share-picker")
	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("cancel: code %d stdout %q stderr %q; a cancel prints nothing", code, stdout, stderr)
	}
}

func TestPortalBackendRefusesAnOwnedName(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	dbustest.Session(t)
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	if _, err := dbustest.SessionConn(t).RequestName(portal.BusName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"portal"}, {"portal", "run"}} {
		stdout, stderr, code := runCaptured(args...)
		if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "lys-shell: portal: cannot request D-Bus name: ") {
			t.Errorf("%v: code %d stdout %q stderr %q", args, code, stdout, stderr)
		}
	}
}

func TestThePortalBackendEndsWithTheSessionBus(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	dbusxtest.EndsWithTheBus(t, portal.BusName, func() error { return servePortal(io.Discard, io.Discard) })
}
