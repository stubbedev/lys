package client

import (
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type action = keymap.Action[*Client]

func on(do func(c *Client)) func(c *Client, focused widget.Widget) {
	return func(c *Client, _ widget.Widget) { do(c) }
}

func turning(by int) func(c *Client, _ widget.Widget) { return on(func(c *Client) { c.turn(by) }) }

// byDays is days where a page is some days of a week, and else page.
func byDays(page, days string) func(c *Client) string {
	return func(c *Client) string {
		if h, ok := c.views.shown.(*hours); ok && h.partly() {
			return days
		}
		return page
	}
}

// settingsAt opens Settings at a setting.
func settingsAt(path string) func(c *Client, _ widget.Widget) {
	return on(func(c *Client) { c.cfg.Host.OpenSetting(settingspage.Setting{Path: path}) })
}

// walks reports whether the keyboard is in a view that walks its days by the
// arrows itself.
func walks(focused widget.Widget) bool {
	switch focused.(type) {
	case *todoList, *widget.TimeGrid, *widget.MonthGrid, *widget.Calendar, *widget.ToggleGroup, *widget.ToggleButton:
		return true
	}
	return false
}

func stays(_ *Client, focused widget.Widget) bool { return !walks(focused) }

var sidebarKeys = []keymap.Chord{keymap.Plain(xkb.KeyF9)}

var (
	todayAction    = action{Name: "calendar-today", Keys: []keymap.Chord{keymap.Plain('t')}, Do: on((*Client).goToday)}
	previousAction = action{Name: "calendar-previous", Icon: symbolic.ChevronLeft, Keys: []keymap.Chord{keymap.Ctrl(xkb.KeyPageUp)}, Do: turning(-1), Now: byDays("calendar-previous", "calendar-previous-days")}
	nextAction     = action{Name: "calendar-next", Icon: symbolic.ChevronRight, Keys: []keymap.Chord{keymap.Ctrl(xkb.KeyPageDown)}, Do: turning(1), Now: byDays("calendar-next", "calendar-next-days")}
	backAction     = action{Name: "calendar-previous", Keys: []keymap.Chord{keymap.Plain(xkb.KeyLeft)}, Do: turning(-1), Applies: stays}
	onAction       = action{Name: "calendar-next", Keys: []keymap.Chord{keymap.Plain(xkb.KeyRight)}, Do: turning(1), Applies: stays}
	dateAction     = action{Name: "calendar-go-to-date", Keys: []keymap.Chord{keymap.Plain('g')}, Do: on((*Client).chooseDate)}
	sidebarAction  = action{Name: "calendar-sidebar-toggle", Icon: symbolic.PanelLeft, Keys: sidebarKeys, Do: func(c *Client, at widget.Widget) { c.panes.toggle(at) }}
	sidebarClose   = action{Name: "calendar-sidebar-close", Keys: []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, Do: on(func(c *Client) { c.panes.close() })}
	paneAction     = action{Name: "calendar-next-pane", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF6), keymap.Shift(xkb.KeyF6)}, Do: func(c *Client, at widget.Widget) { c.cycleFocus(at) }}
	syncAction     = action{Name: "calendar-sync", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF5)}, Do: on((*Client).sync)}
	newAction      = action{Name: "calendar-new-event", Icon: symbolic.Plus, Keys: []keymap.Chord{keymap.Ctrl('n')}, Do: on((*Client).composeHere)}
	todoAction     = action{Name: "calendar-todo-new", Keys: []keymap.Chord{keymap.CtrlShift('n')}, Do: on((*Client).writeTodo)}
	findAction     = action{Name: "calendar-find", Icon: symbolic.Search, Keys: []keymap.Chord{keymap.Ctrl('f')}, Do: on((*Client).find)}
	printAction    = action{Name: "calendar-print", Keys: []keymap.Chord{keymap.Ctrl('p')}, Do: on((*Client).print)}
	importAction   = action{Name: "calendar-import", Keys: []keymap.Chord{keymap.Ctrl('o')}, Do: on((*Client).importFiles)}
	exportAction   = action{Name: "calendar-export", Keys: []keymap.Chord{keymap.Ctrl('e')}, Do: on((*Client).exportCalendar)}
	undoAction     = action{Name: "calendar-undo", Keys: []keymap.Chord{keymap.Ctrl('z')}, Do: on(func(c *Client) { c.history.Back() })}
	redoAction     = action{Name: "calendar-redo", Keys: []keymap.Chord{keymap.CtrlShift('z')}, Do: on(func(c *Client) { c.history.Forward() })}
	declinedAction = action{Name: "calendar-declined-toggle", Keys: []keymap.Chord{keymap.Ctrl('h')}, Do: on((*Client).toggleDeclined)}
	settingsAction = action{Name: "calendar-settings", Keys: []keymap.Chord{keymap.Ctrl(',')}, Do: settingsAt(settingspage.CalendarsPath)}
	accountsAction = action{Name: "calendar-accounts", Do: settingsAt(settingspage.AccountsPath)}
	helpAction     = action{Name: "calendar-shortcuts", Keys: []keymap.Chord{keymap.Plain('?')}, Do: on((*Client).shortcuts)}
)

// The actions for the todo that is chosen. The list takes the keys of the first
// three by itself, and the key map has what the menus are of (menuOfChosen): the
// views have these in the menu of a todo, so they cannot lead to a view.
var (
	openTodoAction    = action{Name: "calendar-open", Keys: []keymap.Chord{keymap.Plain(xkb.KeyReturn)}}
	deleteTodoAction  = action{Name: "calendar-delete", Keys: []keymap.Chord{keymap.Plain(xkb.KeyDelete)}}
	checkAction       = action{Name: "calendar-todo-check", Keys: []keymap.Chord{keymap.Plain(xkb.KeySpace)}}
	setDayAction      = action{Name: "calendar-todo-set-day", Keys: []keymap.Chord{keymap.Plain('d')}}
	setPriorityAction = action{Name: "calendar-todo-set-priority", Keys: []keymap.Chord{keymap.Plain('p')}}
	setListAction     = action{Name: "calendar-todo-set-list", Keys: []keymap.Chord{keymap.Plain('l')}}
	groupAction       = action{Name: "calendar-arrange", Icon: symbolic.ListFilter, Keys: []keymap.Chord{keymap.Plain('b')}}
	layoutAction      = action{
		Name: "calendar-todo-layout", Keys: []keymap.Chord{keymap.Plain('v')},
		Do: on(func(c *Client) { c.views.todos.layOut(asBoard - c.views.todos.layout()) }), Applies: inTodos,
	}
)

func viewActions() []action {
	out := make([]action, 0, len(viewOrder))
	for _, v := range viewOrder {
		out = append(out, action{
			Name: v.kind.message(), Keys: []keymap.Chord{keymap.Plain(v.key)},
			Do: on(func(c *Client) {
				c.views.open(v.kind)
				c.focus(c.views.shown.focus())
			}),
		})
	}
	return out
}

var keySections = keymap.Map[*Client]{
	{Name: "calendar-keys-views", Actions: viewActions()},
	{Name: "calendar-keys-days", Actions: []action{todayAction, previousAction, nextAction, backAction, onAction, dateAction, findAction}},
	{Name: "calendar-keys-changes", Actions: []action{newAction, todoAction, undoAction, redoAction}},
	{Name: "calendar-keys-chosen", Actions: []action{
		openTodoAction, deleteTodoAction, checkAction,
		menuOfChosen(setDayAction, (*Client).dayMenu), menuOfChosen(setPriorityAction, (*Client).priorityMenu), menuOfChosen(setListAction, (*Client).listMenu),
		{Name: "calendar-todo-up", Keys: []keymap.Chord{keymap.Alt(xkb.KeyUp)}},
		{Name: "calendar-todo-down", Keys: []keymap.Chord{keymap.Alt(xkb.KeyDown)}},
		{Name: "calendar-todo-nest", Keys: []keymap.Chord{keymap.Plain(xkb.KeyTab)}},
		{Name: "calendar-todo-unnest", Keys: []keymap.Chord{keymap.Shift(xkb.KeyTab)}},
		{Name: "calendar-todo-fold", Keys: []keymap.Chord{keymap.Plain(xkb.KeyLeft), keymap.Plain(xkb.KeyRight)}},
		{Name: "calendar-todo-carry", Keys: []keymap.Chord{keymap.Alt(xkb.KeyLeft), keymap.Alt(xkb.KeyRight)}},
		bound(groupAction, on(func(c *Client) { c.views.todos.arranging() }), inTodos), layoutAction,
	}},
	{Name: "calendar-keys-files", Actions: []action{printAction, importAction, exportAction}},
	{Name: "calendar-keys-window", Actions: []action{sidebarAction, sidebarClose, paneAction, declinedAction, syncAction, settingsAction, accountsAction, helpAction}},
}

// moreGroups are the actions of the toolbar's menu.
var moreGroups = [][]action{{todoAction}, {printAction, importAction, exportAction}, {declinedAction, syncAction}, {accountsAction, settingsAction, helpAction}}

// OnKey is the window's key hook.
func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, func(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
		focused := r.Focused()
		if !widget.Editable(focused) {
			c.keymap.Press(c, focused, sym, mods)
		}
	})
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("calendar-shortcuts"), c.keymap.Sheet(locale.T()))
}

func (c *Client) cycleFocus(focused widget.Widget) {
	if focused != nil && widget.DescendsFrom(focused, c.views.root) && c.panes.sidebarShows() {
		c.focus(c.side.month)
		return
	}
	c.focus(c.views.shown.focus())
}

func (c *Client) toggleDeclined() {
	c.remembered.Change(func(r *Remembered) { r.Declined = DeclinedHidden - r.Declined })
	c.views.refresh()
}
