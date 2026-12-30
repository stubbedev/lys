package notifications

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func hint(key string, v any) map[string]dbus.Variant {
	return map[string]dbus.Variant{key: dbus.MakeVariant(v)}
}

func TestTheServerAdvertisesHyperlinksAndInlineReply(t *testing.T) {
	bus := dbustest.Start(t)
	svc := newTestService(t)
	server, err := Serve(bus.Conn(t), svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Release)
	var caps []string
	if err := bus.Conn(t).Object(fdnotify.Interface, fdnotify.Path).Call(fdnotify.Interface+".GetCapabilities", 0).Store(&caps); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"body-hyperlinks", "inline-reply"} {
		if !slices.Contains(caps, want) {
			t.Errorf("GetCapabilities = %v, missing %s", caps, want)
		}
	}
}

func TestTheValueHintIsAProgressFromZeroToAHundred(t *testing.T) {
	none := func(ImageData) (string, bool) { return "", false }
	for v, want := range map[any]uint8{int32(40): 40, uint32(80): 80, int32(-5): 0, int32(250): 100, byte(7): 7, int64(100): 100} {
		got, ok := decodeHints(hintsOf(t, hint(fdnotify.ProgressHint, v)), none).progress.Percent()
		if !ok || got != want {
			t.Errorf("value %T(%v) = %d %v, want %d", v, v, got, ok, want)
		}
	}
	for _, v := range []any{"40", 4.0, true} {
		if _, ok := decodeHints(hintsOf(t, hint(fdnotify.ProgressHint, v)), none).progress.Percent(); ok {
			t.Errorf("value %T(%v) read as a progress", v, v)
		}
	}
	if _, ok := decodeHints(hintsOf(t, nil), none).progress.Percent(); ok {
		t.Error("no value hint read as a progress")
	}
}

func TestAStackTagReplacesTheSameAppsNotification(t *testing.T) {
	for _, key := range []string{stackTagDunst, stackTagCanonical} {
		s := newTestService(t)
		first := s.Receive(Request{AppName: "volume", Summary: "Volume 40%", Hints: hint(key, "vol")})
		second := s.Receive(Request{AppName: "volume", Summary: "Volume 50%", Hints: hint(key, "vol")})
		other := s.Receive(Request{AppName: "brightness", Summary: "Brightness 50%", Hints: hint(key, "vol")})
		untagged := s.Receive(Request{AppName: "volume", Summary: "Muted"})
		if first != second {
			t.Errorf("%s: the same tag from the same app got ids %d and %d", key, first, second)
		}
		if other == first || untagged == first {
			t.Errorf("%s: another app's tag or an untagged notification replaced %d", key, first)
		}
		if got := s.Count(); got != 3 {
			t.Errorf("%s: history holds %d rows, want 3 (one per tag and app, plus the untagged one)", key, got)
		}
		if p := s.Popups(); len(p) != 3 || p[2].Summary != "Volume 50%" {
			t.Errorf("%s: popups = %v", key, p)
		}
	}
}

func TestAStackTagIsOfTheProgramWhateverItIsCalled(t *testing.T) {
	s := newTestService(t)
	tagged := func(name, entry string) uint32 {
		hints := hint(stackTagCanonical, "sync")
		hints[fdnotify.DesktopEntryHint] = dbus.MakeVariant(entry)
		return s.Receive(Request{AppName: name, Summary: "Read", Hints: hints})
	}
	first := tagged("Calendar", "org.example.calendar")
	if got := tagged("Agenda", "org.example.calendar"); got != first {
		t.Errorf("under another name it got id %d, not %d", got, first)
	}
	if got := tagged("Kalender", "org.example.other"); got == first {
		t.Error("the tag of another program replaced it")
	}
}

func TestAStackTagSurvivesTheStore(t *testing.T) {
	st, _ := openTestStore(t)
	s := newService(t)
	s.UseClock(fakeclock.New())
	if err := s.AttachStore(st); err != nil {
		t.Fatal(err)
	}
	h := hint(stackTagDunst, "dl")
	h[fdnotify.ProgressHint] = dbus.MakeVariant(int32(30))
	id := s.Receive(Request{AppName: "files", Summary: "Copying", Hints: h})
	s.FlushWrites(5 * time.Second)
	n, err := st.Find(id)
	if err != nil || n == nil {
		t.Fatalf("Find = %v, %v", n, err)
	}
	if p, set := n.Progress.Percent(); !set || p != 30 || n.StackTag != "dl" {
		t.Errorf("stored = progress %d %v, tag %q", p, set, n.StackTag)
	}
}

func TestAReplyIsSentAsNotificationRepliedToARealClient(t *testing.T) {
	bus := dbustest.Start(t)
	svc := newTestService(t)
	server, err := Serve(bus.Conn(t), svc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Release)
	client := bus.Conn(t)
	signals, _ := dbusxtest.Signals(t, client, 8, dbus.WithMatchInterface(fdnotify.Interface))
	obj := client.Object(fdnotify.Interface, fdnotify.Path)
	var chat, plain uint32
	if err := obj.Call(fdnotify.Interface+".Notify", 0, "chat", uint32(0), "", "Ada", "lunch?", []string{notifymodel.InlineReplyActionID, "Reply"}, hint("x-kde-reply-placeholder-text", "Reply to Ada"), int32(-1)).Store(&chat); err != nil {
		t.Fatal(err)
	}
	if err := obj.Call(fdnotify.Interface+".Notify", 0, "mail", uint32(0), "", "New mail", "", []string{}, map[string]dbus.Variant{}, int32(-1)).Store(&plain); err != nil {
		t.Fatal(err)
	}
	if svc.Reply(plain, "hi") {
		t.Error("a notification without inline-reply took a reply")
	}
	if !svc.Reply(chat, "hi") {
		t.Fatal("the reply was refused")
	}
	var got []string
	for len(got) < 2 {
		switch sig := waittest.For(t, signals, "the reply and close signals"); sig.Name {
		case fdnotify.Interface + ".NotificationReplied":
			if sig.Body[0] != chat || sig.Body[1] != "hi" {
				t.Errorf("NotificationReplied%v", sig.Body)
			}
			got = append(got, "replied")
		case fdnotify.Interface + ".NotificationClosed":
			if sig.Body[0] != chat || sig.Body[1] != uint32(Dismissed) {
				t.Errorf("NotificationClosed%v", sig.Body)
			}
			got = append(got, "closed")
		}
	}
	if !slices.Equal(got, []string{"replied", "closed"}) {
		t.Errorf("signals = %v, want the reply then the close", got)
	}
}
