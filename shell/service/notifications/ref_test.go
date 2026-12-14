package notifications

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type answered struct{ ref, key, token string }

func answering(s *Service) *[]answered {
	var got []answered
	s.AnswerRefsWith(func(ref, key, token string) { got = append(got, answered{ref, key, token}) })
	return &got
}

func referring(ref string) Request {
	return Request{AppName: "lys-shell", Summary: "New mail", Actions: []string{notifymodel.DefaultActionID, "Open", notifymodel.LookActionID, "Quick Look"}, Hints: map[string]dbus.Variant{notifymodel.RefHint: dbus.MakeVariant(ref)}}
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
