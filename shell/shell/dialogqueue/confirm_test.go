package dialogqueue

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type fakeConfirmHost struct {
	req dbustest.Var[ConfirmRequest]
	yes dbustest.Var[bool]
}

func (h *fakeConfirmHost) Confirm(r ConfirmRequest) bool {
	h.req.Store(r)
	return h.yes.Load()
}

func TestConfirmRoundTrip(t *testing.T) {
	bus := dbustest.Start(t)
	host := &fakeConfirmHost{}
	release, err := ServeConfirm(bus.Conn(t), host)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	client := NewConfirmClient(bus.Conn(t))
	req := ConfirmRequest{
		Title:      "Allow mail.send?",
		Body:       "To: a@b\nSubject: Hi\n\nHello\n\nAttachment: /tmp/a",
		GrantLabel: "Allow",
		DenyLabel:  "Deny",
	}
	for _, yes := range []bool{true, false} {
		host.yes.Store(yes)
		got, err := client.Confirm(context.Background(), req)
		if err != nil || got != yes {
			t.Errorf("Confirm (yes=%v) = %v, %v", yes, got, err)
		}
		if asked := host.req.Load(); asked != req {
			t.Errorf("Confirm asked %+v, want %+v", asked, req)
		}
	}
}

func TestConfirmFailsWithoutTheServiceOrMethod(t *testing.T) {
	t.Run("no service", func(t *testing.T) {
		bus := dbustest.Start(t)
		got, err := NewConfirmClient(bus.Conn(t)).Confirm(context.Background(), ConfirmRequest{Title: "Allow?"})
		if got || err == nil {
			t.Fatalf("Confirm with no service = %v, %v", got, err)
		}
		de, ok := errors.AsType[dbus.Error](err)
		if !ok || de.Name != dbusx.ErrServiceUnknown {
			t.Errorf("Confirm with no service err = %v, want %s", err, dbusx.ErrServiceUnknown)
		}
	})
	t.Run("no method", func(t *testing.T) {
		bus := dbustest.Start(t)
		release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{
			Name: ConfirmServiceName, Path: ConfirmServicePath, Interface: ConfirmInterface, Methods: otherConfirm{},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		got, err := NewConfirmClient(bus.Conn(t)).Confirm(context.Background(), ConfirmRequest{Title: "Allow?"})
		if got || err == nil {
			t.Fatalf("Confirm without the method = %v, %v", got, err)
		}
		de, ok := errors.AsType[dbus.Error](err)
		if !ok || de.Name != "org.freedesktop.DBus.Error.UnknownMethod" {
			t.Errorf("Confirm without the method err = %v, want UnknownMethod", err)
		}
	})
}

type otherConfirm struct{}

func (otherConfirm) Other() *dbus.Error { return nil }
