package notifications

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// serveToClient serves svc, its history and its notifications, and is a
// client of it on another connection.
func serveToClient(t *testing.T, bus *dbustest.Bus, svc *Service) *notificationsipc.Client {
	t.Helper()
	conn := bus.Conn(t)
	server, err := Serve(conn, svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Release() })
	shellbustest.Own(t, conn)
	return notificationsipc.NewClient(bus.Conn(t))
}

func TestTheHistoryIsPagedWithItsActions(t *testing.T) {
	svc := newTestService(t)
	client := serveToClient(t, dbustest.Start(t), svc)
	const count = 7
	for i := 1; i <= count; i++ {
		svc.Receive(Request{AppName: "app", Summary: strconv.Itoa(i), Body: "body", Actions: []string{"default", "Open", "later", "Later"}})
	}
	for _, page := range []int{1, 3, count, notificationsipc.MaxPage} {
		var summaries []string
		for e, err := range client.History(t.Context(), page) {
			if err != nil {
				t.Fatal(err)
			}
			summaries = append(summaries, e.Summary)
			if want := []fdnotify.Action{{Key: "default", Label: "Open"}, {Key: "later", Label: "Later"}}; e.App != "app" || e.Body != "body" || !slices.Equal(e.Actions, want) {
				t.Errorf("read %+v, want the actions %v", e, want)
			}
		}
		if want := []string{"7", "6", "5", "4", "3", "2", "1"}; !slices.Equal(summaries, want) {
			t.Errorf("in pages of %d the history is %q, want %q", page, summaries, want)
		}
	}
	for _, size := range []int{-1, 0, notificationsipc.MaxPage + 1} {
		if entries, err := client.List(t.Context(), notificationsipc.Key{}, size); !errors.Is(err, dbusx.ErrInvalidArgs) {
			t.Errorf("a page of %d is %d entries, %v", size, len(entries), err)
		}
	}
}

func TestDismissTakesOneNotificationAndClearAll(t *testing.T) {
	svc := newTestService(t)
	client := serveToClient(t, dbustest.Start(t), svc)
	ctx := t.Context()
	first := svc.Receive(Request{AppName: "app", Summary: "first"})
	svc.Receive(Request{AppName: "app", Summary: "second"})
	popup := svc.Receive(Request{AppName: "app", Summary: "shown only", Hints: hint("transient", true)})
	for _, id := range []uint32{first, popup} {
		if err := client.Dismiss(ctx, id); err != nil {
			t.Errorf("dismiss %d: %v", id, err)
		}
		if err := client.Dismiss(ctx, id); !errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("dismiss %d again: %v, want it not found", id, err)
		}
	}
	if svc.Count() != 1 || len(svc.Popups()) != 1 {
		t.Errorf("%d notifications and %d popups are left, want the second", svc.Count(), len(svc.Popups()))
	}
	if err := client.Clear(ctx); err != nil || svc.Count() != 0 || len(svc.Popups()) != 0 {
		t.Errorf("cleared (%v), %d notifications and %d popups are left", err, svc.Count(), len(svc.Popups()))
	}
	if err := client.Clear(ctx); err != nil {
		t.Errorf("clear nothing: %v", err)
	}
}

func TestDismissReachesWhatIsOnlyOnDisk(t *testing.T) {
	st, _ := openTestStore(t)
	seedRows(t, st.db, notifypolicy.DefaultHistoryMemory+50, 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	svc := newStoredService(t, st)
	client := serveToClient(t, dbustest.Start(t), svc)
	oldest := pageAll(t, svc, notificationsipc.MaxPage)[svc.Count()-1].ID
	if err := client.Dismiss(t.Context(), oldest); err != nil {
		t.Fatal(err)
	}
	settle(svc)
	if err := client.Dismiss(t.Context(), oldest); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("dismiss it again: %v, want it not found", err)
	}
}

func TestInvokeTellsTheSenderOfItsActionsOnly(t *testing.T) {
	bus := dbustest.Start(t)
	svc := newTestService(t)
	client := serveToClient(t, bus, svc)
	app := bus.Conn(t)
	pressed, stop := dbusxtest.Signals(t, app, 4, dbus.WithMatchInterface(fdnotify.Interface), dbus.WithMatchMember("ActionInvoked"))
	defer stop()
	posted, err := fdnotify.Notify(t.Context(), app, fdnotify.Message{AppName: "app", Summary: "Hello", Actions: []fdnotify.Action{{Key: "open", Label: "Open"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Invoke(t.Context(), posted.ID, "close"); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an action it does not offer: %v, want it not found", err)
	}
	if err := client.Invoke(t.Context(), posted.ID+1, "open"); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("another notification: %v, want it not found", err)
	}
	if err := client.Invoke(t.Context(), posted.ID, "open"); err != nil {
		t.Fatal(err)
	}
	if got, err := fdnotify.ActionInvoked.Decode(waittest.For(t, pressed, "the action")); err != nil || got != (fdnotify.ActionInvocation{ID: posted.ID, Key: "open"}) {
		t.Errorf("the app was told %+v, %v", got, err)
	}
	orphan := svc.Receive(Request{AppName: "gone", Summary: "Hello", Actions: []string{"open", "Open"}})
	if err := client.Invoke(t.Context(), orphan, "open"); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("an app that left: %v, want it unavailable", err)
	}
	if svc.Count() != 1 {
		t.Errorf("%d notifications are left, want the one whose action reached nobody", svc.Count())
	}
}

func TestDoNotDisturbIsSetToggledAndEnds(t *testing.T) {
	svc := newTestService(t)
	client := serveToClient(t, dbustest.Start(t), svc)
	ctx := t.Context()
	if err := client.SetDnd(ctx, true); err != nil {
		t.Fatal(err)
	}
	if on, err := client.ToggleDnd(ctx); err != nil || on || svc.DND() {
		t.Errorf("toggled off it is %v, %v", on, err)
	}
	now := testClock(svc).Now()
	if err := client.SetDndUntil(ctx, now.Add(-time.Minute)); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("until a time that passed: %v, want it refused as invalid", err)
	}
	until := now.Add(time.Hour).Truncate(time.Second)
	if err := client.SetDndUntil(ctx, until); err != nil {
		t.Fatal(err)
	}
	if status, err := client.Status(ctx); err != nil || !status.Focus.On || status.Focus.Reason != notificationsipc.FocusUntil || !status.Focus.Until.Equal(until) {
		t.Errorf("the state is %+v, %v", status, err)
	}
}

func TestTheStateIsFollowedAsOneAndOnlyWhenItChanges(t *testing.T) {
	svc := newTestService(t)
	client := serveToClient(t, dbustest.Start(t), svc)
	states := dbusxtest.Following(t, client.Follow)
	require := func(what string, want notificationsipc.Status) {
		t.Helper()
		if got := waittest.For(t, states, what); got != want {
			t.Fatalf("%s: %+v, want %+v", what, got, want)
		}
	}
	require("the state at first", notificationsipc.Status{})
	id := svc.Receive(Request{AppName: "app", Summary: "ping", ExpireTimeout: -1})
	require("a notification", notificationsipc.Status{Count: 1, Popups: 1})
	svc.SetDND(true)
	manual := notificationsipc.Focus{On: true, Reason: notificationsipc.FocusManual}
	require("do-not-disturb", notificationsipc.Status{Count: 1, Popups: 1, Focus: manual})
	svc.SetDND(true)
	svc.DismissPopup(id)
	require("the popup gone, and nothing for a state it had", notificationsipc.Status{Count: 1, Focus: manual})
}

func TestALoweredHistoryLimitIsAnnounced(t *testing.T) {
	svc := newTestService(t)
	for range 2 * notifypolicy.MinHistoryMemory {
		svc.Receive(Request{AppName: "app", Summary: "ping", ExpireTimeout: -1})
	}
	client := serveToClient(t, dbustest.Start(t), svc)
	states := dbusxtest.Following(t, client.Follow)
	waittest.For(t, states, "the state at first")
	memory, err := notifypolicy.NewMemoryLimit(notifypolicy.MinHistoryMemory)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetHistoryLimits(memory, notifypolicy.DefaultStoredLimit())
	if got := waittest.For(t, states, "the smaller history"); got.Count != notifypolicy.MinHistoryMemory {
		t.Errorf("the history has %d notifications, want %d", got.Count, notifypolicy.MinHistoryMemory)
	}
}

func TestTheHistorySaysWhenItChangedAtTheSameCount(t *testing.T) {
	svc := newTestService(t)
	client := serveToClient(t, dbustest.Start(t), svc)
	id := svc.Receive(Request{AppName: "app", Summary: "10%"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changes, stop, err := client.Changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stop() }()
	svc.Receive(Request{AppName: "app", Summary: "20%", ReplacesID: id})
	waittest.For(t, changes, "the notification that took the place of another")
	entries, err := client.List(t.Context(), notificationsipc.Key{}, 1)
	if err != nil || len(entries) != 1 || entries[0].Summary != "20%" {
		t.Errorf("the history is %+v, %v", entries, err)
	}
}

func TestAStoppedShellIsNotRunningAndOneWithoutTheServiceUnavailable(t *testing.T) {
	bus := dbustest.Start(t)
	client := notificationsipc.NewClient(bus.Conn(t))
	if _, err := client.Status(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without a shell: %v", err)
	}
	shellbustest.Serve(t, bus.Conn(t), func(*dbus.Conn) (func(), error) { return func() {}, nil })
	if _, err := client.Status(t.Context()); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("a shell without notifications: %v", err)
	}
}
