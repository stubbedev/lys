// Package client is the Notes window: the folders and the tags, the notes in
// them, and the note that is written in.
package client

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/iconpicker"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/undone"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// callTimeout is how long the service may take for an answer.
const callTimeout = 30 * time.Second

// Service is what the window asks (notesapi.Client).
type Service interface {
	editing.Notes
	Find(ctx context.Context, words string, limit uint32) (notesapi.Found, error)
	Linked(ctx context.Context, to notesapi.Link) ([]notesapi.Entry, error)
	Folders(ctx context.Context) ([]notesapi.Folder, error)
	Tags(ctx context.Context) ([]notesapi.Tag, error)
	Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error)
	Delete(ctx context.Context, ids []notesapi.ID) (notesapi.Token, error)
	Move(ctx context.Context, ids []notesapi.ID, folder string) (notesapi.Moved, error)
	Pin(ctx context.Context, ids []notesapi.ID, pinned bool) (notesapi.Token, error)
	SetIcon(ctx context.Context, id notesapi.ID, icon string) (notesapi.Token, error)
	CreateFolder(ctx context.Context, folder string) (notesapi.Token, error)
	RenameFolder(ctx context.Context, from, to string) (notesapi.Token, error)
	DeleteFolder(ctx context.Context, folder string) (notesapi.Token, error)
	Versions(ctx context.Context, id notesapi.ID) ([]notesapi.Version, error)
	VersionText(ctx context.Context, id notesapi.ID, version int64) ([]byte, error)
	Restore(ctx context.Context, id notesapi.ID, version int64) (notesapi.Token, error)
	Undo(ctx context.Context, t notesapi.Token) (notesapi.Token, error)
}

// Host is the window the client is shown in.
type Host interface {
	offloop.Loop
	After(d time.Duration, fn func()) (stop func())
	Focus(w widget.Widget) error
	SetTitle(title string)
	Toast(text string, undo func())
	Offer(text, label string, do func())
	Shortcuts(title string, sections []widget.ShortcutSection)
	Popover(cfg app.PopoverConfig) (dismiss func(), err error)
	OpenURI(uri string)
	// ShowInFiles shows a file in the file manager.
	ShowInFiles(path string)
	OpenSetting(s settingspage.Setting)
	// Copy puts content on the clipboard.
	Copy(content transfer.Content) error
	SaveFile(title, name string, chose func(path string))
	// Small shows a note in a small window of its own.
	Small(id notesapi.ID)
}

// Config is what a Client is made of.
type Config struct {
	widgets.Metrics
	Host    Host
	Service Service
	// Desk has the notes that are open here and in the small windows.
	Desk   *editing.Desk
	Sheet  *widget.Stylesheet
	KeySym keys.Translator
	Zone   *time.Location
	Now    func() time.Time
	// ReadFile reads the pictures that the list shows.
	ReadFile func(path string) ([]byte, error)
	// WriteFile writes a file whole or not at all.
	WriteFile func(path string, data []byte) error
	// MakeFolder makes a folder where there is none yet.
	MakeFolder func(path string) error
	// Emoji are those a note can have as its icon.
	Emoji func() []emoji.Emoji
	// Paper is what the user's country prints on, and OnPaper paints with the
	// look of a printed page.
	Paper   app.Paper
	OnPaper func(paint func(sheet *widget.Stylesheet))
	// IsProgram reports a file that runs or starts something as it is opened.
	IsProgram func(path string) (bool, error)
	Log       *log.Logger
	Memory    remember.Memory[Remembered]
}

func (cfg Config) now() time.Time { return cfg.Now().In(cfg.Zone) }

// Client is the content of the window.
type Client struct {
	cfg        Config
	ctx        context.Context
	cancel     context.CancelFunc
	root       *widget.Box
	side       *sidebar
	list       *noteList
	page       *page
	panes      *panes.Panes
	history    undone.History[notesapi.Token]
	keymap     keymap.Map[*Client]
	remembered *remember.Keeper[Remembered]
	folders    []notesapi.Folder
	tags       []notesapi.Tag
	// dragged are the notes that are dragged in the window.
	dragged []notesapi.ID
}

// New is a client that shows nothing until Start.
func New(cfg Config) *Client {
	if cfg.Scale <= 0 {
		panic(fmt.Sprintf("notes: a client at scale %v", cfg.Scale))
	}
	c := &Client{cfg: cfg, keymap: keySections}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.remembered = remember.Recalled(cfg.Memory, cfg.Host.After, cfg.Log)
	c.history = undone.History[notesapi.Token]{Toast: cfg.Host.Toast, Undo: c.undo}
	c.side = newSidebar(c)
	c.list = newNoteList(c)
	c.page = newPage(c)
	c.panes = panes.New(panes.Config{
		Metrics: cfg.Metrics, Text: locale.T(), Names: panes.Names{
			SidebarWidth: "notes-sidebar-width", SidebarShow: "notes-sidebar-show", SidebarHide: "notes-sidebar-hide",
			ListWidth: "notes-list-width", ListShow: "notes-list-show", ListHide: "notes-list-hide",
		},
		Side: c.side.Root, List: c.list.root, Page: c.page.root,
		SideButton: c.list.side, AloneButton: c.page.alone, BackButton: c.page.back, SideKeys: sidebarKeys, AloneKeys: aloneKeys,
		Remembered: func() panes.Remembered { return c.remembered.Value().Remembered },
		Change: func(change func(*panes.Remembered)) {
			c.remembered.Change(func(r *Remembered) { change(&r.Remembered) })
		},
		FocusSide: func() { c.focus(c.side.List) }, FocusList: func() { c.focus(c.list.list) }, FocusPage: c.focusNote,
		Narrowed: c.list.list.SetSingleClickActivate,
	})
	c.root = widget.NewBox(widget.Column, 0, 0)
	c.root.SetElement("window")
	c.root.AddClass("notes-client")
	if cfg.Sheet != nil {
		c.root.AttachStylesheet(cfg.Sheet)
	}
	c.root.Append(c.panes.Root(), true)
	return c
}

// Root is the window's content.
func (c *Client) Root() widget.Widget { return c.root }

// Close saves the note that is open and keeps what the window remembers.
func (c *Client) Close() {
	c.page.close()
	c.cancel()
	c.remembered.Flush()
}

// Left saves what waits to be as the keyboard leaves the window.
func (c *Client) Left() { c.cfg.Desk.Save() }

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("notes: move the keyboard focus: %v", err)
	}
}

func ask[T any](c *Client, work func(ctx context.Context) (T, error), then func(T, error)) {
	offloop.Call(c.ctx, c.cfg.Host, callTimeout, work, then)
}

// failed tells of what did not go through, and offers to try again.
func (c *Client) failed(what string, err error, again func()) {
	c.cfg.Log.Printf("notes: %v", err)
	c.cfg.Host.Offer(what, locale.T().Get("notes-try-again"), again)
}

// Start shows what the window showed when it was last closed.
func (c *Client) Start() {
	c.focus(c.list.list)
	c.show(c.remembered.Value().Place)
	c.readPlaces()
}

// Changed has the window follow notes that changed; those that are open do by
// themselves.
func (c *Client) Changed() {
	c.readPlaces()
	c.list.refresh()
}

type shelves struct {
	folders []notesapi.Folder
	tags    []notesapi.Tag
}

func (c *Client) readPlaces() {
	ask(c, func(ctx context.Context) (shelves, error) {
		folders, err := c.cfg.Service.Folders(ctx)
		if err != nil {
			return shelves{}, err
		}
		tags, err := c.cfg.Service.Tags(ctx)
		return shelves{folders: folders, tags: tags}, err
	}, func(p shelves, err error) {
		if err != nil {
			c.cfg.Log.Printf("notes: %v", err)
			return
		}
		c.folders, c.tags = p.folders, p.tags
		c.side.refresh()
	})
}

// show lists the notes of p.
func (c *Client) show(p Place) {
	c.remembered.Change(func(r *Remembered) { r.Place = p })
	c.side.Mark(p)
	c.list.show(p)
}

func (c *Client) place() Place { return c.remembered.Value().Place }

// Open shows a note in the window.
func (c *Client) Open(id notesapi.ID) {
	c.page.open(id)
	c.panes.TurnTo(panes.Page)
	c.focusNote()
}

// focusNote has the keyboard in the note, once it is there.
func (c *Client) focusNote() { c.page.takeKeyboard() }

// Write begins a note in the folder that is listed, that of all notes for a
// list of another kind.
func (c *Client) Write(text string) {
	folder := ""
	if p := c.place(); p.Kind == PlaceFolder {
		folder = p.Name
	} else if p.Kind != PlaceToday {
		c.show(Place{})
	}
	c.page.begin(folder, text)
	c.panes.TurnTo(panes.Page)
	c.focusNote()
}

// picked is the note that an action is about.
func (c *Client) picked() (notesapi.Entry, bool) {
	e, ok := c.list.rows.Selected()
	return e.Entry, ok
}

func (c *Client) togglePin() {
	e, ok := c.picked()
	if !ok {
		return
	}
	done := "notes-pinned"
	if e.Pinned {
		done = "notes-unpinned"
	}
	c.change(locale.T().Get(done), func(ctx context.Context) (notesapi.Token, error) {
		return c.cfg.Service.Pin(ctx, []notesapi.ID{e.ID}, !e.Pinned)
	})
}

// chooseIcon has the icon of the note that is open chosen at anchor.
func (c *Client) chooseIcon(anchor widget.Boundser) {
	t, n := locale.T(), c.page.note
	iconpicker.Picker{Metrics: c.cfg.Metrics, Host: c.cfg.Host, Log: c.cfg.Log, Emoji: c.cfg.Emoji, Words: iconpicker.Words{
		Name: t.Get("notes-icon"), Search: t.Get("notes-icon-search"), Nothing: t.Get("notes-nothing-found"),
		Emoji: t.Get("notes-icon-emoji"), Symbols: t.Get("notes-icon-symbols"), Remove: t.Get("notes-icon-remove"),
	}}.Open(anchor, n.Icon(), func(icon string) {
		done := "notes-icon-given"
		if icon == "" {
			done = "notes-icon-removed"
		}
		n.OnceKept(func() {
			c.change(t.Get(done), func(ctx context.Context) (notesapi.Token, error) { return c.cfg.Service.SetIcon(ctx, n.ID(), icon) })
		})
	})
}

func (c *Client) delete() {
	e, ok := c.picked()
	if !ok {
		return
	}
	c.cfg.Desk.Settled(func() {
		c.list.leave(e.ID)
		c.change(locale.T().Get("notes-deleted"), func(ctx context.Context) (notesapi.Token, error) {
			return c.cfg.Service.Delete(ctx, []notesapi.ID{e.ID})
		})
	})
}

// change makes one of the notes' changes, which can be undone.
func (c *Client) change(text string, do func(context.Context) (notesapi.Token, error)) {
	ask(c, do, func(t notesapi.Token, err error) {
		if err != nil {
			c.list.stay()
			c.failed(reason(err), err, func() { c.change(text, do) })
			return
		}
		c.history.Add(text, t)
		c.Changed()
	})
}

func (c *Client) small() {
	if e, ok := c.picked(); ok {
		c.cfg.Desk.Save()
		c.cfg.Host.Small(e.ID)
	}
}
