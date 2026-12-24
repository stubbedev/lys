package notifications

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

type answered struct{ ref, key, token string }

func answering(s *Service) *[]answered {
	var got []answered
	s.AnswerRefsWith(func(ref, key, token string) { got = append(got, answered{ref, key, token}) })
	return &got
}

func referring(ref string) Request {
	return Request{AppName: identity.Name, Summary: "New mail", Actions: []string{notifymodel.DefaultActionID, "Open", notifymodel.LookActionID, "Quick Look"}, Hints: map[string]dbus.Variant{fdnotify.RefHint: dbus.MakeVariant(ref)}}
}

func TestDismissRefClosesOnlyNotificationsAboutThatReference(t *testing.T) {
	s := newTestService(t)
	first := s.Receive(referring("lys-mail:message:7"))
	second := s.Receive(referring("lys-mail:message:8"))
	other := s.Receive(Request{AppName: "app", Summary: "unrelated"})
	s.DismissRef("lys-mail:message:7")
	settle(s)
	got := notifyIDs(t, s)
	if got[first] || !got[second] || !got[other] {
		t.Fatalf("after DismissRef the history holds %v, want only %d and %d", got, second, other)
	}
	s.DismissRef("lys-mail:message:404")
	s.DismissRef("")
	if got := notifyIDs(t, s); len(got) != 2 || !got[second] || !got[other] {
		t.Fatalf("an unmatched DismissRef changed the history: %v", got)
	}
}

func notifyIDs(t *testing.T, s *Service) map[uint32]bool {
	t.Helper()
	page, err := s.Page(nil, notificationsipc.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[uint32]bool, len(page))
	for _, n := range page {
		out[n.ID] = true
	}
	return out
}

func TestAnActionOnANotificationWithAReferenceIsAnsweredFromIt(t *testing.T) {
	s := newTestService(t)
	got := answering(s)
	id := s.Receive(referring("lys-mail:message:7"))
	s.InvokeAction(id, notifymodel.LookActionID, "tok")
	if want := []answered{{"lys-mail:message:7", notifymodel.LookActionID, "tok"}}; !slices.Equal(*got, want) {
		t.Errorf("answered %v, want %v", *got, want)
	}
}

func TestAnActionOnANotificationWithoutAReferenceIsLeftToItsSender(t *testing.T) {
	s := newTestService(t)
	got := answering(s)
	id := s.Receive(Request{AppName: "app", Summary: "hi", Actions: []string{"reply", "Reply"}})
	s.InvokeAction(id, "reply", "")
	s.InvokeAction(9999, notifymodel.LookActionID, "")
	if len(*got) != 0 {
		t.Errorf("answered %v, want nothing: no reference to answer from", *got)
	}
}

func TestAStoredNotificationsReferenceIsAnsweredAfterARestart(t *testing.T) {
	st, path := openTestStore(t)
	first := newStoredService(t, st)
	id := first.Receive(referring("lys-mail:message:7"))
	if err := first.Shutdown(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	second := newStoredService(t, reopened)
	got := answering(second)
	second.InvokeAction(id, notifymodel.DefaultActionID, "")
	settle(second)
	if want := []answered{{"lys-mail:message:7", notifymodel.DefaultActionID, ""}}; !slices.Equal(*got, want) {
		t.Errorf("after a restart answered %v, want %v", *got, want)
	}
}
