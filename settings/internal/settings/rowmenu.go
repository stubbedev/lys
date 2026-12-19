package settings

import (
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func (r *settingRow) command(w widget.Widget) {
	if b, ok := w.(*widget.Button); ok {
		r.commands = append(r.commands, b)
	}
}

func (r *settingRow) commandItems() []widget.MenuItem {
	items := make([]widget.MenuItem, 0, len(r.commands))
	for _, b := range r.commands {
		name := widget.Describe(b).Name
		if name == "" || !widget.IsVisible(b) {
			continue
		}
		items = append(items, widget.MenuItem{Label: name, OnClick: func() { b.ClickAt(widget.Point{}) }, Disabled: !widget.IsEnabled(b)})
	}
	return items
}

func (r *settingRow) OpenContextMenu(at widget.Point) {
	widget.OpenContextMenuAt(r, r.k.face, at, r.commandItems())
}

var copyableKinds = []config.FieldKind{config.FieldEnum, config.FieldInt, config.FieldFloat, config.FieldText}

func (r *fieldRow) OpenContextMenu(at widget.Point) {
	items := r.commandItems()
	if m, ok := r.be.field(r.path); ok && !r.action && slices.Contains(copyableKinds, m.Kind) {
		text := valueText(r.be.slot(r.path).get())
		copyValue := widget.MenuItem{Label: locale.T().Get("settings-copy-value"), OnClick: func() { r.copyValue(text) }, Disabled: text == ""}
		if len(items) > 0 {
			items = append(items, widget.MenuSeparator())
		}
		items = append(items, copyValue)
	}
	widget.OpenContextMenuAt(r, r.k.face, at, items)
}

func valueText(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func (r *fieldRow) copyValue(text string) {
	if err := r.k.copyText(text); err != nil {
		r.showProblem(rowProblem{summary: locale.T().Get("settings-row-not-copied"), err: err})
		return
	}
	r.showProblem(rowProblem{})
}
