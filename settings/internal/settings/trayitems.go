package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	trayBlacklistPath = "modules.systray.blacklist"
	trayOverridesPath = "modules.systray.overrides"
	trayQueryTimeout  = 5 * time.Second
)

type trayItem struct{ id, title, icon string }

// trayListing is the items that answered, and in err one error joined for
// each that did not.
type trayListing struct {
	items []trayItem
	err   error
}

// joinedErrors is how many errors errors.Join put into err, 1 for one it
// did not make.
func joinedErrors(err error) int {
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return len(joined.Unwrap())
	}
	return 1
}

// runningTrayItems reads the items registered with the tray's watcher.
func runningTrayItems() trayListing {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return trayListing{err: fmt.Errorf("connect to the session bus: %w", err)}
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), trayQueryTimeout)
	defer cancel()
	found, err := sni.Registered(ctx, conn)
	items := make([]trayItem, len(found))
	for i, it := range found {
		items[i] = trayItem{id: it.ID, title: it.Title, icon: it.IconName}
	}
	return trayListing{items: items, err: err}
}

func (it trayItem) name() string { return cmp.Or(it.title, it.id) }

var trayItemsRow = func(r *rowSpec) {
	r.key = "settings-tray-items"
	r.fullWidth = true
	r.also = []string{trayOverridesPath}
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
		c := &trayItemsList{k: k, blacklist: slotOf[[]string](s), overrides: slotAt[[]map[string]any](k.store, trayOverridesPath)}
		c.liveList = newLiveList(k, "settings-tray-items-reading", "settings-tray-items-reload", func() { c.load() })
		c.items = widgets.NewKeptRows(func(it trayItem) trayItem { return it }, c.itemRow)
		c.root.claim(c)
		c.load()
		return c
	}
}

type trayItemsList struct {
	*liveList
	k         *kit
	blacklist slot[[]string]
	overrides slot[[]map[string]any]
	listing   *trayListing
	items     *widgets.KeptRows[trayItem, trayItem]
}

func (c *trayItemsList) load() {
	c.startReading()
	async(c.k, c.k.trayItems, c.show)
}

func (c *trayItemsList) show(l trayListing) {
	slices.SortFunc(l.items, func(a, b trayItem) int { return cmp.Or(cmp.Compare(a.name(), b.name()), cmp.Compare(a.id, b.id)) })
	c.listing = &l
	c.refresh()
}

func (c *trayItemsList) refresh() {
	if c.listing == nil {
		return
	}
	t := locale.T()
	c.setRows(c.items.Of(c.listing.items))
	switch {
	case c.listing.err != nil && len(c.listing.items) == 0:
		c.state.Unavailable(symbolic.PanelTop, t.Get("settings-tray-items-unreadable"), c.listing.err)
	case c.listing.err != nil:
		c.state.Error(t.Get("settings-tray-items-unanswered", i18n.Int("n", int64(joinedErrors(c.listing.err)))), c.listing.err, nil)
	case len(c.listing.items) == 0:
		c.state.Empty(symbolic.PanelTop, t.Get("settings-tray-items-none"))
	default:
		c.state.Clear()
	}
}

func hidingPattern(patterns []string, it trayItem) (string, bool) {
	for _, p := range patterns {
		if (config.SystrayConfig{Blacklist: []string{p}}).Hidden(it.id, it.title) {
			return p, true
		}
	}
	return "", false
}

func (c *trayItemsList) itemRow(it trayItem) widgets.KeptRow[trayItem] {
	row := c.k.row(it.name(), "")
	row.AddClass("tray-item")
	row.SetMedia(c.k.icon(cmp.Or(it.icon, symbolic.NoApp)), widget.MediaTile)
	icon := newIconEditor(c.k, c.overrideIcon(it.id))
	row.AddAction(icon.widget())
	sw := widget.NewSwitch(true)
	sw.SetAccessibleName(it.name())
	sw.OnChanged = func(on bool) { c.setShown(it, on) }
	row.withControl(sw)
	return widgets.KeptRow[trayItem]{Root: row, Show: func(trayItem) {
		patterns := c.blacklist.shown()
		pattern, hidden := hidingPattern(patterns, it)
		byRule := hidden && !slices.Contains(patterns, it.id) && !slices.Contains(patterns, it.title)
		detail := it.id
		if byRule {
			detail = locale.T().Get("settings-tray-item-hidden-by", i18n.Str("pattern", pattern))
		}
		row.SetDescription(detail)
		icon.refresh()
		showOn(sw, !hidden)
		sw.SetEnabled(!byRule)
	}}
}

func (c *trayItemsList) setShown(it trayItem, on bool) {
	c.blacklist.change(c, func(patterns []string) []string {
		if on {
			return slices.DeleteFunc(patterns, func(p string) bool { return p == it.id || p == it.title })
		}
		if slices.Contains(patterns, it.id) {
			return patterns
		}
		return append(patterns, it.id)
	})
	c.refresh()
}

func overrideAt(list []map[string]any, id string) int {
	return slices.IndexFunc(list, func(m map[string]any) bool { return m["name"] == id })
}

func (c *trayItemsList) overrideIcon(id string) slot[string] {
	set := func(icon string) error {
		list, err := c.overrides.get()
		if err != nil {
			return err
		}
		at := overrideAt(list, id)
		switch {
		case at < 0 && icon == "":
			return nil
		case at < 0:
			list = slices.Insert(list, 0, map[string]any{"name": id, "icon": icon})
		case icon != "":
			list[at]["icon"] = icon
		default:
			delete(list[at], "icon")
			if len(list[at]) == 1 {
				list = slices.Delete(list, at, at+1)
			}
		}
		return c.overrides.set(list)
	}
	return slot[string]{
		read: func() (string, bool, error) {
			list, err := c.overrides.get()
			at := overrideAt(list, id)
			if err != nil || at < 0 {
				return "", false, err
			}
			icon, err := readAs[string](list[at]["icon"])
			return icon, err == nil, err
		},
		write: set,
		drop:  func() error { return set("") },
		say:   c.overrides.unread,
	}
}
