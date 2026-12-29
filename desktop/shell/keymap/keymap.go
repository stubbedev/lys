// Package keymap is what a window can do: each action with its name, its
// keys and its icon, run by a key, a button or a menu, and listed on a sheet.
package keymap

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const heldMods = app.ModCtrl | app.ModAlt | app.ModSuper | app.ModShift

// Chord is a key with the modifiers held to it.
type Chord struct {
	Sym  xkb.Keysym
	Mods app.Mods
}

// Plain is sym with no modifier.
func Plain(sym xkb.Keysym) Chord { return Chord{Sym: sym} }

// Shift is sym with Shift.
func Shift(sym xkb.Keysym) Chord { return Chord{Sym: sym, Mods: app.ModShift} }

// Ctrl is sym with Ctrl.
func Ctrl(sym xkb.Keysym) Chord { return Chord{Sym: sym, Mods: app.ModCtrl} }

// Alt is sym with Alt.
func Alt(sym xkb.Keysym) Chord { return Chord{Sym: sym, Mods: app.ModAlt} }

// CtrlShift is sym with Ctrl and Shift.
func CtrlShift(sym xkb.Keysym) Chord { return Chord{Sym: sym, Mods: app.ModCtrl | app.ModShift} }

var modifierNames = map[widget.Mods]string{
	widget.ModCtrl:  "key-ctrl",
	widget.ModShift: "key-shift",
	widget.ModAlt:   "key-alt",
	widget.ModSuper: "key-super",
}

var keyNames = map[xkb.Keysym]string{
	xkb.KeyDelete: "key-delete",
	xkb.KeyReturn: "key-enter",
	xkb.KeyEscape: "key-escape",
	xkb.KeySpace:  "key-space",
	xkb.KeyLeft:   "key-left",
	xkb.KeyRight:  "key-right",
	xkb.KeyTab:    "key-tab",
}

// Label writes the chord out, "Ctrl+Z", in the desktop's language.
func (k Chord) Label() string { return k.LabelIn(shelllocale.Desktop()) }

// LabelIn writes the chord out in the language of t, the shell's messages.
func (k Chord) LabelIn(t *i18n.Loader) string {
	parts := make([]string, 0, len(modifierNames)+1)
	for mod := range widget.AccelModifiers() {
		if widget.Mods(k.Mods)&mod != 0 {
			parts = append(parts, t.Get(modifierNames[mod]))
		}
	}
	return strings.Join(append(parts, keyName(t, k.Sym)), "+")
}

func keyName(t *i18n.Loader, sym xkb.Keysym) string {
	if key, ok := keyNames[sym]; ok {
		return t.Get(key)
	}
	label, ok := widget.KeyLabel(sym)
	if !ok {
		panic(fmt.Sprintf("keymap: no name for the key %#x a shortcut is bound to", sym))
	}
	return label
}

// Matches reports whether a press of sym with mods is the chord.
func (k Chord) Matches(sym xkb.Keysym, mods app.Mods) bool {
	held := mods & heldMods
	if r := xkb.KeysymToUTF32(sym); unicode.IsPunct(r) || unicode.IsSymbol(r) {
		held &^= app.ModShift
	}
	return k.Sym == sym && k.Mods == held
}

// Matching reports whether a press is any of keys.
func Matching(keys []Chord, sym xkb.Keysym, mods app.Mods) bool {
	return slices.ContainsFunc(keys, func(k Chord) bool { return k.Matches(sym, mods) })
}

// Tip is title with the first of keys behind it.
func Tip(title string, keys []Chord) string {
	if len(keys) == 0 {
		return title
	}
	return title + " (" + keys[0].Label() + ")"
}

// Action is something the window C can do, named by a message.
type Action[C any] struct {
	Name, Icon string
	Keys       []Chord
	// Do does it for the widget with the keyboard, nil for none. An action
	// without one is on the sheet alone: a widget takes its keys by itself.
	Do func(c C, focused widget.Widget)
	// Applies reports whether it can be done now, nil for always.
	Applies func(c C, focused widget.Widget) bool
	// Now is the message that says what it does as things are, for one that does
	// one thing or its opposite; nil for Name.
	Now func(c C) string
}

// AppliesTo reports whether the action can be done now.
func (a Action[C]) AppliesTo(c C, focused widget.Widget) bool {
	return a.Applies == nil || a.Applies(c, focused)
}

// Run does the action where it applies.
func (a Action[C]) Run(c C, focused widget.Widget) {
	if a.AppliesTo(c, focused) {
		a.Do(c, focused)
	}
}

// Title is the action's name in t's language.
func (a Action[C]) Title(t *i18n.Loader) string { return t.Get(a.Name) }

// TitleNow is what the action does as things are, in t's language.
func (a Action[C]) TitleNow(t *i18n.Loader, c C) string {
	if a.Now == nil {
		return a.Title(t)
	}
	return t.Get(a.Now(c))
}

// Tooltip is the action's name and its key.
func (a Action[C]) Tooltip(t *i18n.Loader) string { return Tip(a.Title(t), a.Keys) }

// Section is some of a window's actions under a heading.
type Section[C any] struct {
	Name    string
	Actions []Action[C]
}

// Map is every action a window has a key for.
type Map[C any] []Section[C]

// Press runs the first action a press is a key of.
func (m Map[C]) Press(c C, focused widget.Widget, sym xkb.Keysym, mods app.Mods) {
	for _, s := range m {
		for _, a := range s.Actions {
			if a.Do != nil && Matching(a.Keys, sym, mods) {
				a.Run(c, focused)
				return
			}
		}
	}
}

// PressBesideText is Press for a window whose keys may be plain letters: while
// a text has the keyboard it leaves the keys that type to it.
func (m Map[C]) PressBesideText(c C, focused widget.Widget, sym xkb.Keysym, mods app.Mods) {
	if !widget.Editable(focused) || passesText(sym, mods) {
		m.Press(c, focused, sym, mods)
	}
}

// passesText reports a key that types nothing and that a text does nothing by.
func passesText(sym xkb.Keysym, mods app.Mods) bool {
	return mods&(app.ModCtrl|app.ModAlt) != 0 || sym >= xkb.KeyF1 && sym <= xkb.KeyF12
}

// Sheet lists every key for a widget.ShortcutsView.
func (m Map[C]) Sheet(t *i18n.Loader) []widget.ShortcutSection {
	out := make([]widget.ShortcutSection, 0, len(m))
	for _, s := range m {
		sec := widget.ShortcutSection{Title: t.Get(s.Name)}
		for _, a := range s.Actions {
			for _, k := range a.Keys {
				sec.Items = append(sec.Items, widget.ShortcutItem{Title: a.Title(t), Keys: k.Label()})
			}
		}
		out = append(out, sec)
	}
	return out
}

type bound[C any] struct {
	c  C
	a  Action[C]
	at widget.Widget
}

func (b bound[C]) Name() string { return b.a.Name }

func (b bound[C]) Enabled() bool { return b.a.AppliesTo(b.c, b.at) }

func (b bound[C]) Activate() { b.a.Run(b.c, b.at) }

func (bound[C]) Subscribe(func()) (cancel func()) { return func() {} }

// IconItems are Items that show the icons of their actions.
func IconItems[C any](m widgets.Metrics, t *i18n.Loader, c C, at widget.Widget, groups ...[]Action[C]) []widget.MenuItem {
	items := Items(t, c, at, groups...)
	i := 0
	for g, group := range groups {
		if g > 0 {
			i++
		}
		for _, a := range group {
			if a.Icon != "" {
				items[i].Icon = m.Icon(a.Icon)
			}
			i++
		}
	}
	return items
}

// Items are the menu items of actions done at a widget, each with its key, a
// separator between the groups.
func Items[C any](t *i18n.Loader, c C, at widget.Widget, groups ...[]Action[C]) []widget.MenuItem {
	var items []widget.MenuItem
	for i, g := range groups {
		if i > 0 {
			items = append(items, widget.MenuSeparator())
		}
		for _, a := range g {
			item := widget.ActionItem(a.TitleNow(t, c), bound[C]{c: c, a: a, at: at})
			if len(a.Keys) > 0 {
				item.Accel = a.Keys[0].Label()
			}
			items = append(items, item)
		}
	}
	return items
}
