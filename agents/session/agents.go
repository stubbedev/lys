package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/agents/worktree"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
)

const (
	// maxDepth is how far below a session of the user agents are started: they
	// may start others, which may not.
	maxDepth = 2
	// maxAtOnce is how many agents at each depth below a session of the user
	// work at the same time. The depths are counted apart, so that one that
	// waits for those it started never has their place.
	maxAtOnce = 8
	// maxStarted is how many agents of one session work or wait to.
	maxStarted = 24
	// maxListed is how many agents of a session are listed.
	maxListed = 200
)

// crew is room for the agents that work below a session of the user, by how
// deep they are.
type crew [maxDepth]chan struct{}

func newCrew() *crew {
	var c crew
	for i := range c {
		c[i] = make(chan struct{}, maxAtOnce)
	}
	return &c
}

// helper is an agent that a session started since the service began.
type helper struct {
	tool.Agent
	// run is the turn that it was started or told more for.
	run  agentsapi.RunID
	stop context.CancelCauseFunc
	// ended is closed once it has. One that is told more afterwards is another
	// helper with the same id.
	ended chan struct{}
	// awaited is how many calls wait for it, which tell the model of its end.
	awaited int
	// heeds is the session whose word it was started or told more by.
	heeds *agentsapi.Peer
	// note is what the model is to know of it beside its answer.
	note string
}

// top is the session of the user that l is, or that it was started below.
func (l *live) top() *live {
	for l.parent != nil {
		l = l.parent
	}
	return l
}

func (l *live) depth() int {
	n := 0
	for range l.above {
		n++
	}
	return n
}

// above are the sessions that l is held to beside itself: those above it.
func (l *live) above(yield func(*live) bool) {
	for l = l.parent; l != nil && yield(l); l = l.parent {
	}
}

// root is where the tools of the session work.
func (l *live) root() string {
	if w := l.session().Worktree; w != nil {
		return w.Root
	}
	return l.workspace.Root
}

// place is the workspace with the files that the session works on.
func (l *live) place() agentsapi.Workspace {
	w := l.workspace
	w.Root = l.root()
	return w
}

// ownWorktree is the worktree that was made for l, nil when it works in the
// workspace, or where the session that started it does.
func (l *live) ownWorktree() *agentsapi.Worktree {
	w := l.session().Worktree
	if w == nil || l.parent != nil && l.parent.root() == w.Root {
		return nil
	}
	return w
}

// has reports whether the session has a tool: whatever its own role is, none
// that a session above it has not.
func (l *live) has(name string) bool {
	for ; l != nil; l = l.parent {
		if l.role != nil && !l.role.Has(name) {
			return false
		}
	}
	return true
}

// ledByUser refuses what only a session of the user takes from a client.
func (l *live) ledByUser() error {
	if l.parent == nil {
		return nil
	}
	return agentsapi.Errorf(agentsapi.CodeInvalid, "the session %s belongs to an agent that another session leads; cancel it, or tell that session", l.id)
}

// asker is who asks for l, nil for a session of the user itself.
func (l *live) asker() *agentsapi.Asker {
	if l.parent == nil {
		return nil
	}
	s := l.session()
	return &agentsapi.Asker{Session: s.ID, Title: s.Title, Kind: s.Kind}
}

// scope is the session that an answer for the session is given for when l asks:
// the nearest one with a worktree of its own, as what is fine in a copy may
// not be in the files of the user, else the user's.
func (l *live) scope() *live {
	for l.parent != nil && l.ownWorktree() == nil {
		l = l.parent
	}
	return l
}

// scopes are the sessions whose answers hold for l, the nearest one first.
func (l *live) scopes() []*live {
	at := l.scope()
	out := []*live{at}
	for at.parent != nil {
		at = at.parent.scope()
		out = append(out, at)
	}
	return out
}

// allowedBy are the scopes for whose allowances the judge looks: of the user's
// session that is their project, after the copy of it. What the user allowed l is not allowed another
// session whose word it goes by: that has a scope of its own.
func (l *live) allowedBy() []approval.Scope {
	scopes := l.scopes()
	if peer := l.heeding(); peer != nil {
		return []approval.Scope{approval.OfPeer(scopes[0].id, peer.Session)}
	}
	var out []approval.Scope
	for _, at := range scopes {
		if at.ownWorktree() != nil {
			out = append(out, approval.OfSession(at.id))
		}
		if at.parent == nil {
			out = append(out, approval.OfProject(l.workspace.ID))
		}
	}
	return out
}

// covers is for whom something is allowed from then on when l asks, and tells
// the user so.
func (l *live) covers() (agentsapi.Extent, string) {
	at := l.scope()
	if peer := l.heeding(); peer != nil {
		return agentsapi.ExtentPeer, locale.Text("agents-covers-peer", i18n.Str("title", peer.Title))
	}
	own := at.ownWorktree()
	switch {
	case own != nil && at.parent == nil:
		return agentsapi.ExtentCopy, locale.Text("agents-covers-copy", i18n.Str("path", own.Path))
	case own != nil:
		return agentsapi.ExtentAgent, locale.Text("agents-covers-worktree", i18n.Str("agent", at.session().Title), i18n.Str("path", own.Path))
	}
	return agentsapi.ExtentProject, locale.Text("agents-covers-project", i18n.Str("path", l.workspace.Root))
}

// approvals is when l asks. A session that another started is as careful as
// that one, and by the word of a peer each is as careful as the peer.
func (l *live) approvals() agentsapi.Approvals {
	careful := agentsapi.ApproveAll
	if peer := l.heeding(); peer != nil {
		careful = peer.Approvals
	}
	for ; l != nil; l = l.parent {
		careful = careful.Careful(l.session().Approvals)
	}
	return careful
}

func (l *live) approvesAll() bool { return l.approvals() == agentsapi.ApproveAll }

// standing is what l may do unasked as long as its approvals stay.
func (l *live) standing() []approval.Standing {
	if l.approvals() != agentsapi.ApproveEdits {
		return nil
	}
	return []approval.Standing{{Rule: files.RuleWrite, Folders: []string{l.root()}}}
}

// charge adds what a request of l took to the sessions above it.
func (l *live) charge(spent agentsapi.Spending) {
	for up := range l.above {
		if err := up.change(context.WithoutCancel(l.s.ctx), func(s *agentsapi.Session) {
			s.Spending = s.Plus(spent)
		}); err != nil {
			l.s.deps.Logf("agents: count what the session %s took: %v", l.id, err)
		}
	}
}

// team implements tool.Agents for a session.
type team struct{ l *live }

var _ tool.Agents = team{}

// Start implements tool.Agents.
func (m team) Start(ctx context.Context, start tool.StartAgent) (tool.Agent, error) {
	l := m.l
	role, err := l.roleOf(start.Kind)
	if err != nil {
		return tool.Agent{}, err
	}
	now, parent := l.s.now(), l.session()
	next := agentsapi.Session{
		ID: agentsapi.SessionID(l.s.deps.NewID()), Workspace: parent.Workspace, Parent: l.id, Title: start.Title, Named: true, Kind: start.Kind.Name,
		Small: parent.Small, Approvals: parent.Approvals, Worktree: parent.Worktree, Created: now, Updated: now,
	}
	var note string
	next.Model, next.Effort, note = l.s.chosen(parent, start.Kind)
	if start.Worktree {
		made, err := l.git().Make(ctx, l.root(), worktreePrefix+string(next.ID))
		if err != nil {
			return tool.Agent{}, err
		}
		next.Worktree = &made
	}
	h, err := l.employ(ctx, store.Session{Session: next, Unattended: l.unattended, Role: &role}, launching{prompt: agentsapi.Prompt{Text: start.Prompt}, note: note, awaited: start.Awaited})
	if err != nil {
		if start.Worktree {
			_, removing := l.git().Finish(context.WithoutCancel(ctx), *next.Worktree)
			err = errors.Join(err, removing)
		}
		return tool.Agent{}, err
	}
	return l.told(h), nil
}

// worktreePrefix begins the names of the worktrees that are made here.
const worktreePrefix = "agent-"

// employ stores a new session and has it begin; there is none when it cannot.
func (l *live) employ(ctx context.Context, session store.Session, with launching) (*helper, error) {
	if err := l.s.deps.Store.AddSession(context.WithoutCancel(ctx), session); err != nil {
		return nil, err
	}
	l.s.all.publish(session.ID, session.Created, agentsapi.SessionChanged{Session: session.Session})
	child, err := l.s.load(context.WithoutCancel(ctx), session.ID)
	if err == nil {
		var h *helper
		if h, err = l.launch(ctx, child, with); err == nil {
			return h, nil
		}
	}
	ctx = context.WithoutCancel(ctx)
	ids := []agentsapi.SessionID{session.ID}
	deleting := l.s.leave(ctx, ids, func() error { return l.s.purge(ctx, ids) })
	return nil, errors.Join(err, deleting)
}

func (l *live) git() worktree.Git {
	return worktree.New(l.s.environOf(l.workspace.ID), l.scratch())
}

// roleOf is what an agent of a kind is told, and has at most.
func (l *live) roleOf(kind library.Agent) (library.Role, error) {
	role := kind.Role
	if len(kind.Skills) > 0 {
		all, err := l.s.deps.Library.Skills(l.project())
		if err != nil {
			return role, err
		}
		for _, name := range kind.Skills {
			i := slices.IndexFunc(all, func(s library.Skill) bool { return s.Name == name && s.Problem == "" })
			if i < 0 {
				return role, fmt.Errorf("the kind %s needs the skill %q, which there is not", kind.Name, name)
			}
			role.Prompt += fmt.Sprintf("\n\nThe skill %s, whose files are in %s:\n\n%s", name, all[i].Dir, all[i].Text)
		}
	}
	return role, nil
}

// chosen is the model of an agent of a kind that parent starts, with its
// effort. When the kind is for one that is not set up here, it is that of
// parent, and the note says so.
func (s *Service) chosen(parent agentsapi.Session, kind library.Agent) (ref agentsapi.ModelRef, effort agentsapi.Effort, note string) {
	ref, effort = parent.Model, kind.Effort
	switch kind.Model {
	case library.ModelLarge:
		effort = cmp.Or(effort, parent.Effort)
	case library.ModelSmall:
		ref = parent.Small
		if small := s.deps.Defaults().Small; effort == agentsapi.EffortDefault && s.known(ref, small) == nil {
			effort = small
		}
	default:
		provider, name, _ := config.SplitAIModelRef(string(kind.Model))
		ref = agentsapi.ModelRef{Provider: provider, Model: name}
	}
	if err := s.known(ref, effort); err != nil {
		return parent.Model, parent.Effort, fmt.Sprintf("The kind %s could not have the model it is for, so it had that of this session, %s: %v.", kind.Name, parent.Model, err)
	}
	return ref, effort, ""
}

// launching is what an agent is started with.
type launching struct {
	prompt agentsapi.Prompt
	note   string
	// awaited is one that a call waits for from the beginning.
	awaited bool
}

// launch has child begin once there is room for it.
func (l *live) launch(ctx context.Context, child *live, with launching) (*helper, error) {
	session := child.session()
	leading, stop := context.WithCancelCause(l.s.ctx)
	prompt := with.prompt
	prompt.Session, prompt.Run = child.id, cmp.Or(prompt.Run, agentsapi.RunID(l.s.deps.NewID()))
	h := &helper{
		ID: child.id, Kind: session.Kind, Title: session.Title, State: tool.AgentQueued,
		run: prompt.Run, stop: stop, ended: make(chan struct{}), note: with.note,
	}
	if with.awaited {
		h.awaited = 1
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	h.heeds = l.heeds
	works := len(l.working())
	err := context.Cause(ctx)
	switch before := l.helpers[child.id]; {
	case err != nil:
	case l.retired:
		err = agentsapi.ErrNotFound
	case before != nil && before.State.Works():
		err = agentsapi.Errorf(agentsapi.CodeBusy, "the agent %s works already", child.id)
	case works >= maxStarted:
		err = agentsapi.Errorf(agentsapi.CodeBusy, "%d agents work or wait to already; wait for one of them", works)
	case !l.s.starts():
		err = agentsapi.ErrClosing
	}
	if err != nil {
		stop(err)
		return nil, err
	}
	l.helpers[child.id] = h
	go func() {
		defer l.s.turns.Done()
		defer stop(nil)
		l.lead(leading, child, h, prompt)
	}()
	return h, nil
}

func (l *live) told(h *helper) tool.Agent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return h.Agent
}

// lead has child say what comes of prompt, and l hear of it.
func (l *live) lead(ctx context.Context, child *live, h *helper, prompt agentsapi.Prompt) {
	outcome, err := l.work(ctx, child, h, prompt)
	ended := tool.Agent{ID: h.ID, Kind: h.Kind, Title: h.Title, State: tool.AgentCompleted, Text: outcome.Text}
	if err == nil && outcome.Error != nil {
		err = outcome.Error
	}
	switch {
	case errors.Is(err, agentsapi.ErrClosing):
		ended.State = tool.AgentInterrupted
	case errors.Is(err, errCancelled) || outcome.Cancelled:
		ended.State = tool.AgentCancelled
	case err != nil:
		ended.State, ended.Why = tool.AgentFailed, upper(err.Error())
	}
	child.disband()
	if err := child.rest(); err != nil {
		l.s.deps.Logf("agents: end what the session %s left running: %v", child.id, err)
	}
	ended.Notes = append(ended.Notes, h.note, child.tidied())
	l.mu.Lock()
	defer l.mu.Unlock()
	h.Agent = ended
	close(h.ended)
	if h.awaited == 0 && !l.retired && (ctx.Err() == nil || errors.Is(context.Cause(ctx), errDismissed)) {
		l.notes = append(l.notes, ended.Report())
	}
}

// work runs the turn of child that answers prompt, once there is room, with
// those that begin when it ends.
func (l *live) work(ctx context.Context, child *live, h *helper, prompt agentsapi.Prompt) (agentsapi.Outcome, error) {
	room := l.top().crew[l.depth()]
	select {
	case room <- struct{}{}:
	case <-ctx.Done():
		return agentsapi.Outcome{}, context.Cause(ctx)
	}
	defer func() { <-room }()
	if ctx.Err() != nil {
		return agentsapi.Outcome{}, context.Cause(ctx)
	}
	accepted, err := child.follows(context.WithoutCancel(ctx), prompt, h.heeds)
	if err != nil {
		return agentsapi.Outcome{}, err
	}
	l.mu.Lock()
	h.State = tool.AgentRunning
	l.mu.Unlock()
	run, stop := accepted.Run, ctx.Done()
	for {
		child.mu.Lock()
		running := child.turn
		if running != nil {
			run = running.run
		}
		child.led = running != nil
		outcome, _ := child.view.Outcome(run)
		child.mu.Unlock()
		if running == nil {
			return outcome, nil
		}
		select {
		case <-running.ended:
		case <-stop:
			stop = nil
			if _, err := child.cancel(context.WithoutCancel(ctx)); err != nil {
				l.s.deps.Logf("agents: cancel the session %s: %v", child.id, err)
			}
		}
	}
}

// follows begins the turn of an agent that answers prompt, by the word of
// heeds. From then on others may join it.
func (l *live) follows(ctx context.Context, prompt agentsapi.Prompt, heeds *agentsapi.Peer) (agentsapi.Accepted, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.heeds = heeds
	accepted, err := l.take(ctx, prompt)
	l.led = err == nil
	return accepted, err
}

// join has an agent that works hear what req says, and reports false for one
// that does not. When the one who leads it goes by the word of heeds, so does
// it from then on.
func (l *live) join(ctx context.Context, req agentsapi.Prompt, heeds *agentsapi.Peer) (agentsapi.Accepted, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if a, ok := l.knows(req.Run); ok && req.Run != "" {
		return a, true, nil
	}
	if !l.led {
		return agentsapi.Accepted{}, false, nil
	}
	if heeds != nil {
		l.heeds = heeds
	}
	a, err := l.take(ctx, req)
	return a, true, err
}

// address has the agent child hear what req says: at its next step while it
// works, and as another task once it has ended.
func (l *live) address(ctx context.Context, child *live, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	if empty(req) {
		return agentsapi.Accepted{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the prompt is empty")
	}
	for {
		var ended <-chan struct{}
		queued := false
		l.mu.Lock()
		heeds := l.heeds
		if h := l.helpers[child.id]; h != nil && h.State.Works() {
			ended, queued = h.ended, h.State == tool.AgentQueued
			if req.Run != "" && h.run == req.Run {
				l.mu.Unlock()
				return agentsapi.Accepted{Run: h.run, Queued: queued}, nil
			}
		}
		l.mu.Unlock()
		if a, joined, err := child.join(context.WithoutCancel(ctx), req, heeds); joined || err != nil {
			return a, err
		}
		switch {
		case queued:
			return agentsapi.Accepted{}, agentsapi.Errorf(agentsapi.CodeBusy, "it has not begun yet")
		case ended == nil:
			if _, err := os.Stat(child.root()); err != nil {
				return agentsapi.Accepted{}, agentsapi.Errorf(agentsapi.CodeNotFound, "its worktree is gone; start another agent: %v", err)
			}
			h, err := l.launch(ctx, child, launching{prompt: req})
			if err != nil {
				return agentsapi.Accepted{}, err
			}
			return agentsapi.Accepted{Run: h.run, Queued: true}, nil
		}
		select {
		case <-ended:
		case <-ctx.Done():
			return agentsapi.Accepted{}, context.Cause(ctx)
		}
	}
}

// errDismissed ends an agent that the user cancelled in its own session, of
// which the one that started it is still to hear.
var errDismissed = fmt.Errorf("in its own session: %w", errCancelled)

// dismiss ends the agent id, though it may not have begun.
func (l *live) dismiss(id agentsapi.SessionID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.helpers[id]; h != nil && h.State.Works() {
		h.stop(errDismissed)
	}
}

// cancel ends the turn and all that the session started, and drops the
// prompts that wait.
func (l *live) cancel(ctx context.Context) ([]agentsapi.Waiting, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.turn != nil {
		l.turn.stop(errCancelled)
	}
	l.cancelAgents()
	return l.clearQueue(ctx)
}

// disband ends all that l started and waits until it has.
func (l *live) disband() {
	l.mu.Lock()
	l.cancelAgents()
	ends := l.working()
	l.mu.Unlock()
	for _, h := range ends {
		<-h.ended
	}
}

// rest ends what the tools of a session that has no turn left running.
func (l *live) rest() error {
	l.mu.Lock()
	var tools *tool.Set
	if l.turn == nil {
		tools, l.tools = l.tools, nil
	}
	l.mu.Unlock()
	if tools == nil {
		return nil
	}
	return tools.Close()
}

// tidied tells of the worktree that was made for l, which goes when nothing
// was done in it; "" for none.
func (l *live) tidied() string {
	own := l.ownWorktree()
	if own == nil || l.s.ctx.Err() != nil {
		return ""
	}
	left, err := l.git().Finish(l.s.ctx, *own)
	if err != nil {
		return upper(err.Error()) + "."
	}
	if left.Removed {
		return "It changed no files, so its worktree is gone."
	}
	lines := []string{whereIs(*own)}
	for _, part := range []struct {
		title string
		lines []string
	}{{"Commits:", left.Commits}, {"Files that differ from what it was given:", left.Files}} {
		if len(part.lines) > 0 {
			lines = append(append(lines, part.title), part.lines...)
		}
	}
	if left.More {
		lines = append(lines, "There are more.")
	}
	if left.Ignored {
		lines = append(lines, "It holds files that git ignores too.")
	}
	return strings.Join(lines, "\n")
}

func whereIs(w agentsapi.Worktree) string {
	return fmt.Sprintf("Its worktree is %s, on the branch %s, which began at %s.", w.Path, w.Branch, w.Base)
}

// working are the agents of l that have not ended. The caller holds l.mu.
func (l *live) working() []*helper {
	return slices.DeleteFunc(slices.Collect(maps.Values(l.helpers)), func(h *helper) bool { return !h.State.Works() })
}

// cancelAgents ends all that l started. The caller holds l.mu.
func (l *live) cancelAgents() {
	for _, h := range l.working() {
		h.stop(errCancelled)
	}
}

// awaitAgents has an agent that was done wait for those it started, as its
// answer is its last. It reports whether there is more for it to hear.
func (t *turn) awaitAgents(ctx context.Context) (bool, error) {
	if t.parent == nil {
		return false, nil
	}
	t.mu.Lock()
	ends := t.working()
	t.mu.Unlock()
	for _, h := range ends {
		select {
		case <-h.ended:
		case <-ctx.Done():
			return false, context.Cause(ctx)
		}
	}
	t.mu.Lock()
	told := len(t.notes) > 0
	t.mu.Unlock()
	return told, t.takeNotes()
}

// List implements tool.Agents.
func (m team) List(ctx context.Context) ([]tool.Agent, error) {
	all, err := m.l.s.deps.Store.Sessions(ctx, agentsapi.ListSessions{Parent: m.l.id, Limit: maxListed})
	if err != nil {
		return nil, err
	}
	out := make([]tool.Agent, len(all))
	for i, s := range all {
		if out[i], err = m.agent(ctx, s.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// agent is the one with an id, as far as it is.
func (m team) agent(ctx context.Context, id agentsapi.SessionID) (tool.Agent, error) {
	m.l.mu.Lock()
	h := m.l.helpers[id]
	m.l.mu.Unlock()
	if h != nil {
		return m.l.told(h), nil
	}
	child, err := m.child(ctx, id)
	if err != nil {
		return tool.Agent{}, err
	}
	return child.stands(), nil
}

// child is the session id, which l started.
func (m team) child(ctx context.Context, id agentsapi.SessionID) (*live, error) {
	child, err := m.l.s.load(ctx, id)
	if errors.Is(err, agentsapi.ErrNotFound) || err == nil && child.parent != m.l {
		return nil, fmt.Errorf("you started no agent %q", id)
	}
	return child, err
}

// stands is an agent of a former service, by its last message.
func (l *live) stands() tool.Agent {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.view.Session
	a := tool.Agent{ID: s.ID, Kind: s.Kind, Title: s.Title, State: tool.AgentInterrupted}
	if l.turn != nil {
		a.State = tool.AgentRunning
	}
	if n := len(l.view.Messages); l.turn == nil && n > 0 {
		last := l.view.Messages[n-1]
		if last.Finish != nil && last.Finish.Reason == agentsapi.StopDone {
			a.State, a.Text = tool.AgentCompleted, last.Text()
		}
	}
	if own := s.Worktree; own != nil {
		if _, err := os.Stat(own.Path); err == nil {
			a.Notes = append(a.Notes, whereIs(*own))
		}
	}
	return a
}

// Wait implements tool.Agents.
func (m team) Wait(ctx context.Context, id agentsapi.SessionID) (tool.Agent, error) {
	m.l.mu.Lock()
	h := m.l.helpers[id]
	if h != nil {
		h.awaited++
	}
	m.l.mu.Unlock()
	if h == nil {
		return m.agent(ctx, id)
	}
	select {
	case <-h.ended:
		return m.l.told(h), nil
	case <-ctx.Done():
		m.l.mu.Lock()
		h.awaited--
		m.l.mu.Unlock()
		return tool.Agent{}, context.Cause(ctx)
	}
}

// Tell implements tool.Agents.
func (m team) Tell(ctx context.Context, id agentsapi.SessionID, text string) (tool.Agent, error) {
	child, err := m.child(ctx, id)
	if err != nil {
		return tool.Agent{}, err
	}
	if _, err := m.l.address(ctx, child, agentsapi.Prompt{Session: id, Text: text}); err != nil {
		return tool.Agent{}, err
	}
	return m.agent(ctx, id)
}

// Cancel implements tool.Agents.
func (m team) Cancel(ctx context.Context, id agentsapi.SessionID) (tool.Agent, error) {
	one, err := m.agent(ctx, id)
	if err != nil {
		return one, err
	}
	if !one.State.Works() {
		return one, fmt.Errorf("the agent %s is %s already", id, one.State)
	}
	m.l.mu.Lock()
	if h := m.l.helpers[id]; h != nil {
		h.stop(errCancelled)
	}
	m.l.mu.Unlock()
	return m.Wait(ctx, id)
}
