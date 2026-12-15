package search

import (
	"context"
	"errors"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/sni"
)

// TrayMenus is the tray items and their menus (dbusmenu) as the launcher
// reads and drives them.
type TrayMenus interface {
	// Items are the tray items, in the tray's order.
	Items() []sni.Item
	// Item is the item key names, false once it left the tray.
	Item(key string) (sni.Item, bool)
	// MenuOpening tells the app its menu is about to show, not waiting
	// for its answer.
	MenuOpening(ctx context.Context, it sni.Item) error
	MenuLayout(ctx context.Context, it sni.Item) (sni.MenuItem, error)
	// MenuClicked sends the entry id dbusmenu's clicked Event.
	MenuClicked(ctx context.Context, it sni.Item, id int32) error
	// WatchMenu ticks on the item's menu changes until stop.
	WatchMenu(key string) (ticks <-chan struct{}, stop func())
	Activate(ctx context.Context, it sni.Item) error
	SecondaryActivate(ctx context.Context, it sni.Item) error
}

// trayPathSeparator joins an entry's path: `App › Submenu › Entry`.
const trayPathSeparator = " › "

// Tray offers each tray item's menu entries from two typed letters, as
// `App › Submenu › Entry`, and each item's own row with Activate and
// Secondary Activate. It reads every menu once as the panel opens and
// again only when the app says its menu changed.
type Tray struct{ tray TrayMenus }

// NewTray offers tray's items and menus.
func NewTray(tray TrayMenus) *Tray { return &Tray{tray: tray} }

// Live implements Live: Load publishes again as menus change.
func (*Tray) Live() {}

// Spec implements Provider.
func (*Tray) Spec() Spec { return Spec{Section: SectionTray, MinQuery: 2} }

// The rows' data.
type (
	trayItemRow  struct{ key, title string }
	trayEntryRow struct {
		key, app string
		id       int32
		toggle   sni.ToggleType
	}
)

// trayMenu is one item's rows as last read.
type trayMenu struct {
	item sni.Item
	rows []Entry
}

// Load implements Loader: the items' rows, published again each time an
// app announces its menu changed (LayoutUpdated, ItemsPropertiesUpdated),
// until the panel closes.
func (t *Tray) Load(ctx context.Context, publish func([]Entry)) {
	items := t.tray.Items()
	menus := make([]trayMenu, len(items))
	changed := make(chan int)
	for i, it := range items {
		menus[i] = trayMenu{item: it}
		if it.MenuPath == "" {
			continue
		}
		ticks, stop := t.tray.WatchMenu(it.Key())
		defer stop()
		go func() {
			for range ticks {
				select {
				case changed <- i:
				case <-ctx.Done():
					return
				}
			}
		}()
		if err := t.tray.MenuOpening(ctx, it); err != nil {
			logRead(ctx, "the tray menu of "+it.ID, err)
		}
		menus[i].rows = t.menuRows(ctx, it)
	}
	publish(trayEntries(menus))
	for {
		select {
		case <-ctx.Done():
			return
		case i := <-changed:
			menus[i].rows = t.menuRows(ctx, menus[i].item)
			publish(trayEntries(menus))
		}
	}
}

// trayEntries are every item's row and its menu's.
func trayEntries(menus []trayMenu) []Entry {
	var out []Entry
	for _, m := range menus {
		title := trayTitle(m.item)
		out = append(out, Entry{
			ID: "tray:" + m.item.Key(), Learn: "tray:" + m.item.ID, Title: title, Keywords: "tray status app",
			Icon: trayIcon(m.item), Data: trayItemRow{key: m.item.Key(), title: title},
		})
		out = append(out, m.rows...)
	}
	return out
}

// trayTitle is the name an item goes by: its title, else its id.
func trayTitle(it sni.Item) string {
	if it.Title != "" {
		return it.Title
	}
	return it.ID
}

// trayIcon is the item's themed icon, else the tray's.
func trayIcon(it sni.Item) launcher.Icon {
	if it.IconName != "" {
		return launcher.IconName(it.IconName)
	}
	return launcher.IconName("ld-panel-top-symbolic")
}

// menuRows reads it's menu as rows; none for a menu that cannot be read,
// which is logged.
func (t *Tray) menuRows(ctx context.Context, it sni.Item) []Entry {
	root, err := t.tray.MenuLayout(ctx, it)
	if err != nil {
		logRead(ctx, "the tray menu of "+it.ID, err)
		return nil
	}
	return appendTrayRows(nil, it, trayTitle(it), root.Children)
}

// appendTrayRows appends the rows of the leaf entries under nodes, each
// titled by its path; hidden, disabled and separator entries are left
// out, and so are those under a hidden or disabled submenu.
func appendTrayRows(out []Entry, it sni.Item, path string, nodes []sni.MenuItem) []Entry {
	for _, n := range nodes {
		if !n.Visible || !n.Enabled || n.Separator {
			continue
		}
		title := path + trayPathSeparator + n.Text()
		if len(n.Children) > 0 {
			out = appendTrayRows(out, it, title, n.Children)
			continue
		}
		id := "tray:" + it.Key() + ":" + strconv.FormatInt(int64(n.ID), 10)
		e := Entry{
			ID: id, Learn: "tray:" + it.ID + trayPathSeparator + title, Title: title, Keywords: "tray menu",
			Icon: trayIcon(it), Data: trayEntryRow{key: it.Key(), app: trayTitle(it), id: n.ID, toggle: n.Toggle},
		}
		if n.Toggle != sni.ToggleNone {
			e.Hint = trayToggleState(n.ToggleState)
		}
		out = append(out, e)
	}
	return out
}

// trayToggleState says a checkbox or radio entry's state.
func trayToggleState(s sni.ToggleState) string {
	if s == sni.ToggleChecked {
		return i18n.T("launcher-tray-on")
	}
	return i18n.T("launcher-tray-off")
}

// The targets gone since they were listed.
var (
	errTrayItemGone  = errors.New("the tray item left the tray")
	errTrayEntryGone = errors.New("the tray menu no longer offers the entry")
)

// Actions implements Provider: an entry is invoked, a checkbox or radio
// one toggled in place; an item's row Activates or Secondary Activates
// it.
func (t *Tray) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case trayItemRow:
		activate := func(titleKey, icon string, do func(context.Context, sni.Item) error) Action {
			title := i18n.T(titleKey)
			return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
				it, ok := t.tray.Item(d.key)
				if !ok {
					return Failed{Summary: i18n.T("launcher-tray-item-gone", i18n.Str("app", d.title)), Err: errTrayItemGone}
				}
				if err := do(ctx, it); err != nil {
					return failed(title, err)
				}
				return Close{}
			}}
		}
		return []Action{
			activate("launcher-action-activate", "ld-app-window-symbolic", t.tray.Activate),
			activate("launcher-action-secondary-activate", "ld-app-window-symbolic", t.tray.SecondaryActivate),
		}
	case trayEntryRow:
		titleKey := "launcher-action-invoke"
		if d.toggle != sni.ToggleNone {
			titleKey = "launcher-action-toggle"
		}
		return []Action{{Title: i18n.T(titleKey), Icon: "ld-check-symbolic", Run: func(ctx context.Context) Outcome {
			return t.click(ctx, e.Title, d)
		}}}
	}
	return nil
}

// click invokes the entry d while its item is in the tray and its menu
// still offers it, enabled: a toggle stays in the panel, whose row the
// app's change announcement brings up to date; any other closes it.
func (t *Tray) click(ctx context.Context, title string, d trayEntryRow) Outcome {
	it, ok := t.tray.Item(d.key)
	if !ok {
		return Failed{Summary: i18n.T("launcher-tray-item-gone", i18n.Str("app", d.app)), Err: errTrayItemGone}
	}
	root, err := t.tray.MenuLayout(ctx, it)
	if err != nil {
		return failed(title, err)
	}
	if !offers(root.Children, d.id) {
		return Failed{Summary: i18n.T("launcher-tray-entry-gone", i18n.Str("entry", title)), Err: errTrayEntryGone}
	}
	if err := t.tray.MenuClicked(ctx, it, d.id); err != nil {
		return failed(title, err)
	}
	if d.toggle != sni.ToggleNone {
		return Stay{}
	}
	return Close{}
}

// offers reports whether the entry id is under nodes, visible and
// enabled with every submenu above it.
func offers(nodes []sni.MenuItem, id int32) bool {
	for _, n := range nodes {
		if !n.Visible || !n.Enabled {
			continue
		}
		if n.ID == id || offers(n.Children, id) {
			return true
		}
	}
	return false
}
