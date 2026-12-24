package mail

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fdnotify/fdnotifytest"
)

func notifierPressing(t *testing.T, press ...fdnotifytest.Signal) (DesktopNotifier, *fdnotifytest.Daemon) {
	t.Helper()
	bus, d := fdnotifytest.StartDaemon(t, press...)
	return DesktopNotifier{Sender: desktopnotify.NewSender(bus.Conn(t))}, d
}

func offeredActions(d *fdnotifytest.Daemon) [][]string {
	var out [][]string
	for _, n := range d.Notifications() {
		out = append(out, n.Actions)
	}
	return out
}

func offeredRefs(d *fdnotifytest.Daemon) []string {
	var out []string
	for _, n := range d.Notifications() {
		if ref, ok := n.Hints[fdnotify.RefHint].Value().(string); ok {
			out = append(out, ref)
		}
	}
	return out
}

// mailActions are the actions every new-mail notification offers.
func mailActions() []string {
	return []string{"default", shelllocale.T("mail-notification-open"), "mark-read", shelllocale.T("mail-mark-read"), "archive", shelllocale.T("mail-archive")}
}

func TestOfferingPostsTheMailActionsAndTheMessageWithoutWaiting(t *testing.T) {
	n, d := notifierPressing(t)
	if err := n.Offer(context.Background(), Note{Summary: "Ada", Body: "Lunch", Ref: RefOf(7)}); err != nil {
		t.Fatal(err)
	}
	if got := offeredActions(d); len(got) != 1 || !slices.Equal(got[0], mailActions()) {
		t.Errorf("offered %q, want open, mark read and archive", got)
	}
	if got := offeredRefs(d); !slices.Equal(got, []string{"lys-mail:message:7"}) {
		t.Errorf("the notifications are about %q, want message 7", got)
	}
}

func TestAWaitingNotifierHandsThePressToTheService(t *testing.T) {
	cases := map[string]struct {
		press []fdnotifytest.Signal
		want  []press
	}{
		"clicked":          {[]fdnotifytest.Signal{fdnotifytest.Emit("ActivationToken", fdnotifytest.DaemonID, "tok-9"), fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "default")}, []press{{"default", "tok-9"}}},
		"clicked unminted": {[]fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "default")}, []press{{"default", ""}}},
		"archived":         {[]fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "archive")}, []press{{"archive", ""}}},
		"closed":           {[]fdnotifytest.Signal{fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(2))}, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			n, _ := notifierPressing(t, c.press...)
			var got []press
			w := WaitingNotifier{DesktopNotifier: n, Pressed: func(ref, key, token string) {
				if ref != RefOf(7) {
					t.Errorf("pressed on %q, want message 7", ref)
				}
				got = append(got, press{key, token})
			}}
			if err := w.Offer(context.Background(), Note{Summary: "Ada", Ref: RefOf(7)}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("pressed %v, want %v", got, c.want)
			}
		})
	}
}

func TestACountOnlyNotificationOffersNoActions(t *testing.T) {
	n, d := notifierPressing(t)
	if err := n.Tell(context.Background(), Note{Summary: "Work", Body: "3 new messages"}); err != nil {
		t.Fatal(err)
	}
	if got := offeredActions(d); len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("offered %q, want no actions", got)
	}
}
