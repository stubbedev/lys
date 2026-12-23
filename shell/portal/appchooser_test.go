package portal

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestRequestSenderReadsTheHandle(t *testing.T) {
	for handle, want := range map[dbus.ObjectPath]string{
		"/org/freedesktop/portal/desktop/request/1_49/t":       ":1.49",
		"/org/freedesktop/portal/desktop/request/1_2/lys7":     ":1.2",
		"/org/freedesktop/portal/desktop/request/12_345_6/tok": ":12.345.6",
	} {
		if got, ok := requestSender(handle); !ok || got != want {
			t.Errorf("requestSender(%s) = %q %v, want %q", handle, got, ok, want)
		}
	}
	for _, handle := range []dbus.ObjectPath{
		"/org/freedesktop/portal/desktop/request/1_49",
		"/org/freedesktop/portal/desktop/request//t",
		"/org/freedesktop/portal/desktop/request/1_49/t/x",
		"/org/freedesktop/portal/desktop/request/org_app/t",
		"/org/freedesktop/portal/desktop/session/1_49/t",
		"/x",
	} {
		if got, ok := requestSender(handle); ok {
			t.Errorf("requestSender(%s) = %q, want none", handle, got)
		}
	}
}

// chooserHandle is a request handle of the app on conn.
func chooserHandle(conn *dbus.Conn) dbus.ObjectPath {
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	return dbus.ObjectPath(portalrequest.Handles + sender + "/t")
}

// The frontend closes the requests of an app that leaves the bus. The
// app chooser stays up then, and what the user picks is the reply,
// since opening needs no app; an app that closes its request while
// connected takes the chooser down, cancelled.
func TestAppChooserOutlivesAnAppThatLeft(t *testing.T) {
	for _, c := range []struct {
		name  string
		leave bool
	}{{"app left", true}, {"app connected", false}} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, nil)
			d := serveDialogs(t, r, true)
			d.hold.Store(true)
			app := r.bus.Conn(t)
			h := chooserHandle(app)
			done := make(chan uint32, 1)
			go func() {
				var code uint32
				var res map[string]dbus.Variant
				if err := r.obj.Call(chooseApp, 0, h, "", "", []string{"org.chosen.App"}, Vardict{}).Store(&code, &res); err != nil {
					t.Error(err)
				}
				done <- code
			}()
			d.waitOpen(t, h)
			if c.leave {
				name := app.Names()[0]
				if err := app.Close(); err != nil {
					t.Fatal(err)
				}
				waittest.Until(t, func() bool {
					on, err := dbusx.HasOwner(t.Context(), r.client, name)
					if err != nil {
						t.Fatal(err)
					}
					return !on
				}, "the app to leave the bus")
			}
			if err := r.client.Object(BusName, h).Call(RequestIface+".Close", 0).Err; err != nil {
				t.Fatal(err)
			}
			if !c.leave {
				if code := waittest.For(t, done, "Close to end the call"); code != portalrequest.ResponseCancelled {
					t.Errorf("Close from a connected app replied %d, want cancelled", code)
				}
				if got := d.dismissed.Load(); len(got) != 1 {
					t.Errorf("dismissed %v, want the chooser", got)
				}
				return
			}
			if got := d.dismissed.Load(); len(got) != 0 {
				t.Errorf("the chooser of an app that left was dismissed: %v", got)
			}
			d.release(string(h))
			if code := waittest.For(t, done, "the chooser's answer"); code != portalrequest.ResponseSuccess {
				t.Errorf("the pick after the app left replied %d, want success", code)
			}
		})
	}
}
