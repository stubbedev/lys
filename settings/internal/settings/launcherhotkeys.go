package settings

import (
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/ui/widget"
)

// launcherHotkeysRow is launcher.search.hotkeys: each row a launcher
// row's actions panel (Set Hotkey…) added, its key recorded as the
// lys-wm bind that presses the shell's shortcut for the row, and taken
// off with its bind. No row is named here: only the panel adds one, and
// the page shows the row once one has.
func launcherHotkeysRow(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newLauncherHotkeysEditor(k, slotOf[[]map[string]any](s))
	}
}

// holdsItems holds for a list holding anything.
var holdsItems = holding(func(items []any) bool { return len(items) > 0 })

// launcherHotkeyAction is the lys-wm bind action that presses id's
// shortcut.
func launcherHotkeyAction(id rowid.ID) string {
	return appShortcut{app: shellbus.AppID, ID: id.Ref()}.action()
}

// launcherHotkey is one row of launcher.search.hotkeys, read.
type launcherHotkey struct {
	id    rowid.ID
	title string
}

// launcherHotkeysOf are the hotkeys items hold; one naming no row is
// logged and left out.
func launcherHotkeysOf(items []map[string]any) []launcherHotkey {
	out := make([]launcherHotkey, 0, len(items))
	for _, item := range items {
		id, err := rowid.Parse(valueText(item["row"]))
		if err != nil {
			log.Printf("settings: %s: %v", config.LauncherHotkeysPath, err)
			continue
		}
		out = append(out, launcherHotkey{id: id, title: valueText(item["title"])})
	}
	return out
}

// launcherHotkeysEditor lists the hotkeys, each with lys-wm's recorder of
// its key and a button taking it off.
type launcherHotkeysEditor struct {
	onBox
	k       *kit
	hotkeys slot[[]map[string]any]
	rows    *widget.ItemGroup
	shown   []launcherHotkey
	built   bool
	chords  []*actionChord
	binds   slot[[]map[string]any]
}

func newLauncherHotkeysEditor(k *kit, hotkeys slot[[]map[string]any]) *launcherHotkeysEditor {
	e := &launcherHotkeysEditor{k: k, hotkeys: hotkeys, rows: widget.NewItemGroup()}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	e.root.Append(e.rows, false)
	e.refresh()
	return e
}

// refresh lists the hotkeys again when they changed, else shows each
// key as lys-wm binds it now.
func (e *launcherHotkeysEditor) refresh() {
	hotkeys := launcherHotkeysOf(e.hotkeys.shown())
	if e.built && slices.Equal(hotkeys, e.shown) {
		e.refreshChords()
		return
	}
	e.built, e.shown = true, hotkeys
	e.build()
}

// build lists the hotkeys shown; while lys-wm's config is being read
// nothing, and a config that cannot be read says so in their place.
func (e *launcherHotkeysEditor) build() {
	t := locale.T()
	e.rows.Clear()
	e.chords = e.chords[:0]
	w, err := e.k.wmBackend()
	switch {
	case errors.Is(err, errWMOpening):
		return
	case err != nil:
		state := e.k.cardState()
		state.Error(t.Get("settings-launcher-hotkeys-wm"), err, nil)
		e.rows.Append(state.widget())
		return
	}
	e.binds = slotAt[[]map[string]any](w, bindsKey)
	names := bindActionNames(e.k)
	for _, hk := range e.shown {
		source, _, _ := hk.id.Split()
		chord := newActionChord(e.k, e.binds, names, launcherHotkeyAction(hk.id), hk.title)
		row := e.k.row(hk.title, t.Get(config.EnumLabelKey(reflect.TypeFor[config.LauncherSearchProvider]().Name(), string(source))))
		row.withControls(chord.recorder, e.k.removeButton("settings-launcher-hotkey-remove", func() { e.remove(hk.id) }))
		row.AddDetail(chord.clash)
		e.chords = append(e.chords, chord)
		e.rows.Append(row)
	}
	e.refreshChords()
}

func (e *launcherHotkeysEditor) refreshChords() {
	for _, c := range e.chords {
		c.refresh(e.binds)
	}
}

// remove takes id's hotkey off: its lys-wm bind, then the row.
func (e *launcherHotkeysEditor) remove(id rowid.ID) {
	binds, err := e.binds.get()
	if err == nil {
		err = e.binds.set(rebound(binds, launcherHotkeyAction(id), ""))
	}
	if err != nil {
		e.binds.unread(fmt.Errorf("unbind the hotkey of %s: %w", id, err))
		return
	}
	e.hotkeys.change(e, func(items []map[string]any) []map[string]any {
		return slices.DeleteFunc(items, func(item map[string]any) bool { return item["row"] == string(id) })
	})
}
