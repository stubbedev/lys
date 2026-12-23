package dialogqueue

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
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

type fakeDeciderHost struct {
	fakeConfirmHost
	decision dbustest.Var[Decision]
}

func (h *fakeDeciderHost) Decide(r ConfirmRequest) Decision {
	h.req.Store(r)
	return h.decision.Load()
}

func serveConfirm(t *testing.T, conn *dbus.Conn, host ConfirmHost) {
	t.Helper()
	shellbustest.Serve(t, conn, func(conn *dbus.Conn) (func(), error) { return ServeConfirm(conn, host) })
}

func TestConfirmRoundTrip(t *testing.T) {
	bus := dbustest.Start(t)
	host := &fakeConfirmHost{}
	serveConfirm(t, bus.Conn(t), host)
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
		if !ok || de.Name != dbusx.NameServiceUnknown {
			t.Errorf("Confirm with no service err = %v, want %s", err, dbusx.NameServiceUnknown)
		}
	})
	t.Run("no method", func(t *testing.T) {
		bus := dbustest.Start(t)
		shellbustest.Serve(t, bus.Conn(t), func(conn *dbus.Conn) (func(), error) {
			return dbusx.Export(conn, ConfirmAddress.Path, dbusx.Interface{Name: ConfirmInterface, Methods: otherConfirm{}})
		})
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

func TestConfirmDecisionRoundTrip(t *testing.T) {
	bus := dbustest.Start(t)
	host := &fakeDeciderHost{}
	serveConfirm(t, bus.Conn(t), host)
	client := NewConfirmClient(bus.Conn(t))
	req := ConfirmRequest{
		Title: "Allow mail.send?", Body: "mail.send {}", GrantLabel: "Allow", DenyLabel: "Deny",
		Tool: "mail.send", ChatID: "chat-1", AllowChatLabel: "Always for this chat",
	}
	for _, want := range []Decision{DecisionAllowOnce, DecisionAllowChat, DecisionDeny} {
		host.decision.Store(want)
		got, err := client.Decide(context.Background(), req)
		if err != nil || got != want {
			t.Errorf("Decide (want %v) = %v, %v", want, got, err)
		}
		if asked := host.req.Load(); asked != req {
			t.Errorf("Decide asked %+v, want %+v", asked, req)
		}
	}
}

func TestConfirmDecisionLegacyHostOnlyAnswersOnceOrDeny(t *testing.T) {
	bus := dbustest.Start(t)
	host := &fakeConfirmHost{}
	serveConfirm(t, bus.Conn(t), host)
	client := NewConfirmClient(bus.Conn(t))
	for _, yes := range []bool{true, false} {
		host.yes.Store(yes)
		got, err := client.Decide(context.Background(), ConfirmRequest{Title: "Allow?"})
		if err != nil {
			t.Fatalf("Decide = %v", err)
		}
		want := DecisionDeny
		if yes {
			want = DecisionAllowOnce
		}
		if got != want {
			t.Errorf("Decide (yes=%v) = %v, want %v", yes, got, want)
		}
	}
	_, err := client.Decide(context.Background(), ConfirmRequest{Title: "Allow?", ChatID: "chat-1"})
	if err == nil {
		t.Fatal("a legacy host answered a per-chat decision instead of falling back")
	}
	de, ok := errors.AsType[dbus.Error](err)
	if !ok || de.Name != "org.freedesktop.DBus.Error.UnknownMethod" {
		t.Errorf("legacy chat Decide err = %v, want UnknownMethod", err)
	}
}

type otherConfirm struct{}

func (otherConfirm) Other() *dbus.Error { return nil }
