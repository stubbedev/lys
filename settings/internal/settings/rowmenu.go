package settings

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

type rowEntry func() (widget.MenuItem, bool)

type clicker interface {
	widget.Widget
	ClickAt(widget.Point)
}

func (r *settingRow) command(w widget.Widget) {
	if e, ok := commandEntry(w, r.Title); ok {
		r.entries = append(r.entries, e)
	}
}

func commandEntry(w widget.Widget, title func() string) (rowEntry, bool) {
	c, ok := w.(clicker)
	if !ok {
		return nil, false
	}
	if _, checkable := checkedOf(c); checkable {
		return checkEntry(c, title), true
	}
	if b, ok := w.(*widget.Button); ok {
		return buttonEntry(b), true
	}
	return nil, false
}

func commandItems(ws []widget.Widget) []widget.MenuItem {
	var items []widget.MenuItem
	for _, w := range ws {
		e, ok := commandEntry(w, func() string { return "" })
		if !ok {
			continue
		}
		if it, ok := e(); ok {
			items = append(items, it)
		}
	}
	return items
}

type commandBox struct {
	*widget.Box
	k *kit
}

func (k *kit) commandBox(b *widget.Box) *commandBox { return &commandBox{Box: b, k: k} }

func (b *commandBox) OpenContextMenu(at widget.Point) {
	widget.OpenContextMenuAt(b, b.k.face, at, commandItems(b.Children()))
}

func (b *commandBox) Gesture(g widget.Gesture) bool {
	return openOnLongPress(b, b.k, g, func() []widget.MenuItem { return commandItems(b.Children()) })
}

func openOnLongPress(from widget.Widget, k *kit, g widget.Gesture, items func() []widget.MenuItem) bool {
	if g.Kind != widget.GestureLongPress {
		return false
	}
	opened := items()
	if len(opened) == 0 {
		return false
	}
	widget.OpenContextMenuAt(from, k.face, g.At, opened)
	return true
}

func checkedOf(c clicker) (on, checkable bool) {
	switch s := c.(type) {
	case interface{ On() bool }:
		return s.On(), true
	case interface{ Active() bool }:
		return s.Active(), true
	case interface{ Checked() bool }:
		return s.Checked(), true
	}
	return false, false
}

func buttonEntry(b *widget.Button) rowEntry {
	return func() (widget.MenuItem, bool) {
		name := widget.Describe(b).Name
		if name == "" || !widget.IsVisible(b) {
			return widget.MenuItem{}, false
		}
		return widget.MenuItem{Label: name, OnClick: func() { b.ClickAt(widget.Point{}) }, Disabled: !widget.IsEnabled(b)}, true
	}
}

func checkEntry(c clicker, title func() string) rowEntry {
	return func() (widget.MenuItem, bool) {
		name := cmp.Or(widget.Describe(c).Name, title())
		if name == "" || !widget.IsVisible(c) {
			return widget.MenuItem{}, false
		}
		on, _ := checkedOf(c)
		return widget.MenuItem{Label: name, Kind: widget.ItemCheck, Checked: on, OnClick: func() { c.ClickAt(widget.Point{}) }, Disabled: !widget.IsEnabled(c)}, true
	}
}

func (r *settingRow) activates(entry func() widget.MenuItem) {
	r.entries = slices.Insert(r.entries, 0, func() (widget.MenuItem, bool) { return entry(), true })
	r.SetOnActivate(func() { entry().Run()() })
}

// chosenBy leads the row with radio, which a click on the row checks too.
func (r *settingRow) chosenBy(radio *widget.CheckButton) *settingRow {
	r.SetMedia(radio, widget.MediaBare)
	r.activates(func() widget.MenuItem {
		return widget.MenuItem{Label: r.Title(), Kind: widget.ItemRadio, Checked: radio.Checked(), OnClick: func() { radio.SetChecked(true) }}
	})
	return r
}

func (r *settingRow) opens(open func()) {
	r.activates(func() widget.MenuItem {
		return widget.MenuItem{Label: locale.T().Get("settings-row-open"), OnClick: open}
	})
}

func keyEntry(key string, run func()) rowEntry {
	return func() (widget.MenuItem, bool) { return widget.MenuItem{Label: locale.T().Get(key), OnClick: run}, true }
}

func (r *settingRow) offers(entry rowEntry) { r.entries = append(r.entries, entry) }

func (r *settingRow) commandItems() []widget.MenuItem {
	items := make([]widget.MenuItem, 0, len(r.entries))
	for _, e := range r.entries {
		if it, ok := e(); ok {
			items = append(items, it)
		}
	}
	return items
}

func (r *settingRow) menuItems() []widget.MenuItem {
	var items []widget.MenuItem
	for _, group := range r.menuGroups {
		g := group()
		if len(g) > 0 && len(items) > 0 {
			items = append(items, widget.MenuSeparator())
		}
		items = append(items, g...)
	}
	return items
}

func (r *settingRow) OpenContextMenu(at widget.Point) {
	widget.OpenContextMenuAt(r, r.k.face, at, r.menuItems())
}

func (r *settingRow) Gesture(g widget.Gesture) bool {
	return openOnLongPress(r, r.k, g, r.menuItems)
}

var copyableKinds = []config.FieldKind{config.FieldEnum, config.FieldInt, config.FieldFloat, config.FieldText}

func (r *fieldRow) copyItems() []widget.MenuItem {
	m, ok := r.be.field(r.path)
	if !ok || r.action || !slices.Contains(copyableKinds, m.Kind) {
		return nil
	}
	text := valueText(slotOf[any](r.be.place(r.path)).shown())
	return []widget.MenuItem{{Label: locale.T().Get("settings-copy-value"), OnClick: func() { r.copyValue(text) }, Disabled: text == ""}}
}

func valueText(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func (r *fieldRow) copyValue(text string) {
	if err := r.k.copyText(text); err != nil {
		r.root.showProblem(rowProblem{summary: locale.T().Get("settings-row-not-copied"), err: err})
		return
	}
	r.root.showProblem(rowProblem{})
}
