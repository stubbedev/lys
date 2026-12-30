package desktopnotify

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fdnotify/fdnotifytest"
	"github.com/stubbedev/lys/lib/icons/stock"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestSendDeliversToTheDaemon(t *testing.T) {
	bus, d := fdnotifytest.StartDaemon(t)
	err := NewSender(bus.Conn(t)).Send(context.Background(), Notice{AppName: "Messages", Summary: "Alice", Body: "Lunch?", Icon: stock.HelpAbout})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Last(t); got.AppName != "Messages" || got.Icon != stock.HelpAbout || got.Summary != "Alice" || got.Body != "Lunch?" || got.Timeout != -1 {
		t.Errorf("the daemon got %+v", got)
	}
}

func TestSendWithoutADaemonErrors(t *testing.T) {
	bus := dbustest.Start(t)
	if err := NewSender(bus.Conn(t)).Send(context.Background(), Notice{AppName: "Messages", Summary: "s"}); err == nil {
		t.Error("no daemon on the bus: want an error")
	}
}

func TestANoticeCarriesOnlyTheHintsItHas(t *testing.T) {
	bus, d := fdnotifytest.StartDaemon(t)
	sender := NewSender(bus.Conn(t))
	for name, c := range map[string]struct {
		notice Notice
		want   map[string]any
	}{
		"plain":    {Notice{}, map[string]any{}},
		"icon":     {Notice{Icon: "/tmp/shot.png"}, map[string]any{fdnotify.ImagePathHint: "/tmp/shot.png"}},
		"low":      {Notice{Urgency: fdnotify.UrgencyLow}, map[string]any{fdnotify.UrgencyHint: byte(0)}},
		"critical": {Notice{Urgency: fdnotify.UrgencyCritical}, map[string]any{fdnotify.UrgencyHint: byte(2)}},
		"reminder": {Notice{Category: fdnotify.ReminderCategory}, map[string]any{fdnotify.CategoryHint: "x-lys.reminder"}},
		"program":  {Notice{AppName: "Kalender", DesktopEntry: "org.example.calendar"}, map[string]any{fdnotify.DesktopEntryHint: "org.example.calendar"}},
		"about":    {Notice{Ref: "lys-mail:message:7"}, map[string]any{fdnotify.RefHint: "lys-mail:message:7"}},
	} {
		if err := sender.Send(context.Background(), c.notice); err != nil {
			t.Fatal(err)
		}
		got := d.Last(t).Hints
		if len(got) != len(c.want) {
			t.Errorf("%s: hints = %v, want %v", name, got, c.want)
		}
		for hint, want := range c.want {
			if value, ok := got[hint]; !ok || value != dbus.MakeVariant(want) {
				t.Errorf("%s: hints = %v, want %v", name, got, c.want)
			}
		}
	}
}
