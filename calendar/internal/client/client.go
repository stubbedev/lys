// Package client is the Calendar window: the days, the events and the todos
// of lys-calendar.
package client

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/contacts/called"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/undone"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// callTimeout is how long the service may take for an answer.
const callTimeout = 30 * time.Second

// Host is the window the client is shown in.
type Host interface {
	offloop.Loop
	After(d time.Duration, fn func()) (stop func())
	Focus(w widget.Widget) error
	Focused() widget.Widget
	SetTitle(title string)
	Toast(text string, undo func())
	Offer(text, label string, do func())
	Shortcuts(title string, sections []widget.ShortcutSection)
	Popover(cfg app.PopoverConfig) (dismiss func(), err error)
	OpenURI(uri string)
	OpenSetting(s settingspage.Setting)
	Choose(title string, options []string, chose func(i int))
	ChooseFiles(title string, chose func(paths []string))
	SaveFile(title, name string, chose func(path string))
	Print(job app.PrintJob, done func(error))
}

// Config is what a Client is made of.
type Config struct {
	widgets.Metrics
	// Variants are the bold and slanted faces of Font.
	Variants widget.VariantFunc
	Host     Host
	Service  Service
	Accounts Accounts
	Contacts Contacts
	// ContactsWindow and MailWindow are the windows that show the contact of
	// somebody and write to them.
	ContactsWindow personcard.Window
	MailWindow     MailWindow
	Sheet          *widget.Stylesheet
	KeySym         keys.Translator
	Zone           *time.Location
	Now            func() time.Time
	// Clock names days and months in the desktop's language.
	Clock  strftime.Names
	Region Region
	// Options are what the user chose in the settings.
	Options config.CalendarConfig
	// Reader reads an event from the words it is written in.
	Reader quickadd.Reader
	Log    *log.Logger
	Memory remember.Memory[Remembered]
	Files  Files
	// Paper is what the user's country prints on, and OnPaper paints with the
	// theme of a printed page.
	Paper   app.Paper
	OnPaper func(paint func(sheet *widget.Stylesheet))
}

// Client is the content of the window.
type Client struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc
	root   *widget.Box
	names  names
	// words are how days and rules are said, and field what todos are written
	// with.
	words     wording.Words
	field     todofield.Config
	called    *called.Names
	cards     *personcard.Cards
	book      *book
	views     *views
	side      *sidebar
	bar       *toolbar
	panes     *panes
	sheet     *widget.Sheet
	sheetBody *leaver
	sheetFoot *leaver
	// sheetHas is what the sheet shows, nil for nothing, and sheetLeft that it
	// closes without keeping what was written.
	sheetHas  *sheeted
	sheetLeft bool
	status    *status
	problems  *problems
	history   undone.History[calendarapi.Token]
	writes    writes
	// editing is the form of a popover or the sheet, nil for none.
	editing    fields
	keymap     keymap.Map[*Client]
	remembered *remember.Keeper[Remembered]
	// day is the one the window is at, whichever view shows it.
	day       widget.Date
	calendars []calendarapi.Calendar
	accounts  []accountsapi.Account
	// dragged is the todo being dragged in the window.
	dragged *calendarapi.Task
	started bool
	// opened is whether the calendars were read, and unavailable why they
	// could not be.
	opened bool
	// waiting is what is done once they were.
	waiting     []func()
	unavailable error
}

// New is a client that shows nothing until Start.
func New(cfg Config) *Client {
	if cfg.Scale <= 0 {
		panic(fmt.Sprintf("calendar: a client at scale %v", cfg.Scale))
	}
	c := &Client{cfg: cfg, names: newNames(cfg.Clock, cfg.Region), keymap: keySections}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.remembered = remember.Recalled(cfg.Memory, cfg.Host.After, cfg.Log)
	c.called = called.New(called.Config{Book: cfg.Contacts, Life: c.ctx, Loop: cfg.Host, Log: cfg.Log})
	c.cards = personcard.New(personcard.Config{
		Metrics: cfg.Metrics, Book: cfg.Contacts, Window: cfg.ContactsWindow, Host: cfg.Host, Life: c.ctx, Log: cfg.Log, Write: c.writeTo,
	})
	c.words = wording.Words{Names: cfg.Clock, WeekStart: cfg.Region.WeekStart, TwelveHour: cfg.Region.TwelveHour, Zone: cfg.Zone, Now: cfg.Now}
	c.field = todofield.Config{
		Metrics: cfg.Metrics, Words: c.words, Reader: cfg.Reader, Lists: c.lists,
		Color: func(k calendarapi.Calendar) render.Color { return c.book.color(k.Look.Color) },
		Menu:  c.menuAt, ChooseDay: c.chooseDay, Focus: c.focus,
	}
	c.day = c.today()
	c.history = undone.History[calendarapi.Token]{Toast: cfg.Host.Toast, Undo: c.undo}
	c.book = newBook(c)
	c.status = newStatus(c)
	c.problems = &problems{c: c}
	c.bar = newToolbar(c)
	c.views = newViews(c)
	c.side = newSidebar(c)
	c.panes = newPanes(c)
	c.root = widget.NewBox(widget.Column, 0, 0)
	c.root.SetElement("window")
	c.root.AddClass("calendar-client")
	if cfg.Sheet != nil {
		c.root.AttachStylesheet(cfg.Sheet)
	}
	c.newSheet()
	c.root.Append(c.sheet, true)
	c.views.open(c.remembered.Value().View)
	return c
}

// SetOptions has the window follow what the user chose anew.
func (c *Client) SetOptions(o config.CalendarConfig) {
	c.cfg.Options = o
	c.side.month.SetWeekNumbers(o.WeekNumbers)
	for _, v := range c.views.held {
		if v, ok := v.(interface{ heed(o config.CalendarConfig) }); ok {
			v.heed(o)
		}
	}
	c.bar.retitle()
}

// Root is the window's content.
func (c *Client) Root() widget.Widget { return c.root }

// Close ends what the client still waits for and keeps what it remembers.
func (c *Client) Close() {
	c.cancel()
	c.remembered.Flush()
}

func (c *Client) today() widget.Date { return c.words.Today() }

func (c *Client) source() widget.EventSource {
	return widget.EventSource{Model: c.book, Zone: c.cfg.Zone, Now: c.cfg.Now}
}

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("calendar: move the keyboard focus: %v", err)
	}
}

func ask[T any](c *Client, work func(ctx context.Context) (T, error), then func(T, error)) {
	offloop.Call(c.ctx, c.cfg.Host, callTimeout, work, then)
}

// writes counts the changes that the service was told of, and those it answered.
type writes struct{ begun, ended int }

// write is ask for a change to what a form can be of. What is read meanwhile may
// be from before it.
func write[T any](c *Client, work func(ctx context.Context) (T, error), then func(T, error)) {
	c.writes.begun++
	ask(c, work, func(done T, err error) {
		c.writes.ended++
		then(done, err)
	})
}

// steady reports whether what is read now is of after every change, and still
// is when the answer is there.
func (c *Client) steady() (still func() bool) {
	at := c.writes
	return func() bool { return at.begun == at.ended && at == c.writes }
}

// failed tells of what did not go through where the user did it, and offers
// to try again.
func (c *Client) failed(what string, err error, again func()) {
	c.cfg.Log.Printf("calendar: %v", err)
	c.cfg.Host.Offer(what, locale.T().Get("calendar-try-again"), again)
}

type opening struct {
	calendars []calendarapi.Calendar
	accounts  []accountsapi.Account
	problems  []calendarapi.Problem
	// unnamed is why the accounts could not be read, which costs their names
	// alone.
	unnamed error
}

// Start reads the calendars and shows the view the window last had.
func (c *Client) Start() {
	c.started = true
	c.bar.retitle()
	c.focus(c.views.shown.focus())
	c.readCalendars()
}

func (c *Client) readCalendars() {
	ask(c, func(ctx context.Context) (opening, error) {
		calendars, err := c.cfg.Service.Calendars(ctx)
		if err != nil {
			return opening{}, err
		}
		problems, err := c.cfg.Service.Problems(ctx)
		if err != nil {
			return opening{}, err
		}
		accounts, err := c.cfg.Accounts.Accounts(ctx)
		return opening{calendars: calendars, accounts: accounts, problems: problems, unnamed: err}, nil
	}, func(o opening, err error) {
		c.unavailable = err
		if err != nil {
			c.cfg.Log.Printf("calendar: %v", err)
			c.views.refresh()
			c.status.refresh()
			return
		}
		if o.unnamed != nil {
			c.cfg.Log.Printf("calendar: %v", o.unnamed)
		}
		c.opened, c.calendars, c.accounts = true, o.calendars, o.accounts
		c.side.refresh()
		c.problems.show(o.problems)
		c.book.changed()
		waiting := c.waiting
		c.waiting = nil
		for _, do := range waiting {
			do()
		}
	})
}

// Changed reads again what the service says has changed.
func (c *Client) Changed() { c.readCalendars() }

// reread has the views show what was changed here.
func (c *Client) reread() { c.book.changed() }

func (c *Client) calendar(id calendarapi.CalendarID) (calendarapi.Calendar, bool) {
	at := slices.IndexFunc(c.calendars, func(k calendarapi.Calendar) bool { return k.ID == id })
	if at < 0 {
		return calendarapi.Calendar{}, false
	}
	return c.calendars[at], true
}

// shows reports whether the views show i: not one of a hidden calendar, nor a
// declined event where those are hidden.
func (c *Client) shows(i *item) bool {
	if cal, ok := c.calendar(i.calendar()); ok && !cal.Look.Shown {
		return false
	}
	return i.event.State != widget.EventDeclined || c.remembered.Value().Declined == DeclinedShown
}

// goToday shows what is today in whichever view there is.
func (c *Client) goToday() {
	if c.views.kind == todosView {
		c.views.todos.showOnly(todoFilter{scope: todosToday})
		return
	}
	c.goTo(c.today())
}

// goTo shows day in whichever view there is, and by itself where that has no
// days.
func (c *Client) goTo(day widget.Date) {
	if c.views.kind == todosView {
		c.openDay(day)
		return
	}
	c.day = day
	c.views.shown.show(day)
	c.moved()
}

// arrive takes the day a view went to by itself.
func (c *Client) arrive(day widget.Date) {
	c.day = day
	c.moved()
}

func (c *Client) moved() {
	c.side.showDay(c.day)
	c.bar.retitle()
}

func (c *Client) turn(by int) {
	if day := c.views.shown.turn(by); day != c.day {
		c.goTo(day)
	}
}

func (c *Client) openDay(day widget.Date) {
	c.day = day
	c.views.open(dayView)
	c.moved()
}

func (c *Client) sync() {
	ask(c, func(ctx context.Context) (struct{}, error) { return struct{}{}, c.cfg.Service.Sync(ctx) },
		func(_ struct{}, err error) {
			if err != nil {
				c.failed(locale.T().Get("calendar-sync-failed"), err, c.sync)
			}
		})
}

// look changes how a calendar looks, at once here and then in the service.
func (c *Client) look(id calendarapi.CalendarID, change func(*calendarapi.Look)) {
	at := slices.IndexFunc(c.calendars, func(k calendarapi.Calendar) bool { return k.ID == id })
	if at < 0 {
		return
	}
	from := c.calendars[at].Look
	to := from
	change(&to)
	c.calendars[at].Look = to
	c.side.refresh()
	c.views.refresh()
	ask(c, func(ctx context.Context) (calendarapi.Token, error) { return c.cfg.Service.SetLook(ctx, id, from, to) },
		func(_ calendarapi.Token, err error) {
			if err != nil {
				c.failed(locale.T().Get("calendar-change-failed"), err, func() { c.look(id, change) })
				c.readCalendars()
				return
			}
			if to.Shown && !from.Shown {
				c.reread()
			}
		})
}

// toggle checks a todo off, or on again.
func (c *Client) toggle(id widget.EventID) {
	i, ok := c.book.find(id)
	if !ok {
		return
	}
	t, ok := i.entry.(task)
	if !ok || t.ReadOnly {
		return
	}
	c.setDone(t.Task, t.Done == 0)
}
