// Package bridge lets the terminal client show and lead the sessions of
// lys-agentd.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/tui/checkpoints"
	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/session"
	"github.com/stubbedev/lys/agents/internal/tui/util"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

// readAtOnce is how many sessions or messages are read at a time.
const readAtOnce = 200

// Config is where a client is started.
type Config struct {
	Service agentsapi.Service
	// Dir is the folder of the project, and Environ what the commands of the
	// project and those of the user get.
	Dir     string
	Environ func() []string
	// Home is what ~ stands for.
	Home string
	// Shell runs the commands of the user.
	Shell Shell
	// Settings is the file that the client keeps its own settings in.
	Settings string
	// Approvals is when the first session that the client begins asks, "" for
	// what the config says. Those begun later go by the config.
	Approvals agentsapi.Approvals
}

// Workspace is a project and its sessions, as the client asks for them.
type Workspace struct {
	cfg     Config
	service agentsapi.Service
	in      agentsapi.Workspace
	ctx     context.Context
	stop    context.CancelFunc

	// writes is held as the settings are written.
	writes sync.Mutex

	mu        sync.Mutex
	send      func(tea.Msg)
	activity  agentsapi.Activity
	sessions  map[agentsapi.SessionID]agentsapi.Session
	follows   map[agentsapi.SessionID]*followed
	pictures  map[agentsapi.FileRef]agentsapi.File
	asks      []open
	viewed    agentsapi.SessionID
	unattend  context.CancelFunc
	models    []agentsapi.Model
	providers []agentsapi.Provider
	// renewed is closed when models and providers are read again.
	renewed  chan struct{}
	commands []agentsapi.Command
	prompts  []agentsapi.Command
	offered  offers
	reads    map[string]map[string]time.Time
	kinds    []agentsapi.AgentKind
	config   *config.Config
	kept     settings
}

var _ workspace.Workspace = (*Workspace)(nil)

// Open opens the project that cfg names.
func Open(ctx context.Context, cfg Config) (*Workspace, error) {
	in, err := cfg.Service.OpenWorkspace(ctx, agentsapi.OpenWorkspace{Root: cfg.Dir, Env: cfg.Environ()})
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancel(ctx)
	w := &Workspace{
		cfg: cfg, service: cfg.Service, in: in, ctx: ctx, stop: stop,
		sessions: map[agentsapi.SessionID]agentsapi.Session{}, follows: map[agentsapi.SessionID]*followed{}, pictures: map[agentsapi.FileRef]agentsapi.File{},
		reads: map[string]map[string]time.Time{}, renewed: make(chan struct{}),
	}
	if err := w.begin(); err != nil {
		stop()
		return nil, err
	}
	return w, nil
}

func (w *Workspace) begin() (err error) {
	if w.kept, err = readSettings(w.cfg.Settings); err != nil {
		return err
	}
	if err := w.reread(w.ctx); err != nil {
		return err
	}
	if w.commands, err = w.service.Commands(w.ctx, w.in.ID); err != nil {
		return err
	}
	if w.kinds, err = w.service.AgentKinds(w.ctx, w.in.ID); err != nil {
		return err
	}
	return w.rereadModels(w.ctx)
}

// Find is the session of the project whose ID begins with prefix.
func (w *Workspace) Find(prefix string) (agentsapi.SessionID, error) {
	s, err := w.service.FindSession(w.ctx, agentsapi.FindSession{Prefix: prefix})
	if err != nil {
		return "", fmt.Errorf("find session %s: %w", prefix, err)
	}
	if s.Workspace != w.in.ID {
		return "", fmt.Errorf("session %s is not of the project %s", prefix, w.in.Root)
	}
	return s.ID, nil
}

// Shutdown implements workspace.Workspace.
func (w *Workspace) Shutdown() { w.stop() }

// WorkingDir implements workspace.Workspace.
func (w *Workspace) WorkingDir() string { return w.in.Root }

func (w *Workspace) failed(what string, err error) {
	w.tell(util.NewErrorMsg(errors.New(what + ": " + err.Error())))
}

// reread reads the sessions of the project.
func (w *Workspace) reread(ctx context.Context) error {
	all, err := w.list(ctx, agentsapi.ListSessions{Workspace: w.in.ID})
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, s := range all {
		w.sessions[s.ID] = s
	}
	return nil
}

func (w *Workspace) list(ctx context.Context, of agentsapi.ListSessions) ([]agentsapi.Session, error) {
	of.Limit = readAtOnce
	var all []agentsapi.Session
	for {
		some, err := w.service.Sessions(ctx, of)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
		if len(some) < readAtOnce {
			return all, nil
		}
		of.After = some[len(some)-1].ID
	}
}

func (w *Workspace) known(id string) (agentsapi.Session, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.sessions[agentsapi.SessionID(id)]
	return s, ok
}

func (w *Workspace) put(s agentsapi.Session) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sessions[s.ID] = s
}

// CreateSession implements workspace.Workspace.
func (w *Workspace) CreateSession(ctx context.Context, _ string) (session.Session, error) {
	w.mu.Lock()
	req := agentsapi.NewSession{Workspace: w.in.ID, Approvals: w.cfg.Approvals}
	req.Model, req.Effort = chosen(w.kept.Models[config.SelectedModelTypeLarge])
	req.Small, _ = chosen(w.kept.Models[config.SelectedModelTypeSmall])
	for _, s := range w.sessions {
		if s.Workspace == w.in.ID && desk.Blank(s) && !w.activity.Sessions[s.ID].Works && !w.activity.Sessions[s.ID].Attended {
			req.Blank = s.ID
		}
	}
	w.mu.Unlock()
	s, err := w.service.CreateSession(ctx, req)
	if err != nil {
		return session.Session{}, err
	}
	w.mu.Lock()
	w.cfg.Approvals = ""
	w.sessions[s.ID] = s
	w.mu.Unlock()
	return toldSession(s), nil
}

// GetSession implements workspace.Workspace.
func (w *Workspace) GetSession(ctx context.Context, id string) (session.Session, error) {
	if s, ok := w.known(id); ok {
		return toldSession(s), nil
	}
	s, err := w.service.FindSession(ctx, agentsapi.FindSession{Prefix: id})
	if err != nil {
		return session.Session{}, err
	}
	w.put(s)
	return toldSession(s), nil
}

// ListSessions implements workspace.Workspace.
func (w *Workspace) ListSessions(ctx context.Context) ([]session.Session, error) {
	all, err := w.list(ctx, agentsapi.ListSessions{Workspace: w.in.ID})
	if err != nil {
		return nil, err
	}
	out := make([]session.Session, 0, len(all))
	for _, s := range all {
		w.put(s)
		if !desk.Blank(s) {
			out = append(out, toldSession(s))
		}
	}
	return out, nil
}

// RenameSession implements workspace.Workspace.
func (w *Workspace) RenameSession(ctx context.Context, id, title string) error {
	s, err := w.service.ChangeSession(ctx, agentsapi.ChangeSession{Session: agentsapi.SessionID(id), Title: &title})
	if err != nil {
		return err
	}
	w.put(s)
	return nil
}

// DeleteSession implements workspace.Workspace.
func (w *Workspace) DeleteSession(ctx context.Context, id string) error {
	_, err := w.service.DeleteSession(ctx, agentsapi.SessionID(id))
	return err
}

// SetCurrentSession implements workspace.Workspace.
func (w *Workspace) SetCurrentSession(ctx context.Context, id string) error {
	viewed := agentsapi.SessionID(id)
	w.leaveAllBut(viewed)
	w.mu.Lock()
	w.viewed = viewed
	if w.unattend != nil {
		w.unattend()
		w.unattend = nil
	}
	if viewed == "" {
		w.mu.Unlock()
		return nil
	}
	var attending context.Context
	attending, w.unattend = context.WithCancel(w.ctx)
	w.mu.Unlock()
	go w.attend(attending, viewed)
	w.followSession(viewed)
	started, err := w.list(ctx, agentsapi.ListSessions{Parent: viewed})
	if err != nil {
		return err
	}
	for _, s := range started {
		w.put(s)
		if w.works(s.ID) {
			w.followSession(s.ID)
		}
	}
	w.tellServers(ctx, viewed)
	return nil
}

// attend has the service know the session that is before the user, until ctx
// ends.
func (w *Workspace) attend(ctx context.Context, id agentsapi.SessionID) {
	for ctx.Err() == nil {
		if _, err := w.service.Attend(ctx, id); errors.Is(err, agentsapi.ErrNotFound) || !pause(ctx, firstRetry) {
			return
		}
	}
}

func (w *Workspace) messages(ctx context.Context, id string) ([]agentsapi.Message, error) {
	of := agentsapi.ListMessages{Session: agentsapi.SessionID(id), Limit: readAtOnce}
	var pages [][]agentsapi.Message
	for {
		some, err := w.service.Messages(ctx, of)
		if err != nil {
			return nil, err
		}
		pages = append(pages, some)
		if len(some) < readAtOnce {
			break
		}
		of.Before = some[0].ID
	}
	slices.Reverse(pages)
	return slices.Concat(pages...), nil
}

func (w *Workspace) showAll(ctx context.Context, id agentsapi.SessionID, all []agentsapi.Message) []message.Message {
	calls := callsIn(all)
	out := make([]message.Message, len(all))
	for i, m := range all {
		out[i] = w.show(ctx, id, m, calls)
	}
	return out
}

// ListMessages implements workspace.Workspace.
func (w *Workspace) ListMessages(ctx context.Context, id string) ([]message.Message, error) {
	all, err := w.messages(ctx, id)
	if err != nil {
		return nil, err
	}
	if s, ok := w.known(id); ok && s.Parent != "" {
		w.followSession(s.ID)
	}
	return w.showAll(ctx, agentsapi.SessionID(id), all), nil
}

// ListUserMessages implements workspace.Workspace.
func (w *Workspace) ListUserMessages(ctx context.Context, id string) ([]message.Message, error) {
	all, err := w.messages(ctx, id)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(m agentsapi.Message) bool { return m.Kind != agentsapi.KindPrompt })
	slices.Reverse(all)
	return w.showAll(ctx, agentsapi.SessionID(id), all), nil
}

// PromptHistory implements workspace.Workspace.
func (w *Workspace) PromptHistory(ctx context.Context, id string) ([]message.PromptHistoryEntry, error) {
	past, err := w.service.PromptHistory(ctx, agentsapi.HistoryOf{Workspace: w.in.ID, Session: agentsapi.SessionID(id), Limit: readAtOnce})
	if err != nil {
		return nil, err
	}
	out := make([]message.PromptHistoryEntry, len(past))
	for i, p := range past {
		out[i] = message.PromptHistoryEntry{Text: p.Text, Shell: p.Command}
	}
	return out, nil
}

// ListCheckpoints implements workspace.Workspace. The files were kept as each
// prompt was sent, or the rewind says that they were not.
func (w *Workspace) ListCheckpoints(ctx context.Context, id string) ([]checkpoints.Checkpoint, error) {
	all, err := w.ListUserMessages(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]checkpoints.Checkpoint, len(all))
	for i, m := range all {
		out[i] = checkpoints.Checkpoint{ID: m.ID, SessionID: id, MessageID: m.ID, CreatedAt: m.CreatedAt}
	}
	return out, nil
}

// Rewind implements workspace.Workspace.
func (w *Workspace) Rewind(ctx context.Context, id, prompt string, mode checkpoints.Mode) error {
	at, err := messageOf(prompt)
	if err != nil {
		return err
	}
	_, err = w.service.Rewind(ctx, agentsapi.Rewind{Session: agentsapi.SessionID(id), Prompt: at, Restore: agentsapi.Restores(mode)})
	return err
}

// absolute is path from the root of the project.
func (w *Workspace) absolute(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(w.in.Root, path)
}
