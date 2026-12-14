package mail

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/shell/internal/desktopnotify"
)

type pressingDaemon struct {
	conn  *dbus.Conn
	press [][]any

	mu      sync.Mutex
	actions [][]string
	about   []string
}

func (d *pressingDaemon) Notify(_ string, _ uint32, _, _, _ string, actions []string, hints map[string]dbus.Variant, _ int32) (uint32, *dbus.Error) {
	d.mu.Lock()
	d.actions = append(d.actions, actions)
	if ref, ok := hints[notifymodel.RefHint].Value().(string); ok {
		d.about = append(d.about, ref)
	}
	d.mu.Unlock()
	if len(actions) > 0 {
		go func() {
			time.Sleep(20 * time.Millisecond)
			for _, sig := range d.press {
				_ = d.conn.Emit(fdnotify.Path, fdnotify.Interface+"."+sig[0].(string), sig[1:]...)
			}
		}()
	}
	return 9, nil
}

func (d *pressingDaemon) offered() [][]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.actions)
}

func (d *pressingDaemon) refs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.about)
}

func notifierPressing(t *testing.T, press ...[]any) (DesktopNotifier, *pressingDaemon) {
	t.Helper()
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	d := &pressingDaemon{conn: conn, press: press}
	if err := conn.Export(d, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	return DesktopNotifier{Sender: desktopnotify.NewSender(bus.Conn(t))}, d
}

// mailActions are the actions every new-mail notification offers.
func mailActions() []string {
	return []string{"default", i18n.T("mail-notification-open"), "mark-read", i18n.T("mail-mark-read"), "archive", i18n.T("mail-archive")}
}

func TestOfferingPostsTheMailActionsAndTheMessageWithoutWaiting(t *testing.T) {
	n, d := notifierPressing(t)
	if err := n.Offer(context.Background(), Note{Summary: "Ada", Body: "Lunch", Ref: refOf(7)}); err != nil {
		t.Fatal(err)
	}
	if got := d.offered(); len(got) != 1 || !slices.Equal(got[0], mailActions()) {
		t.Errorf("offered %q, want open, mark read and archive", got)
	}
	if got := d.refs(); !slices.Equal(got, []string{"lys-mail:message:7"}) {
		t.Errorf("the notifications are about %q, want message 7", got)
	}
}

func TestAWaitingNotifierHandsThePressToTheService(t *testing.T) {
	cases := map[string]struct {
		press [][]any
		want  []press
	}{
		"clicked":          {[][]any{{"ActivationToken", uint32(9), "tok-9"}, {"ActionInvoked", uint32(9), "default"}}, []press{{"default", "tok-9"}}},
		"clicked unminted": {[][]any{{"ActionInvoked", uint32(9), "default"}}, []press{{"default", ""}}},
		"archived":         {[][]any{{"ActionInvoked", uint32(9), "archive"}}, []press{{"archive", ""}}},
		"closed":           {[][]any{{"NotificationClosed", uint32(9), uint32(2)}}, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			n, _ := notifierPressing(t, c.press...)
			var got []press
			w := WaitingNotifier{DesktopNotifier: n, Pressed: func(ref, key, token string) {
				if ref != refOf(7) {
					t.Errorf("pressed on %q, want message 7", ref)
				}
				got = append(got, press{key, token})
			}}
			if err := w.Offer(context.Background(), Note{Summary: "Ada", Ref: refOf(7)}); err != nil {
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
	if got := d.offered(); len(got) != 1 || len(got[0]) != 0 {
		t.Errorf("offered %q, want no actions", got)
	}
}
