package client

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const heldMods = app.ModCtrl | app.ModAlt | app.ModSuper | app.ModShift

type chord struct {
	sym  xkb.Keysym
	mods app.Mods
}

var modifierNames = map[widget.Mods]string{
	widget.ModCtrl:  "mail-key-ctrl",
	widget.ModShift: "mail-key-shift",
	widget.ModAlt:   "mail-key-alt",
	widget.ModSuper: "mail-key-super",
}

var keyNames = map[xkb.Keysym]string{
	xkb.KeyDelete: "mail-key-delete",
	xkb.KeyReturn: "mail-key-enter",
	xkb.KeyEscape: "mail-key-escape",
	xkb.KeySpace:  "mail-key-space",
	xkb.KeyLeft:   "mail-key-left",
	xkb.KeyRight:  "mail-key-right",
}

func (k chord) label(t *i18n.Loader) string {
	parts := make([]string, 0, len(modifierNames)+1)
	for mod := range widget.AccelModifiers() {
		if widget.Mods(k.mods)&mod != 0 {
			parts = append(parts, t.Get(modifierNames[mod]))
		}
	}
	return strings.Join(append(parts, keyName(t, k.sym)), "+")
}

func keyName(t *i18n.Loader, sym xkb.Keysym) string {
	if key, ok := keyNames[sym]; ok {
		return t.Get(key)
	}
	label, ok := widget.KeyLabel(sym)
	if !ok {
		panic(fmt.Sprintf("mail: no name for the key %#x a shortcut is bound to", sym))
	}
	return label
}

func matching(keys []chord, sym xkb.Keysym, mods app.Mods) bool {
	return slices.ContainsFunc(keys, func(k chord) bool { return k.matches(sym, mods) })
}

func (k chord) matches(sym xkb.Keysym, mods app.Mods) bool {
	held := mods & heldMods
	if r := xkb.KeysymToUTF32(sym); unicode.IsPunct(r) || unicode.IsSymbol(r) {
		held &^= app.ModShift
	}
	return k.sym == sym && k.mods == held
}

type action struct {
	name, icon string
	keys       []chord
	do         func(c *Client, focused widget.Widget)
}

func on(do func(c *Client)) func(c *Client, focused widget.Widget) {
	return func(c *Client, _ widget.Widget) { do(c) }
}

func ctrl(sym xkb.Keysym) chord { return chord{sym: sym, mods: app.ModCtrl} }

func plain(sym xkb.Keysym) chord { return chord{sym: sym} }

func shift(sym xkb.Keysym) chord { return chord{sym: sym, mods: app.ModShift} }

func ctrlShift(sym xkb.Keysym) chord { return chord{sym: sym, mods: app.ModCtrl | app.ModShift} }

var (
	viewKeys    = []chord{ctrl('t')}
	sidebarKeys = []chord{plain(xkb.KeyF9)}
)

var (
	archiveAction  = action{"mail-archive", archiveIcon, []chord{ctrl('e')}, on((*Client).archive)}
	trashAction    = action{"mail-trash", trashIcon, []chord{plain(xkb.KeyDelete)}, on((*Client).trash)}
	deleteAction   = action{"mail-delete-forever", trashIcon, []chord{shift(xkb.KeyDelete)}, on((*Client).deleteForever)}
	readAction     = action{"mail-toggle-read", readIcon, []chord{ctrl('u')}, on((*Client).toggleRead)}
	flagAction     = action{"mail-toggle-flag", flagIcon, []chord{ctrl('k')}, on((*Client).toggleFlag)}
	moveAction     = action{"mail-move", moveIcon, []chord{ctrl('m')}, on((*Client).moveTo)}
	undoAction     = action{"mail-undo", "", []chord{ctrl('z')}, on((*Client).undo)}
	composeAction  = action{"mail-compose-new", composeIcon, []chord{ctrl('n')}, on(func(c *Client) { c.compose(NewMessage(mailto.Mail{})) })}
	replyAction    = action{"mail-reply", replyIcon, []chord{ctrl('r')}, on(func(c *Client) { c.answer(Reply) })}
	replyAllAction = action{"mail-reply-all", replyAllIcon, []chord{ctrlShift('r')}, on(func(c *Client) { c.answer(ReplyAll) })}
	forwardAction  = action{"mail-forward", forwardIcon, []chord{ctrl('l')}, on(func(c *Client) { c.answer(Forward) })}
	searchAction   = action{"mail-search", "", []chord{ctrl('f')}, on(func(c *Client) { c.focus(c.messages.search) })}
	filterAction   = action{"mail-filters-toggle", "", []chord{ctrlShift('f')}, on(func(c *Client) {
		if first, open := c.messages.filters.flip(); open {
			c.focus(first)
		}
	})}
	viewAction    = action{"mail-view-toggle", threadedIcon, viewKeys, on(func(c *Client) { c.messages.flip() })}
	syncAction    = action{"mail-sync", syncIcon, []chord{plain(xkb.KeyF5)}, on((*Client).sync)}
	sidebarAction = action{"mail-sidebar-toggle", sidebarIcon, sidebarKeys, func(c *Client, at widget.Widget) { c.panes.toggle(at) }}
	sidebarClose  = action{"mail-sidebar-close", "", []chord{plain(xkb.KeyEscape)}, on(func(c *Client) { c.panes.close() })}
	paneAction    = action{"mail-next-pane", "", []chord{plain(xkb.KeyF6), shift(xkb.KeyF6)}, func(c *Client, at widget.Widget) { c.cycleFocus(at) }}
	openAction    = action{"mail-open-row", "", []chord{plain(xkb.KeyRight)}, func(c *Client, at widget.Widget) { c.unfold(at, true) }}
	closeAction   = action{"mail-close-row", "", []chord{plain(xkb.KeyLeft)}, func(c *Client, at widget.Widget) { c.unfold(at, false) }}
	pageAction    = action{"mail-page-down", "", []chord{plain(xkb.KeySpace)}, on(func(c *Client) { c.reader.turn(1) })}
	pageUpAction  = action{"mail-page-up", "", []chord{shift(xkb.KeySpace)}, on(func(c *Client) { c.reader.turn(-1) })}
	helpAction    = action{"mail-shortcuts", "", []chord{plain('?')}, on((*Client).shortcuts)}
)

type keySection struct {
	name    string
	actions []action
}

var keySections = []keySection{
	{"mail-keys-messages", []action{archiveAction, trashAction, deleteAction, readAction, flagAction, moveAction, undoAction}},
	{"mail-keys-writing", []action{composeAction, replyAction, replyAllAction, forwardAction}},
	{"mail-keys-navigation", []action{searchAction, filterAction, viewAction, sidebarAction, sidebarClose, syncAction, paneAction, openAction, closeAction, pageAction, pageUpAction, helpAction}},
}

func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, c.key)
}

func (c *Client) key(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	focused := r.Focused()
	if m := c.composer; m != nil && widget.DescendsFrom(focused, m.root) {
		m.key(sym, mods)
		return
	}
	if widget.Editable(focused) {
		return
	}
	for _, s := range c.keymap {
		for _, a := range s.actions {
			if matching(a.keys, sym, mods) {
				a.do(c, focused)
				return
			}
		}
	}
}

func (a action) title() string { return locale.T().Get(a.name) }

func (a action) tooltip() string { return shortcutTip(a.title(), a.keys) }

func shortcutTip(title string, keys []chord) string {
	if len(keys) == 0 {
		return title
	}
	return title + " (" + keys[0].label(locale.T()) + ")"
}

func shortcutSections(keymap []keySection) []widget.ShortcutSection {
	out := make([]widget.ShortcutSection, 0, len(keymap))
	for _, s := range keymap {
		sec := widget.ShortcutSection{Title: locale.T().Get(s.name)}
		for _, a := range s.actions {
			for _, k := range a.keys {
				sec.Items = append(sec.Items, widget.ShortcutItem{Title: a.title(), Keys: k.label(locale.T())})
			}
		}
		out = append(out, sec)
	}
	return out
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("mail-shortcuts"), shortcutSections(c.keymap))
}

func (c *Client) unfold(focused widget.Widget, open bool) {
	switch focused {
	case widget.Widget(c.messages.list):
		c.messages.expand(open)
	case widget.Widget(c.side.list):
		c.side.unfold(open)
	}
}

func (c *Client) cycleFocus(focused widget.Widget) {
	if focused == widget.Widget(c.messages.list) && c.panes.sidebarShows(c.panes.showing()) {
		c.focus(c.side.list)
		return
	}
	c.focus(c.messages.list)
}

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("mail: move the keyboard focus: %v", err)
	}
}
