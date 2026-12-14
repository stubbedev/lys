package bar

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/notifications"
)

// keyedCentre is the notification centre over svc's notifications,
// held in a popover's content and laid out under a router focused on
// its first notification.
func keyedCentre(t *testing.T, svc *notifications.Service) (ModuleContext, *notificationView, *widget.Router, *fakePopover) {
	t.Helper()
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	pop := &fakePopover{}
	r := &widget.Router{}
	checkOnLoopOf(t, ctx, func() error {
		v.attachPopover(pop)
		root := widget.NewBox(widget.Column, 0, 0)
		root.Append(v, true)
		widget.SizeWithin(root, widget.Size{W: 380, H: 900})
		root.Arrange(render.Rect{W: 380, H: 900})
		r.Root = root
		return r.SetFocus(v.dropdownFocus())
	})
	return ctx, v, r, pop
}

// invocations records the actions svc's notifications are invoked
// with, as "id action".
type invocations struct {
	mu  sync.Mutex
	got []string
}

func (in *invocations) follow(svc *notifications.Service) {
	svc.SetEmitter(func(member string, args ...any) {
		if strings.HasSuffix(member, ".ActionInvoked") {
			in.mu.Lock()
			defer in.mu.Unlock()
			in.got = append(in.got, fmt.Sprint(args...))
		}
	})
}

func (in *invocations) has(want string) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return slices.Contains(in.got, want)
}

func (in *invocations) list() []string {
	in.mu.Lock()
	defer in.mu.Unlock()
	return slices.Clone(in.got)
}

var mailActions = []string{"default", "Open", notifymodel.LookActionID, "Quick Look"}

// The arrows step through the notifications in the order the centre
// lists them, newest first, staying on the first and the last.
func TestTheCentresArrowsStepThroughTheNotificationsInOrder(t *testing.T) {
	svc := newNotifTestService(t)
	first := svc.Receive(notifications.Request{AppName: "mail", Summary: "First", Actions: mailActions})
	second := svc.Receive(notifications.Request{AppName: "mail", Summary: "Second", Actions: mailActions})
	third := svc.Receive(notifications.Request{AppName: "mail", Summary: "Third", Actions: mailActions})
	ctx, v, r, _ := keyedCentre(t, svc)
	doOnLoopOf(ctx, func() {
		ids := func() uint32 {
			for _, g := range v.groups {
				for _, it := range g.items {
					if widget.Widget(it.main) == r.Focused() {
						return it.n.ID
					}
				}
			}
			return 0
		}
		var got []uint32
		for _, k := range []widget.KeyAction{widget.KeyUp, widget.KeyDown, widget.KeyDown, widget.KeyDown, widget.KeyUp} {
			r.KeyAction(k, 0)
			got = append(got, ids())
		}
		if want := []uint32{third, second, first, first, second}; !slices.Equal(got, want) {
			t.Errorf("the arrows stepped through %v, want %v", got, want)
		}
	})
}

// Space on a new-mail notification's row shows it in Quick Look
// through its look action and closes the centre; on a notification
// without one, or on a button of the row, it does not.
func TestSpaceOnANewMailNotificationShowsItInQuickLook(t *testing.T) {
	svc := newNotifTestService(t)
	plain := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"default", "Open"}})
	mail := svc.Receive(notifications.Request{AppName: "mail", Summary: "Lunch", Actions: mailActions})
	var in invocations
	in.follow(svc)
	ctx, v, r, pop := keyedCentre(t, svc)
	items := map[uint32]*notifItem{}
	for _, g := range v.groups {
		for _, it := range g.items {
			items[it.n.ID] = it
		}
	}
	doOnLoopOf(ctx, func() {
		if err := r.SetFocus(findByClass(items[mail], "notification-dropdown-item-dismiss")); err != nil {
			t.Fatal(err)
		}
		if items[mail].InterceptKey(r.Focused(), widget.KeySpace, 0) {
			t.Error("Space on the dismiss button showed the notification in Quick Look")
		}
		if items[plain].InterceptKey(items[plain].main, widget.KeySpace, 0) {
			t.Error("Space on a notification without a look action was taken for Quick Look")
		}
		if pop.dismissed != 0 {
			t.Errorf("keys not taken closed the centre %d times", pop.dismissed)
		}
		if err := r.SetFocus(items[mail].main); err != nil {
			t.Fatal(err)
		}
		r.KeyAction(widget.KeySpace, 0)
	})
	want := fmt.Sprint(mail, notifymodel.LookActionID)
	waittest.Until(t, func() bool { return in.has(want) }, "the look action from Space")
	if pop.dismissed != 1 {
		t.Errorf("Space closed the centre %d times, want 1", pop.dismissed)
	}
	if got := in.list(); len(got) != 1 {
		t.Errorf("Space invoked %q, want only the look action", got)
	}
}
