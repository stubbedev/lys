package settings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

type checkItem struct{ value, detail string }

// checkListing is what a checklist read: its items, or why it could
// not, a summary saying so (never "" when it could not) and the error
// behind it, if any.
type checkListing struct {
	items   []checkItem
	failure string
	err     error
}

type checklistSpec struct {
	readingKey, reloadKey, missingKey, emptyKey string
	icon                                        string
	read                                        func(k *kit) checkListing
	keepOne                                     bool
	// slot is the list of what is checked, at the row's place.
	slot  func(at valuePlace) slot[[]string]
	label func(value string) string
}

func checklistRow(spec checklistSpec) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			c := &checklist{k: k, slot: spec.slot(s), spec: spec}
			c.liveList = newLiveList(k, spec.readingKey, spec.reloadKey, func() { c.load() })
			c.items = widgets.NewKeptRows(func(it checkItem) checkItem { return it }, c.itemRow)
			c.root.claim(c)
			c.load()
			return c
		}
	}
}

type checklist struct {
	*liveList
	k       *kit
	slot    slot[[]string]
	spec    checklistSpec
	listing *checkListing
	items   *widgets.KeptRows[checkItem, checkItem]
}

func (c *checklist) load() {
	c.startReading()
	async(c.k, func() checkListing { return c.spec.read(c.k) }, c.show)
}

func (c *checklist) title(value string) string {
	if c.spec.label == nil {
		return value
	}
	return c.spec.label(value)
}

func (c *checklist) show(l checkListing) {
	slices.SortFunc(l.items, func(a, b checkItem) int {
		return cmp.Or(cmp.Compare(strings.ToLower(c.title(a.value)), strings.ToLower(c.title(b.value))), cmp.Compare(a.value, b.value))
	})
	c.listing = &l
	c.refresh()
}

func (c *checklist) refresh() {
	if c.listing == nil {
		return
	}
	t := locale.T()
	chosen := c.slot.shown()
	var items []checkItem
	for _, v := range chosen {
		if !slices.ContainsFunc(c.listing.items, func(it checkItem) bool { return it.value == v }) {
			items = append(items, checkItem{value: v, detail: t.Get(c.spec.missingKey)})
		}
	}
	items = append(items, c.listing.items...)
	c.setRows(c.items.Of(items))
	switch {
	case c.listing.failure != "":
		c.state.Unavailable(c.spec.icon, c.listing.failure, c.listing.err)
	case len(chosen) == 0 && len(c.listing.items) == 0:
		c.state.Empty(c.spec.icon, t.Get(c.spec.emptyKey))
	default:
		c.state.Clear()
	}
}

func (c *checklist) itemRow(it checkItem) widgets.KeptRow[checkItem] {
	title, detail := c.title(it.value), it.detail
	if detail == "" && title != it.value {
		detail = it.value
	}
	row := c.k.row(title, detail)
	row.AddClass("checklist-item")
	row.SetMedia(c.k.icon(c.spec.icon), widget.MediaTile)
	sw := widget.NewSwitch(false)
	sw.SetAccessibleName(title)
	sw.OnChanged = func(on bool) { c.choose(it.value, on) }
	return widgets.KeptRow[checkItem]{Root: row.withControl(sw), Show: func(checkItem) {
		chosen := c.slot.shown()
		on := slices.Contains(chosen, it.value)
		showOn(sw, on)
		sw.SetEnabled(!on || !c.spec.keepOne || len(chosen) > 1)
	}}
}

func (c *checklist) choose(value string, on bool) {
	c.slot.change(c, func(chosen []string) []string {
		chosen = slices.DeleteFunc(chosen, func(v string) bool { return v == value })
		if on {
			chosen = append(chosen, value)
		}
		return chosen
	})
	c.refresh()
}
