package client

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type action = keymap.Action[*Client]

func on(do func(c *Client)) func(c *Client, focused widget.Widget) {
	return func(c *Client, _ widget.Widget) { do(c) }
}

func picking(c *Client, _ widget.Widget) bool {
	_, ok := c.picked()
	return ok
}

func inFolder(c *Client, _ widget.Widget) bool {
	_, ok := c.listedFolder()
	return ok
}

// outsideText leaves undoing what was typed to the text it was typed in.
func outsideText(_ *Client, focused widget.Widget) bool { return !widget.Editable(focused) }

func writing(c *Client, _ widget.Widget) bool { return c.page.note != nil && c.page.versions == nil }

// dated reports a caret in an item that can become a todo.
func dated(c *Client, at widget.Widget) bool { return writing(c, at) && c.page.note.Dated() }

func noteOpen(c *Client, _ widget.Widget) bool { return c.page.note != nil }

func inSidebar(c *Client, focused widget.Widget) bool {
	return focused != nil && widget.DescendsFrom(focused, c.side.Root)
}

func folderHere(c *Client, focused widget.Widget) bool {
	return inFolder(c, focused) && inSidebar(c, focused)
}

func noteHere(c *Client, focused widget.Widget) bool {
	return picking(c, focused) && !inSidebar(c, focused)
}

const (
	newName       = "notes-new"
	readAgainName = "notes-read-again"
)

var (
	sidebarKeys  = []keymap.Chord{keymap.Plain(xkb.KeyF9)}
	findKeys     = []keymap.Chord{keymap.Ctrl('f')}
	aloneKeys    = []keymap.Chord{keymap.Shift(xkb.KeyF9)}
	newKeys      = []keymap.Chord{keymap.Ctrl('n')}
	pinKeys      = []keymap.Chord{keymap.Ctrl('d')}
	replaceKeys  = []keymap.Chord{keymap.Ctrl('h')}
	versionsKeys = []keymap.Chord{keymap.CtrlShift('h')}
	todoKeys     = []keymap.Chord{keymap.CtrlShift('t')}
	personKeys   = []keymap.Chord{keymap.CtrlShift('i')}
)

var (
	newAction            = action{Name: newName, Icon: symbolic.SquarePen, Keys: newKeys, Do: on(func(c *Client) { c.Write("") })}
	templateAction       = action{Name: "notes-new-from-template", Icon: symbolic.FilePlus, Keys: []keymap.Chord{keymap.CtrlShift('n')}, Do: func(c *Client, at widget.Widget) { c.chooseTemplate(at) }}
	saveTemplateAction   = action{Name: "notes-make-template", Icon: symbolic.Save, Do: on((*Client).makeTemplate), Applies: writing}
	smallAction          = action{Name: "notes-small-window", Icon: symbolic.ExternalLink, Keys: []keymap.Chord{keymap.CtrlShift('o')}, Do: on((*Client).small), Applies: picking}
	pinAction            = action{Name: "notes-pin", Icon: symbolic.Pin, Keys: pinKeys, Do: on((*Client).togglePin), Applies: picking}
	moveAction           = action{Name: "notes-move", Icon: symbolic.FolderOpen, Keys: []keymap.Chord{keymap.Ctrl('m')}, Do: on((*Client).chooseFolder), Applies: picking}
	copyLinkAction       = action{Name: "notes-copy-link", Icon: symbolic.Link, Keys: []keymap.Chord{keymap.CtrlShift('l')}, Do: on((*Client).copyLink), Applies: picking}
	copyFormattedAction  = action{Name: "notes-copy-formatted", Icon: symbolic.Type, Do: on((*Client).copyFormatted), Applies: writing}
	copyMarkdownAction   = action{Name: "notes-copy-markdown", Icon: symbolic.Hash, Do: on((*Client).copyMarkdown), Applies: writing}
	exportPDFAction      = action{Name: "notes-export-pdf", Icon: symbolic.FileText, Do: on(func(c *Client) { c.export(pdfFile) }), Applies: writing}
	exportPageAction     = action{Name: "notes-export-page", Icon: symbolic.Globe, Do: on(func(c *Client) { c.export(webPage) }), Applies: writing}
	exportMarkdownAction = action{Name: "notes-export-markdown", Icon: symbolic.FileCode, Do: on(func(c *Client) { c.export(markdownFile) }), Applies: writing}
	versionsAction       = action{Name: "notes-versions", Icon: symbolic.History, Keys: versionsKeys, Do: on((*Client).toggleVersions), Applies: noteOpen, Now: func(c *Client) string {
		if c.page.versions != nil {
			return versionsBackAction.Name
		}
		return "notes-versions"
	}}
	versionsBackAction = action{Name: "notes-versions-close", Icon: symbolic.ChevronLeft, Keys: versionsKeys, Do: on((*Client).leaveVersions)}
	iconAction         = action{Name: "notes-icon", Icon: symbolic.Smile, Do: on(func(c *Client) { c.chooseIcon(c.page.anchor()) }), Applies: writing}
	todoAction         = action{Name: "notes-add-todo", Icon: symbolic.CalendarClock, Keys: todoKeys, Do: on(func(c *Client) { c.page.note.AddTodo() }), Applies: dated}
	personAction       = action{Name: "notes-show-person", Icon: symbolic.User, Keys: personKeys, Do: on(func(c *Client) { c.page.note.ShowPerson() }), Applies: func(c *Client, at widget.Widget) bool { return writing(c, at) && c.page.note.OnPerson() }}
	deleteAction       = action{Name: "notes-delete", Icon: symbolic.Delete, Keys: []keymap.Chord{keymap.Plain(xkb.KeyDelete)}, Do: on((*Client).delete), Applies: noteHere}
	undoAction         = action{Name: "notes-undo", Icon: symbolic.Undo2, Keys: []keymap.Chord{keymap.Ctrl('z')}, Do: on(func(c *Client) { c.history.Back() }), Applies: outsideText}
	redoAction         = action{Name: "notes-redo", Icon: symbolic.Redo2, Keys: []keymap.Chord{keymap.CtrlShift('z')}, Do: on(func(c *Client) { c.history.Forward() }), Applies: outsideText}

	findAction    = action{Name: "notes-find-here", Icon: symbolic.Search, Keys: findKeys, Do: on(func(c *Client) { c.page.note.Find.Open() }), Applies: writing}
	replaceAction = action{Name: "notes-replace", Icon: symbolic.Replace, Keys: replaceKeys, Do: on(func(c *Client) { c.page.note.Find.OpenReplace() }), Applies: writing}
	searchAction  = action{Name: "notes-search", Icon: symbolic.Search, Keys: []keymap.Chord{keymap.CtrlShift('f')}, Do: on((*Client).search)}

	newFolderAction    = action{Name: "notes-new-folder", Icon: symbolic.FolderPlus, Keys: []keymap.Chord{keymap.CtrlShift('d')}, Do: on((*Client).createFolder)}
	renameFolderAction = action{Name: "notes-rename-folder", Icon: symbolic.Pencil, Keys: []keymap.Chord{keymap.Plain(xkb.KeyF2)}, Do: on((*Client).renameFolder), Applies: inFolder}
	deleteFolderAction = action{Name: "notes-delete-folder", Icon: symbolic.Delete, Keys: []keymap.Chord{keymap.Plain(xkb.KeyDelete)}, Do: on((*Client).deleteFolder), Applies: folderHere}

	sidebarAction = action{Name: "notes-sidebar-toggle", Icon: symbolic.PanelLeft, Keys: sidebarKeys, Do: func(c *Client, at widget.Widget) { c.panes.ToggleSidebar(at) }}
	aloneAction   = action{Name: "notes-alone-toggle", Icon: symbolic.List, Keys: aloneKeys, Do: func(c *Client, at widget.Widget) { c.panes.ToggleList(at) }}
	backAction    = action{Name: "notes-back", Icon: symbolic.ChevronLeft, Keys: []keymap.Chord{keymap.Alt(xkb.KeyLeft)}, Do: on(func(c *Client) { c.panes.Back() })}
	closeAction   = action{Name: "notes-sidebar-close", Keys: []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, Do: on((*Client).escape)}
	paneAction    = action{Name: "notes-next-pane", Keys: []keymap.Chord{keymap.Plain(xkb.KeyF6), keymap.Shift(xkb.KeyF6)}, Do: func(c *Client, at widget.Widget) { c.panes.Cycle(at, c.page.note == nil) }}
	syncAction    = action{Name: readAgainName, Keys: []keymap.Chord{keymap.Plain(xkb.KeyF5)}, Do: on((*Client).Changed)}
	// settingsAction opens Settings at the folder of the notes.
	settingsAction = action{Name: "notes-settings", Icon: symbolic.Settings, Keys: []keymap.Chord{keymap.Ctrl(',')}, Do: on(func(c *Client) { c.cfg.Host.OpenSetting(settingspage.Setting{Path: settingspage.NotesPath}) })}
	helpAction     = action{Name: "notes-shortcuts", Icon: symbolic.Keyboard, Keys: []keymap.Chord{keymap.Plain('?'), keymap.Plain(xkb.KeyF1)}, Do: on((*Client).shortcuts)}
)

// smallKeys are those of a note in a window of its own.
var smallKeys = keymap.Map[*editing.Note]{{Name: "notes-keys-notes", Actions: []keymap.Action[*editing.Note]{
	{Name: "notes-add-todo", Keys: todoKeys, Do: func(n *editing.Note, _ widget.Widget) { n.AddTodo() }},
	{Name: "notes-show-person", Keys: personKeys, Do: func(n *editing.Note, _ widget.Widget) { n.ShowPerson() }},
}}, {Name: "notes-keys-find", Actions: []keymap.Action[*editing.Note]{
	{Name: "notes-find-here", Keys: findKeys, Do: func(n *editing.Note, _ widget.Widget) { n.Find.Open() }},
	{Name: "notes-replace", Keys: replaceKeys, Do: func(n *editing.Note, _ widget.Widget) { n.Find.OpenReplace() }},
}}}

var keySections = keymap.Map[*Client]{
	{Name: "notes-keys-notes", Actions: []action{newAction, templateAction, pinAction, moveAction, copyLinkAction, versionsAction, todoAction, personAction, smallAction, deleteAction, undoAction, redoAction}},
	{Name: "notes-keys-find", Actions: []action{searchAction, findAction, replaceAction}},
	{Name: "notes-keys-folders", Actions: []action{newFolderAction, renameFolderAction, deleteFolderAction}},
	{Name: "notes-keys-window", Actions: []action{sidebarAction, aloneAction, backAction, closeAction, paneAction, syncAction, settingsAction, helpAction}},
}

// OnKey is the window's key hook, which hears a key after the widget with the
// keyboard did.
func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, func(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
		c.keymap.PressBesideText(c, r.Focused(), sym, mods)
	})
}

func (c *Client) shortcuts() {
	c.cfg.Host.Shortcuts(locale.T().Get("notes-shortcuts"), c.keymap.Sheet(locale.T()))
}

func (c *Client) search() {
	c.panes.ShowList()
	c.list.search.SelectAll()
	c.focus(c.list.search)
}
