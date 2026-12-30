// Package client is the Agents window: the projects with their sessions, and
// the session that is read and written in.
package client

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/offloop"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/undone"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/keys"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// foundSessions is how many sessions a search shows, and moreSessions how
	// many more a project does each time it is asked to.
	foundSessions = 100
	moreSessions  = 20

	// callTimeout is how long the service may take for an answer.
	callTimeout = 30 * time.Second
	// The service is asked again so long after it was lost, twice as long each
	// time it still is.
	firstRetry = time.Second
	lastRetry  = 30 * time.Second
)

// Service is what the window asks (agentsapi.Service).
type Service interface {
	agentsapi.Watching
	agentsapi.Watched
	Messages(ctx context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error)
	File(ctx context.Context, req agentsapi.FileRef) (agentsapi.File, error)
	OpenWorkspace(ctx context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error)
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error)
	Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error)
	SearchSessions(ctx context.Context, req agentsapi.SearchSessions) (agentsapi.FoundSessions, error)
	FindSession(ctx context.Context, req agentsapi.FindSession) (agentsapi.Session, error)
	ChangeSession(ctx context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error)
	DeleteSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error)
	RestoreSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.Session, error)
	DeletedSessions(ctx context.Context, req agentsapi.None) ([]agentsapi.DeletedSession, error)
	Models(ctx context.Context, req agentsapi.None) ([]agentsapi.Model, error)
	Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error)
	Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error)
	ClearQueue(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error)
	Commands(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Command, error)
	Prompts(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Command, error)
	RunCommand(ctx context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error)
	Allowances(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error)
	WithdrawAllowance(ctx context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error)
	Brings(ctx context.Context, id agentsapi.WorkspaceID) (agentsapi.Brings, error)
	TrustWorkspace(ctx context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error)
	Compact(ctx context.Context, req agentsapi.Compact) (agentsapi.None, error)
	agentsapi.Copies
	agentsapi.Goals
	agentsapi.Rewinds
	agentsapi.Asks
	agentsapi.Attention
}

// Host is the window the client is shown in.
type Host interface {
	offloop.Loop
	After(d time.Duration, fn func()) (stop func())
	Focus(w widget.Widget) error
	SetTitle(title string)
	Offer(text, label string, do func())
	Toast(text string, undo func())
	Popover(cfg app.PopoverConfig) (dismiss func(), err error)
	Shortcuts(title string, sections []widget.ShortcutSection)
	ChooseFolder(title string, chose func(path string))
	ChooseFiles(title string, chose func(paths []string))
	OpenURI(uri string)
	Copy(content transfer.Content) error
}

// Config is what a Client is made of.
type Config struct {
	widgets.Metrics
	Host    Host
	Service Service
	// Pictures are what the pictures in messages load through, and Home what ~
	// in the address of one is.
	Pictures preview.Sources
	Home     string
	Sheet    *widget.Stylesheet
	KeySym   keys.Translator
	Zone     *time.Location
	Now      func() time.Time
	// Environ is what the commands of a project that is opened run with.
	Environ func() []string
	Log     *log.Logger
	Memory  remember.Memory[Remembered]
}

func (cfg Config) now() time.Time { return cfg.Now().In(cfg.Zone) }

// Client is the content of the window.
type Client struct {
	cfg        Config
	ctx        context.Context
	cancel     context.CancelFunc
	root       *widget.Box
	side       *sidebar
	page       *page
	panes      *panes.Panes
	keymap     keymap.Map[*Client]
	remembered *remember.Keeper[Remembered]
	projects   desk.Projects
	history    undone.History[reversal]
	// read is that the projects were, and lost why the service does not answer.
	read bool
	lost error
	// reading is that they are being read, and again that they changed
	// meanwhile.
	reading, again bool
	// once are run when the projects have been read.
	once []func()
	// closeCard closes the card that is open over the window, if one is.
	closeCard func()
	// allowed is that card while it lists what is always allowed.
	allowed *allowedCard
	// readings counts how often the deleted sessions were read on their own.
	readings int
	// trash is that the deleted sessions are shown rather than a session.
	trash bool
	// active is that the window has the keyboard, and unattend ends that the
	// service knows the session is before the user.
	active   bool
	unattend context.CancelFunc
}

// New is a client that shows nothing until Start.
func New(cfg Config) *Client {
	if cfg.Scale <= 0 {
		panic(fmt.Sprintf("agents: a client at scale %v", cfg.Scale))
	}
	c := &Client{cfg: cfg, keymap: keySections, closeCard: func() {}, unattend: func() {}}
	c.cfg.Pictures.Own = c.picture
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.remembered = remember.Recalled(cfg.Memory, cfg.Host.After, cfg.Log)
	c.history = undone.History[reversal]{Toast: cfg.Host.Toast, Undo: c.undo}
	c.side = newSidebar(c)
	c.page = newPage(c)
	c.panes = panes.New(panes.Config{
		Metrics: cfg.Metrics, Text: locale.T(),
		Names: panes.Names{SidebarWidth: "agents-sidebar-width", SidebarShow: "agents-sidebar-show", SidebarHide: "agents-sidebar-hide"},
		Side:  c.side.root, Page: c.page.root, SidebarWidth: sidebarW, SideButton: c.page.side, SideKeys: sidebarKeys,
		Remembered: func() panes.Remembered { return c.remembered.Value().Remembered },
		Change: func(change func(*panes.Remembered)) {
			c.remembered.Change(func(r *Remembered) { change(&r.Remembered) })
		},
		FocusSide: func() { c.focus(c.side.List) }, FocusPage: c.page.takeKeyboard,
	})
	c.root = widget.NewBox(widget.Column, 0, 0)
	c.root.SetElement("window")
	c.root.AddClass("agents-client")
	if cfg.Sheet != nil {
		c.root.AttachStylesheet(cfg.Sheet)
	}
	c.root.Append(c.panes.Root(), true)
	return c
}

// Root is the window's content.
func (c *Client) Root() widget.Widget { return c.root }

// Close keeps what the window remembers.
func (c *Client) Close() {
	c.cancel()
	c.remembered.Flush()
}

func (c *Client) focus(w widget.Widget) {
	if err := c.cfg.Host.Focus(w); err != nil {
		c.cfg.Log.Printf("agents: move the keyboard focus: %v", err)
	}
}

func ask[T any](c *Client, work func(ctx context.Context) (T, error), then func(T, error)) {
	offloop.Call(c.ctx, c.cfg.Host, callTimeout, work, then)
}

// failed tells of what did not go through, and offers to try again.
func (c *Client) failed(what string, err error, again func()) {
	c.cfg.Log.Printf("agents: %v", err)
	c.cfg.Host.Offer(locale.T().Get(what), locale.T().Get("agents-try-again"), again)
}

// Start shows what the window showed when it was last closed, and follows the
// sessions.
func (c *Client) Start() {
	c.focus(c.side.List)
	c.page.show(c.open())
	c.attend()
	c.follow()
}

// Active is that the window has the keyboard, or no more.
func (c *Client) Active(on bool) {
	c.active = on
	c.attend()
}

// attend has the service know the session that is before the user now.
func (c *Client) attend() {
	c.unattend()
	id := c.open()
	if !c.active || id == "" {
		return
	}
	var ctx context.Context
	ctx, c.unattend = context.WithCancel(c.ctx)
	c.persist(ctx, func(func()) error {
		_, err := c.cfg.Service.Attend(ctx, id)
		return err
	}, func(err error) bool { return !errors.Is(err, agentsapi.ErrNotFound) })
}

// open is the session that is shown, "" for none.
func (c *Client) open() agentsapi.SessionID { return c.remembered.Value().Session }

// follow has the window follow what goes on in every session.
func (c *Client) follow() {
	host := c.cfg.Host
	var after agentsapi.Cursor
	c.persist(c.ctx, func(alive func()) error {
		return agentsapi.Watch(c.ctx, c.cfg.Service, after, func(now agentsapi.Activity) error {
			alive()
			after = now.Cursor
			host.Invoke(func() {
				c.projects.Activity = now
				c.reread()
			})
			return nil
		}, func(e agentsapi.Event) error {
			alive()
			after = e.Cursor
			host.Invoke(func() {
				if c.projects.Moves(e) {
					c.readDeleted()
				}
				if !c.projects.Apply(e) {
					c.reread()
				}
				if w, ok := e.What.(agentsapi.WorkspaceChanged); ok {
					c.allowsOtherwise(w.Workspace.ID)
				}
				c.refresh()
			})
			return nil
		})
	}, func(err error) bool {
		c.loses(err)
		after = agentsapi.Cursor{}
		return true
	})
}

// persist runs work beside the loop until ctx ends, and again a while after
// the service was lost, which ends it, as long as lost wants it to. Work calls
// alive as the service answers.
func (c *Client) persist(ctx context.Context, work func(alive func()) error, lost func(error) bool) {
	host, wait := c.cfg.Host, firstRetry
	alive := func() { wait = firstRetry }
	var run func()
	run = func() {
		err := work(alive)
		if ctx.Err() != nil {
			return
		}
		host.Invoke(func() {
			if ctx.Err() != nil || !lost(err) {
				return
			}
			host.After(wait, func() {
				wait = min(2*wait, lastRetry)
				go run()
			})
		})
	}
	go run()
}

// loses tells that the service does not answer, nil for one that does again.
func (c *Client) loses(err error) {
	if err != nil && (c.lost == nil || c.lost.Error() != err.Error()) {
		c.cfg.Log.Printf("agents: %v", err)
	}
	if (c.lost == nil) != (err == nil) {
		c.lost, c.projects.Away = err, err != nil
		c.refresh()
	}
}

type listing struct {
	workspaces []agentsapi.Workspace
	sessions   []agentsapi.Session
	deleted    []agentsapi.DeletedSession
}

// reread reads the projects and their latest sessions.
func (c *Client) reread() {
	if c.reading {
		c.again = true
		return
	}
	c.reading = true
	service := c.cfg.Service
	ask(c, func(ctx context.Context) (listing, error) {
		workspaces, err := service.Workspaces(ctx, agentsapi.None{})
		if err != nil {
			return listing{}, err
		}
		sessions, err := service.Sessions(ctx, agentsapi.ListSessions{Limit: desk.ReadSessions})
		if err != nil {
			return listing{}, err
		}
		deleted, err := service.DeletedSessions(ctx, agentsapi.None{})
		return listing{workspaces: workspaces, sessions: sessions, deleted: deleted}, err
	}, func(l listing, err error) {
		c.reading = false
		c.loses(err)
		if err != nil {
			return
		}
		c.read = true
		c.projects.Become(l.workspaces, l.sessions, len(l.sessions) < desk.ReadSessions)
		c.showDeleted(l.deleted)
		c.refresh()
		if c.again {
			c.again = false
			c.reread()
			return
		}
		once := c.once
		c.once = nil
		for _, do := range once {
			do()
		}
	})
}

// whenRead runs do once the projects have been read.
func (c *Client) whenRead(do func()) {
	if c.read {
		do()
		return
	}
	c.once = append(c.once, do)
}

func (c *Client) refresh() {
	c.side.refresh()
	c.page.refresh()
}

// Open shows a session.
func (c *Client) Open(id agentsapi.SessionID) {
	c.trash = false
	if id != c.open() {
		c.remembered.Change(func(r *Remembered) { r.Session = id })
		c.page.show(id)
		c.attend()
	}
	c.side.mark()
	c.page.refresh()
}

// close leaves a session that is no more.
func (c *Client) close(id agentsapi.SessionID) {
	if c.open() == id {
		c.Open("")
	}
}

// Find shows the session whose id begins with prefix.
func (c *Client) Find(prefix agentsapi.SessionID) {
	ask(c, func(ctx context.Context) (agentsapi.Session, error) {
		return c.cfg.Service.FindSession(ctx, agentsapi.FindSession{Prefix: string(prefix)})
	}, func(s agentsapi.Session, err error) {
		if err != nil {
			c.failed("agents-find-failed", err, func() { c.Find(prefix) })
			return
		}
		c.turnTo(s.ID)
	})
}

// current is the project that is worked in: that of the session that is
// shown, else the one that was last, nil without any.
func (c *Client) current() *desk.Project {
	if s, ok := c.projects.Session(c.open()); ok {
		return c.projects.Of(s.Workspace)
	}
	return c.projects.Latest()
}

// Begin begins a session in the project that is worked in, or in one that is
// chosen when there is none.
func (c *Client) Begin() {
	c.whenRead(func() {
		if p := c.current(); p != nil {
			c.begin(p.ID)
			return
		}
		c.chooseProject()
	})
}

// begin begins a session in a project. One that nothing was said in yet does
// for it.
func (c *Client) begin(in agentsapi.WorkspaceID) {
	var blank agentsapi.SessionID
	if p := c.projects.Of(in); p != nil {
		for _, s := range p.Sessions {
			if desk.Blank(s) && c.projects.Activity.Of(s) == agentsapi.StateIdle {
				if s.ID == c.open() {
					c.turnTo(s.ID)
					return
				}
				blank = s.ID
				break
			}
		}
	}
	ask(c, func(ctx context.Context) (agentsapi.Session, error) {
		return c.cfg.Service.CreateSession(ctx, agentsapi.NewSession{Workspace: in, Blank: blank})
	}, func(s agentsapi.Session, err error) {
		if err != nil {
			c.page.talk.composer.moves = false
			c.failed(whyNotBegun(err), err, func() { c.begin(in) })
			return
		}
		c.projects.Put(s)
		c.side.clearSearch()
		c.side.refresh()
		c.turnTo(s.ID)
	})
}

// turnTo shows a session with the keyboard in it.
func (c *Client) turnTo(id agentsapi.SessionID) {
	c.Open(id)
	c.panes.CloseSidebar()
	c.page.takeKeyboard()
}

func (c *Client) chooseProject() {
	c.cfg.Host.ChooseFolder(locale.T().Get("agents-choose-project"), c.OpenProject)
}

// OpenProject has the project in a folder listed, and shows its latest
// session, a new one when it has none.
func (c *Client) OpenProject(root string) {
	ask(c, func(ctx context.Context) (agentsapi.Workspace, error) {
		return c.cfg.Service.OpenWorkspace(ctx, agentsapi.OpenWorkspace{Root: root, Env: c.cfg.Environ()})
	}, func(w agentsapi.Workspace, err error) {
		if err != nil {
			c.failed(whyNoProject(err), err, func() { c.OpenProject(root) })
			return
		}
		c.read = false
		c.whenRead(func() {
			if p := c.projects.Of(w.ID); p != nil && len(p.Sessions) > 0 {
				c.turnTo(p.Sessions[0].ID)
				return
			}
			c.begin(w.ID)
		})
		c.reread()
	})
}

func whyNotBegun(err error) string {
	if errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeNoModel}) {
		return desk.NoModelMessage
	}
	return "agents-begin-failed"
}

func whyNoProject(err error) string {
	if errors.Is(err, agentsapi.ErrInvalid) || errors.Is(err, agentsapi.ErrNotFound) {
		return "agents-no-project"
	}
	return "agents-open-failed"
}

// more lists more sessions of a project.
func (c *Client) more(in agentsapi.WorkspaceID) {
	p := c.projects.Of(in)
	if p == nil {
		return
	}
	p.Shows += moreSessions
	if !p.More || len(p.Sessions) >= p.Shows {
		c.side.refresh()
		return
	}
	req := agentsapi.ListSessions{Workspace: in, Limit: p.Shows}
	ask(c, func(ctx context.Context) ([]agentsapi.Session, error) {
		return c.cfg.Service.Sessions(ctx, req)
	}, func(sessions []agentsapi.Session, err error) {
		if err != nil {
			c.failed("agents-read-failed", err, func() { c.more(in) })
			return
		}
		if p := c.projects.Of(in); p != nil {
			p.Sessions, p.More = sessions, len(sessions) == req.Limit
			c.side.refresh()
		}
	})
}

// OnKey is the window's key hook, which hears a key after the widget with the
// keyboard did.
func (c *Client) OnKey() func(r *widget.Router, code uint32, mods app.Mods) {
	return keys.OnKey(c.cfg.KeySym, func(r *widget.Router, sym xkb.Keysym, mods app.Mods) {
		c.keymap.PressBesideText(c, r.Focused(), sym, mods)
	})
}
