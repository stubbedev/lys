package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

var notifDropdownSize = widget.Size{W: 425, H: 725}

func notifHistoryHas(t *testing.T, svc *notifications.Service, id uint32) bool {
	t.Helper()
	return slices.ContainsFunc(notifytest.History(t, svc), func(n *notifications.Notification) bool { return n.ID == id })
}

func TestNotificationDropdownItemContextMenu(t *testing.T) {
	svc := newNotifTestService(t)
	mailID := svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail"})
	chatID := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"reply", "Reply", "default", "Open"}})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	chat, mail := v.groups[0].items[0], v.groups[1].items[0]

	var chatMenu, chatKeyMenu, mailMenu, headerMenu []widget.MenuItem
	doOnLoopOf(ctx, func() {
		chatMenu = menutest.RightClick(t, v, chat.main, notifDropdownSize)
		chatKeyMenu = menutest.MenuKey(t, v, chat.main, notifDropdownSize)
		mailMenu = menutest.RightClick(t, v, mail.main, notifDropdownSize)
		headerMenu = menutest.RightClick(t, v, findByClass(v, "dropdown-header").(widget.Boundser), notifDropdownSize)
	})
	dismiss := shelllocale.T("notification-dropdown-item-dismiss")
	want := []string{shelllocale.T("notification-open"), "Reply", shelllocale.T("notification-look"), "", dismiss}
	if got := menutest.Labels(chatMenu); !slices.Equal(got, want) {
		t.Fatalf("the chat menu = %q, want %q", got, want)
	}
	if got := menutest.Labels(chatKeyMenu); !slices.Equal(got, want) {
		t.Errorf("the Menu key opened %q, want %q", got, want)
	}
	if menutest.Entry(t, chatMenu, shelllocale.T("notification-look")).Enabled() {
		t.Error("Quick Look is enabled for a notification attaching nothing")
	}
	if !menutest.Entry(t, chatMenu, shelllocale.T("notification-open")).Enabled() {
		t.Error("Open is disabled for a notification with a default action")
	}
	if menutest.Entry(t, mailMenu, shelllocale.T("notification-open")).Enabled() {
		t.Error("Open is enabled for a notification without a default action")
	}
	if headerMenu != nil {
		t.Errorf("a right click on the header opened %q", menutest.Labels(headerMenu))
	}

	doOnLoopOf(ctx, func() { menutest.Choose(t, mailMenu, dismiss) })
	waitHeadless(t, v.ctx.loop, "the mail group gone", func() bool { return len(v.groups) == 1 })
	if notifHistoryHas(t, svc, mailID) {
		t.Error("Dismiss left the notification in the history")
	}
	doOnLoopOf(ctx, func() { menutest.Choose(t, chatMenu, "Reply") })
	waitHeadless(t, v.ctx.loop, "the invoked chat gone", func() bool { return len(v.groups) == 0 })
	if notifHistoryHas(t, svc, chatID) {
		t.Error("the Reply entry left the notification in the history")
	}
}

func TestNotificationDropdownGroupContextMenu(t *testing.T) {
	svc := newNotifTestService(t)
	for range 2 {
		svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail"})
	}
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	var items []widget.MenuItem
	doOnLoopOf(ctx, func() { items = menutest.RightClick(t, v, v.groups[0].head, notifDropdownSize) })
	clear := shelllocale.T("notification-dropdown-group-clear")
	if got := menutest.Labels(items); !slices.Equal(got, []string{clear}) {
		t.Fatalf("the group menu = %q", got)
	}
	doOnLoopOf(ctx, func() { menutest.Choose(t, items, clear) })
	waitHeadless(t, v.ctx.loop, "the empty state", func() bool { return v.empty.Visible() })
}
