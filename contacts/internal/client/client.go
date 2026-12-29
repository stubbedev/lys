// Package client is the Contacts window: the groups and the address books, the
// people in them, and the card of one.
package client

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/faces"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/undone"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// callTimeout is how long the service may take for an answer.
const callTimeout = 30 * time.Second

// Service is what the window asks (contactsapi.Client).
type Service interface {
	Books(ctx context.Context) ([]contactsapi.Book, error)
	AddBook(ctx context.Context, n contactsapi.NewBook) (contactsapi.AddedBook, error)
	RenameBook(ctx context.Context, id contactsapi.BookID, name string) (contactsapi.Token, error)
	RemoveBook(ctx context.Context, id contactsapi.BookID) (contactsapi.Token, error)
	SetUsual(ctx context.Context, id contactsapi.BookID) (contactsapi.Token, error)
	Sync(ctx context.Context) error
	Problems(ctx context.Context) ([]contactsapi.Problem, error)
	Settle(ctx context.Context, id int64) error

	AllPeople(ctx context.Context, f contactsapi.Filter) ([]contactsapi.Summary, error)
	Search(ctx context.Context, words string, limit uint32) ([]contactsapi.Summary, error)
	Person(ctx context.Context, id contactsapi.CardID) (contactsapi.Person, error)
	Persons(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Person, error)
	Picture(ctx context.Context, id contactsapi.CardID, side uint32) ([]byte, error)
	Days(ctx context.Context) ([]contactsapi.Day, error)

	AddContact(ctx context.Context, to contactsapi.BookID, contact contactsapi.Contact) (contactsapi.Changed, error)
	ChangeContact(ctx context.Context, id contactsapi.CardID, from, to contactsapi.Contact) (contactsapi.Changed, error)
	SetPicture(ctx context.Context, id contactsapi.CardID, picture []byte) (contactsapi.Changed, error)
	MoveCard(ctx context.Context, id contactsapi.CardID, to contactsapi.BookID) (contactsapi.Changed, error)
	DeletePeople(ctx context.Context, ids []contactsapi.CardID) (contactsapi.Token, error)
	DeleteCard(ctx context.Context, id contactsapi.CardID) (contactsapi.Token, error)

	Duplicates(ctx context.Context, limit uint32) ([]contactsapi.Pair, error)
	Join(ctx context.Context, ids []contactsapi.CardID) (contactsapi.Token, error)
	Part(ctx context.Context, id contactsapi.CardID) (contactsapi.Token, error)
	KeepApart(ctx context.Context, a, b contactsapi.CardID) (contactsapi.Token, error)

	Groups(ctx context.Context) ([]contactsapi.Group, error)
	Memberships(ctx context.Context, ids []contactsapi.CardID) ([]contactsapi.Membership, error)
	AddGroup(ctx context.Context, in contactsapi.BookID, name string, ids []contactsapi.CardID) (contactsapi.AddedGroup, error)
	RenameGroup(ctx context.Context, id contactsapi.GroupID, name string) (contactsapi.AddedGroup, error)
	DeleteGroup(ctx context.Context, id contactsapi.GroupID) (contactsapi.Token, error)
	SetMembers(ctx context.Context, id contactsapi.GroupID, in, out []contactsapi.CardID) (contactsapi.Token, error)

	Import(ctx context.Context, to contactsapi.BookID, file []byte) (contactsapi.Imported, error)
	Export(ctx context.Context, ids []contactsapi.CardID) ([]byte, error)
	ExportBook(ctx context.Context, id contactsapi.BookID) ([]byte, error)
	Read(ctx context.Context, file []byte) ([]contactsapi.Contact, error)
	Undo(ctx context.Context, t contactsapi.Token) (contactsapi.Token, error)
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
	ChooseFolder(title string, chose func(path string))
	ChooseFiles(title string, chose func(paths []string))
	SaveFile(title, name string, chose func(path string))
	Copy(content transfer.Content) error
	OpenURI(uri string)
	OpenSetting(s settingspage.Setting)
}

// Files are what the window reads and writes of the disk.
type Files interface {
	Read(path string) ([]byte, error)
	Write(path string, data []byte) error
	// Share writes a file for others to read soon, and is where it is.
	Share(name string, data []byte) (path string, err error)
}

// Config is what a Client is made of.
type Config struct {
	widgets.Metrics
	Host    Host
	Service Service
	// Around is what the other programs know of people.
	Around Around
	Files  Files
	Sheet  *widget.Stylesheet
	KeySym keys.Translator
	// Clock names the months in the desktop's language.
	Clock  strftime.Names
	Zone   *time.Location
	Now    func() time.Time
	Log    *log.Logger
	Memory remember.Memory[Remembered]
}

func (cfg Config) now() time.Time { return cfg.Now().In(cfg.Zone) }

// Client is the content of the window.
type Client struct {
	cfg        Config
	ctx        context.Context
	cancel     context.CancelFunc
	root       *widget.Box
	side       *sidebar
	list       *people
	page       *page
	faces      *faces.Faces
	panes      *panes.Panes
	history    undone.History[*step]
	actions    *actions
	remembered *remember.Keeper[Remembered]
	shelves    shelves
	// shelvesRead counts the reads of them.
	shelvesRead int
	// dragged are the people that are dragged in the window.
	dragged []contactsapi.CardID
	// saves are the changes of what was typed that are on their way.
	saves sync.WaitGroup
}

// New is a client that shows nothing until Start.
func New(cfg Config) *Client {
	if cfg.Scale <= 0 {
		panic(fmt.Sprintf("contacts: a client at scale %v", cfg.Scale))
	}
	c := &Client{cfg: cfg, actions: newActions()}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.remembered = remember.Recalled(cfg.Memory, cfg.Host.After, cfg.Log)
	c.history = undone.History[*step]{Toast: cfg.Host.Toast, Undo: c.undo}
	c.faces = faces.New(faces.Config{Metrics: cfg.Metrics, Pictures: cfg.Service, Life: c.ctx, Loop: cfg.Host, Log: cfg.Log})
	c.side = newSidebar(c)
	c.list = newPeople(c)
	c.page = newPage(c)
	c.panes = panes.New(panes.Config{
		Metrics: cfg.Metrics, Text: locale.T(), Names: panes.Names{
			SidebarWidth: "contacts-sidebar-width", SidebarShow: "contacts-sidebar-show", SidebarHide: "contacts-sidebar-hide",
			ListWidth: "contacts-list-width", ListShow: "contacts-list-show", ListHide: "contacts-list-hide",
		},
		Side: c.side.Root, List: c.list.root, Page: c.page.root,
		SideButton: c.list.side, AloneButton: c.page.alone, BackButton: c.page.back, SideKeys: sidebarKeys, AloneKeys: aloneKeys,
		Remembered: func() panes.Remembered { return c.remembered.Value().Remembered },
		Change: func(change func(*panes.Remembered)) {
			c.remembered.Change(func(r *Remembered) { change(&r.Remembered) })
		},
		FocusSide: func() { c.focus(c.side.List) }, FocusList: func() { c.focus(c.list.list) }, FocusPage: c.page.takeKeyboard,
		Narrowed: c.list.list.SetSingleClickActivate,
	})
	c.root = widget.NewBox(widget.Column, 0, 0)
	c.root.SetElement("window")
	c.root.AddClass("contacts-client")
	if cfg.Sheet != nil {
		c.root.AttachStylesheet(cfg.Sheet)
	}
	c.root.Append(c.panes.Root(), true)
	return c
}

// Root is the window's content.
func (c *Client) Root() widget.Widget { return c.root }

// Close takes what is typed and keeps what the window remembers.
func (c *Client) Close() {
	c.page.view.leave()
	c.saves.Wait()
	c.cancel()
	c.remembered.Flush()
}

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("contacts: move the keyboard focus: %v", err)
	}
}

func ask[T any](c *Client, work func(ctx context.Context) (T, error), then func(T, error)) {
	offloop.Call(c.ctx, c.cfg.Host, callTimeout, work, then)
}

// failed tells of what did not go through, and offers to try again.
func (c *Client) failed(what string, err error, again func()) {
	c.cfg.Log.Printf("contacts: %v", err)
	c.cfg.Host.Offer(what, locale.T().Get("contacts-try-again"), again)
}

// Start shows what the window showed when it was last closed.
func (c *Client) Start() {
	c.focus(c.list.list)
	c.show(c.remembered.Value().Place)
	c.readShelves()
}

// Changed has the window follow contacts that changed.
func (c *Client) Changed() {
	c.readShelves()
	c.list.refresh()
	c.page.refresh()
}

// show lists the people of p.
func (c *Client) show(p Place) {
	c.remembered.Change(func(r *Remembered) { r.Place = p })
	c.side.Mark(p)
	c.list.show(p)
}

func (c *Client) place() Place { return c.remembered.Value().Place }

// Open shows a person.
func (c *Client) Open(id contactsapi.CardID) {
	c.page.open(id)
	c.list.mark()
	c.panes.TurnTo(panes.Page)
	c.page.takeKeyboard()
}

// Find lists the people whom words fit.
func (c *Client) Find(words string) {
	c.panes.ShowList()
	c.list.search.SetText(words)
	c.list.find(words)
}

// change makes a change, which can be undone, and goes on with then.
func (c *Client) change(text string, do func(context.Context) (contactsapi.Token, error), then func()) {
	ask(c, do, func(t contactsapi.Token, err error) {
		if err != nil {
			c.list.stay()
			c.failed(reason(err), err, func() { c.change(text, do, then) })
			return
		}
		c.changed(text, t)
		then()
	})
}

// changed remembers a change that was made and shows it.
func (c *Client) changed(text string, undo ...contactsapi.Token) {
	c.history.Add(text, stepOf(undo...))
	c.Changed()
}

func nothing() {}
