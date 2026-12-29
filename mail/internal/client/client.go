package client

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/called"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/recipients"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

const readDelay = 150 * time.Millisecond

type Mail interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
	Page(ctx context.Context, account, folder string, f mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error)
	Inboxes(ctx context.Context, f mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error)
	Thread(ctx context.Context, thread int64, limit uint32) ([]mailapi.Summary, error)
	Display(ctx context.Context, id int64) (mailapi.Shown, error)
	RemotePictures(ctx context.Context, id int64, addresses []string) (*os.File, error)
	Attachment(ctx context.Context, id int64, part string) (*os.File, error)
	Source(ctx context.Context, id int64) (*os.File, error)
	Sync(ctx context.Context, account string) error
	Envelope(ctx context.Context, id int64) (mailapi.Envelope, error)
	Linked(ctx context.Context, l mailapi.Link) (int64, error)
	Search(ctx context.Context, terms string, f mailapi.Filter, before int64, limit uint32) ([]mailapi.Summary, error)
	MarkRead(ctx context.Context, ids []int64, read bool) error
	Flag(ctx context.Context, ids []int64, flagged bool) error
	Move(ctx context.Context, ids []int64, folder string) ([]mailapi.Moved, error)
	MoveTo(ctx context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error)
	Delete(ctx context.Context, ids []int64) error
	Body(ctx context.Context, id int64) (mailapi.Body, error)
	Identities(ctx context.Context) ([]mailapi.Identity, error)
	Send(ctx context.Context, d mailapi.Draft) ([]string, error)
	SaveDraft(ctx context.Context, d mailapi.Draft) (mailapi.Saved, error)
	Draft(ctx context.Context, id int64) (mailapi.Resumed, error)
}

type Host interface {
	Invoke(fn func())
	Spawn(fn func())
	After(d time.Duration, fn func()) (stop func())
	Focus(w widget.Widget) error
	SetTitle(title string)
	Toast(text string, undo func())
	Confirm(q apphost.Confirmation)
	Choose(title string, options []string, chose func(i int))
	Shortcuts(title string, sections []widget.ShortcutSection)
	OpenFile(path string)
	OpenSetting(s settingspage.Setting)
	// BeginEvent and BeginTodo open what is to be added in Calendar.
	BeginEvent(d calendarapi.Draft)
	BeginTodo(d calendarapi.TodoDraft)
	QuickLook(path string)
	ChooseFiles(title string, chose func(paths []string))
	// Popover shows content below anchor, the keyboard staying where it
	// is, until dismiss or anything else closes it; closed hears that.
	Popover(anchor widget.Boundser, content widget.Widget, closed func()) (dismiss func(), err error)
	CloseWindow()
	Copy(content transfer.Content) error
}

// Contacts are the people the user knows; a contactsapi.Client has them.
type Contacts interface {
	recipients.People
	personcard.Book
}

type Config struct {
	Host Host
	Mail Mail
	// Contacts are whom to write to, and what the user calls those who write.
	Contacts Contacts
	// ContactsWindow is the window of the contacts.
	ContactsWindow personcard.Window
	Shelf          *shelf.Shelf
	Files          LocalFiles
	widgets.Metrics
	Sheet   *widget.Stylesheet
	KeySym  keys.Translator
	MIME    *mime.Database
	Fonts   *htmlview.Fonts
	OpenURI func(uri string)
	Zone    *time.Location
	Now     func() time.Time
	Log     *log.Logger
	Memory  remember.Memory[Remembered]
	// Random is where the Content-IDs of the pictures in a message's
	// text come from.
	Random io.Reader
}

type Client struct {
	cfg      Config
	ctx      context.Context
	cancel   context.CancelFunc
	root     *widget.Box
	names    *called.Names
	cards    *personcard.Cards
	side     *sidebar
	messages *messageList
	reader   *reader
	panes    *panes
	// readerSlot holds the reader, split with the message being
	// written, composer, while there is one; waiting is the message
	// to write once that one closed.
	readerSlot *widget.Box
	split      *widget.Paned
	composer   *composer
	waiting    *composer
	// closingWindow is the window closing once the message being
	// written is saved.
	closingWindow bool
	accounts      []mailapi.Account
	folders       map[string][]mailapi.Folder
	undos         []*undoable
	// dragged are the messages being dragged, nil for none.
	dragged *picked
	// awaited is the link to open once there are accounts, nil for none.
	awaited    *mailapi.Link
	keymap     keymap.Map[*Client]
	remembered *remember.Keeper[Remembered]
}

func New(cfg Config) *Client {
	if cfg.Scale <= 0 {
		panic(fmt.Sprintf("mail: a client at scale %v", cfg.Scale))
	}
	c := &Client{cfg: cfg, folders: map[string][]mailapi.Folder{}, keymap: keySections}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.remembered = remember.Recalled(cfg.Memory, cfg.Host.After, cfg.Log)
	c.names = called.New(called.Config{Book: cfg.Contacts, Life: c.ctx, Loop: cfg.Host, Log: cfg.Log, Learned: c.renamed})
	c.cards = personcard.New(personcard.Config{
		Metrics: cfg.Metrics, Book: cfg.Contacts, Window: cfg.ContactsWindow, Host: cfg.Host, Life: c.ctx, Log: cfg.Log,
		Write: func(who contactsapi.Mailbox) { c.writeTo(mailapi.Address{Name: who.Name, Addr: who.Address}) },
	})
	remembered := c.remembered.Value()
	c.side = newSidebar(c, remembered.Folded)
	c.messages = newMessageList(c, remembered.View, remembered.Filter)
	c.reader = newReader(c)
	c.readerSlot = widget.NewBox(widget.Column, 0, 0)
	c.readerSlot.Append(c.reader.root, true)
	c.panes = newPanes(c, remembered.Sidebar)
	c.root = widget.NewBox(widget.Column, 0, 0)
	c.root.SetElement("window")
	c.root.AddClass("mail-client")
	if cfg.Sheet != nil {
		c.root.AttachStylesheet(cfg.Sheet)
	}
	c.root.Append(c.panes.adaptive, true)
	return c
}

func (c *Client) Root() widget.Widget { return c.root }

func (c *Client) Close() {
	for _, m := range []*composer{c.composer, c.waiting} {
		if m != nil {
			m.cancel()
		}
	}
	c.cancel()
	c.reader.close()
	c.remembered.Flush()
}

// Closing lets the window close once the message being written is
// saved: it saves it and closes the window after, or asks to discard a
// message no draft can hold.
func (c *Client) Closing() bool {
	m := c.composer
	if m == nil || !m.dirty() {
		return true
	}
	if _, fe := m.pending(); fe != nil {
		m.askDiscard()
		return false
	}
	c.closingWindow = true
	m.close()
	return false
}

// hold shows m's pane below the reader, once the message written
// before, saved, has closed.
func (c *Client) hold(m *composer) bool {
	if prev := c.composer; prev != nil {
		if gone := c.waiting; gone != nil {
			gone.cancel()
		}
		c.waiting = m
		prev.close()
		return c.composer == m
	}
	c.composer = m
	c.split = widget.NewPaned(widget.Column, c.reader.root, m.root)
	height := c.readerSlot.Bounds().H
	if height == 0 {
		height = c.cfg.Px(windowHeight)
	}
	c.split.SetPosition(height * composeReaderShare / 100)
	c.readerSlot.Clear()
	c.readerSlot.Append(c.split, true)
	return true
}

// release takes m's pane away and shows the message waiting, if any.
func (c *Client) release(m *composer) {
	if c.composer != m {
		return
	}
	c.composer, c.split = nil, nil
	c.readerSlot.Clear()
	c.readerSlot.Append(c.reader.root, true)
	if next := c.waiting; next != nil {
		c.waiting = nil
		c.hold(next)
		next.focusFirst()
		return
	}
	c.focus(c.messages.list)
	if c.closingWindow {
		c.closingWindow = false
		c.cfg.Host.CloseWindow()
	}
}

type runner interface {
	life() context.Context
	host() Host
}

func (c *Client) life() context.Context { return c.ctx }

func (c *Client) host() Host { return c.cfg.Host }

func off[T any](r runner, work func(ctx context.Context) (T, error), then func(T, error)) {
	offFor(r, mailapi.CallTimeout, work, then)
}

func offFor[T any](r runner, timeout time.Duration, work func(ctx context.Context) (T, error), then func(T, error)) {
	offloop.Call(r.life(), r.host(), timeout, work, then)
}

func (c *Client) fail(what string, err error) {
	c.cfg.Log.Printf("mail: %v", err)
	c.cfg.Host.Toast(what, nil)
}

type mailbox struct {
	accounts []mailapi.Account
	folders  map[string][]mailapi.Folder
}

// Start opens the folder the window showed when it last closed.
func (c *Client) Start() {
	c.focus(c.messages.list)
	off(c, func(ctx context.Context) (mailbox, error) {
		accounts, err := c.cfg.Mail.Accounts(ctx)
		if err != nil {
			return mailbox{}, err
		}
		folders := make(map[string][]mailapi.Folder, len(accounts))
		for _, a := range accounts {
			if folders[a.ID], err = c.cfg.Mail.Folders(ctx, a.ID); err != nil {
				return mailbox{}, err
			}
		}
		return mailbox{accounts: accounts, folders: folders}, nil
	}, func(m mailbox, err error) {
		if err != nil {
			c.messages.unavailable()
			c.fail(locale.T().Get("mail-unavailable"), err)
			return
		}
		c.accounts, c.folders = m.accounts, m.folders
		c.side.refresh()
		c.show(c.remembered.Value().Opened.source())
	})
}

func (c *Client) show(s Source) {
	if !c.side.choose(s) {
		c.cfg.Log.Printf("mail: no folder %q in the account %q to show, so the window shows all inboxes", s.Folder(), s.Account())
		c.side.choose(Unified())
	}
}

func (c *Client) open(s Source) {
	c.remembered.Change(func(r *Remembered) { r.Opened = placeOf(s) })
	c.messages.load(s)
	c.cfg.Host.SetTitle(c.titleOf(s))
}

func (c *Client) titleOf(s Source) string {
	if terms, ok := s.Terms(); ok {
		return i18n.Unisolated(locale.T().Get("mail-search-title", i18n.Str("terms", terms)))
	}
	return c.side.title(s)
}

func (c *Client) AccountsChanged(accounts []mailapi.Account) {
	c.accounts = accounts
	for id := range c.folders {
		if !slices.ContainsFunc(accounts, func(a mailapi.Account) bool { return a.ID == id }) {
			delete(c.folders, id)
		}
	}
	c.side.refresh()
	c.messages.settle()
	for _, a := range accounts {
		c.refreshFolders(a.ID)
	}
	c.openAwaited()
}

func (c *Client) AccountChanged(ev mailapi.AccountEvent) {
	at := slices.IndexFunc(c.accounts, func(a mailapi.Account) bool { return a.ID == ev.Account })
	if at < 0 {
		return
	}
	c.accounts[at].State, c.accounts[at].Error = ev.State, ev.Error
	c.messages.settle()
	if ev.State == mailapi.StateOnline {
		c.refreshFolders(ev.Account)
		return
	}
	c.side.refresh()
}

func (c *Client) refreshFolders(account string) {
	off(c, func(ctx context.Context) ([]mailapi.Folder, error) { return c.cfg.Mail.Folders(ctx, account) },
		func(folders []mailapi.Folder, err error) {
			if err != nil {
				c.cfg.Log.Printf("mail: %v", err)
				return
			}
			c.folders[account] = folders
			c.side.refresh()
			c.resume()
		})
}

func (c *Client) resume() {
	src := c.messages.source()
	if c.messages.syncing() && slices.ContainsFunc(c.folders[src.Account()], func(f mailapi.Folder) bool { return f.Name == src.Folder() }) {
		c.messages.reload()
	}
}

func (c *Client) CountsChanged(ev mailapi.CountsEvent) {
	list := c.folders[ev.Account]
	at := slices.IndexFunc(list, func(f mailapi.Folder) bool { return f.Name == ev.Folder })
	if at < 0 {
		c.refreshFolders(ev.Account)
		return
	}
	list[at].Unread = ev.Unread
	c.side.refresh()
	c.resume()
}

// ContactsChanged has the window call everybody as the contacts do now.
func (c *Client) ContactsChanged() { c.names.Renew() }

// renamed has the window call those it shows as the contacts do.
func (c *Client) renamed() {
	c.messages.relist()
	c.reader.rename()
}

func (c *Client) NewMail(ev mailapi.NewMailEvent) {
	cur := c.messages.source()
	if cur == FolderOf(ev.Account, ev.Folder) || cur.Unified() && ev.Folder == mailapi.Inbox {
		c.messages.refresh(0)
	}
}

// Reveal shows a message in its folder, a draft to write on.
func (c *Client) Reveal(env mailapi.Envelope) {
	c.messages.reveal(env.ID)
	c.show(FolderOf(env.Account, env.Folder))
	if slices.Contains(env.Flags, mailapi.FlagDraft) {
		c.compose(Resume(env.ID))
		return
	}
	c.reader.show(env.ID, env.Subject)
}

func (c *Client) Gone() { c.reader.gone() }

func (c *Client) sync() {
	accounts := []string{c.messages.source().Account()}
	if c.messages.source().Unified() {
		accounts = accounts[:0]
		for _, a := range c.accounts {
			accounts = append(accounts, a.ID)
		}
	}
	for _, id := range accounts {
		off(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, c.cfg.Mail.Sync(ctx, id) },
			func(_ struct{}, err error) {
				if err != nil {
					c.fail(locale.T().Get("mail-sync-failed"), err)
				}
			})
	}
}

// compose writes the message s seeds in a pane below the reader.
func (c *Client) compose(s Seed) { openComposer(c.cfg, s, c, c.composed) }

func (c *Client) follow(href string) {
	if _, ok := urischeme.Cut(href, urischeme.Mailto); ok {
		m, err := mailto.Parse(href)
		if err != nil {
			c.cfg.Log.Printf("mail: a link to %q: %v", href, err)
			return
		}
		c.compose(NewMessage(m))
		return
	}
	if !urischeme.FromStranger(href) {
		c.cfg.Log.Printf("mail: a link to %q is not to the web, a calendar, a phone or mail", href)
		return
	}
	c.cfg.OpenURI(href)
}

func (c *Client) composed(text string) {
	if text != "" {
		c.cfg.Host.Toast(text, nil)
	}
	src := c.messages.source()
	if role := c.folderRole(src); role == mailapi.RoleDrafts || role == mailapi.RoleSent {
		c.messages.returned(1)
	}
}

func (c *Client) answer(seed func(id int64) Seed) {
	if r, ok := c.messages.one(); ok {
		c.compose(seed(r.ID))
	}
}

func (c *Client) search(text string) {
	if text == "" {
		c.open(c.side.cur)
		return
	}
	c.messages.load(Search(text))
	c.cfg.Host.SetTitle(c.titleOf(Search(text)))
}
