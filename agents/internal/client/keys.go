package client

import (
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

type action = keymap.Action[*Client]

func on(do func(c *Client)) func(c *Client, focused widget.Widget) {
	return func(c *Client, _ widget.Widget) { do(c) }
}

const (
	newName         = "agents-new"
	openProjectName = "agents-open-project"
)

var (
	newKeys     = []keymap.Chord{keymap.Ctrl('n')}
	sidebarKeys = []keymap.Chord{keymap.Plain(xkb.KeyF9)}
)

var (
	newAction     = action{Name: newName, Icon: symbolic.SquarePen, Keys: newKeys, Do: on((*Client).Begin)}
	projectAction = action{Name: openProjectName, Icon: symbolic.FolderOpen, Keys: []keymap.Chord{keymap.Ctrl('o')}, Do: on((*Client).chooseProject)}
	searchAction  = action{Name: "agents-search", Icon: symbolic.Search, Keys: []keymap.Chord{keymap.CtrlShift('f')}, Do: on((*Client).search)}

	nextAction     = action{Name: "agents-next-session", Keys: []keymap.Chord{keymap.Alt(xkb.KeyDown)}, Do: on(func(c *Client) { c.side.step(1) })}
	previousAction = action{Name: "agents-previous-session", Keys: []keymap.Chord{keymap.Alt(xkb.KeyUp)}, Do: on(func(c *Client) { c.side.step(-1) })}

	sidebarAction = action{Name: "agents-sidebar-toggle", Icon: symbolic.PanelLeft, Keys: sidebarKeys, Do: func(c *Client, at widget.Widget) { c.panes.toggle(at) }}
	closeAction   = action{Name: "agents-sidebar-close", Keys: []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, Do: on(func(c *Client) { c.panes.close() })}
	paneAction    = action{Name: "agents-next-pane", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF6), keymap.Shift(xkb.KeyF6)}, Do: func(c *Client, at widget.Widget) { c.cycleFocus(at) }}
	helpAction    = action{Name: "agents-shortcuts", Keys: []keymap.Chord{keymap.Plain('?'), keymap.Plain(xkb.KeyF1)}, Do: on((*Client).shortcuts)}
)

var keySections = keymap.Map[*Client]{
	{Name: "agents-keys-sessions", Actions: []action{newAction, projectAction, searchAction, nextAction, previousAction}},
	{Name: "agents-keys-window", Actions: []action{sidebarAction, closeAction, paneAction, helpAction}},
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("agents-shortcuts"), c.keymap.Sheet(locale.T()))
}

func (c *Client) search() {
	c.panes.showSidebar()
	c.side.search.SelectAll()
	c.focus(c.side.search)
}

// cycleFocus goes from the sidebar to the session and back.
func (c *Client) cycleFocus(focused widget.Widget) {
	if c.panes.sidebarShows() && (focused == nil || !widget.DescendsFrom(focused, c.side.root)) {
		c.focus(c.side.list)
		return
	}
	c.page.takeKeyboard()
}
