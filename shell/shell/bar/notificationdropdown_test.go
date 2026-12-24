package bar

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func TestNotifTimeLabel(t *testing.T) {
	if got := notifTimeLabel(notifyview.Age{Unit: notifyview.AgeJustNow}); got != shelllocale.T("notification-dropdown-time-just-now") {
		t.Errorf("just now = %q", got)
	}
	if got := notifTimeLabel(notifyview.Age{Unit: notifyview.AgeMinutes, Count: 5}); got != shelllocale.T("notification-dropdown-time-minutes-ago", i18n.Str("minutes", "5")) {
		t.Errorf("minutes = %q", got)
	}
	if got := notifTimeLabel(notifyview.Age{Unit: notifyview.AgeHours, Count: 3}); got != shelllocale.T("notification-dropdown-time-hours-ago", i18n.Str("hours", "3")) {
		t.Errorf("hours = %q", got)
	}
	if got := notifTimeLabel(notifyview.Age{Unit: notifyview.AgeDays, Count: 12}); got != shelllocale.T("notification-dropdown-time-days-ago", i18n.Str("days", "12")) {
		t.Errorf("days = %q", got)
	}
}

func newNotifTestService(t *testing.T) *notifications.Service {
	t.Helper()
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	svc := notifytest.NewService(t)
	svc.SetDND(false)
	return svc
}

func TestNotificationDropdownEmptyAndDND(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	if !v.empty.Visible() || v.scroll.Visible() || v.clearAll.Visible() {
		t.Errorf("no service: empty shown %v, list shown %v, clear all shown %v", v.empty.Visible(), v.scroll.Visible(), v.clearAll.Visible())
	}

	svc := newNotifTestService(t)
	ctx.Notifications = svc
	v = openView(t, ctx, notificationDropdown).(*notificationView)
	if !v.empty.Visible() || v.scroll.Visible() || v.headerIcon.Name() != symbolic.Bell {
		t.Errorf("empty service: empty shown %v, list shown %v, icon %q", v.empty.Visible(), v.scroll.Visible(), v.headerIcon.Name())
	}
	// The switch writes DND; the service's change comes back as the
	// muted bells without writing again.
	doOnLoopOf(ctx, func() { v.dnd.SetOn(true) })
	if !svc.DND() {
		t.Fatal("the switch did not enable DND")
	}
	waitHeadless(t, v.ctx.loop, "the muted bells", func() bool {
		return v.headerIcon.Name() == symbolic.BellOff && v.emptyIcon.Name() == symbolic.BellOff
	})
	// A service-side change moves the switch.
	svc.SetDND(false)
	waitHeadless(t, v.ctx.loop, "the switch off", func() bool { return !v.dnd.On() })
	if svc.DND() {
		t.Error("syncing the switch wrote DND back")
	}
}

func TestNotificationDropdownGroups(t *testing.T) {
	svc := newNotifTestService(t)
	for range 5 {
		svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail", Body: "<b>body</b> text"})
	}
	chat := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"reply", "Reply", "default", "Open"}})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)

	if !v.scroll.Visible() || v.empty.Visible() || !v.clearAll.Visible() || len(v.groups) != 2 {
		t.Fatalf("list shown %v, empty shown %v, %d groups", v.scroll.Visible(), v.empty.Visible(), len(v.groups))
	}
	chatGroup, mail := v.groups[0], v.groups[1]
	if chatGroup.app != "chat" || mail.app != "mail" {
		t.Fatalf("groups = %q, %q; want the newest app first", chatGroup.app, mail.app)
	}
	if chatGroup.count.Visible() || !mail.count.Visible() || mail.count.Text() != "5" {
		t.Errorf("counts: chat shown %v, mail %q", chatGroup.count.Visible(), mail.count.Text())
	}
	if len(mail.items) != notifMaxVisibleItems || mail.overflow != 2 || !mail.moreRow.Visible() {
		t.Errorf("mail: %d items, overflow %d", len(mail.items), mail.overflow)
	}
	if mail.moreLabel.Text() != shelllocale.T("notification-dropdown-group-more", i18n.Int("count", 2)) {
		t.Errorf("more = %q", mail.moreLabel.Text())
	}

	// Show all, then collapse back to the cap.
	doOnLoopOf(ctx, mail.showAll)
	if len(mail.items) != 5 || mail.moreRow.Visible() {
		t.Errorf("show all: %d items, more shown %v", len(mail.items), mail.moreRow.Visible())
	}
	doOnLoopOf(ctx, mail.toggle)
	if mail.expanded || mail.itemsBox.Visible() || itemText(mail.head, "description") != "Mail" || len(mail.items) != notifMaxVisibleItems || mail.overflow != 2 {
		t.Errorf("collapse: expanded %v, %d items, overflow %d", mail.expanded, len(mail.items), mail.overflow)
	}
	doOnLoopOf(ctx, mail.toggle)

	// A new mail updates the group in place, keeping its widget, and
	// moves it to the top.
	svc.Receive(notifications.Request{AppName: "mail", Summary: "Newest"})
	waitHeadless(t, v.ctx.loop, "the regroup", func() bool { return len(v.groups) == 2 && v.groups[0] == mail })
	if mail.items[0].n.Summary != "Newest" || mail.count.Text() != "6" {
		t.Errorf("updated mail group: first %q count %q", mail.items[0].n.Summary, mail.count.Text())
	}

	// The chat item: a default action row and one visible action.
	item := chatGroup.items[0]
	main := item.main
	if !main.HasClass("notification-dropdown-item-default") {
		t.Error("the default action did not mark the row")
	}
	actions := findByClass(item, "notification-dropdown-item-actions").(*widget.Box)
	if rows := actions.Children(); len(rows) != 1 || len(rows[0].(*widget.Grid).Children()) != 1 {
		t.Errorf("action rows = %v, want one row with Reply", rows)
	}
	pop := &fakePopover{}
	doOnLoopOf(ctx, func() {
		v.attachPopover(pop)
		widget.SizeWithin(item, widget.Size{W: 360, H: 400})
		item.Arrange(render.Rect{W: 360, H: 400})
		routeClick(item, treetest.WithClass(main, "title")[0])
	})
	if pop.dismissed != 1 {
		t.Error("the default action did not close the dropdown")
	}
	waitHeadless(t, v.ctx.loop, "the chat group gone", func() bool { return len(v.groups) == 1 })
	for _, n := range notifytest.History(t, svc) {
		if n.ID == chat {
			t.Error("the invoked notification stayed")
		}
	}

	// Clearing the group empties the dropdown.
	doOnLoopOf(ctx, mail.clear)
	waitHeadless(t, v.ctx.loop, "the empty state", func() bool { return v.empty.Visible() && !v.scroll.Visible() })
	if v.clearAll.Visible() {
		t.Error("clear all stays without notifications")
	}
}

func TestNotificationItemBodyIconAndUrgency(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "firefox", Summary: "Download", Body: "a &amp; <b>b</b>", Hints: map[string]dbus.Variant{"urgency": dbus.MakeVariant(byte(2))}})
	svc.Receive(notifications.Request{AppName: "plain", Summary: "No body"})
	cfg := config.Defaults()
	cfg.Notification.IconSource = config.IconSourceMapped
	ctx := newTestContext(t, cfg)
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)

	var ff, plain *notifItem
	for _, g := range v.groups {
		switch g.app {
		case "firefox":
			ff = g.items[0]
		case "plain":
			plain = g.items[0]
		}
	}
	if !ff.HasClass("critical") || plain.HasClass("critical") || !plain.HasClass("normal") {
		t.Error("urgency classes")
	}
	body := findByClass(ff, "notification-dropdown-item-body").(*widget.RichLabel)
	if body.Text() != "a & b" || body.MaxLines() != 2 || !body.Wrap() {
		t.Errorf("body = %q (max lines %d, wrap %v)", body.Text(), body.MaxLines(), body.Wrap())
	}
	if findByClass(plain, "notification-dropdown-item-body") != nil || len(plain.Children()) != 1 {
		t.Error("an empty body still shows a label")
	}
	icon := findByClass(ff, "notification-dropdown-item-icon").(*widget.Icon)
	if icon.Name() != symbolic.LogoFirefox || icon.HasClass("file-icon") || len(treetest.WithClass(ff.main, "media")) != 1 {
		t.Errorf("mapped icon = %q, want the themed glyph on the media tile", icon.Name())
	}
	if ff.time.Text() != shelllocale.T("notification-dropdown-time-just-now") {
		t.Errorf("time = %q", ff.time.Text())
	}
	doOnLoopOf(ctx, func() {
		v.ctx.Clock = fakeWallAt(time.Now().Add(2 * time.Hour))
		v.refreshTimes()
	})
	if ff.time.Text() != shelllocale.T("notification-dropdown-time-hours-ago", i18n.Str("hours", "2")) {
		t.Errorf("refreshed time = %q", ff.time.Text())
	}
}

// TestNotificationGroupHeaderClickTargets pins the header's click
// split: the whole header item toggles the group, and the clear button
// inside it dismisses without toggling.
func TestNotificationGroupHeaderClickTargets(t *testing.T) {
	svc := newNotifTestService(t)
	for range 5 {
		svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail"})
	}
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	g := v.groups[0]
	header := g.head
	doOnLoopOf(ctx, func() {
		widget.SizeWithin(v, widget.Size{W: 425, H: 725})
		v.Arrange(render.Rect{W: 425, H: 725})
		routeClick(v, header)
		if g.expanded {
			t.Error("a header click did not collapse the group")
		}
		routeClick(v, header)
		if !g.expanded {
			t.Error("a second header click did not re-expand the group")
		}
		routeClick(v, findByClass(g, "notification-dropdown-group-clear"))
	})
	waitHeadless(t, v.ctx.loop, "the cleared group", func() bool { return len(v.groups) == 0 })
	if !g.expanded {
		t.Error("the clear button's click toggled the group")
	}
}

// clearableDropdown is a laid-out notification dropdown over a stored
// history of three mails and two chats, every one still popped up.
func clearableDropdown(t *testing.T) (*notificationView, *notifications.Service, notifytest.Store) {
	t.Helper()
	svc := newNotifTestService(t)
	st := notifytest.AttachStore(t, svc)
	for i := range 3 {
		svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail " + strconv.Itoa(i)})
	}
	for i := range 2 {
		svc.Receive(notifications.Request{AppName: "chat", Summary: "Chat " + strconv.Itoa(i)})
	}
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	doOnLoopOf(ctx, func() {
		widget.SizeWithin(v, widget.Size{W: 425, H: 725})
		v.Arrange(render.Rect{W: 425, H: 725})
	})
	return v, svc, st
}

// A click on the header's clear all empties the dropdown, the history,
// the store and the popups; a click on the header beside it clears
// nothing.
func TestNotificationDropdownClearAllClick(t *testing.T) {
	v, svc, st := clearableDropdown(t)
	title := treetest.WithClass(v.Children()[0], "title")[0]
	doOnLoopOf(v.ctx, func() { routeClick(v, title) })
	if svc.Count() != 5 || len(st.Stored(t)) != 5 || len(svc.Popups()) != 5 || len(v.groups) != 2 || !v.clearAll.Visible() {
		t.Fatalf("a click beside clear all: count %d, stored %d, popups %d, groups %d", svc.Count(), len(st.Stored(t)), len(svc.Popups()), len(v.groups))
	}

	doOnLoopOf(v.ctx, func() { routeClick(v, v.clearAll) })
	waitHeadless(t, v.ctx.loop, "the empty state", func() bool { return v.empty.Visible() && !v.scroll.Visible() && len(v.groups) == 0 })
	if v.clearAll.Visible() {
		t.Error("clear all stays without notifications")
	}
	if n := len(notifytest.History(t, svc)); n != 0 || svc.Count() != 0 {
		t.Errorf("history after clear all = %d (count %d)", n, svc.Count())
	}
	if n := len(st.Stored(t)); n != 0 {
		t.Errorf("store after clear all = %d", n)
	}
	if n := len(svc.Popups()); n != 0 {
		t.Errorf("popups after clear all = %d", n)
	}
}

// A group's clear takes its app's notifications out of the dropdown,
// the history, the store and the popups, and leaves the other app's.
func TestNotificationGroupClearRemovesOnlyItsApp(t *testing.T) {
	v, svc, st := clearableDropdown(t)
	var mail *notifGroup
	for _, g := range v.groups {
		if g.app == "mail" {
			mail = g
		}
	}
	doOnLoopOf(v.ctx, func() { routeClick(v, findByClass(mail, "notification-dropdown-group-clear")) })
	waitHeadless(t, v.ctx.loop, "the mail group gone", func() bool { return len(v.groups) == 1 })
	if v.groups[0].app != "chat" || len(v.groups[0].items) != 2 {
		t.Fatalf("left group %q with %d items, want chat with 2", v.groups[0].app, len(v.groups[0].items))
	}
	for name, left := range map[string][]*notifications.Notification{
		"history": notifytest.History(t, svc),
		"store":   st.Stored(t),
		"popups":  svc.Popups(),
	} {
		if len(left) != 2 || left[0].AppName != "chat" || left[1].AppName != "chat" {
			t.Errorf("%s after the mail clear = %v, want the two chats", name, left)
		}
	}
}

// The more row is a link button: a click shows the hidden items and
// hides the row.
func TestNotificationMoreRowShowsAll(t *testing.T) {
	svc := newNotifTestService(t)
	for range 5 {
		svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail"})
	}
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	g := v.groups[0]
	doOnLoopOf(ctx, func() {
		widget.SizeWithin(v, widget.Size{W: 425, H: 725})
		v.Arrange(render.Rect{W: 425, H: 725})
	})

	more, ok := findByClass(g, "notification-dropdown-group-more").(*widget.Button)
	if !ok || !more.HasClass(css.Link) || !g.moreRow.Visible() {
		t.Fatal("the overflow row is not a shown link button")
	}
	doOnLoopOf(ctx, func() { routeClick(v, more) })
	if len(g.items) != 5 || g.overflow != 0 || g.moreRow.Visible() {
		t.Errorf("the more click did not show all: %d items, overflow %d", len(g.items), g.overflow)
	}
}

// TestNotificationItemCursor pins the pointer on a default-action
// item, and no pointer without one; the actions sit in a homogeneous
// row.
func TestNotificationItemCursor(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"default", "Open", "reply", "Reply"}})
	svc.Receive(notifications.Request{AppName: "plain", Summary: "Quiet"})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)

	var chat, plain *notifItem
	for _, g := range v.groups {
		switch g.app {
		case "chat":
			chat = g.items[0]
		case "plain":
			plain = g.items[0]
		}
	}
	if widget.CursorNameOf(chat.main) != xcursor.ShapePointer {
		t.Error("the default-action item does not ask for the pointer")
	}
	if widget.CursorNameOf(plain.main) != "" {
		t.Error("an item without a default action asks for the pointer")
	}
	row := treetest.First[*widget.Grid](t, chat)
	if !row.ColumnHomogeneous() || len(row.Children()) != 1 {
		t.Errorf("the action row = homogeneous %v, %d buttons; want Reply alone", row.ColumnHomogeneous(), len(row.Children()))
	}
}

// TestNotificationItemFileIconFallsBack pins the icon's load failure:
// an unloadable file picture shows the themed bell and its
// tile never takes the file-icon class; a loadable one keeps the file
// icon and the class.
func TestNotificationItemFileIconFallsBack(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone.png")
	kept := filepath.Join(t.TempDir(), "kept.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatalf("png: %v", err)
	}
	if err := os.WriteFile(kept, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "a", Summary: "Gone", Hints: map[string]dbus.Variant{"image-path": dbus.MakeVariant(gone)}})
	svc.Receive(notifications.Request{AppName: "b", Summary: "Kept", Hints: map[string]dbus.Variant{"image-path": dbus.MakeVariant(kept)}})
	cfg := config.Defaults()
	cfg.Notification.IconSource = config.IconSourceAutomatic
	ctx := newTestContext(t, cfg)
	ctx.Notifications = svc
	var missIcon, keepIcon *widget.Icon
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	onHeadlessLoop(v.ctx.loop, func() bool {
		var missing, loaded *notifItem
		for _, g := range v.groups {
			switch g.app {
			case "a":
				missing = g.items[0]
			case "b":
				loaded = g.items[0]
			}
		}
		missIcon = findByClass(missing, "notification-dropdown-item-icon").(*widget.Icon)
		if missIcon.Name() != notifyview.FallbackIcon || missIcon.HasClass("file-icon") {
			t.Errorf("the unloadable file icon = %q (file-icon %v), want the bell", missIcon.Name(), missIcon.HasClass("file-icon"))
		}
		keepIcon = findByClass(loaded, "notification-dropdown-item-icon").(*widget.Icon)
		return true
	})
	waitHeadless(t, ctx.loop, "the loadable file shows, as a picture", func() bool {
		return keepIcon.Name() != notifyview.FallbackIcon && keepIcon.HasClass("file-icon")
	})
}

// The sized panel forwards the popover handle to content that acts on
// its popover, and ignores content that does not.
func TestPanelBoxForwardsThePopover(t *testing.T) {
	inner := &notificationView{Box: widget.NewBox(widget.Column, 0, 0)}
	pop := &fakePopover{}
	newPanelBox(inner, 0, 0).attachPopover(pop)
	inner.popdown()
	entry := widget.NewEntry(widget.TextFace{Font: testFont(t), Px: 12}, 0)
	inner.focus(entry)
	if pop.dismissed != 1 || pop.focused != entry {
		t.Errorf("forwarded: dismissed %d focused %v", pop.dismissed, pop.focused)
	}
	newPanelBox(widget.NewBox(widget.Column, 0, 0), 0, 0).attachPopover(pop) // ignored
	var unset popoverHook
	unset.popdown() // no popover yet: a no-op
	// A focus asked for before the popover exists lands on attach.
	unset.focus(entry)
	late := &fakePopover{}
	unset.attachPopover(late)
	if late.focused != entry {
		t.Error("the pending focus was lost")
	}
}

// TestNotificationItemDismissInsideADefaultActionRow pins the row's
// click split: the dismiss button inside a row with a default action
// dismisses, without invoking the action or closing the dropdown.
// Regression: the row was a button, a hit leaf, so its dismiss button
// could never be clicked.
func TestNotificationItemDismissInsideADefaultActionRow(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"default", "Open"}})
	var invoked []string
	svc.SetEmitter(func(member string, args ...any) {
		if strings.HasSuffix(member, ".ActionInvoked") {
			invoked = append(invoked, member)
		}
	})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	pop := &fakePopover{}
	item := v.groups[0].items[0]
	doOnLoopOf(ctx, func() {
		v.attachPopover(pop)
		widget.SizeWithin(item, widget.Size{W: 360, H: 400})
		item.Arrange(render.Rect{W: 360, H: 400})
		routeClick(item, findByClass(item, "notification-dropdown-item-dismiss"))
	})
	waittest.Until(t, func() bool { return len(notifytest.History(t, svc)) == 0 }, "the dismissal")
	if pop.dismissed != 0 || len(invoked) != 0 {
		t.Errorf("dismiss closed the dropdown (%d) or invoked %v", pop.dismissed, invoked)
	}
}

// TestANotificationItemOpensFromAClickOnItsBody pins the dropdown
// item's click target: a click on its body invokes the default action
// and closes the dropdown, as a click on its title row does; an item
// without a default action opens nothing from its body.
func TestANotificationItemOpensFromAClickOnItsBody(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "plain", Summary: "No default", Body: "nothing to open"})
	open := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Body: "are you there?", Actions: []string{"default", "Open"}})
	var invoked []string
	svc.SetEmitter(func(member string, args ...any) {
		if strings.HasSuffix(member, ".ActionInvoked") {
			invoked = append(invoked, fmt.Sprint(args...))
		}
	})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	pop := &fakePopover{}
	items := map[uint32]*notifItem{}
	for _, g := range v.groups {
		for _, it := range g.items {
			items[it.n.ID] = it
		}
	}
	click := func(it *notifItem) {
		doOnLoopOf(ctx, func() {
			widget.SizeWithin(it, widget.Size{W: 360, H: 400})
			it.Arrange(render.Rect{W: 360, H: 400})
			routeClick(it, findByClass(it, "notification-dropdown-item-body"))
		})
	}
	doOnLoopOf(ctx, func() { v.attachPopover(pop) })
	for id, it := range items {
		if id != open {
			click(it)
		}
	}
	if len(invoked) != 0 || pop.dismissed != 0 {
		t.Fatalf("a click on the body of an item without a default action invoked %v or closed the dropdown %d times", invoked, pop.dismissed)
	}
	click(items[open])
	want := fmt.Sprint(open, notifymodel.DefaultActionID)
	waittest.Until(t, func() bool { return slices.Contains(invoked, want) }, "the default action from a click on the body")
	if pop.dismissed != 1 {
		t.Errorf("a click on the body closed the dropdown %d times, want 1", pop.dismissed)
	}
}

// barMinter answers every token request with token and err.
type barMinter struct {
	token string
	err   error
}

func (m barMinter) RequestActivationToken(done func(string, error)) { done(m.token, m.err) }

// An action pressed in the dropdown carries the token minted from the
// press, announced right before the ActionInvoked; without
// xdg-activation the action goes alone.
func TestNotificationItemActionCarriesItsToken(t *testing.T) {
	svc := newNotifTestService(t)
	var seen []string
	svc.SetEmitter(func(member string, args ...any) {
		if !strings.HasSuffix(member, ".NotificationClosed") {
			seen = append(seen, strings.TrimPrefix(member, fdnotify.Interface+".")+fmt.Sprint(args...))
		}
	})
	first := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"reply", "Reply"}})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	doOnLoopOf(ctx, func() {
		v.minter = barMinter{token: "tok-3"}
		v.groups[0].items[0].invoke("reply")
	})
	waittest.Until(t, func() bool { return len(notifytest.History(t, svc)) == 0 }, "the action")
	if want := []string{"ActivationToken" + fmt.Sprint(first, "tok-3"), "ActionInvoked" + fmt.Sprint(first, "reply")}; !slices.Equal(seen, want) {
		t.Errorf("signals = %q, want %q", seen, want)
	}

	seen = nil
	second := svc.Receive(notifications.Request{AppName: "chat", Summary: "Again", Actions: []string{"reply", "Reply"}})
	waitHeadless(t, v.ctx.loop, "the new item", func() bool {
		return len(v.groups) == 1 && len(v.groups[0].items) == 1 && v.groups[0].items[0].n.ID == second
	})
	doOnLoopOf(ctx, func() {
		v.minter = barMinter{err: app.ErrActivationUnavailable}
		v.groups[0].items[0].invoke("reply")
	})
	if want := []string{"ActionInvoked" + fmt.Sprint(second, "reply")}; !slices.Equal(seen, want) {
		t.Errorf("without xdg-activation: %q, want %q", seen, want)
	}
}

// A body with no spaces to wrap at (a file path) wraps and ellipsizes
// inside its item instead of running out past the card.
func TestNotificationLongBodyStaysInItsItem(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	svc := newNotifTestService(t)
	ctx.Notifications = svc
	svc.Receive(notifications.Request{AppName: "shot", Summary: "Screenshot saved", Body: "/home/stubbe/Pictures/Screenshot_2026-10-25_16-04-33_with_a_long_unbroken_name.png"})
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	waitHeadless(t, v.ctx.loop, "the item", func() bool { return v.scroll.Visible() })
	checkOnLoopOf(t, ctx, func() error {
		rev := dropdownTree(v, ctx.Config)
		card := rev
		rev.SetRevealed(true)
		ctx.Theme.Attach(card)
		widget.SizeWithinAsChild(card, widget.Size{W: 425, H: 400})
		widget.ArrangeAsChild(card, render.Rect{W: 425, H: 400})
		item := treetest.WithClass(card, "notification-dropdown-item")[0].(widget.Boundser).Bounds()
		label := treetest.WithClass(card, "notification-dropdown-item-body")[0]
		body := label.(widget.Boundser).Bounds()
		if body.X+body.W > item.X+item.W {
			t.Errorf("the body %+v runs past its item %+v", body, item)
		}
		const W, H = 425, 400
		data := make([]byte, render.Stride(W)*H)
		label.Paint(render.NewScaled(data, render.Stride(W), W, H, render.DeviceScale{Num: 1, Denom: 1}))
		inked, outside := 0, 0
		for y := range H {
			for x := range W {
				if data[(y*W+x)*4+3] == 0 {
					continue
				}
				inked++
				if x >= body.X+body.W {
					outside++
				}
			}
		}
		if inked == 0 {
			return errors.New("the body painted nothing")
		}
		if outside != 0 {
			t.Errorf("the body inked %d pixels past its right edge x=%d", outside, body.X+body.W)
		}
		return nil
	})
}

// TestNotificationDropdownPagesTheHistory pins the paging: the dropdown
// reads a page, the next only when the list scrolls near its end, and
// a change rereads as deep as it had read.
func TestNotificationDropdownPagesTheHistory(t *testing.T) {
	svc := newNotifTestService(t)
	memory, err := notifypolicy.NewMemoryLimit(notifypolicy.MaxHistoryMemory)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetHistoryLimits(memory, notifypolicy.DefaultStoredLimit())
	const sent = 2*notifPageSize + 20
	for i := range sent {
		svc.Receive(notifications.Request{AppName: "app" + strconv.Itoa(i%4), Summary: "n"})
	}
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)

	read := func() int {
		n := 0
		for _, g := range v.groups {
			n += len(g.notifs)
		}
		return n
	}
	if len(v.notifs) != notifPageSize || read() != notifPageSize || !v.more {
		t.Fatalf("first read %d (grouped %d, more %v), want one page", len(v.notifs), read(), v.more)
	}
	if v.notifs[0].ID != sent {
		t.Errorf("newest read = %d, want %d", v.notifs[0].ID, sent)
	}
	// The groups collapse to a few items each: nothing overflows, so
	// nothing scrolls, and no page follows.
	doOnLoopOf(ctx, v.scrolled)
	if len(v.notifs) != notifPageSize {
		t.Errorf("a list that does not scroll read %d", len(v.notifs))
	}
	doOnLoopOf(ctx, v.loadMore)
	doOnLoopOf(ctx, v.loadMore)
	if len(v.notifs) != sent || v.more || read() != sent {
		t.Fatalf("after two more pages read %d (grouped %d, more %v), want all %d", len(v.notifs), read(), v.more, sent)
	}
	for i, n := range v.notifs {
		if n.ID != uint32(sent-i) {
			t.Fatalf("read[%d] = %d, want %d", i, n.ID, sent-i)
		}
	}
	doOnLoopOf(ctx, v.loadMore)
	if len(v.notifs) != sent {
		t.Errorf("past the end read %d", len(v.notifs))
	}
	svc.Receive(notifications.Request{AppName: "app0", Summary: "new"})
	waitHeadless(t, v.ctx.loop, "the same depth reread from the newest", func() bool {
		return len(v.notifs) == sent && v.notifs[0].ID == sent+1 && v.more
	})
}

// A reread of a history mostly past the in-memory window, read again
// from the store as new values, builds no item: an item matches its
// notification by Key, not by the value a read returned. A replacement
// of an entry only on disk builds that one item, showing its new text.
func TestNotificationCentreRereadsStoredEntriesWithoutBuilding(t *testing.T) {
	svc := newNotifTestService(t)
	notifytest.AttachStore(t, svc)
	memory, err := notifypolicy.NewMemoryLimit(notifypolicy.MinHistoryMemory)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetHistoryLimits(memory, notifypolicy.DefaultStoredLimit())
	const apps, sent = 10, 30
	ids := make([]uint32, sent)
	for i := range sent {
		ids[i] = svc.Receive(notifications.Request{AppName: "app" + strconv.Itoa(i%apps), Summary: "n" + strconv.Itoa(i)})
	}
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	items := func() map[*notifItem]bool { return onLoopOf(ctx, func() map[*notifItem]bool { return shownItems(v) }) }
	reread := func() {
		t.Helper()
		doOnLoopOf(ctx, v.rebuild)
		waitHeadless(t, v.ctx.loop, "the reread shown", func() bool { return !v.loading })
	}
	before := items()
	if len(before) != sent {
		t.Fatalf("the centre shows %d items, want all %d", len(before), sent)
	}
	reread()
	if got := builtItems(before, items()); got != 0 {
		t.Errorf("a reread built %d items, want 0", got)
	}

	stored := ids[0]
	svc.Receive(notifications.Request{AppName: "app0", ReplacesID: stored, Summary: "replaced"})
	waitHeadless(t, v.ctx.loop, "the replacement shown", func() bool {
		for it := range shownItems(v) {
			if it.n.ID == stored {
				return itemText(it.main, "title") == "replaced"
			}
		}
		return false
	})
	if got := builtItems(before, items()); got != 1 {
		t.Errorf("a replacement of a stored entry built %d items, want 1", got)
	}
}

// Both clears leave the loop free and the dropdown follows them at once,
// however long the bus takes; each app still gets its closed signal, and
// the other group's do not go out.
func TestNotificationClearsDoNotWaitForTheBus(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target func(*notificationView) widget.Widget
		done   func(*notificationView) bool
		closed int32
	}{
		{"clear all", func(v *notificationView) widget.Widget { return v.clearAll }, func(v *notificationView) bool { return len(v.groups) == 0 }, 5},
		{"group clear", func(v *notificationView) widget.Widget {
			for _, g := range v.groups {
				if g.app == "mail" {
					return findByClass(g, "notification-dropdown-group-clear")
				}
			}
			return nil
		}, func(v *notificationView) bool { return len(v.groups) == 1 && v.groups[0].app == "chat" }, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, svc, _ := clearableDropdown(t)
			release := make(chan struct{})
			releaseBus := sync.OnceFunc(func() { close(release) })
			t.Cleanup(releaseBus)
			var closed atomic.Int32
			svc.SetEmitter(func(string, ...any) {
				<-release
				closed.Add(1)
			})
			clicked := make(chan struct{})
			go func() {
				defer close(clicked)
				onHeadlessLoop(v.ctx.loop, func() bool {
					routeClick(v, tc.target(v))
					return true
				})
			}()
			waittest.For(t, clicked, "the click past the blocked bus")
			waitHeadless(t, v.ctx.loop, "the dropdown updated while the bus blocks", func() bool { return tc.done(v) })
			if got := closed.Load(); got != 0 {
				t.Errorf("%d signals before the bus took any", got)
			}
			releaseBus()
			waitHeadless(t, v.ctx.loop, "every closed signal", func() bool { return closed.Load() == tc.closed })
			time.Sleep(quietWindow)
			if got := closed.Load(); got != tc.closed {
				t.Errorf("closed signals = %d, want %d", got, tc.closed)
			}
		})
	}
}

// The dropdown rereads the history when it changes, not when only a
// popup left, and not after it closed.
func TestNotificationDropdownRereadsOnlyTheHistory(t *testing.T) {
	v, svc, _ := clearableDropdown(t)
	read := onHeadlessLoop(v.ctx.loop, func() *notifications.Notification { return v.notifs[0] })
	firstRead := onHeadlessLoop(v.ctx.loop, func() *[]*notifications.Notification { s := v.notifs; return &s })

	svc.DismissPopup(read.ID)
	svc.SetDND(true)
	t.Cleanup(func() { svc.SetDND(false) })
	waitHeadless(t, v.ctx.loop, "the feed caught up to the DND change", func() bool { return v.dnd.On() })
	if same := onHeadlessLoop(v.ctx.loop, func() bool { return &v.notifs[0] == &(*firstRead)[0] }); !same {
		t.Error("a popup leaving reread the history")
	}

	svc.Close(read.ID, notifications.Dismissed)
	waitHeadless(t, v.ctx.loop, "the reread", func() bool { return len(v.notifs) == 4 })

	closeView(v.ctx, v)
	svc.Receive(notifications.Request{AppName: "mail", Summary: "after"})
	time.Sleep(quietWindow)
	if got := onHeadlessLoop(v.ctx.loop, func() int { return len(v.notifs) }); got != 4 {
		t.Errorf("a closed dropdown reread the history: %d notifications", got)
	}
}

func TestNotificationDropdownReadsTheHistoryOffTheLoop(t *testing.T) {
	ctx, a := loopContext(t)
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "app", Summary: "one", ExpireTimeout: -1})
	ctx.Notifications = svc
	release := make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	var reads atomic.Int32
	loopGoroutine := make(chan struct{}, 1)
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	apptest.Until(t, a, "the first page shows", func() bool { return len(v.notifs) == 1 })
	apptest.On(a, func() bool {
		v.pageOf = func(before *notificationsipc.Key, limit int) ([]*notifications.Notification, error) {
			reads.Add(1)
			select {
			case loopGoroutine <- struct{}{}:
			default:
			}
			<-release
			return svc.Page(before, limit)
		}
		v.rebuild()
		return true
	})
	apptest.Answer(t, "the held read started", loopGoroutine)
	ran := make(chan struct{})
	a.Invoke(func() { close(ran) })
	apptest.Answer(t, "the loop ran while the read held", ran)
	if got := reads.Load(); got != 1 {
		t.Errorf("%d page reads for one rebuild, want 1", got)
	}
}

func TestReadNotifPagesReportsTheFailure(t *testing.T) {
	broken := errors.New("store unreadable")
	calls := 0
	pageOf := func(_ *notificationsipc.Key, limit int) ([]*notifications.Notification, error) {
		calls++
		if calls > 1 {
			return nil, broken
		}
		page := make([]*notifications.Notification, limit)
		for i := range page {
			page[i] = &notifications.Notification{ID: uint32(limit - i)}
		}
		return page, nil
	}
	var read []*notifications.Notification
	more, err := readNotifPages(pageOf, &read, notificationsipc.MaxPage+1)
	if !errors.Is(err, broken) || more {
		t.Errorf("more %v err %v, want the store's error and no more", more, err)
	}
	if len(read) != notificationsipc.MaxPage {
		t.Errorf("read %d, want the %d before the failure kept", len(read), notificationsipc.MaxPage)
	}
	read = nil
	calls = 0
	if more, err := readNotifPages(pageOf, &read, 5); err != nil || !more || len(read) != 5 {
		t.Errorf("a healthy full read: more %v err %v, %d read", more, err, len(read))
	}
}

func TestNotificationDropdownShowsAFailedRead(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail"})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	if v.failed.Visible() || v.readAlert.Visible() {
		t.Fatal("a healthy read shows a failure")
	}

	broken := errors.New("store unreadable")
	onHeadlessLoop(v.ctx.loop, func() bool {
		v.pageOf = func(*notificationsipc.Key, int) ([]*notifications.Notification, error) { return nil, broken }
		v.rebuild()
		return true
	})
	waitHeadless(t, v.ctx.loop, "the error page", func() bool { return v.failed.Visible() })
	if onHeadlessLoop(v.ctx.loop, func() bool { return v.empty.Visible() || v.scroll.Visible() || v.readAlert.Visible() }) {
		t.Error("a failed read with nothing read shows the empty state, the list or the alert")
	}
	if got := itemText(v.failed, "title"); got != shelllocale.T("notification-dropdown-error-title") {
		t.Errorf("the error page reads %q", got)
	}

	onHeadlessLoop(v.ctx.loop, func() bool {
		v.pageOf = svc.Page
		v.rebuild()
		return true
	})
	waitHeadless(t, v.ctx.loop, "the list back", func() bool { return v.scroll.Visible() && !v.failed.Visible() && !v.readAlert.Visible() })
}

func TestNotificationDropdownKeepsWhatItReadOverAFailedPage(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail"})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	broken := errors.New("store unreadable")
	onHeadlessLoop(v.ctx.loop, func() bool {
		v.pageOf = func(before *notificationsipc.Key, limit int) ([]*notifications.Notification, error) {
			if before != nil {
				return nil, broken
			}
			return svc.Page(before, limit)
		}
		v.more = true
		v.loadMore()
		return true
	})
	waitHeadless(t, v.ctx.loop, "the read alert", func() bool { return v.readAlert.Visible() })
	if onHeadlessLoop(v.ctx.loop, func() bool {
		return !v.scroll.Visible() || v.failed.Visible() || v.empty.Visible() || len(v.notifs) != 1
	}) {
		t.Error("a failed later page hides what was read")
	}
	if got := v.readAlert.Title(); got != shelllocale.T("notification-dropdown-error-title") {
		t.Errorf("alert = %q", got)
	}
}

func TestNotificationDropdownEmptyHistoryIsNotAFailure(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = newNotifTestService(t)
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	if !v.empty.Visible() || v.failed.Visible() || v.readAlert.Visible() {
		t.Errorf("empty history: empty %v, error page %v, alert %v", v.empty.Visible(), v.failed.Visible(), v.readAlert.Visible())
	}
}

func TestOnlyWebAndMailLinksOfAnItemOpenWithTheClicksToken(t *testing.T) {
	svc := newNotifTestService(t)
	svc.Receive(notifications.Request{AppName: "chat", Summary: "Link", Body: `see <a href="https://example.com/a">this</a>`})
	ctx := newTestContext(t, config.Defaults())
	ctx.Notifications = svc
	var opened []string
	ctx.OpenTarget = func(target, token string) error {
		opened = append(opened, target+"|"+token)
		return nil
	}
	v := openView(t, ctx, notificationDropdown).(*notificationView)
	doOnLoopOf(ctx, func() {
		v.minter = barMinter{token: "tok"}
		for _, href := range []string{"https://example.com/a", "file:///etc/passwd", "javascript:alert(1)", "mailto:ada@example.com"} {
			v.groups[0].items[0].openLink(href)
		}
	})
	if want := []string{"https://example.com/a|tok", "mailto:ada@example.com|tok"}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want the web and mail links only", opened)
	}
}
