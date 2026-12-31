package settings

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func monitorAt(entries []map[string]any, name string) int {
	return slices.IndexFunc(entries, func(m map[string]any) bool { return m["name"] == name })
}

func withMonitorField(entries []map[string]any, name, key string, value any) []map[string]any {
	out := make([]map[string]any, 0, len(entries)+1)
	found := false
	for _, m := range entries {
		c := maps.Clone(m)
		if c["name"] == name {
			c[key], found = value, true
		}
		out = append(out, c)
	}
	if !found {
		out = append(out, map[string]any{"name": name, "fit-mode": string(wallpapermode.FitFill), "wallpaper": "", key: value})
	}
	return out
}

func withoutMonitor(entries []map[string]any, name string) []map[string]any {
	return slices.DeleteFunc(entries, func(m map[string]any) bool { return m["name"] == name })
}

type monitorWallpapers struct {
	onBox
	k      *kit
	slot   slot[[]map[string]any]
	picker *monitorPicker
	detail *widget.ItemGroup
	away   *widget.ItemGroup
	gone   *widgets.KeptRows[string, string]
	own    *monitorOwn
	note   *widget.Label
	feed   *tileFeed
	tiles  []monitorTile
	thumbs *thumbCache
}

func newMonitorWallpapers(k *kit, s slot[[]map[string]any]) *monitorWallpapers {
	c := &monitorWallpapers{k: k, slot: s}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.thumbs = newThumbCache(k, decodeThumb, c.paintThumbs)
	c.root.AddClass("monitor-wallpapers")
	c.picker = newMonitorPicker(k, func(string) { c.showDetail() })
	c.picker.SetAccessibleName(locale.T().Get("settings-monitors"))
	c.note = k.note("")
	c.detail = widget.NewItemGroup()
	c.away = widget.NewItemGroup()
	c.gone = widgets.WholeRows(func(name string) widget.Widget {
		remove := k.removeButton("settings-list-remove", func() { c.removeAway(name) })
		return k.row(name, locale.T().Get("settings-wallpaper-monitor-away")).withControl(remove)
	})
	c.root.Append(c.picker, false)
	c.root.Append(c.note, false)
	c.root.Append(c.detail, false)
	c.root.Append(c.away, false)
	c.feed = watchTiles(k, c.showTiles)
	return c
}

func (*monitorWallpapers) quietHidden() {}

func (c *monitorWallpapers) close() {
	c.thumbs.close()
	c.feed.close()
}

func (c *monitorWallpapers) showTiles(tiles []monitorTile) {
	c.tiles = tiles
	c.picker.setTiles(tiles)
	if c.picker.current() == "" && len(tiles) > 0 {
		c.picker.setSelected([]string{tiles[0].name})
	}
	c.refresh()
}

func (c *monitorWallpapers) wallpaperOf(name string) string {
	entries := c.slot.shown()
	if i := monitorAt(entries, name); i >= 0 {
		if p := valueText(entries[i]["wallpaper"]); p != "" {
			return p
		}
	}
	return c.k.store.config(wallpaperPath).Wallpaper.Wallpaper
}

func (c *monitorWallpapers) paintThumbs() {
	for _, t := range c.tiles {
		c.picker.setThumb(t.name, c.thumbs.get(c.wallpaperOf(t.name)))
	}
}

func (c *monitorWallpapers) refresh() {
	c.paintThumbs()
	t := locale.T()
	c.picker.SetVisible(len(c.tiles) > 0)
	c.note.SetText(t.Get("settings-monitors-none"))
	c.note.SetVisible(len(c.tiles) == 0)
	c.showDetail()
	c.showAway()
}

// monitorOwn are the rows of the display selected: whether it has its own
// wallpaper, and which and how while it does.
type monitorOwn struct {
	name     string
	on       *widget.Switch
	row      widget.Widget
	settings []widget.Widget
	controls []control
}

func (c *monitorWallpapers) showDetail() {
	name := c.picker.current()
	if name == "" {
		c.own = nil
		c.detail.Clear()
		return
	}
	if c.own == nil || c.own.name != name {
		c.own = c.newOwn(name)
	}
	own := monitorAt(c.slot.shown(), name) >= 0
	showOn(c.own.on, own)
	rows := []widget.Widget{c.own.row}
	if own {
		for _, ctl := range c.own.controls {
			ctl.refresh()
		}
		rows = append(rows, c.own.settings...)
	}
	c.detail.SetItems(rows...)
}

func (c *monitorWallpapers) newOwn(name string) *monitorOwn {
	t := locale.T()
	title := t.Get("settings-wallpaper-monitor-own", i18n.Str("monitor", name))
	o := &monitorOwn{name: name, on: widget.NewSwitch(false)}
	o.on.SetAccessibleName(title)
	o.on.OnChanged = func(on bool) {
		c.slot.change(c, func(entries []map[string]any) []map[string]any {
			if on {
				return withMonitorField(entries, name, "wallpaper", c.wallpaperOf(name))
			}
			return withoutMonitor(entries, name)
		})
		c.refresh()
	}
	o.row = c.k.row(title, description("settings-wallpaper-monitor-own")).withControl(o.on)
	path := newFileEditor(c.k, c.field(name, "wallpaper"))
	fit := newChoiceCards(c.k, c.field(name, "fit-mode"), config.MetaOf[wallpapermode.FitMode](), fitPictures)
	o.controls = []control{path, fit}
	o.settings = []widget.Widget{
		c.k.row(t.Get("settings-wallpaper-path-label"), "").withControl(path.widget()),
		c.k.row(t.Get("settings-wallpaper-monitor-fit"), "").withControl(fit.widget()),
	}
	return o
}

// field is the text under key of the entry of the display name.
func (c *monitorWallpapers) field(name, key string) slot[string] {
	set := func(v string) error {
		entries, err := c.slot.get()
		if err != nil {
			return err
		}
		err = c.slot.set(withMonitorField(entries, name, key, v))
		c.paintThumbs()
		return err
	}
	return slot[string]{
		read: func() (string, bool, error) {
			entries, err := c.slot.get()
			i := monitorAt(entries, name)
			if err != nil || i < 0 {
				return "", false, err
			}
			v, err := readAs[string](entries[i][key])
			return v, err == nil, err
		},
		write: set,
		drop:  func() error { return set("") },
		say:   c.slot.unread,
	}
}

func (c *monitorWallpapers) showAway() {
	var away []string
	for _, m := range c.slot.shown() {
		name := valueText(m["name"])
		if !slices.ContainsFunc(c.tiles, func(tile monitorTile) bool { return tile.name == name }) {
			away = append(away, name)
		}
	}
	c.away.SetItems(c.gone.Of(away)...)
}

// removeAway takes the wallpaper of the display name, not connected, off
// the list, its Undo putting it back where it stood.
func (c *monitorWallpapers) removeAway(name string) {
	stored := c.slot.shown()
	at := monitorAt(stored, name)
	if at < 0 {
		return
	}
	entry := stored[at]
	c.slot.commit(c, withoutMonitor(stored, name))
	c.refresh()
	c.k.offerUndo(name, func() {
		c.slot.change(c, func(entries []map[string]any) []map[string]any {
			if monitorAt(entries, name) >= 0 {
				return entries
			}
			return insertAt(entries, at, entry)
		})
		c.refresh()
	})
}
