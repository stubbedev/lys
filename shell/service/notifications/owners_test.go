package notifications

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func transient(app string, replaces uint32) Request {
	return Request{
		AppName: app, Summary: "now", ReplacesID: replaces, ExpireTimeout: -1,
		Actions: []string{"default", "Open"}, Hints: map[string]dbus.Variant{"transient": dbus.MakeVariant(true)},
	}
}

func invoked(s *Service) *[]uint32 {
	var ids []uint32
	s.SetEmitter(func(signal string, args ...any) {
		if signal == fdnotify.ActionInvoked.Name() {
			ids = append(ids, args[0].(uint32))
		}
	})
	return &ids
}

func TestATransientNotificationIsKnownWhileItsPopupShows(t *testing.T) {
	show := func(s *Service) uint32 { return s.Receive(transient("app", 0)) }
	for _, c := range []struct {
		name  string
		reach func(s *Service) uint32
		known bool
	}{
		{"shown", show, true},
		{"replaced while shown", func(s *Service) uint32 { return s.Receive(transient("app", show(s))) }, true},
		{"timed out", func(s *Service) uint32 { id := show(s); advance(s, time.Hour); return id }, false},
		{"dismissed", func(s *Service) uint32 { id := show(s); s.DismissPopup(id); return id }, false},
		{"released with no time left", func(s *Service) uint32 {
			id := show(s)
			s.InhibitPopup(id)
			s.timers[id].duration = 0
			s.ReleasePopup(id)
			return id
		}, false},
		{"held back by do-not-disturb", func(s *Service) uint32 { s.SetDND(true); return show(s) }, false},
		{"held back in the place of one that shows", func(s *Service) uint32 {
			id := s.Receive(Request{AppName: "app", Summary: "kept", ExpireTimeout: -1})
			s.SetDND(true)
			return s.Receive(transient("app", id))
		}, true},
		{"held back in the place of one that showed", func(s *Service) uint32 {
			id := s.Receive(Request{AppName: "app", Summary: "kept", ExpireTimeout: -1})
			s.SetDND(true)
			s.Receive(transient("app", id))
			advance(s, time.Hour)
			return id
		}, false},
		{"one of the history whose popup timed out", func(s *Service) uint32 {
			id := s.Receive(Request{AppName: "app", Summary: "kept", ExpireTimeout: -1})
			advance(s, time.Hour)
			return id
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newTestService(t)
			id := c.reach(s)
			if got := s.Receive(transient("app", id)); (got == id) != c.known {
				t.Errorf("replacing %d gave %d; known: want %v", id, got, c.known)
			}
			s = newTestService(t)
			ids := invoked(s)
			id = c.reach(s)
			s.InvokeAction(id, "default", "")
			if (len(*ids) == 1) != c.known {
				t.Errorf("the app was told of actions on %v; known: want %v", *ids, c.known)
			}
		})
	}
}

func TestTransientNotificationsLeaveNothingBehind(t *testing.T) {
	for _, dnd := range []bool{false, true} {
		for _, n := range []int{10, 100} {
			s := newTestService(t)
			s.SetDND(dnd)
			for range n {
				s.Receive(transient("app", 0))
			}
			advance(s, time.Hour)
			if len(s.owners) != 0 || len(s.timers) != 0 || len(s.Popups()) != 0 {
				t.Errorf("%d transient notifications, do-not-disturb %v, left %d owners, %d timers and %d popups", n, dnd, len(s.owners), len(s.timers), len(s.Popups()))
			}
		}
	}
}
