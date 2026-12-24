package bar

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Notification dropdown constants.
const (
	notifMaxVisibleItems = 3
	notifIconPx          = 32
	notifTimeTick        = 30 * time.Second
	// notifPageSize is how many notifications the dropdown reads at
	// once; scrolling within notifPageAhead px of the end reads the next.
	notifPageSize  = 50
	notifPageAhead = 200
)

func notifTimeLabel(age notifyview.Age) string {
	return notifyview.TimeLabel(age, "notification-dropdown")
}

// notificationView is the notification dropdown: the header (bell or
// muted bell, clear all), the do-not-disturb row, and the app groups or
// the empty state, following the service while open.
type notificationView struct {
	ctx  ModuleContext
	svc  *notifications.Service
	font render.Font
	px   float64
	// minter mints the activation tokens action presses carry.
	minter notifyui.TokenMinter
	popoverHook

	*widget.Box
	headerIcon, emptyIcon *widget.Icon
	clearAll              *widget.Button
	dnd                   *widget.Switch
	dndItem               *widget.Item
	syncing               bool
	// body is the content: the empty state, the error page, the read
	// alert and the list swap by visibility, no Stack.
	body      *widget.Box
	empty     *widget.StatusPage
	failed    *widget.StatusPage
	readAlert *widget.Alert
	scroll    *widget.Scroll
	list      *widget.Box
	groups    []*notifGroup
	// notifs is the history read so far, newest first; more reports
	// whether the last read came back full, so older ones may follow;
	// readErr is why the last read stopped short, nil when it did not.
	notifs  []*notifications.Notification
	more    bool
	readErr error

	*openFollow
	// pageOf reads the history; reads are v.reading's alone, off the loop.
	pageOf  func(before *notificationsipc.Key, limit int) ([]*notifications.Notification, error)
	reading uint64
	loading bool
}

func notificationDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &notificationView{ctx: ctx, svc: ctx.Notifications, font: font, px: px, minter: notifyui.Minter(ctx.App)}
	v.openFollow = newOpenFollow(ctx, v.follow)
	if v.svc != nil {
		v.pageOf = v.svc.Page
	}
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "notification-dropdown")

	clearLabel := widget.NewLabel(widget.TextFace{Font: font, Px: px}, shelllocale.T("notification-dropdown-clear-all"), 0)
	v.clearAll = dropdownButton(clearLabel, v.dismissAll, "notification-dropdown-clear-all", css.Ghost, css.Small)
	header, headerIcon := dropdownHeaderIcon(font, symbolic.Bell, shelllocale.T("notification-dropdown-title"), v.clearAll)
	v.headerIcon = headerIcon
	v.Append(header, false)

	dndCard, dndGroup := itemCard()
	dndCard.AddClass("notification-dropdown-dnd-row")
	dnd := widget.NewItem(font, shelllocale.T("notification-dropdown-dnd-label"), "")
	v.dndItem = dnd
	dnd.SetSmall(true)
	v.dnd = namedSwitch(shelllocale.T("notification-dropdown-dnd-label"), false)
	v.dnd.OnChanged = v.dndToggled
	dnd.AddAction(v.dnd)
	dndGroup.Append(dnd)

	empty, emptyIcon := widgets.EmptyStateIcon(widget.TextFace{Font: font, Px: px}, symbolic.Bell, shelllocale.T("notification-dropdown-empty-title"), shelllocale.T("notification-dropdown-empty-description"))
	v.emptyIcon = emptyIcon
	v.empty = empty
	v.list = widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	v.list.AddClass("notification-dropdown-groups")
	scroll := dropdownScroll(v.list, "notification-dropdown-scroll")
	v.scroll = scroll
	scroll.WatchRange(v.scrolled)
	v.failed = widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.Bell, shelllocale.T("notification-dropdown-error-title"), shelllocale.T("notification-dropdown-error-description"))
	v.failed.AddClass("notification-dropdown-error")
	v.failed.SetVisible(false)
	v.readAlert = widget.NewAlert(font, shelllocale.T("notification-dropdown-error-title"), "")
	v.readAlert.SetIcon(widget.NewThemeIcon(symbolic.Info, itemIconPx))
	v.readAlert.AddClass("notification-dropdown-read-alert")
	v.readAlert.SetVisible(false)
	v.body = dropdownContent("notification-dropdown-content")
	v.body.Append(dndCard, false)
	v.body.Append(empty, true)
	v.body.Append(v.failed, true)
	v.body.Append(v.readAlert, false)
	v.body.Append(scroll, true)
	v.Append(v.body, true)

	return v
}

// NavigateFocus is the centre's arrow keys: Up and Down step from a
// notification's title row to the one listed before or after it,
// staying on the first and the last, and from any other control move
// as the dashboard's do.
func (v *notificationView) NavigateFocus(target widget.Widget, k widget.KeyAction) widget.Widget {
	step, stepping := rowSteps[k]
	rows := v.itemRows()
	at := slices.Index(rows, target)
	if !stepping || at < 0 {
		return navigateArrows(v.Box, v.scroll, target, k)
	}
	next := rows[min(max(at+step, 0), len(rows)-1)]
	scrollToControl(v.scroll, next)
	return next
}

// dropdownFocus is the newest notification's title row, which a
// dropdown opened from the keyboard starts on.
func (v *notificationView) dropdownFocus() widget.Widget {
	if rows := v.itemRows(); len(rows) > 0 {
		return rows[0]
	}
	return nil
}

// rowSteps are the keys stepping between notifications, and which way.
var rowSteps = map[widget.KeyAction]int{widget.KeyUp: -1, widget.KeyDown: 1}

// itemRows are the title rows of the notifications listed that take
// the keyboard, in the order they show.
func (v *notificationView) itemRows() []widget.Widget {
	var rows []widget.Widget
	for _, g := range v.groups {
		if !g.expanded {
			continue
		}
		for _, it := range g.items {
			if widget.Describe(it.main).Focusable {
				rows = append(rows, it.main)
			}
		}
	}
	return rows
}

// syncDND follows the do-not-disturb state: the switch (without
// writing back) and the bell icons.
func (v *notificationView) syncDND() {
	var focus notificationsipc.Focus
	if v.svc != nil {
		focus = v.svc.Focus()
	}
	on := focus.On
	v.dndItem.SetDescription(focusText(focus))
	v.syncing = true
	v.dnd.SetOn(on)
	v.syncing = false
	icon := symbolic.Bell
	if on {
		icon = symbolic.BellOff
	}
	v.headerIcon.SetThemeName(icon)
	v.emptyIcon.SetThemeName(icon)
}

func (v *notificationView) dndToggled(on bool) {
	if v.syncing || v.svc == nil {
		return
	}
	v.svc.SetDND(on)
}

// dismissAll leaves the loop to the store write and a closed signal per
// notification; the history's change comes back to rebuild.
func (v *notificationView) dismissAll() {
	if v.svc != nil {
		v.svc.Detach(v.svc.DismissAll)
	}
}

func (v *notificationView) dismiss(id uint32) {
	v.svc.Close(id, notifications.Dismissed)
}

// rebuild rereads the history as deep as the dropdown has read it,
// at least a page, after a change.
func (v *notificationView) rebuild() {
	if v.pageOf == nil {
		v.regroup()
		return
	}
	v.readInto(nil, max(notifPageSize, len(v.notifs)))
}

// readInto reads up to n notifications older than the last of kept, off the
// loop, and shows kept and them; a read that a newer one replaced shows nothing.
func (v *notificationView) readInto(kept []*notifications.Notification, n int) {
	v.reading++
	asked := v.reading
	v.loading = true
	mountOffLoop(v.ctx, func() {
		more, err := readNotifPages(v.pageOf, &kept, n)
		show := func() {
			if asked != v.reading {
				return
			}
			v.loading = false
			v.notifs, v.more, v.readErr = kept, more, err
			v.regroup()
		}
		returnToLoop(v.ctx, show)
	})
}

// readNotifPages appends up to n notifications older than the last of notifs, a
// page at a time, reporting whether more may follow, or the error that
// stopped the read with what it read before.
func readNotifPages(pageOf func(*notificationsipc.Key, int) ([]*notifications.Notification, error), notifs *[]*notifications.Notification, n int) (bool, error) {
	more := false
	for n > 0 {
		var before *notificationsipc.Key
		if len(*notifs) > 0 {
			k := (*notifs)[len(*notifs)-1].Key()
			before = &k
		}
		limit := min(n, notificationsipc.MaxPage)
		page, err := pageOf(before, limit)
		if err != nil {
			err = fmt.Errorf("notification dropdown: reading the history: %w", err)
			log.Print(err)
			return false, err
		}
		*notifs = append(*notifs, page...)
		more = len(page) == limit
		if !more {
			return false, nil
		}
		n -= limit
	}
	return more, nil
}

// scrolled reads the next page once the list scrolls near its end.
func (v *notificationView) scrolled() {
	r := v.scroll.AxisRange(widget.Column)
	if !v.more || !r.Overflows() || r.Offset < r.Max()-notifPageAhead {
		return
	}
	v.ctx.Invoke(v.loadMore)
}

// loadMore reads the next page into the groups.
func (v *notificationView) loadMore() {
	if !v.more || v.loading {
		return
	}
	v.readInto(slices.Clone(v.notifs), notifPageSize)
}

// regroup reconciles the groups with what has been read: stale groups
// go, existing ones take their new notifications (keeping their
// expansion and every item still showing its notification), new ones
// are added, and the list takes the newest-first order, moving the
// groups it keeps. A failed read shows the error page when nothing was read, and
// the read alert over what was.
func (v *notificationView) regroup() {
	notifs := v.notifs
	failed := v.readErr != nil
	v.clearAll.SetVisible(len(notifs) > 0)
	v.empty.SetVisible(len(notifs) == 0 && !failed)
	v.failed.SetVisible(len(notifs) == 0 && failed)
	v.readAlert.SetVisible(len(notifs) > 0 && failed)
	v.scroll.SetVisible(len(notifs) > 0)
	byApp := make(map[string]*notifGroup, len(v.groups))
	for _, g := range v.groups {
		byApp[g.app] = g
	}
	next := make([]*notifGroup, 0, len(v.groups))
	for _, data := range notifyui.GroupBy(notifs, notifyui.AppKey) {
		g, ok := byApp[data.Key]
		if ok {
			g.update(data.Notifs)
		} else {
			g = newNotifGroup(v, data)
		}
		next = append(next, g)
	}
	v.groups = next
	want := make([]widget.Widget, len(next))
	for i, g := range next {
		want[i] = g
	}
	notifyui.Reconcile(notifyui.BoxChildren(v.list), want)
}

func (v *notificationView) refreshTimes() {
	for _, g := range v.groups {
		for _, it := range g.items {
			it.refreshTime()
		}
	}
}

// follow rebuilds on history changes, syncs DND, and refreshes the
// relative times every 30s, until the dropdown closes.
func (v *notificationView) follow(life context.Context) {
	v.syncDND()
	v.rebuild()
	if v.svc == nil {
		return
	}
	history, stopHistory := v.svc.HistoryChanges()
	rebuilds := feed.NewLatest(v.ctx.Invoke, func(struct{}) {
		if life.Err() == nil {
			v.rebuild()
		}
	})
	v.ctx.Go(func() {
		defer stopHistory()
		for {
			select {
			case <-life.Done():
				return
			case _, ok := <-history:
				if !ok {
					return
				}
				rebuilds.Give(struct{}{})
			}
		}
	})
	events, stop := v.svc.Subscribe()
	v.ctx.Go(func() {
		defer stop()
		tick := time.NewTicker(notifTimeTick)
		defer tick.Stop()
		for {
			select {
			case <-life.Done():
				return
			case <-tick.C:
				v.ctx.Invoke(v.refreshTimes)
			case ev, ok := <-events:
				if !ok {
					return
				}
				if ev.Kind == notifications.EventDnd {
					v.ctx.Invoke(v.syncDND)
				}
			}
		}
	})
}

// notifGroup: lys-ui's card whose header Item
// (the app's icon and name, the newest summary while collapsed, the
// count, clear, and the chevron) toggles the group, over the visible
// items and the "N more" link.
type notifGroup struct {
	*widget.Box
	view     *notificationView
	app      string
	expanded bool
	notifs   []*notifications.Notification
	items    []*notifItem
	overflow int

	head      *widget.Item
	icon      *widget.Icon
	count     *widget.Badge
	chevron   *widget.Icon
	itemsBox  *widget.Box
	list      *widget.ItemGroup
	moreRow   *widget.Box
	moreLabel *widget.Label
}

func newNotifGroup(v *notificationView, data notifyui.Group) *notifGroup {
	g := &notifGroup{view: v, app: data.Key, expanded: true, Box: widget.NewBox(widget.Column, 0, 0)}
	g.AddClass(css.Card, "notification-dropdown-group")

	appName := data.Key
	if appName == "" {
		appName = shelllocale.T("notification-dropdown-unknown-app")
	}
	// The whole header is the click target; its actions (the clear
	// button) keep their own clicks.
	g.head = widget.NewItem(v.font, appName, "")
	g.head.SetSmall(true)
	g.head.SetEllipsize(true)
	g.head.AddClass("notification-dropdown-group-header")
	g.icon = widget.NewThemeIcon(notifyview.FallbackIcon, itemIconPx)
	g.head.SetMedia(g.icon, widget.MediaTile)
	g.head.SetOnActivate(g.toggle)
	g.count = widget.NewBadge(v.font, "")
	g.count.SetVariant(widget.BadgeSecondary)
	g.count.AddClass("notification-dropdown-group-count")
	g.head.AddAction(g.count)
	clear := widget.MenuItem{Label: shelllocale.T("notification-dropdown-group-clear"), OnClick: g.clear}
	clearLabel := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, clear.Label, 0)
	g.head.AddAction(dropdownButton(clearLabel, clear.OnClick, "notification-dropdown-group-clear", css.Ghost, css.Small))
	g.chevron = widget.NewThemeIcon(symbolic.ChevronUp, itemIconPx)
	g.head.AddAction(g.chevron)
	g.Append(widget.NewContextMenu(v.font, g.head, clear), false)

	g.itemsBox = widget.NewBox(widget.Column, 0, 0)
	g.itemsBox.AddClass("notification-dropdown-group-items")
	g.list = widget.NewItemGroup()
	g.itemsBox.Append(g.list, false)
	g.moreLabel = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	g.moreRow = itemBody()
	g.moreRow.Append(dropdownButton(g.moreLabel, g.showAll, "notification-dropdown-group-more", css.Link, css.Small), false)
	g.itemsBox.Append(g.moreRow, false)
	g.Append(g.itemsBox, false)

	g.update(data.Notifs)
	return g
}

// update refreshes the group icon (always the mapped one of the newest)
// and reconciles the items by Key: an item still showing its very
// notification stays, read again from the store or not.
func (g *notifGroup) update(notifs []*notifications.Notification) {
	g.icon.SetThemeName(notifyui.ResolveIcon(config.IconSourceMapped, notifs[0]).Name)
	g.notifs = notifs
	g.count.SetText(strconv.Itoa(len(notifs)))
	g.count.SetVisible(len(notifs) > 1)
	limit := notifMaxVisibleItems
	if len(g.items) > notifMaxVisibleItems {
		limit = len(notifs)
	}
	visible := notifs[:min(len(notifs), limit)]
	g.overflow = len(notifs) - len(visible)
	shown := make(map[notificationsipc.Key]*notifItem, len(g.items))
	for _, it := range g.items {
		shown[it.n.Key()] = it
	}
	items := make([]*notifItem, len(visible))
	for i, n := range visible {
		it, ok := shown[n.Key()]
		if !ok {
			it = newNotifItem(g.view, n)
		}
		items[i] = it
	}
	g.setItems(items)
	g.sync()
}

// setItems makes items the group's rows, in order, moving the ones it
// keeps; an unchanged list touches nothing.
func (g *notifGroup) setItems(items []*notifItem) {
	if slices.Equal(g.items, items) {
		return
	}
	g.items = items
	rows := make([]widget.Widget, len(items))
	for i, it := range items {
		rows[i] = it
	}
	g.list.SetItems(rows...)
}

// sync follows expanded and overflow.
func (g *notifGroup) sync() {
	g.itemsBox.SetVisible(g.expanded)
	if g.expanded {
		g.head.SetDescription("")
	} else {
		g.head.SetDescription(g.notifs[0].Summary)
	}
	if g.expanded {
		g.chevron.SetThemeName(symbolic.ChevronUp)
	} else {
		g.chevron.SetThemeName(symbolic.ChevronDown)
	}
	g.moreLabel.SetText(shelllocale.T("notification-dropdown-group-more", i18n.Int("count", int64(g.overflow))))
	g.moreRow.SetVisible(g.overflow > 0)
}

// toggle expands or collapses the group: collapsing drops back to the
// default cap.
func (g *notifGroup) toggle() {
	g.expanded = !g.expanded
	if !g.expanded && len(g.items) > notifMaxVisibleItems {
		g.setItems(g.items[:notifMaxVisibleItems:notifMaxVisibleItems])
		g.overflow = len(g.notifs) - notifMaxVisibleItems
	}
	g.sync()
}

func (g *notifGroup) showAll() {
	items := slices.Clip(g.items)
	for _, n := range g.notifs[len(g.items):] {
		items = append(items, newNotifItem(g.view, n))
	}
	g.setItems(items)
	g.overflow = 0
	g.sync()
}

// clear is ClearGroup, off the loop as dismissAll is.
func (g *notifGroup) clear() {
	ids := make([]uint32, len(g.notifs))
	for i, n := range g.notifs {
		ids[i] = n.ID
	}
	svc := g.view.svc
	svc.Detach(func() { svc.Dismiss(ids) })
}

// notifItem is the notification as lys-ui's Item
// (its icon, the summary, the relative time and the dismiss button)
// over the two-line body and the non-default actions in rows of three.
// A default action makes the item a control that closes the dropdown
// and invokes it.
type notifItem struct {
	*widget.Box
	view *notificationView
	n    *notifications.Notification
	main *widget.Item
	time *widget.Label
	// look shows the attachment in Quick Look, nil without one.
	look func()
}

// itemIcon builds the item's icon: an unloadable file picture falls
// back to the themed bell and reports
// whether the glyph still draws a picture, so it sits bare, without
// the media tile, only when the file actually shows.
func itemIcon(icon notifyview.Icon, size int, icons *widgets.FileIcons, fileShows func()) (*widget.Icon, bool) {
	return notifyview.NewIcon(icon, size, icons, fileShows), icon.File == "" && notifyview.IsFileIcon(icon)
}

func newNotifItem(v *notificationView, n *notifications.Notification) *notifItem {
	it := &notifItem{view: v, n: n, Box: widget.NewBox(widget.Column, 0, 0)}
	it.AddClass("notification-dropdown-item", notifyview.UrgencyClass(n.Urgency))

	it.main = widget.NewItem(v.font, n.Summary, "")
	it.main.SetSmall(true)
	it.main.SetEllipsize(true)
	it.main.AddClass("notification-dropdown-item-main")
	icon := notifyui.ResolveIcon(v.ctx.Config.Notification.IconSource, n)
	size := itemIconPx
	if notifyview.IsFileIcon(icon) {
		size = notifIconPx
	}
	var glyph *widget.Icon
	glyph, isFile := itemIcon(icon, size, v.ctx.fileIcons(), func() {
		if glyph != nil {
			glyph.AddClass("file-icon")
			it.main.SetMedia(glyph, widget.MediaBare)
		}
	})
	glyph.AddClass("notification-dropdown-item-icon")
	frame := widget.MediaTile
	if isFile || (icon.File != "" && glyph.Name() == icon.File) {
		frame = widget.MediaBare
		glyph.AddClass("file-icon")
	}
	it.main.SetMedia(glyph, frame)
	it.time = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	it.time.AddClass("notification-dropdown-item-time", css.Caption, css.DimLabel)
	it.main.AddAction(it.time)
	attachment, looker := notifyview.Attachment(icon, n.ImagePath), notifyview.Looker("notification dropdown", v.ctx.NotificationLook)
	if look := notifyview.LookButton(attachment, looker, itemIconPx); look != nil {
		it.main.AddAction(look)
		it.look = look.OnClick
	}
	id := n.ID
	commands := notifyui.Commands{Open: it.invokeDefault, Action: it.invoke, Look: it.look, Dismiss: func() { v.dismiss(id) }, DismissLabel: shelllocale.T("notification-dropdown-item-dismiss")}
	it.main.AddAction(ghostIconButton(widget.NewThemeIcon(symbolic.Close, itemIconPx), commands.DismissLabel, commands.Dismiss, "notification-dropdown-item-dismiss"))
	content := widget.NewBox(widget.Column, 0, 0)
	it.Append(widget.NewContextMenuFunc(v.font, content, func() []widget.MenuItem { return notifyui.Menu(it.n, commands) }), false)
	// A default action makes the item open on a click anywhere its
	// buttons and body links do not take, and on the title row's
	// keyboard activation.
	if _, ok := n.DefaultAction(); ok {
		it.main.AddClass("notification-dropdown-item-default")
		it.SetCursorName(xcursor.ShapePointer)
		it.main.SetOnActivate(it.invokeDefault)
		it.SetOnClickWithin(it.invokeDefault)
	}
	content.Append(it.main, false)

	body := itemBody()
	if n.Body != "" {
		text := widget.NewRichLabel(widget.TextFace{Font: v.font, Px: v.px}, notifyview.BodyMarkup(n.Body), 0)
		text.SetVariants(app.FontVariantsOf(v.font))
		text.AddClass("notification-dropdown-item-body", css.DimLabel)
		text.SetWrap(true)
		text.SetEllipsize(widget.EllipsizeEnd)
		text.SetMaxLines(2)
		text.OnLinkClick = it.openLink
		body.Append(text, false)
	}
	if percent, ok := n.Progress.Percent(); ok {
		bar := widget.NewProgressBar(float64(percent) / 100)
		bar.AddClass("notification-dropdown-item-progress")
		body.Append(bar, false)
	}
	if actions := it.actionRows(); actions != nil {
		body.Append(actions, false)
	}
	if len(body.Children()) > 0 {
		content.Append(body, false)
	}
	it.refreshTime()
	return it
}

// actionRows are the notification's action buttons, nil without
// visible actions.
func (it *notifItem) actionRows() widget.Widget {
	visible := notifyui.VisibleActions(it.n)
	if len(visible) == 0 {
		return nil
	}
	v := it.view
	gap := widget.Current().Spacing / 2
	box := widget.NewBox(widget.Column, gap, 0)
	box.AddClass("notification-dropdown-item-actions")
	for chunk := range slices.Chunk(visible, notifyview.ActionsPerRow) {
		// The homogeneous row: a column-homogeneous grid gives every
		// button the widest button's width, gtk Box homogeneous's
		// equal shares.
		row := widget.NewGrid(gap, 0)
		row.SetColumnHomogeneous(true)
		row.AddClass("notification-dropdown-item-action-row")
		for i, a := range chunk {
			label := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, a.Label, 0)
			label.SetAlignment(render.AlignCenter)
			key := a.ID
			btn := dropdownButton(label, func() { it.invoke(key) }, "notification-dropdown-item-action-btn", css.Outline, css.Small)
			row.Attach(btn, i, 0, 1, 1)
		}
		box.Append(row, false)
	}
	return box
}

// invoke runs an action with a token from the press and dismisses the
// notification (invoke, then dismiss, resident or not).
func (it *notifItem) invoke(key string) {
	svc, id := it.view.svc, it.n.ID
	notifyui.WithActivationToken(it.view.minter, func(token string) {
		mountOffLoop(it.view.ctx, func() { invokeAndDismiss(svc, id, key, token) })
	})
}

// invokeAndDismiss runs a notification's action with the token its
// press minted and dismisses it, resident or not.
func invokeAndDismiss(svc *notifications.Service, id uint32, key, token string) {
	svc.InvokeAction(id, key, token)
	svc.Close(id, notifications.Dismissed)
}

// invokeDefault closes the dropdown first: the default action usually
// raises another window.
func (it *notifItem) invokeDefault() {
	it.view.popdown()
	it.invoke(notifymodel.DefaultActionID)
}

// InterceptKey is Space on the item's title row showing what it tells
// of in Quick Look, closing the dropdown first, when the notification
// offers that; every other key, and Space on its buttons, goes through.
func (it *notifItem) InterceptKey(target widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	if a != widget.KeySpace || mods != 0 || target != widget.Widget(it.main) {
		return false
	}
	if _, ok := it.n.LookAction(); !ok {
		return false
	}
	it.view.popdown()
	it.invoke(notifymodel.LookActionID)
	return true
}

func (it *notifItem) refreshTime() {
	it.time.SetText(notifTimeLabel(notifyview.RelativeTime(it.view.ctx.Clock.Now(), it.n.Added)))
}

// openLink opens a body link with a token from the click; only web and
// mail links open.
func (it *notifItem) openLink(href string) {
	if !notifyui.OpenableLink(href) {
		log.Printf("notifications: not opening %q: only http, https and mailto links open", href)
		return
	}
	it.view.popdown()
	notifyui.WithActivationToken(it.view.minter, func(token string) {
		mountOffLoop(it.view.ctx, func() {
			if err := it.view.ctx.OpenTarget(href, token); err != nil {
				log.Printf("notifications: open %s: %v", href, err)
			}
		})
	})
}
