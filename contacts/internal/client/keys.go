package client

import (
	"unicode"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type action = keymap.Action[*Client]

func on(do func(c *Client)) func(c *Client, focused widget.Widget) {
	return func(c *Client, _ widget.Widget) { do(c) }
}

func picking(c *Client, _ widget.Widget) bool { return len(c.picked()) > 0 }

func pickingSome(c *Client, _ widget.Widget) bool { return len(c.picked()) > 1 }

// saying reports a person on the page with something of a kind
// that there is something to do with.
func saying(k *kind) func(c *Client, focused widget.Widget) bool {
	return func(c *Client, _ widget.Widget) bool {
		d := c.page.card()
		return d != nil && len(doableOf(k, d.person)) > 0
	}
}

// reachable reports people who can be written to: of several that is only known
// once they are read.
func reachable(c *Client, focused widget.Widget) bool {
	return pickingSome(c, focused) || saying(emailKind)(c, focused)
}

func meets(c *Client, _ widget.Widget) bool {
	d := c.page.card()
	return d != nil && room(d.person) != ""
}

func onPage(c *Client, _ widget.Widget) bool { return c.page.card() != nil }

func pictured(c *Client, _ widget.Widget) bool {
	d := c.page.card()
	return d != nil && len(d.writable()) > 0
}

func inGroup(c *Client, _ widget.Widget) bool {
	g, ok := c.listedGroup()
	return ok && !g.ReadOnly
}

func inBook(c *Client, _ widget.Widget) bool {
	_, ok := c.listedBook()
	return ok
}

func inOwnBook(c *Client, _ widget.Widget) bool {
	b, ok := c.listedBook()
	return ok && !b.ReadOnly && !b.Usual
}

func inRemovableBook(c *Client, _ widget.Widget) bool {
	b, ok := c.listedBook()
	return ok && c.shelves.removable(b)
}

// outsideText leaves undoing what was typed to the text it was typed in.
func outsideText(_ *Client, focused widget.Widget) bool { return !widget.Editable(focused) }

func inSidebar(c *Client, focused widget.Widget) bool {
	return focused != nil && widget.DescendsFrom(focused, c.side.Root)
}

func somethingHere(c *Client, focused widget.Widget) bool {
	if inSidebar(c, focused) {
		return inGroup(c, focused)
	}
	return picking(c, focused)
}

// settingsAt opens Settings at a setting.
func settingsAt(path string) func(*Client, widget.Widget) {
	return on(func(c *Client) { c.cfg.Host.OpenSetting(settingspage.Setting{Path: path}) })
}

// deleteHere deletes the people that are picked, or with the keyboard in the
// sidebar the group that is listed.
func deleteHere(c *Client, focused widget.Widget) {
	if inSidebar(c, focused) {
		c.deleteGroup()
		return
	}
	c.delete()
}

const exportName = "contacts-export"

var (
	sidebarKeys = []keymap.Chord{keymap.Plain(xkb.KeyF9)}
	aloneKeys   = []keymap.Chord{keymap.Shift(xkb.KeyF9)}
	newKeys     = []keymap.Chord{keymap.Ctrl('n')}
)

// actions are everything the window can do.
type actions struct {
	begin        action
	write        action
	call         action
	video        action
	invite       action
	picture      action
	chooseGroups action
	shareCode    action
	copy         action
	copyLink     action
	export       action
	join         action
	delete       action
	undo         action
	redo         action
	search       action
	next         action
	previous     action
	newGroup     action
	renameGroup  action
	deleteGroup  action
	newBook      action
	addFolder    action
	renameBook   action
	usual        action
	removeBook   action
	importFiles  action
	exportPlace  action
	sidebar      action
	alone        action
	back         action
	close        action
	pane         action
	sync         action
	accounts     action
	settings     action
	help         action

	// people are done with those picked in the list, and person with the one on
	// the page.
	people, person [][]action
	keys           keymap.Map[*Client]
}

func newActions() *actions {
	a := &actions{
		begin:        action{Name: "contacts-new", Icon: symbolic.UserPlus, Keys: newKeys, Do: on(func(c *Client) { c.Begin(contactsapi.Mailbox{}) })},
		write:        action{Name: "contacts-write", Icon: symbolic.Mail, Keys: []keymap.Chord{keymap.Ctrl('m')}, Do: on((*Client).write), Applies: reachable},
		call:         action{Name: "contacts-call", Icon: symbolic.Phone, Keys: []keymap.Chord{keymap.Ctrl('l')}, Do: (*Client).call, Applies: saying(phoneKind)},
		video:        action{Name: "contacts-video", Icon: symbolic.Video, Keys: []keymap.Chord{keymap.CtrlShift('l')}, Do: on((*Client).video), Applies: meets},
		invite:       action{Name: "contacts-invite", Icon: symbolic.Calendar, Keys: []keymap.Chord{keymap.CtrlShift('m')}, Do: on((*Client).invite), Applies: reachable},
		picture:      action{Name: "contacts-picture", Icon: symbolic.Camera, Keys: []keymap.Chord{keymap.CtrlShift('p')}, Do: (*Client).choosePicture, Applies: pictured},
		chooseGroups: action{Name: "contacts-choose-groups", Icon: symbolic.Tag, Keys: []keymap.Chord{keymap.Ctrl('g')}, Do: (*Client).chooseGroups, Applies: picking},
		shareCode:    action{Name: "contacts-share-code", Icon: symbolic.ScanQRCode, Keys: []keymap.Chord{keymap.CtrlShift('q')}, Do: on((*Client).shareCode), Applies: onPage},
		copy:         action{Name: "contacts-copy", Icon: symbolic.Copy, Keys: []keymap.Chord{keymap.CtrlShift('c')}, Do: on((*Client).copy), Applies: picking},
		copyLink:     action{Name: "contacts-copy-link", Do: on((*Client).copyLink), Applies: onPage},
		export:       action{Name: exportName, Icon: symbolic.Save, Keys: []keymap.Chord{keymap.Ctrl('s')}, Do: on((*Client).export), Applies: picking},
		join:         action{Name: "contacts-join", Icon: symbolic.Merge, Keys: []keymap.Chord{keymap.Ctrl('j')}, Do: on((*Client).join), Applies: pickingSome},
		delete:       action{Name: "contacts-delete", Icon: symbolic.Delete, Keys: []keymap.Chord{keymap.Plain(xkb.KeyDelete)}, Do: deleteHere, Applies: somethingHere},
		undo:         action{Name: "contacts-undo", Keys: []keymap.Chord{keymap.Ctrl('z')}, Do: on(func(c *Client) { c.history.Back() }), Applies: outsideText},
		redo:         action{Name: "contacts-redo", Keys: []keymap.Chord{keymap.CtrlShift('z')}, Do: on(func(c *Client) { c.history.Forward() }), Applies: outsideText},

		search:   action{Name: "contacts-search", Icon: symbolic.Search, Keys: []keymap.Chord{keymap.Ctrl('f')}, Do: on((*Client).search)},
		next:     action{Name: "contacts-next-letter", Keys: []keymap.Chord{keymap.Alt(xkb.KeyDown)}, Do: on(func(c *Client) { c.list.nextSection(1) })},
		previous: action{Name: "contacts-previous-letter", Keys: []keymap.Chord{keymap.Alt(xkb.KeyUp)}, Do: on(func(c *Client) { c.list.nextSection(-1) })},

		newGroup:    action{Name: "contacts-new-group", Keys: []keymap.Chord{keymap.CtrlShift('n')}, Do: on((*Client).newGroup)},
		renameGroup: action{Name: "contacts-rename-group", Do: on((*Client).renameGroup), Applies: inGroup},
		deleteGroup: action{Name: "contacts-delete-group", Do: on((*Client).deleteGroup), Applies: inGroup},
		newBook:     action{Name: "contacts-new-book", Do: on((*Client).newBook)},
		addFolder:   action{Name: "contacts-add-folder", Do: on((*Client).addFolder)},
		renameBook:  action{Name: "contacts-rename-book", Do: on((*Client).renameBook), Applies: inBook},
		usual:       action{Name: "contacts-make-usual", Do: on((*Client).makeUsual), Applies: inOwnBook},
		removeBook:  action{Name: "contacts-remove-book", Do: on((*Client).removeBook), Applies: inRemovableBook},
		importFiles: action{Name: "contacts-import", Icon: symbolic.Download, Keys: []keymap.Chord{keymap.Ctrl('o')}, Do: on((*Client).chooseImport)},
		exportPlace: action{Name: "contacts-export-place", Do: on((*Client).exportPlace)},

		sidebar:  action{Name: "contacts-sidebar-toggle", Icon: symbolic.PanelLeft, Keys: sidebarKeys, Do: func(c *Client, at widget.Widget) { c.panes.ToggleSidebar(at) }},
		alone:    action{Name: "contacts-alone-toggle", Icon: symbolic.List, Keys: aloneKeys, Do: func(c *Client, at widget.Widget) { c.panes.ToggleList(at) }},
		back:     action{Name: "contacts-back", Icon: symbolic.ChevronLeft, Keys: []keymap.Chord{keymap.Alt(xkb.KeyLeft)}, Do: on(func(c *Client) { c.panes.Back() })},
		close:    action{Name: "contacts-sidebar-close", Keys: []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, Do: on(func(c *Client) { c.panes.CloseSidebar() })},
		pane:     action{Name: "contacts-next-pane", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF6), keymap.Shift(xkb.KeyF6)}, Do: func(c *Client, at widget.Widget) { c.panes.Cycle(at, c.page.vacant()) }},
		sync:     action{Name: "contacts-sync", Icon: symbolic.RefreshCw, Keys: []keymap.Chord{keymap.Plain(xkb.KeyF5)}, Do: on((*Client).sync)},
		accounts: action{Name: "contacts-accounts", Do: settingsAt(settingspage.AccountsPath)},
		settings: action{Name: "contacts-settings", Keys: []keymap.Chord{keymap.Ctrl(',')}, Do: settingsAt(settingspage.ContactsPath)},
		help:     action{Name: "contacts-shortcuts", Keys: []keymap.Chord{keymap.Plain('?'), keymap.Plain(xkb.KeyF1)}, Do: on((*Client).shortcuts)},
	}
	a.people = [][]action{{a.write, a.invite}, {a.chooseGroups, a.copy, a.export}, {a.join, a.delete}}
	a.person = [][]action{
		{a.picture, a.chooseGroups},
		{a.shareCode, a.copy, a.copyLink, a.export},
		{a.join, a.delete},
		{a.newGroup, a.importFiles, a.help},
	}
	a.keys = keymap.Map[*Client]{
		{Name: "contacts-keys-people", Actions: []action{
			a.begin, a.write, a.call, a.video, a.invite, a.chooseGroups, a.picture, a.join, a.delete, a.undo, a.redo,
		}},
		{Name: "contacts-keys-find", Actions: []action{a.search, a.next, a.previous}},
		{Name: "contacts-keys-share", Actions: []action{a.importFiles, a.export, a.copy, a.shareCode}},
		{Name: "contacts-keys-window", Actions: []action{a.newGroup, a.sidebar, a.alone, a.back, a.close, a.pane, a.sync, a.settings, a.accounts, a.help}},
	}
	return a
}

// OnKey is the window's key hook, which hears a key after the widget with the
// keyboard did. What is typed in the list begins a search.
func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, func(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
		focused := r.Focused()
		typed := xkb.KeysymToUTF32(sym)
		if focused == widget.Widget(c.list.list) && mods&(app.ModCtrl|app.ModAlt) == 0 && (unicode.IsLetter(typed) || unicode.IsDigit(typed)) {
			c.list.typed(typed)
			return
		}
		c.actions.keys.PressBesideText(c, focused, sym, mods)
	})
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("contacts-shortcuts"), c.actions.keys.Sheet(locale.T()))
}

func (c *Client) search() {
	c.panes.ShowList()
	c.list.search.SelectAll()
	c.focus(c.list.search)
}

func (c *Client) iconButton(a action) *widget.Button {
	return keymap.Button(c.cfg.Metrics, locale.T(), c, a)
}

func (c *Client) toolbar() *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), c.cfg.Space(tokens.SpaceSM))
	bar.AddClass("pane-toolbar", css.Toolbar)
	return bar
}
