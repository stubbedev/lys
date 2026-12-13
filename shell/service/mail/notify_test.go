package mail

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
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
}

func (d *pressingDaemon) Notify(_ string, _ uint32, _, _, _ string, actions []string, _ map[string]dbus.Variant, _ int32) (uint32, *dbus.Error) {
	d.mu.Lock()
	d.actions = append(d.actions, actions)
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

func TestADesktopNotificationOffersTheMailActionsAndReportsThePressed(t *testing.T) {
	cases := map[string]struct {
		press [][]any
		want  Reply
	}{
		"clicked":          {[][]any{{"ActivationToken", uint32(9), "tok-9"}, {"ActionInvoked", uint32(9), "default"}}, Reply{Action: ActionOpen, Token: "tok-9"}},
		"clicked unminted": {[][]any{{"ActionInvoked", uint32(9), "default"}}, Reply{Action: ActionOpen}},
		"marked read":      {[][]any{{"ActionInvoked", uint32(9), "mark-read"}}, Reply{Action: ActionMarkRead}},
		"archived":         {[][]any{{"ActionInvoked", uint32(9), "archive"}}, Reply{Action: ActionArchive}},
		"closed":           {[][]any{{"NotificationClosed", uint32(9), uint32(2)}}, Reply{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			n, d := notifierPressing(t, c.press...)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			reply, err := n.Ask(ctx, Note{Summary: "Ada", Body: "Lunch", Icon: "mail-unread"})
			if err != nil || reply != c.want {
				t.Errorf("reply %+v, %v; want %v", reply, err, c.want)
			}
			want := []string{"default", i18n.T("mail-notification-open"), "mark-read", i18n.T("mail-mark-read"), "archive", i18n.T("mail-archive")}
			if got := d.offered(); len(got) != 1 || !slices.Equal(got[0], want) {
				t.Errorf("offered %q, want open, mark read and archive", got)
			}
		})
	}
}

func TestADesktopNotificationRefusesAnActionItDidNotOffer(t *testing.T) {
	n, _ := notifierPressing(t, []any{"ActionInvoked", uint32(9), "delete"})
	reply, err := n.Ask(context.Background(), Note{Summary: "Ada"})
	if err == nil || !strings.Contains(err.Error(), `"delete"`) || reply != (Reply{}) {
		t.Errorf("an action not offered = %+v, %v; want an error naming it", reply, err)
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
