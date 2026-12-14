package notifications

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func reach(t *testing.T, s *Service, id uint32) Reach {
	t.Helper()
	r, err := s.Reach(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestANotificationReachesItsSenderUntilItLeavesTheBus(t *testing.T) {
	bus := dbustest.Start(t)
	svc := newTestService(t)
	server, err := Serve(bus.Conn(t), svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Release() })
	app := bus.Conn(t)
	var id uint32
	err = app.Object(fdnotify.Interface, fdnotify.Path).Call(fdnotify.Interface+".Notify", 0,
		"app", uint32(0), "", "Hello", "there", []string{"default", "Open"}, map[string]dbus.Variant{}, int32(-1)).Store(&id)
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.Page(nil, 1)
	if err != nil || len(page) != 1 || page[0].Sender != app.Names()[0] {
		t.Fatalf("history %v (%v), want the notification from %s", page, err, app.Names()[0])
	}
	if got := reach(t, svc, id); got != ReachSender {
		t.Fatalf("reach %d while the sender is on the bus, want ReachSender", got)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return reach(t, svc, id) == ReachHistory }, "the notification reaching no one once its sender left")
}

func TestANotificationOffTheBusReachesNoSender(t *testing.T) {
	svc := newTestService(t)
	id := svc.Receive(Request{AppName: "app", Summary: "hi", Actions: []string{"default", "Open"}})
	if got := reach(t, svc, id); got != ReachHistory {
		t.Errorf("reach %d without a sender, want ReachHistory", got)
	}
	svc.SetPresence(func(context.Context, string) (bool, error) { return true, nil })
	if got := reach(t, svc, id); got != ReachHistory {
		t.Errorf("reach %d without a sender name to ask about, want ReachHistory", got)
	}
}

func TestANotificationGoneFromTheHistoryReachesNothing(t *testing.T) {
	svc := newTestService(t)
	id := svc.Receive(Request{AppName: "app", Summary: "hi", Sender: ":1.5"})
	svc.Close(id, Dismissed)
	if got := reach(t, svc, id); got != ReachGone {
		t.Errorf("reach %d of a dismissed notification, want ReachGone", got)
	}
	if got := reach(t, svc, 9999); got != ReachGone {
		t.Errorf("reach %d of an id never given, want ReachGone", got)
	}
}

func TestANotificationWithAReferenceIsAnsweredByTheShell(t *testing.T) {
	svc := newTestService(t)
	id := svc.Receive(referring("lys-mail:message:7"))
	if got := reach(t, svc, id); got != ReachHistory {
		t.Errorf("reach %d with nothing answering references, want ReachHistory", got)
	}
	answering(svc)
	if got := reach(t, svc, id); got != ReachSender {
		t.Errorf("reach %d with the shell answering it, want ReachSender", got)
	}
}

func TestAFailedPresenceCheckIsAnErrorNamingTheSender(t *testing.T) {
	svc := newTestService(t)
	down := errors.New("bus down")
	svc.SetPresence(func(context.Context, string) (bool, error) { return false, down })
	id := svc.Receive(Request{AppName: "app", Summary: "hi", Sender: ":1.5"})
	r, err := svc.Reach(context.Background(), id)
	if !errors.Is(err, down) || r != ReachHistory {
		t.Errorf("reach %d, %v; want ReachHistory and the bus's error", r, err)
	}
}
