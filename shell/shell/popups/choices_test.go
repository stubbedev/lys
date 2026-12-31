package popups

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/widget"
)

// menus is a host that keeps the menu that was opened.
type menus struct {
	widget.SurfaceHost
	items  []widget.MenuItem
	closed func()
}

func (m *menus) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, opts widget.MenuOptions) {
	m.items, m.closed = items, opts.OnClosed
}

var reminderLooks = map[string]fdnotify.ActionLook{
	"join":   {Icon: symbolic.Video},
	"done":   {Icon: symbolic.Check},
	"snooze": {Icon: symbolic.Timer, Choices: []fdnotify.Action{{Key: "snooze-start", Label: "When it starts"}, {Key: "snooze-5", Label: "In 5 minutes"}}},
}

// ofCalendar are the hints that Calendar sends, with the looks of its buttons.
func ofCalendar(looks map[string]fdnotify.ActionLook) map[string]dbus.Variant {
	return map[string]dbus.Variant{
		fdnotify.ActionLooksHint: dbus.MakeVariant(looks), fdnotify.DesktopEntryHint: dbus.MakeVariant(calendarapi.AppID),
		fdnotify.ImagePathHint: dbus.MakeVariant(calendarapi.ClientProgram),
	}
}

func (s *surface) remind(summary string) uint32 {
	return s.remindOf(summary, "10:00 – 10:30 · Room 1", "join", "Join")
}

// remindOf is a reminder with a button of its own beside the snoozing one.
func (s *surface) remindOf(summary, body, key, label string) uint32 {
	s.clock.Advance(time.Millisecond)
	return s.svc.Receive(notifications.Request{
		AppName: "Calendar", Summary: summary, Body: body, ExpireTimeout: -1,
		Actions: []string{"default", "Open", key, label, "snooze", "Snooze"},
		Hints:   ofCalendar(reminderLooks),
	})
}

func (s *surface) button(id uint32, i int) *widget.Button {
	s.t.Helper()
	return treetest.All[*widget.Button](s.card(id).Actions)[i]
}

func TestAPopupStaysWhileOneOfItsChoicesIsMade(t *testing.T) {
	for name, pause := range map[string]bool{"paused by the hover": true, "counting on": false} {
		t.Run(name, func(t *testing.T) {
			cfg := config.DefaultsNotification()
			cfg.PopupDurationMS, cfg.PopupHoverPause = 40, pause
			s := newSurface(t, cfg)
			host := &menus{}
			widget.SetSurfaceHost(s.host, host)
			id := s.remind("Standup")
			s.sync()
			s.hover(s.card(id).Summary)
			s.button(id, 1).OnClick()
			if len(host.items) != 2 {
				t.Fatalf("the choices are %+v", host.items)
			}
			s.leave()
			s.clock.Advance(time.Hour)
			if len(s.svc.Popups()) != 1 || !s.stackOf(id).expanded() {
				t.Fatal("the popup did not stay for its menu")
			}
			host.closed()
			if s.stackOf(id).expanded() {
				t.Error("the stack stays open once the menu is closed and the pointer elsewhere")
			}
			s.clock.Advance(40 * time.Millisecond)
			if len(s.svc.Popups()) != 0 {
				t.Error("the popup never times out after its menu")
			}
		})
	}
}

func TestAReloadEndsAChoice(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupDurationMS = 40
	s := newSurface(t, cfg)
	host := &menus{}
	widget.SetSurfaceHost(s.host, host)
	id := s.remind("Standup")
	s.sync()
	s.hover(s.card(id).Summary)
	s.button(id, 1).OnClick()
	next := config.Defaults()
	next.Notification = cfg
	s.p.SetConfig(next, config.ChangesOf(""))
	host.closed()
	s.clock.Advance(40 * time.Millisecond)
	if got := len(s.svc.Popups()); got != 0 {
		t.Errorf("%d popups stay after a reload while choosing", got)
	}
}

func TestTheNotificationsOfTheCalendarLayOut(t *testing.T) {
	for name, labels := range map[string][3]string{"short": {"Accept", "Maybe", "Decline"}, "long": {"Accepteren", "Misschien", "Afwijzen"}} {
		t.Run(name, func(t *testing.T) { layOut(t, name, labels) })
	}
}

func layOut(t *testing.T, name string, labels [3]string) {
	if testbuild.Race {
		t.Skip("the race detector draws nothing")
	}
	treetest.BundledIcons(t, "calendar/resources/"+calendarapi.ClientProgram+".svg")
	s := newSurface(t, config.DefaultsNotification())
	invitation := s.svc.Receive(notifications.Request{
		AppName: "Calendar", Summary: "Design review", Body: "Ana Silva invites you\nTomorrow 14:00 – 15:00 · Room 2", ExpireTimeout: -1,
		Actions: []string{"default", "Open", "accept", labels[0], "maybe", labels[1], "decline", labels[2]},
		Hints: ofCalendar(map[string]fdnotify.ActionLook{
			"accept": {Icon: symbolic.Check}, "maybe": {Icon: symbolic.CircleDot}, "decline": {Icon: symbolic.Close},
		}),
	})
	todo := s.remindOf("Call the printer", "Today 17:30 · Work", "done", "Done")
	reminder := s.remind("Standup with the team")
	s.sync()
	s.hover(s.card(reminder).Summary)
	size := widget.SizeWithin(s.host, widget.Size{W: surfaceW, H: surfaceH})
	d := treetest.NewFrames(treetest.DrawRaster)
	d.Start(t, s.host, size.W, size.H, 2*render.FractionalDenom, render.Color(0xff202020))
	d.Settle(t, 8)
	for _, id := range []uint32{invitation, todo, reminder} {
		card := s.card(id).Root.Bounds()
		for i, button := range treetest.All[*widget.Button](s.card(id).Actions) {
			at := button.Bounds()
			if at.Empty() || at.Intersect(card) != at {
				t.Errorf("button %d lies at %+v in %+v", i, at, card)
			}
			label := treetest.First[*widget.Label](t, button).Bounds()
			if label.Empty() || label.Intersect(at) != label {
				t.Errorf("the words of button %d lie at %+v in %+v", i, label, at)
			}
		}
	}
	windowtest.Goldens{}.Keep(t, windowtest.Shown(t, d, s.host.Bounds()), "shell-notifications-"+name)
}
