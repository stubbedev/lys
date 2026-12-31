// Package session runs the agents' sessions. The service owns every turn:
// a turn goes on when the client that asked for it is gone, any number of
// clients follow it through events, and what it does is stored before it is
// told of.
package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
)

// Models are the models that sessions use.
type Models interface {
	// List are the models a user may choose, one of them the default when
	// there is any.
	List() []agentsapi.Model
	// Open is the client of a model; its error has the code CodeNoModel or
	// CodeSignIn.
	Open(ref agentsapi.ModelRef) (model.Client, error)
}

// Judge allows calls of tools, or not.
type Judge interface {
	Allow(ctx context.Context, call approval.Call, ask approval.Ask) error
	// Forget is that what is allowed in a workspace changed.
	Forget(id agentsapi.WorkspaceID)
}

// Library is what the user and their projects wrote for the agents.
type Library interface {
	Commands(p library.Project) ([]agentsapi.Command, error)
	Command(p library.Project, id agentsapi.CommandID) (agentsapi.Command, error)
	Say(p library.Project, req agentsapi.RunCommand) (string, error)
	Skills(p library.Project) ([]library.Skill, error)
	Agents(p library.Project) ([]library.Agent, error)
}

// Where is where a session works: in a workspace, or for it in a worktree.
type Where struct{ Workspace, Root string }

// Defaults are what the user chose for sessions that do not say.
type Defaults struct {
	Approvals agentsapi.Approvals
	// Effort is that of the model of a new session, Small that of the small
	// one, for what a session asks it.
	Effort, Small agentsapi.Effort
	// MaxOutput is how many tokens an answer has at most, 0 for
	// model.DefaultMaxOutput.
	MaxOutput int
}

// Deps is what the service works with.
type Deps struct {
	Store  *store.Store
	Models Models
	Kit    tool.Kit
	Judge  Judge
	// Defaults are what a session that does not say goes by.
	Defaults func() Defaults
	// Library has the commands that the user may run, and the skills that
	// agents begin with.
	Library Library
	Hooks   Hooks
	// ServerTools are the tools of an MCP server of the user.
	ServerTools func(ctx context.Context, server string) ([]agentsapi.ServerTool, error)
	// Brought tells what a project brings for the user to trust it.
	Brought Brought
	// Instructions are what a new session in a workspace is told at its
	// beginning.
	Instructions func(ctx context.Context, in Where, trusted bool) ([]string, error)
	// Scratch is a directory for what the tools of the sessions write.
	Scratch string
	// Checkpoints is a directory for the files of the projects as they were
	// before each prompt, and Home the user's home folder, whose files are not
	// kept.
	Checkpoints string
	Home        string
	// MostKept is how many bytes those files may take.
	MostKept int64
	// Environ is the environment of the commands of a workspace that was
	// opened without one.
	Environ []string
	Now     func() time.Time
	// NewID makes an id nothing else has.
	NewID func() string
	Logf  func(format string, args ...any)
}

// Service implements agentsapi.Service but for agentsapi.Providers.
type Service struct {
	deps Deps
	// ctx ends with the service, and turns are those that run.
	ctx   context.Context
	end   context.CancelCauseFunc
	turns sync.WaitGroup
	all   *topic
	seen  attention

	// starting guards that no turn begins once Close waits for them.
	starting sync.Mutex

	mu       sync.Mutex
	sessions map[agentsapi.SessionID]*live
	environ  map[agentsapi.WorkspaceID][]string
	info     map[agentsapi.ModelRef]model.Info
	closing  bool
	// keeping has, for each workspace, room for the one that keeps its files.
	keeping map[agentsapi.WorkspaceID]chan struct{}
	kept    kept

	// tidying is held by the one that tidies what is kept.
	tidying sync.Mutex
}

var _ agentsapi.Service = struct {
	*Service
	agentsapi.Providers
}{}

// Open begins the service over what is stored, and closes what a former one
// left open.
func Open(ctx context.Context, deps Deps) (*Service, error) {
	recovered, err := deps.Store.Recover(ctx, deps.Now(), func(id agentsapi.SessionID, c agentsapi.Call, ran bool) agentsapi.Result {
		session, err := deps.Store.Session(ctx, id)
		return lost(c, ran, err == nil && session.Setup != nil && slices.Contains(session.Setup.Repeatable, c.Tool))
	})
	if err != nil {
		return nil, fmt.Errorf("recover the sessions: %w", err)
	}
	for _, id := range recovered {
		deps.Logf("agents: the session %s was interrupted", id)
	}
	s := &Service{
		deps: deps, all: newTopic(deps.NewID()), sessions: map[agentsapi.SessionID]*live{},
		environ: map[agentsapi.WorkspaceID][]string{}, info: map[agentsapi.ModelRef]model.Info{}, keeping: map[agentsapi.WorkspaceID]chan struct{}{},
		kept: kept{bytes: map[agentsapi.WorkspaceID]int64{}, added: map[agentsapi.WorkspaceID]int{}},
	}
	s.ctx, s.end = context.WithCancelCause(context.Background())
	s.expireLater()
	return s, nil
}

// Close ends the turns that run, as interrupted, and waits for them.
func (s *Service) Close() error {
	s.mu.Lock()
	s.closing = true
	open := make([]*live, 0, len(s.sessions))
	for _, l := range s.sessions {
		open = append(open, l)
	}
	s.mu.Unlock()
	s.starting.Lock()
	s.end(agentsapi.ErrClosing)
	s.starting.Unlock()
	s.turns.Wait()
	errs := make([]error, 0, len(open))
	for _, l := range open {
		errs = append(errs, l.close(agentsapi.ErrClosing))
	}
	s.all.close(agentsapi.ErrClosing)
	return errors.Join(errs...)
}

// starts counts a turn that is about to begin, false when none may.
func (s *Service) starts() bool {
	s.starting.Lock()
	defer s.starting.Unlock()
	if s.ctx.Err() != nil {
		return false
	}
	s.turns.Add(1)
	return true
}

// now is the time as it is stored and sent.
func (s *Service) now() time.Time { return s.deps.Now().UTC().Truncate(time.Millisecond) }

// OpenWorkspace implements agentsapi.Workspaces.
func (s *Service) OpenWorkspace(ctx context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error) {
	if !filepath.IsAbs(req.Root) {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the workspace %q is no absolute path", req.Root)
	}
	root, err := filepath.EvalSymlinks(req.Root)
	if err != nil {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeNotFound, "open the workspace: %v", err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the workspace %s is no directory", root)
	}
	w, err := s.deps.Store.OpenWorkspace(ctx, agentsapi.WorkspaceID(s.deps.NewID()), root, s.now())
	if err != nil {
		return agentsapi.Workspace{}, err
	}
	if len(req.Env) > 0 {
		s.mu.Lock()
		s.environ[w.ID] = req.Env
		s.mu.Unlock()
	}
	return w, nil
}

func (s *Service) environOf(id agentsapi.WorkspaceID) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if env, ok := s.environ[id]; ok {
		return env
	}
	return s.deps.Environ
}

// Workspaces implements agentsapi.Workspaces.
func (s *Service) Workspaces(ctx context.Context, _ agentsapi.None) ([]agentsapi.Workspace, error) {
	return s.deps.Store.Workspaces(ctx)
}

// ServerTools implements agentsapi.Servers.
func (s *Service) ServerTools(ctx context.Context, server string) ([]agentsapi.ServerTool, error) {
	return s.deps.ServerTools(ctx, server)
}

// Allowances implements agentsapi.Workspaces.
func (s *Service) Allowances(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	return s.deps.Store.Allowances(ctx, id)
}

// WithdrawAllowance implements agentsapi.Workspaces.
func (s *Service) WithdrawAllowance(ctx context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error) {
	w, err := s.deps.Store.Workspace(ctx, req.Workspace)
	if err != nil {
		return agentsapi.None{}, err
	}
	if err := s.deps.Store.DropAllowance(ctx, w.ID, req.Allowance); err != nil {
		return agentsapi.None{}, err
	}
	s.deps.Judge.Forget(w.ID)
	s.tellOf(w)
	return agentsapi.None{}, nil
}

// known is ref when a user may choose it, with an effort it takes.
func (s *Service) known(ref agentsapi.ModelRef, effort agentsapi.Effort) error {
	models := s.deps.Models.List()
	i := slices.IndexFunc(models, func(m agentsapi.Model) bool { return m.Ref == ref })
	if i < 0 {
		return agentsapi.Errorf(agentsapi.CodeNoModel, "there is no model %q", ref)
	}
	takes := models[i].Efforts
	if len(takes) == 0 {
		takes = agentsapi.Efforts()
	}
	if effort != agentsapi.EffortDefault && !slices.Contains(takes, effort) {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%s takes no effort %q, only %v", ref, effort, takes)
	}
	return nil
}

func defaultModel(models []agentsapi.Model) (agentsapi.ModelRef, error) {
	i := slices.IndexFunc(models, func(m agentsapi.Model) bool { return m.Default })
	if i < 0 {
		return agentsapi.ModelRef{}, agentsapi.Errorf(agentsapi.CodeNoModel, "no model is set up; add an AI provider in the settings")
	}
	return models[i].Ref, nil
}

// CreateSession implements agentsapi.Sessions.
func (s *Service) CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error) {
	var none agentsapi.Session
	if _, err := s.deps.Store.Workspace(ctx, req.Workspace); err != nil {
		return none, err
	}
	models := s.deps.Models.List()
	if req.Model == (agentsapi.ModelRef{}) {
		ref, err := defaultModel(models)
		if err != nil {
			return none, err
		}
		req.Model = ref
	}
	if err := s.known(req.Model, req.Effort); err != nil {
		return none, err
	}
	if req.Small == (agentsapi.ModelRef{}) {
		req.Small = req.Model
		if i := slices.IndexFunc(models, func(m agentsapi.Model) bool { return m.Small }); i >= 0 {
			req.Small = models[i].Ref
		}
	}
	if err := s.known(req.Small, agentsapi.EffortDefault); err != nil {
		return none, err
	}
	defaults := s.deps.Defaults()
	req.Approvals = cmp.Or(req.Approvals, defaults.Approvals)
	if !req.Approvals.Known() {
		return none, agentsapi.Errorf(agentsapi.CodeInvalid, "unknown approvals %q", req.Approvals)
	}
	if req.Effort == agentsapi.EffortDefault && s.known(req.Model, defaults.Effort) == nil {
		req.Effort = defaults.Effort
	}
	now := s.now()
	session := agentsapi.Session{
		ID: agentsapi.SessionID(s.deps.NewID()), Workspace: req.Workspace, Title: strings.TrimSpace(req.Title), Model: req.Model, Small: req.Small,
		Effort: req.Effort, Approvals: req.Approvals, Created: now, Updated: now,
	}
	session.Named = session.Title != ""
	if req.Blank != "" && !req.Unattended {
		if renewed, ok, err := s.renew(ctx, req.Blank, session); ok || err != nil {
			return renewed, err
		}
	}
	if err := s.deps.Store.AddSession(ctx, store.Session{Session: session, Unattended: req.Unattended}); err != nil {
		return none, err
	}
	s.all.publish(session.ID, now, agentsapi.SessionChanged{Session: session})
	return session, nil
}

// renew has the session id begin anew as next, and reports false for one that
// is not blank any more, or not of the user in the same workspace.
func (s *Service) renew(ctx context.Context, id agentsapi.SessionID, next agentsapi.Session) (agentsapi.Session, bool, error) {
	l, err := s.load(ctx, id)
	if errors.Is(err, agentsapi.ErrNotFound) {
		return next, false, nil
	}
	if err != nil {
		return next, false, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.parent != nil || l.unattended || l.workspace.ID != next.Workspace || !l.blank() {
		return next, false, nil
	}
	next.ID, next.Created = l.id, l.view.Session.Created
	return next, true, l.setSession(ctx, next)
}

// Sessions implements agentsapi.Sessions.
func (s *Service) Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	return s.deps.Store.Sessions(ctx, req)
}

// SearchSessions implements agentsapi.Sessions.
func (s *Service) SearchSessions(ctx context.Context, req agentsapi.SearchSessions) (agentsapi.FoundSessions, error) {
	return s.deps.Store.SearchSessions(ctx, req)
}

// FindSession implements agentsapi.Sessions.
func (s *Service) FindSession(ctx context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	return s.deps.Store.FindSession(ctx, req.Prefix)
}

// ChangeSession implements agentsapi.Sessions.
func (s *Service) ChangeSession(ctx context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.Session{}, err
	}
	if req.Title != nil && strings.TrimSpace(*req.Title) == "" {
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeInvalid, "a title cannot be empty")
	}
	if req.Approvals != nil && !req.Approvals.Known() {
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeInvalid, "unknown approvals %q", *req.Approvals)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.view.Session
	set(&next.Model, req.Model)
	set(&next.Small, req.Small)
	set(&next.Approvals, req.Approvals)
	if req.Place != nil {
		if err := l.placed(); err != nil {
			return agentsapi.Session{}, err
		}
		next.Place = *req.Place
	}
	switch {
	case req.Effort != nil:
		next.Effort = *req.Effort
	case req.Model != nil:
		next.Effort = agentsapi.EffortDefault
	}
	if err := errors.Join(s.known(next.Model, next.Effort), s.known(next.Small, agentsapi.EffortDefault)); err != nil {
		return agentsapi.Session{}, err
	}
	if req.Title != nil {
		next.Title, next.Named = strings.TrimSpace(*req.Title), true
	}
	return next, l.setSession(ctx, next)
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

// Snapshot implements agentsapi.Sessions.
func (s *Service) Snapshot(ctx context.Context, id agentsapi.SessionID) (agentsapi.View, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return agentsapi.View{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.trim(store.PageMessages)
	return l.view.Clone(), nil
}

// Messages implements agentsapi.Sessions.
func (s *Service) Messages(ctx context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error) {
	if _, err := s.deps.Store.Session(ctx, req.Session); err != nil {
		return nil, err
	}
	page, _, err := s.deps.Store.Messages(ctx, req)
	return told(page), err
}

// File implements agentsapi.Sessions.
func (s *Service) File(ctx context.Context, req agentsapi.FileRef) (agentsapi.File, error) {
	return s.deps.Store.File(ctx, req)
}

func told(messages []store.Message) []agentsapi.Message {
	out := make([]agentsapi.Message, len(messages))
	for i, m := range messages {
		out[i] = m.Message
	}
	return out
}

// Activity implements agentsapi.Sessions. The cursor is read first: what
// happens meanwhile is told of again, which changes nothing.
func (s *Service) Activity(context.Context, agentsapi.None) (agentsapi.Activity, error) {
	all := agentsapi.Activity{Cursor: s.all.cursor(), Sessions: map[agentsapi.SessionID]agentsapi.Doing{}}
	s.mu.Lock()
	held := slices.Collect(maps.Values(s.sessions))
	s.mu.Unlock()
	for _, l := range held {
		if doing := l.doing(); !doing.Nothing() {
			all.Sessions[l.id] = doing
		}
	}
	for _, id := range s.seen.sessions() {
		doing := all.Sessions[id]
		doing.Attended = true
		all.Sessions[id] = doing
	}
	return all, nil
}

// Models implements agentsapi.Sessions.
func (s *Service) Models(context.Context, agentsapi.None) ([]agentsapi.Model, error) {
	return s.deps.Models.List(), nil
}

func empty(req agentsapi.Prompt) bool {
	return strings.TrimSpace(req.Text) == "" && len(req.Files) == 0
}

func checkPrompt(req agentsapi.Prompt) error {
	if len(req.Files) > agentsapi.MaxFiles {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%d files are attached, more than %d", len(req.Files), agentsapi.MaxFiles)
	}
	for _, f := range req.Files {
		if len(f.Data) > agentsapi.MaxFile {
			return agentsapi.Errorf(agentsapi.CodeInvalid, "%s holds %d bytes, more than %d", f.Name, len(f.Data), agentsapi.MaxFile)
		}
		if !f.IsPicture() && !strings.HasPrefix(f.MIME, "text/") {
			return agentsapi.Errorf(agentsapi.CodeInvalid, "%s is of type %s; only pictures and text can be attached", f.Name, f.MIME)
		}
	}
	return nil
}

// Prompt implements agentsapi.Turns.
func (s *Service) Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	if err := checkPrompt(req); err != nil {
		return agentsapi.Accepted{}, err
	}
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.Accepted{}, err
	}
	if l.parent != nil {
		return l.parent.address(ctx, l, req)
	}
	ctx = context.WithoutCancel(ctx)
	if err := l.settle(ctx); err != nil {
		return agentsapi.Accepted{}, err
	}
	return l.prompt(ctx, req)
}

// projectOf is the workspace id as the library reads it.
func (s *Service) projectOf(ctx context.Context, id agentsapi.WorkspaceID) (library.Project, error) {
	w, err := s.deps.Store.Workspace(ctx, id)
	return library.Project{Root: w.Root, Trusted: w.Trusted}, err
}

// Commands implements agentsapi.Commands.
func (s *Service) Commands(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Command, error) {
	p, err := s.projectOf(ctx, id)
	if err != nil {
		return nil, err
	}
	all, err := s.deps.Library.Commands(p)
	for i := range all {
		all[i].Text = ""
	}
	return all, err
}

// Prompts implements agentsapi.Commands.
func (s *Service) Prompts(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Command, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	tools, err := l.equipped(ctx)
	if err != nil {
		return nil, err
	}
	return tools.Commands(ctx)
}

// ReadCommand implements agentsapi.Commands.
func (s *Service) ReadCommand(ctx context.Context, req agentsapi.ReadCommand) (agentsapi.Command, error) {
	p, err := s.projectOf(ctx, req.Workspace)
	if err != nil {
		return agentsapi.Command{}, err
	}
	return s.deps.Library.Command(p, req.Command)
}

// RunCommand implements agentsapi.Commands.
func (s *Service) RunCommand(ctx context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.Accepted{}, err
	}
	if err := l.ledByUser(); err != nil {
		return agentsapi.Accepted{}, err
	}
	if err := l.settle(context.WithoutCancel(ctx)); err != nil {
		return agentsapi.Accepted{}, err
	}
	said, err := l.say(ctx, req)
	if err != nil {
		return agentsapi.Accepted{}, err
	}
	return s.Prompt(ctx, agentsapi.Prompt{Session: req.Session, Text: said.Text, Files: slices.Concat(req.Files, said.Files), Run: req.Run})
}

// Cancel implements agentsapi.Turns.
func (s *Service) Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if l.parent != nil {
		l.parent.dismiss(l.id)
	}
	below := s.below(l)
	dropped, err := l.cancel(ctx)
	errs := []error{err}
	for _, one := range below {
		_, err := one.cancel(ctx)
		errs = append(errs, err)
	}
	return dropped, errors.Join(errs...)
}

// below are the sessions that are held and that l, or one it started, did.
func (s *Service) below(l *live) []*live {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*live
	for _, other := range s.sessions {
		if slices.Contains(slices.Collect(other.above), l) {
			out = append(out, other)
		}
	}
	return out
}

// ClearQueue implements agentsapi.Turns.
func (s *Service) ClearQueue(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.clearQueue(ctx)
}

// Compact implements agentsapi.Turns. The fold is a turn of its own, whose
// end tells how it went.
func (s *Service) Compact(ctx context.Context, req agentsapi.Compact) (agentsapi.None, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	if err := l.ledByUser(); err != nil {
		return agentsapi.None{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.turn != nil {
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeBusy, "the session is at work; compact it when the turn has ended")
	}
	return agentsapi.None{}, l.begin(agentsapi.RunID(s.deps.NewID()), func(ctx context.Context, t *turn) error { return t.compact(ctx, req.Instructions) })
}

// SetGoal implements agentsapi.Goals.
func (s *Service) SetGoal(ctx context.Context, req agentsapi.SetGoal) (agentsapi.Accepted, error) {
	goal, err := agentsapi.NewGoal(req.Text)
	if err != nil {
		return agentsapi.Accepted{}, err
	}
	if err := s.aim(ctx, req.Session, goal); err != nil {
		return agentsapi.Accepted{}, err
	}
	return s.Prompt(ctx, agentsapi.Prompt{Session: req.Session, Text: goal.Text})
}

// ClearGoal implements agentsapi.Goals.
func (s *Service) ClearGoal(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	return agentsapi.None{}, s.aim(ctx, id, nil)
}

func (s *Service) aim(ctx context.Context, id agentsapi.SessionID, goal *agentsapi.Goal) error {
	l, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if err := l.ledByUser(); err != nil {
		return err
	}
	return l.change(ctx, func(next *agentsapi.Session) { next.Goal = goal })
}

// StopJob implements agentsapi.Turns.
func (s *Service) StopJob(ctx context.Context, req agentsapi.StopJob) (agentsapi.None, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	l.mu.Lock()
	tools := l.tools
	l.mu.Unlock()
	if tools == nil {
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeNotFound, "%s: %v", req.Job, tool.ErrNoJob)
	}
	if err := tools.StopJob(req.Job); errors.Is(err, tool.ErrNoJob) {
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeNotFound, "%v", err)
	} else if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, nil
}

// AnswerApproval implements agentsapi.Asks.
func (s *Service) AnswerApproval(ctx context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, l.answerApproval(req)
}

// AnswerForm implements agentsapi.Asks.
func (s *Service) AnswerForm(ctx context.Context, req agentsapi.AnswerForm) (agentsapi.None, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, l.answerForm(req)
}

// AnswerSecret implements agentsapi.Asks.
func (s *Service) AnswerSecret(ctx context.Context, req agentsapi.AnswerSecret) (agentsapi.None, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.None{}, err
	}
	return agentsapi.None{}, l.answerSecret(req)
}

// Follow implements agentsapi.Events.
func (s *Service) Follow(ctx context.Context, req agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	if req.Topic == agentsapi.AllSessions {
		return s.all.follow(ctx, req.After, deliver)
	}
	l, err := s.load(ctx, agentsapi.SessionID(req.Topic))
	if err != nil {
		return err
	}
	return l.topic.follow(ctx, req.After, deliver)
}
