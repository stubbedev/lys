// Package tui is the client of the agents in a terminal.
package tui

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
)

const (
	callTimeout = 30 * time.Second
	// firstRetry and lastRetry are how long it waits before it asks a service
	// again that did not answer, at first and at most.
	firstRetry, lastRetry = time.Second, 15 * time.Second
	// told is for how long a notice shows.
	told = 5 * time.Second
)

// Service is what the client asks (agentsapi.Service).
type Service interface {
	agentsapi.Watched
	agentsapi.Copies
	agentsapi.Goals
	agentsapi.Asks
	agentsapi.Attention
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	OpenWorkspace(ctx context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error)
	Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error)
	CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error)
	ChangeSession(ctx context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error)
	DeleteSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error)
	RestoreSession(ctx context.Context, id agentsapi.SessionID) (agentsapi.Session, error)
	Activity(ctx context.Context, req agentsapi.None) (agentsapi.Activity, error)
	Messages(ctx context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error)
	Models(ctx context.Context, req agentsapi.None) ([]agentsapi.Model, error)
	Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error)
	LookBack(ctx context.Context, req agentsapi.LookBack) (agentsapi.Past, error)
	Rewind(ctx context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error)
	UndoRewind(ctx context.Context, req agentsapi.UndoRewind) (agentsapi.Rewound, error)
	Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error)
	ClearQueue(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error)
	Compact(ctx context.Context, req agentsapi.Compact) (agentsapi.None, error)
	Commands(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Command, error)
	Prompts(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Command, error)
	RunCommand(ctx context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error)
}

// Config is what the client works with.
type Config struct {
	Service Service
	// Editor edits what is written, nil when the user has none.
	Editor Editor
	// Dir is the folder of the project, Home what ~ stands for, and Environ what
	// the commands of a project get.
	Dir, Home string
	Environ   func() []string
	// Approvals is when the session that the client begins with asks, "" for
	// what the config says. Those begun later go by the config.
	Approvals agentsapi.Approvals
	Zone      *time.Location
	Now       func() time.Time
}

// focus is what has the keyboard.
type focus int

const (
	onField focus = iota
	// onList is the sessions to go on with, or what was said.
	onList
	onAsk
	// onNothing is where the rest of a password goes that a program no longer
	// asks for.
	onNothing
)

// happened is something to be done on the loop.
type happened func() tea.Cmd

// Client is the program in the terminal.
type Client struct {
	cfg  Config
	ctx  context.Context
	news chan happened
	size tea.WindowSizeMsg
	// code is the look of code in a line.
	code func(...string) string

	projects desk.Projects
	focus    focus
	field    prompt
	// session is the one that is shown, held what the service tells of it and
	// seen how it stands, nil until it is known.
	session agentsapi.SessionID
	held    *desk.Held
	seen    *desk.Seen
	leave   context.CancelFunc
	// away is that the keyboard is not in the terminal, and unattend ends that
	// the service knows the session is before the user.
	away     bool
	unattend context.CancelFunc

	start start
	talk  talk
	ask   *card
	// chooser is the list that is open over the field, nil for none.
	chooser *chooser
	// finder is what looks for something in what was said, nil for none.
	finder *finder

	// notice is the latest that happened, and problem what went wrong last.
	notice  string
	problem string
	notices int
	// undo takes back the latest change that can be, nil for none.
	undo func() tea.Cmd
	// ticks is that the time is told again.
	ticks bool
}

// New is a client for the project in cfg.Dir, which works until ctx ends.
func New(ctx context.Context, cfg Config) *Client {
	c := &Client{cfg: cfg, ctx: ctx, news: make(chan happened), code: strong.Render, unattend: func() {}}
	c.field = newPrompt(c)
	c.talk = talk{c: c, opened: map[string]bool{}}
	return c
}

// Run shows the client until it is closed or ctx ends.
func Run(ctx context.Context, cfg Config) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	_, err := tea.NewProgram(New(ctx, cfg), tea.WithContext(ctx)).Run()
	return err
}

// Init implements tea.Model.
func (c *Client) Init() tea.Cmd {
	return tea.Batch(c.hear, c.follow)
}

// hear waits for the next news.
func (c *Client) hear() tea.Msg {
	select {
	case <-c.ctx.Done():
		return nil
	case do := <-c.news:
		return heard(do)
	}
}

// heard is news, after which the next are waited for.
type heard happened

// tell has do done on the loop.
func (c *Client) tell(ctx context.Context, do happened) {
	select {
	case <-ctx.Done():
	case c.news <- do:
	}
}

// persist runs work until ctx ends, and again a while after the service was
// lost, which ends it, as long as lost wants it to. Work calls alive as the
// service answers.
func persist(ctx context.Context, work func(alive func()) error, lost func(error) bool) {
	wait := firstRetry
	for {
		err := work(func() { wait = firstRetry })
		if ctx.Err() != nil || !lost(err) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
			wait = min(2*wait, lastRetry)
		}
	}
}

// follow follows what goes on in every session.
func (c *Client) follow() tea.Msg {
	var after agentsapi.Cursor
	persist(c.ctx, func(alive func()) error {
		return agentsapi.Watch(c.ctx, c.cfg.Service, after, func(now agentsapi.Activity) error {
			alive()
			c.tell(c.ctx, func() tea.Cmd {
				c.projects.Activity, c.projects.Away = now, false
				if c.session == "" {
					return c.openProject(c.cfg.Dir)
				}
				return c.reread(nil)
			})
			return nil
		}, func(e agentsapi.Event) error {
			alive()
			c.tell(c.ctx, func() tea.Cmd {
				if !c.projects.Apply(e) {
					return c.reread(nil)
				}
				return nil
			})
			return nil
		})
	}, func(error) bool {
		c.tell(c.ctx, func() tea.Cmd {
			c.projects.Away = true
			return nil
		})
		after = agentsapi.Cursor{}
		return true
	})
	return nil
}

// call asks the service beside the loop, and has then go on with what it
// answers.
func call[T any](c *Client, do func(ctx context.Context) (T, error), then func(T, error) tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		ctx, stop := context.WithTimeout(c.ctx, callTimeout)
		defer stop()
		got, err := do(ctx)
		return happened(func() tea.Cmd { return then(got, err) })
	}
}

// listing is every project with its latest sessions.
type listing struct {
	workspaces []agentsapi.Workspace
	sessions   []agentsapi.Session
}

// reread reads the projects and their latest sessions, and goes on with then,
// nil for nothing.
func (c *Client) reread(then func() tea.Cmd) tea.Cmd {
	service := c.cfg.Service
	return call(c, func(ctx context.Context) (l listing, err error) {
		if l.workspaces, err = service.Workspaces(ctx, agentsapi.None{}); err != nil {
			return l, err
		}
		l.sessions, err = service.Sessions(ctx, agentsapi.ListSessions{Limit: desk.ReadSessions})
		return l, err
	}, func(l listing, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-read-failed", err)
		}
		c.projects.Become(l.workspaces, l.sessions, len(l.sessions) < desk.ReadSessions)
		if then == nil {
			return nil
		}
		return then()
	})
}

// openProject begins a session in the project at root.
func (c *Client) openProject(root string) tea.Cmd {
	return call(c, func(ctx context.Context) (agentsapi.Workspace, error) {
		return c.cfg.Service.OpenWorkspace(ctx, agentsapi.OpenWorkspace{Root: root, Env: c.cfg.Environ()})
	}, func(w agentsapi.Workspace, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-open-failed", err)
		}
		return c.reread(func() tea.Cmd { return c.begin(w.ID) })
	})
}

// begin begins a session in a project. One that nothing was said in yet does
// for it.
func (c *Client) begin(in agentsapi.WorkspaceID) tea.Cmd {
	var blank agentsapi.SessionID
	if p := c.projects.Of(in); p != nil {
		if i := slices.IndexFunc(p.Sessions, func(s agentsapi.Session) bool { return desk.Blank(s) && c.projects.StateOf(s) == agentsapi.StateIdle }); i >= 0 {
			blank = p.Sessions[i].ID
		}
	}
	if blank != "" && blank == c.session {
		return nil
	}
	approvals := c.cfg.Approvals
	return call(c, func(ctx context.Context) (agentsapi.Session, error) {
		return c.cfg.Service.CreateSession(ctx, agentsapi.NewSession{Workspace: in, Blank: blank, Approvals: approvals})
	}, func(s agentsapi.Session, err error) tea.Cmd {
		if err != nil {
			return c.failed("agents-begin-failed", err)
		}
		c.cfg.Approvals = ""
		c.projects.Put(s)
		return c.open(s.ID)
	})
}

// open shows a session.
func (c *Client) open(id agentsapi.SessionID) tea.Cmd {
	c.chooser, c.finder = nil, nil
	if id == c.session {
		return nil
	}
	if c.leave != nil {
		c.leave()
	}
	ctx, leave := context.WithCancel(c.ctx)
	held := &desk.Held{}
	c.leave, c.held, c.seen, c.ask, c.focus = leave, held, nil, nil, onField
	c.field.turnTo(c.session, id)
	c.session = id
	c.start, c.talk = start{chosen: 0}, talk{c: c, opened: map[string]bool{}}
	var told atomic.Bool
	held.Watch(func() {
		if told.Swap(true) {
			return
		}
		c.tell(ctx, func() tea.Cmd {
			told.Store(false)
			if held != c.held {
				return nil
			}
			return c.show(held.Now())
		})
	})
	return tea.Batch(func() tea.Msg {
		var view agentsapi.View
		persist(ctx, func(alive func()) error {
			return agentsapi.Keep(ctx, c.cfg.Service, id, &view, func(what agentsapi.What) error {
				alive()
				held.Set(&view, what)
				return nil
			})
		}, func(err error) bool {
			if errors.Is(err, agentsapi.ErrNotFound) {
				c.tell(ctx, c.gone)
				return false
			}
			held.GoAway()
			view.Cursor = agentsapi.Cursor{}
			return true
		})
		return nil
	}, c.start.read(c, id), c.attend())
}

// attend has the service know the session that is before the user now. A
// terminal that never tells where the keyboard is counts as one that has it.
func (c *Client) attend() tea.Cmd {
	c.unattend()
	id := c.session
	if c.away || id == "" {
		return nil
	}
	var ctx context.Context
	ctx, c.unattend = context.WithCancel(c.ctx)
	return func() tea.Msg {
		persist(ctx, func(func()) error {
			_, err := c.cfg.Service.Attend(ctx, id)
			return err
		}, func(err error) bool { return !errors.Is(err, agentsapi.ErrNotFound) })
		return nil
	}
}

// gone leaves a session that is no more for a new one.
func (c *Client) gone() tea.Cmd {
	in := c.workspace()
	c.session = ""
	return c.begin(in)
}

// workspace is that of the session that is shown.
func (c *Client) workspace() agentsapi.WorkspaceID {
	if c.seen != nil {
		return c.seen.Session.Workspace
	}
	if s, ok := c.projects.Session(c.session); ok {
		return s.Workspace
	}
	if in := c.projects.Latest(); in != nil {
		return in.ID
	}
	return ""
}

// show shows the session as it stands now.
func (c *Client) show(now desk.Seen) tea.Cmd {
	if now.Deleted {
		return c.gone()
	}
	c.seen = &now
	c.talk.lay()
	if c.finder != nil {
		c.finder.look(&c.talk)
	}
	return tea.Batch(c.asks(), c.tick())
}

// tick tells the time again while the agent works.
func (c *Client) tick() tea.Cmd {
	if c.ticks || c.seen == nil || !c.seen.Works() {
		return nil
	}
	c.ticks = true
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		return happened(func() tea.Cmd {
			c.ticks = false
			return c.tick()
		})
	})
}

// failed tells what did not go through.
func (c *Client) failed(what string, err error) tea.Cmd {
	c.problem = locale.T().Get(what) + ": " + err.Error()
	if errors.Is(err, &agentsapi.Error{Code: agentsapi.CodeNoModel}) {
		c.problem = locale.T().Get(desk.NoModelMessage)
	}
	return nil
}

// say tells what happened, for a while. Undo takes it back, nil for what cannot
// be.
func (c *Client) say(text string, undo func() tea.Cmd) tea.Cmd {
	c.notice, c.problem = text, ""
	if undo != nil {
		c.undo = undo
	}
	c.notices++
	of := c.notices
	return tea.Tick(told, func(time.Time) tea.Msg {
		return happened(func() tea.Cmd {
			if of == c.notices {
				c.notice = ""
			}
			return nil
		})
	})
}

// Update implements tea.Model.
func (c *Client) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case heard:
		return c, tea.Batch(msg(), c.hear)
	case happened:
		return c, msg()
	case tea.WindowSizeMsg:
		c.size = msg
		c.field.area.SetWidth(c.inside())
		c.talk.lay()
		return c, nil
	case tea.ColorProfileMsg:
		c.code = strong.Render
		if msg.Profile == colorprofile.NoTTY {
			c.code = ticked
		}
		c.talk.made = nil
		c.talk.lay()
		return c, nil
	case tea.KeyPressMsg:
		return c, c.pressed(msg)
	case tea.FocusMsg:
		c.away = false
		return c, c.attend()
	case tea.BlurMsg:
		c.away = true
		return c, c.attend()
	case tea.PasteMsg:
		return c, c.pasted(msg.Content)
	}
	return c, c.field.update(msg)
}

// pressed does what a key is for where the keyboard is.
func (c *Client) pressed(k tea.KeyPressMsg) tea.Cmd {
	c.problem = ""
	key := k.String()
	if key == "ctrl+c" {
		if c.field.draft().Empty() {
			return tea.Quit
		}
		c.field.write(desk.Draft{})
		return nil
	}
	if c.chooser != nil {
		return c.chooser.pressed(c, k)
	}
	if c.finder != nil {
		return c.finder.pressed(c, k)
	}
	for _, a := range c.actions() {
		if a.key != "" && a.key == key {
			return a.do()
		}
	}
	switch key {
	case actionsKey:
		return c.chooseAction()
	case "pgup":
		c.scroll(1)
		return nil
	case "pgdown":
		c.scroll(-1)
		return nil
	case "tab":
		c.turnFocus()
		return nil
	}
	switch c.focus {
	case onAsk:
		return c.askPressed(k)
	case onList:
		if c.fresh() {
			return c.start.pressed(c, k)
		}
		return c.talk.pressed(k)
	case onNothing:
		return nil
	case onField:
	}
	return c.field.pressed(k)
}

// writes has a key meant for the field while something else has the keyboard.
func (c *Client) writes(k tea.KeyPressMsg) tea.Cmd {
	c.focus = onField
	return c.field.pressed(k)
}

// turnFocus goes from the field to the question, on to what was said and back.
func (c *Client) turnFocus() {
	switch {
	case (c.focus == onField || c.focus == onNothing) && c.ask != nil:
		c.focus = onAsk
	case c.focus == onNothing:
		c.focus = onField
	case c.focus != onList && c.listed() > 0:
		c.focus = onList
		if c.fresh() {
			c.start.chosen = 0
		} else {
			c.talk.chooseLast()
		}
	default:
		c.focus = onField
	}
}

// listed is how much there is to choose from beside the field.
func (c *Client) listed() int {
	if c.fresh() {
		return len(c.recent())
	}
	return len(c.talk.items)
}

// scroll goes through what is asked about or was said, by pages.
func (c *Client) scroll(pages int) {
	if c.focus == onAsk {
		c.ask.scroll(-pages * c.ask.shows)
		return
	}
	c.talk.scroll(pages * max(1, c.talk.height-1))
}

// fresh reports a session in which nothing was said.
func (c *Client) fresh() bool { return c.seen == nil || desk.Untouched(&c.seen.View) }
