package settings

import (
	"errors"
	"log"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/shellipc"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// launcherHotkeysPath is the rows the launcher's actions panel gave a
// hotkey.
const launcherHotkeysPath = "launcher.search.hotkeys"

// launcherHotkeysRow is launcher.search.hotkeys: each row a launcher
// row's actions panel (Set Hotkey…) added, its key recorded as the
// lys-wm bind that presses the shell's shortcut for the row, and taken
// off with its bind. No row is named here: only the panel adds one, and
// the page shows the row once one has.
func launcherHotkeysRow(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s slot, _ config.FieldMeta) control { return newLauncherHotkeysEditor(k, s) }
}

// holdsItems reports a list holding anything.
func holdsItems(v any) bool {
	items, _ := v.([]any)
	return len(items) > 0
}

// launcherHotkeyAction is the lys-wm bind action that presses id's
// shortcut.
func launcherHotkeyAction(id rowid.ID) string {
	return appShortcut{app: shellipc.AppID, ID: id.Ref()}.action()
}

// launcherHotkey is one row of launcher.search.hotkeys, read.
type launcherHotkey struct {
	id    rowid.ID
	title string
}

// launcherHotkeysOf reads the slot's value; a row naming no row is
// logged and left out.
func launcherHotkeysOf(v any) []launcherHotkey {
	items, _ := v.([]any)
	out := make([]launcherHotkey, 0, len(items))
	for _, it := range items {
		m, _ := it.(map[string]any)
		row, _ := m["row"].(string)
		title, _ := m["title"].(string)
		id, err := rowid.Parse(row)
		if err != nil {
			log.Printf("settings: %s: %v", launcherHotkeysPath, err)
			continue
		}
		out = append(out, launcherHotkey{id: id, title: title})
	}
	return out
}

// launcherHotkeysEditor lists the hotkeys, each with lys-wm's recorder of
// its key and a button taking it off.
type launcherHotkeysEditor struct {
	*widget.Box
	k       *kit
	hotkeys slot
	rows    *widget.ItemGroup
	shown   []launcherHotkey
	built   bool
	chords  []*actionChord
	binds   slot
}

func newLauncherHotkeysEditor(k *kit, hotkeys slot) *launcherHotkeysEditor {
	e := &launcherHotkeysEditor{Box: gapBox(widget.Column), k: k, hotkeys: hotkeys, rows: widget.NewItemGroup()}
	e.Append(e.rows, false)
	e.refresh()
	return e
}

// refresh lists the hotkeys again when they changed, else shows each
// key as lys-wm binds it now.
func (e *launcherHotkeysEditor) refresh() {
	hotkeys := launcherHotkeysOf(e.hotkeys.get())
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
		e.rows.Append(state)
		return
	}
	e.binds = w.slot(bindsKey)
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
	if err := e.binds.set(rebound(bindItems(e.binds), launcherHotkeyAction(id), "")); err != nil {
		log.Printf("settings: unbind the hotkey of %s: %v", id, err)
		return
	}
	items, _ := e.hotkeys.get().([]any)
	kept := slices.DeleteFunc(slices.Clone(items), func(it any) bool {
		m, _ := it.(map[string]any)
		return m["row"] == string(id)
	})
	if err := e.hotkeys.set(kept); err != nil {
		log.Printf("settings: remove the hotkey of %s: %v", id, err)
	}
}
