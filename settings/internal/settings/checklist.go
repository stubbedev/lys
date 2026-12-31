package settings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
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
	items   []*checkRow
	syncing bool
}

// checkRow is an item's row and the switch that checks it.
type checkRow struct {
	checkItem
	sw *widget.Switch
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
	if !slices.EqualFunc(items, c.items, func(it checkItem, shown *checkRow) bool { return it == shown.checkItem }) {
		c.clearRows()
		c.items = make([]*checkRow, len(items))
		for i, it := range items {
			c.items[i] = c.addRow(it)
		}
	}
	c.syncing = true
	for _, it := range c.items {
		on := slices.Contains(chosen, it.value)
		it.sw.SetOn(on)
		it.sw.SetEnabled(!on || !c.spec.keepOne || len(chosen) > 1)
	}
	c.syncing = false
	switch {
	case c.listing.failure != "":
		c.state.Unavailable(c.spec.icon, c.listing.failure, c.listing.err)
	case len(chosen) == 0 && len(c.listing.items) == 0:
		c.state.Empty(c.spec.icon, t.Get(c.spec.emptyKey))
	default:
		c.state.Clear()
	}
}

func (c *checklist) addRow(it checkItem) *checkRow {
	title, detail := c.title(it.value), it.detail
	if detail == "" && title != it.value {
		detail = it.value
	}
	row := c.k.row(title, detail)
	row.AddClass("checklist-item")
	row.SetMedia(c.k.icon(c.spec.icon), widget.MediaTile)
	sw := widget.NewSwitch(false)
	sw.SetAccessibleName(title)
	sw.OnChanged = func(on bool) {
		if !c.syncing {
			c.choose(it.value, on)
		}
	}
	c.rows.Append(row.withControl(sw))
	return &checkRow{checkItem: it, sw: sw}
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
