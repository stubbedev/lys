package client

import (
	"github.com/stubbedev/lys/agents/desk"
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

	renameAction = action{Name: "agents-rename", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF2)}, Do: on((*Client).rename), Applies: inSession}
	deleteAction = action{Name: "agents-delete", Keys: []keymap.Chord{keymap.Plain(xkb.KeyDelete)}, Do: on((*Client).deleteOpen), Applies: inList}
	// deleteAnyAction deletes the session that is shown wherever the keyboard is,
	// which the key does in the list alone.
	deleteAnyAction = action{Name: "agents-delete", Do: on((*Client).deleteOpen), Applies: inSession}
	allowedAction   = action{Name: "agents-allowed", Do: on((*Client).showAllowed), Applies: inProject}
	goalAction      = action{Name: "agents-goal", Icon: symbolic.Pencil, Keys: []keymap.Chord{keymap.Ctrl('g')}, Do: on((*Client).askGoal), Applies: inSession}
	clearGoalAction = action{Name: "agents-goal-clear", Icon: symbolic.X, Do: on((*Client).clearGoal), Applies: aimed}
	backAction      = action{Name: "agents-go-back", Keys: []keymap.Chord{keymap.Alt(xkb.KeyLeft)}, Do: on((*Client).chooseBack), Applies: rested}
	forthAction     = action{Name: "agents-back-undone", Do: on((*Client).undoBack), Applies: wentBack}
	foldAction      = action{Name: "agents-fold-project", Do: on((*Client).foldChosen), Applies: chosenProject}
	reviewAction    = action{Name: "agents-review-project", Do: on(func(c *Client) { c.review(c.current().ID, c.besideProject()) }), Applies: inProject}
	bringAction     = action{Name: "agents-copy-bring", Do: on((*Client).bringOver), Applies: inCopy}
	openCopyAction  = action{Name: "agents-copy-open", Do: on((*Client).openCopy), Applies: inCopy}
	dropAction      = action{Name: "agents-copy-drop", Do: on((*Client).dropCopy), Applies: inCopy}
	undoAction      = action{Name: "agents-undo", Keys: []keymap.Chord{keymap.Ctrl('z')}, Do: on(func(c *Client) { c.history.Back() }), Applies: outsideText}
	redoAction      = action{Name: "agents-redo", Keys: []keymap.Chord{keymap.CtrlShift('z')}, Do: on(func(c *Client) { c.history.Forward() }), Applies: outsideText}

	sendAction    = action{Name: "agents-send", Icon: symbolic.ArrowUp, Keys: []keymap.Chord{keymap.Plain(xkb.KeyReturn)}}
	lineAction    = action{Name: "agents-new-line", Keys: []keymap.Chord{keymap.Shift(xkb.KeyReturn)}}
	filesAction   = action{Name: "agents-add-files", Icon: symbolic.Paperclip, Keys: []keymap.Chord{keymap.CtrlShift('a')}, Do: on(func(c *Client) { c.page.talk.composer.chooseFiles() }), Applies: inSession}
	commandAction = action{Name: "agents-add-command", Icon: symbolic.SquareTerminal, Do: on(func(c *Client) { c.page.talk.composer.mark(desk.CommandMark) }), Applies: inSession}
	mentionAction = action{Name: "agents-add-mention", Icon: symbolic.FileText, Do: on(func(c *Client) { c.page.talk.composer.mark(desk.FileMark) }), Applies: inSession}
	stopAction    = action{Name: "agents-stop", Keys: []keymap.Chord{keymap.Ctrl('.')}, Do: on(func(c *Client) { c.page.talk.composer.stop() }), Applies: atWork}
	answerAction  = action{Name: "agents-to-ask", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF8)}, Do: on(func(c *Client) { c.page.talk.asks.takeKeyboard() }), Applies: asked}

	sidebarAction = action{Name: "agents-sidebar-toggle", Icon: symbolic.PanelLeft, Keys: sidebarKeys, Do: func(c *Client, at widget.Widget) { c.panes.ToggleSidebar(at) }}
	closeAction   = action{Name: "agents-sidebar-close", Keys: []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, Do: on((*Client).dismiss)}
	paneAction    = action{Name: "agents-next-pane", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF6), keymap.Shift(xkb.KeyF6)}, Do: func(c *Client, at widget.Widget) { c.cycleFocus(at) }}
	helpAction    = action{Name: "agents-shortcuts", Keys: []keymap.Chord{keymap.Plain('?'), keymap.Plain(xkb.KeyF1)}, Do: on((*Client).shortcuts)}
)

// sessionActions are what can be done about a session, copyActions about the copy
// it works in, and projectActions about its project.
var (
	sessionActions = [][]action{{goalAction}, {renameAction, deleteAnyAction}, {backAction, forthAction}, {helpAction}}
	copyActions    = [][]action{{bringAction, openCopyAction}, {dropAction}}
	projectActions = [][]action{{newAction}, {allowedAction, reviewAction}}
)

// addActions are what can go with a prompt.
var addActions = []action{filesAction, mentionAction, commandAction}

var keySections = keymap.Map[*Client]{
	{Name: "agents-keys-sessions", Actions: []action{newAction, projectAction, searchAction, nextAction, previousAction, renameAction, deleteAction, backAction, undoAction, redoAction}},
	{Name: "agents-keys-write", Actions: []action{sendAction, lineAction, filesAction, goalAction, stopAction, answerAction}},
	{Name: "agents-keys-window", Actions: []action{sidebarAction, closeAction, paneAction, helpAction}},
}

func inSession(c *Client, _ widget.Widget) bool { return c.open() != "" }

// inList reports that a session of the list is meant, rather than text that is
// written.
func inList(c *Client, focused widget.Widget) bool {
	return inSession(c, focused) && focused != nil && widget.DescendsFrom(focused, c.side.List) && !widget.Editable(focused)
}

// chosenProject reports that a row of a project is chosen in the list.
func chosenProject(c *Client, _ widget.Widget) bool { return c.side.chosen().project != "" }

func inProject(c *Client, _ widget.Widget) bool { return c.current() != nil }

// outsideText leaves undoing what was typed to the text it was typed in.
func outsideText(_ *Client, focused widget.Widget) bool { return !widget.Editable(focused) }

func atWork(c *Client, _ widget.Widget) bool {
	shown := c.page.talk.shown
	return shown != nil && shown.Turn != nil
}

// rested reports a session that something was said in, and in which nothing goes
// on that would have to end first.
func rested(c *Client, _ widget.Widget) bool {
	shown := c.page.talk.shown
	return shown != nil && desk.Rested(shown)
}

// wentBack reports a session that went back and was not worked in since.
func wentBack(c *Client, _ widget.Widget) bool {
	shown := c.page.talk.shown
	return shown != nil && desk.WentBack(shown)
}

// aimed reports a session that has a goal.
func aimed(c *Client, _ widget.Widget) bool {
	shown := c.page.talk.shown
	return shown != nil && shown.Session.Goal != nil
}

func asked(c *Client, _ widget.Widget) bool { return c.page.talk.asks.shown != nil }

// dismiss closes what is open over the window's content.
func (c *Client) dismiss() {
	if !c.page.talk.composer.offers.close() {
		c.panes.CloseSidebar()
	}
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("agents-shortcuts"), c.keymap.Sheet(locale.T()))
}

func (c *Client) search() {
	c.panes.ShowSidebar()
	c.side.search.SelectAll()
	c.focus(c.side.search)
}

// cycleFocus goes from the sidebar to the field, on to what was said and back.
func (c *Client) cycleFocus(focused widget.Widget) {
	talk := c.page.talk
	switch {
	case focused != nil && talk.reading.Visible() && (widget.DescendsFrom(focused, talk.composer.root) || widget.DescendsFrom(focused, talk.asks.root)):
		c.focus(talk.reading)
	case c.panes.SidebarShows() && (focused == nil || !widget.DescendsFrom(focused, c.side.root)):
		c.focus(c.side.List)
	default:
		c.page.takeKeyboard()
	}
}
