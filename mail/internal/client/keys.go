package client

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type action = keymap.Action[*Client]

func picking(c *Client, _ widget.Widget) bool {
	_, ok := c.picked()
	return ok
}

func pickingOne(c *Client, _ widget.Widget) bool {
	_, ok := c.messages.one()
	return ok
}

func pickingOutside(role mailapi.Role) func(c *Client, _ widget.Widget) bool {
	return func(c *Client, _ widget.Widget) bool {
		p, ok := c.picked()
		return ok && !c.allIn(p, role)
	}
}

func syncing(c *Client, _ widget.Widget) bool { return len(c.accounts) > 0 }

func accountFolded(folded bool) func(c *Client, _ widget.Widget) bool {
	return func(c *Client, _ widget.Widget) bool {
		row, ok := c.side.picked()
		return ok && row.kind != sideUnified && c.side.folded[row.account.ID] == folded
	}
}

func on(do func(c *Client)) func(c *Client, focused widget.Widget) {
	return func(c *Client, _ widget.Widget) { do(c) }
}

var (
	viewKeys    = []keymap.Chord{keymap.Ctrl('t')}
	sidebarKeys = []keymap.Chord{keymap.Plain(xkb.KeyF9)}
)

var (
	archiveAction     = action{Name: "mail-archive", Icon: archiveIcon, Keys: []keymap.Chord{keymap.Ctrl('e')}, Do: on((*Client).archive), Applies: pickingOutside(mailapi.RoleArchive)}
	trashAction       = action{Name: "mail-trash", Icon: symbolic.Delete, Keys: []keymap.Chord{keymap.Plain(xkb.KeyDelete)}, Do: on((*Client).trash), Applies: picking}
	deleteAction      = action{Name: "mail-delete-forever", Icon: symbolic.Delete, Keys: []keymap.Chord{keymap.Shift(xkb.KeyDelete)}, Do: on((*Client).deleteForever), Applies: picking}
	readAction        = action{Name: "mail-toggle-read", Keys: []keymap.Chord{keymap.Ctrl('u')}, Do: on((*Client).toggleRead), Applies: picking, Now: marks(mailapi.FlagSeen, "mail-mark-read", "mail-mark-unread")}
	flagAction        = action{Name: "mail-toggle-flag", Icon: flagIcon, Keys: []keymap.Chord{keymap.Ctrl('k')}, Do: on((*Client).toggleFlag), Applies: picking, Now: marks(mailapi.FlagFlagged, "mail-flag", "mail-unflag")}
	moveAction        = action{Name: "mail-move", Icon: moveIcon, Keys: []keymap.Chord{keymap.Ctrl('m')}, Do: on((*Client).moveTo), Applies: picking}
	copyLinkAction    = action{Name: "mail-copy-link", Keys: []keymap.Chord{keymap.CtrlShift('l')}, Do: on((*Client).copyLink), Applies: pickingOne}
	eventAction       = action{Name: "mail-add-to-calendar", Do: on((*Client).addToCalendar), Applies: pickingOne}
	todoAction        = action{Name: "mail-make-todo", Do: on((*Client).makeTodo), Applies: pickingOne}
	undoAction        = action{Name: "mail-undo", Keys: []keymap.Chord{keymap.Ctrl('z')}, Do: on((*Client).undo)}
	composeAction     = action{Name: "mail-compose-new", Icon: composeIcon, Keys: []keymap.Chord{keymap.Ctrl('n')}, Do: on(func(c *Client) { c.compose(NewMessage(mailto.Mail{})) })}
	showAction        = action{Name: "mail-show-message", Do: on(func(c *Client) { c.messages.activated(c.messages.anchor()) }), Applies: pickingOne}
	replyAction       = action{Name: "mail-reply", Icon: replyIcon, Keys: []keymap.Chord{keymap.Ctrl('r')}, Do: on(func(c *Client) { c.answer(Reply) }), Applies: pickingOne}
	replyAllAction    = action{Name: "mail-reply-all", Icon: replyAllIcon, Keys: []keymap.Chord{keymap.CtrlShift('r')}, Do: on(func(c *Client) { c.answer(ReplyAll) }), Applies: pickingOne}
	forwardAction     = action{Name: "mail-forward", Icon: forwardIcon, Keys: []keymap.Chord{keymap.Ctrl('l')}, Do: on(func(c *Client) { c.answer(Forward) }), Applies: pickingOne}
	searchAction      = action{Name: "mail-search", Keys: []keymap.Chord{keymap.Ctrl('f')}, Do: on(func(c *Client) { c.focus(c.messages.search) })}
	filterAction      = action{Name: "mail-filters-focus", Keys: []keymap.Chord{keymap.CtrlShift('f')}, Do: on(func(c *Client) { c.messages.narrow.open() })}
	clearAction       = action{Name: "mail-filters-clear", Icon: symbolic.X}
	selectAllAction   = action{Name: "mail-select-all", Keys: []keymap.Chord{keymap.Ctrl('a')}}
	selectAlsoAction  = action{Name: "mail-select-also", Keys: []keymap.Chord{keymap.Ctrl(xkb.KeySpace)}}
	unselectAction    = action{Name: "mail-select-none", Icon: symbolic.Close, Do: on(func(c *Client) { c.messages.unselect() })}
	viewAction        = action{Name: "mail-view-toggle", Keys: viewKeys, Do: on(func(c *Client) { c.messages.flip() })}
	syncAction        = action{Name: "mail-sync", Icon: syncIcon, Keys: []keymap.Chord{keymap.Plain(xkb.KeyF5)}, Do: on((*Client).sync), Applies: syncing}
	sidebarAction     = action{Name: "mail-sidebar-toggle", Icon: sidebarIcon, Keys: sidebarKeys, Do: func(c *Client, at widget.Widget) { c.panes.toggle(at) }}
	escapeAction      = action{Name: "mail-escape", Keys: []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, Do: on((*Client).escape)}
	paneAction        = action{Name: "mail-next-pane", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF6), keymap.Shift(xkb.KeyF6)}, Do: func(c *Client, at widget.Widget) { c.cycleFocus(at) }}
	openAction        = action{Name: "mail-open-row", Keys: []keymap.Chord{keymap.Plain(xkb.KeyRight)}, Do: func(c *Client, at widget.Widget) { c.unfold(at, true) }}
	closeAction       = action{Name: "mail-close-row", Keys: []keymap.Chord{keymap.Plain(xkb.KeyLeft)}, Do: func(c *Client, at widget.Widget) { c.unfold(at, false) }}
	showFoldersAction = action{Name: "mail-account-unfold", Icon: foldedIcon, Do: on(func(c *Client) { c.side.foldPicked(false) }), Applies: accountFolded(true)}
	hideFoldersAction = action{Name: "mail-account-fold", Icon: unfoldedIcon, Do: on(func(c *Client) { c.side.foldPicked(true) }), Applies: accountFolded(false)}
	pageAction        = action{Name: "mail-page-down", Keys: []keymap.Chord{keymap.Plain(xkb.KeySpace)}, Do: on(func(c *Client) { c.reader.turn(1) })}
	pageUpAction      = action{Name: "mail-page-up", Keys: []keymap.Chord{keymap.Shift(xkb.KeySpace)}, Do: on(func(c *Client) { c.reader.turn(-1) })}
	accountsAction    = action{Name: "mail-accounts", Keys: []keymap.Chord{keymap.Ctrl(',')}, Do: on((*Client).openAccounts)}
	helpAction        = action{Name: "mail-shortcuts", Keys: []keymap.Chord{keymap.Plain('?')}, Do: on((*Client).shortcuts)}
)

var keySections = keymap.Map[*Client]{
	{Name: "mail-keys-messages", Actions: []action{archiveAction, trashAction, deleteAction, readAction, flagAction, moveAction, copyLinkAction, undoAction, selectAllAction, selectAlsoAction}},
	{Name: "mail-keys-writing", Actions: []action{composeAction, replyAction, replyAllAction, forwardAction}},
	{Name: "mail-keys-navigation", Actions: []action{searchAction, filterAction, viewAction, sidebarAction, escapeAction, syncAction, paneAction, openAction, closeAction, pageAction, pageUpAction, accountsAction, helpAction}},
}

func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, c.key)
}

func (c *Client) key(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
	focused := r.Focused()
	c.messages.keyed = focused != nil && widget.DescendsFrom(focused, c.messages.list)
	defer c.messages.offer()
	if m := c.composer; m != nil && widget.DescendsFrom(focused, m.root) {
		m.key(sym, mods)
		return
	}
	if widget.Editable(focused) {
		return
	}
	c.keymap.Press(c, focused, sym, mods)
}

// marks is what toggling flag does to the messages picked.
func marks(flag mailapi.Flag, set, clear string) func(c *Client) string {
	return func(c *Client) string {
		if p, ok := c.picked(); ok {
			if _, off := states(c.messages, p.ids, flag); len(off) == 0 {
				return clear
			}
		}
		return set
	}
}

// escape goes back from several messages picked to one, and closes a sidebar
// that is over the list.
func (c *Client) escape() {
	if c.messages.several() && !c.panes.overlaid {
		c.messages.unselect()
		return
	}
	c.panes.close()
}

func (c *Client) openAccounts() {
	c.cfg.Host.OpenSetting(settingspage.Setting{Path: settingspage.AccountsPath})
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("mail-shortcuts"), c.keymap.Sheet(locale.T()))
}

func (c *Client) unfold(focused widget.Widget, open bool) {
	switch focused {
	case widget.Widget(c.messages.list):
		c.messages.expand(open)
	case widget.Widget(c.side.List):
		c.side.unfold(open)
	}
}

func (c *Client) cycleFocus(focused widget.Widget) {
	if focused == widget.Widget(c.messages.list) && c.panes.sidebarShows(c.panes.showing()) {
		c.focus(c.side.List)
		return
	}
	c.focus(c.messages.list)
}

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("mail: move the keyboard focus: %v", err)
	}
}
