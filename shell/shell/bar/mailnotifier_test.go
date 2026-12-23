package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/notifications"
)

func TestMailNotificationsOnLysShellsDaemonAreAnsweredFromTheDaemon(t *testing.T) {
	notifs := notifications.NewService(fakeclock.New())
	var pressed []string
	notifier := mailNotifier(notifs, nil, func(ref, key, token string) { pressed = append(pressed, ref+" "+key+" "+token) })
	if _, ok := notifier.(mail.DesktopNotifier); !ok {
		t.Fatalf("the notifier is %T, want one that posts and leaves the answer to the daemon", notifier)
	}
	id := notifs.Receive(notifications.Request{AppName: "Mail", Summary: "Alice", Actions: []string{notifymodel.LookActionID, "Quick Look"}, Hints: map[string]dbus.Variant{fdnotify.RefHint: dbus.MakeVariant("lys-mail:message:7")}})
	notifs.InvokeAction(id, notifymodel.LookActionID, "tok")
	if want := []string{"lys-mail:message:7 quick-look tok"}; !slices.Equal(pressed, want) {
		t.Errorf("pressed %q, want %q", pressed, want)
	}
}

func TestMailNotificationsOnAnotherDaemonWaitForTheirPress(t *testing.T) {
	notifier := mailNotifier(nil, nil, func(string, string, string) {})
	if _, ok := notifier.(mail.WaitingNotifier); !ok {
		t.Errorf("the notifier is %T, want one that waits for the press", notifier)
	}
}
