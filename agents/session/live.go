package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
)

// errCancelled ends a turn that the user cancelled.
var errCancelled = errors.New("cancelled by the user")

// maxIdle is how many sessions are held at once before those that nothing
// goes on in are let go.
const maxIdle = 32

// idleFor is how long nothing must have asked for a session before it is let
// go, so that none goes between two requests of a client, or during one.
const idleFor = time.Minute

// joins reports a prompt that is folded into the turn that runs.
func joins(w agentsapi.Waiting) bool { return w.Run == "" }

// live is a session that something goes on in or that is followed.
type live struct {
	s         *Service
	id        agentsapi.SessionID
	workspace agentsapi.Workspace
	trusted   atomic.Bool
	// unattended is a session nobody answers in.
	unattended bool
	topic      *topic
	// parent is the session that started this one, nil for one of the user,
	// and role what it is there for. A session has room in crew for those
	// that work below it when it has no parent.
	parent *live
	role   *library.Role
	crew   *crew
	// asked is when a request last loaded it, under the service's mu.
	asked time.Time

	// equipping is held while the tools are made, so that they are made once.
	equipping sync.Mutex
	// settling is held while the copy it is to work in is made.
	settling sync.Mutex

	mu      sync.Mutex
	view    agentsapi.View
	setup   *store.Setup
	tools   *tool.Set
	turn    *turn
	queue   []agentsapi.Waiting
	order   int64
	notes   []string
	waiting map[agentsapi.AskID]waiting
	retired bool
	// helpers are the agents it started since it was loaded.
	helpers map[agentsapi.SessionID]*helper
	// led is, for an agent, that its parent waits for the turns there are, so
	// that another may join them.
	led bool
	// off are the servers that the user switched off for it.
	off []string

	// allowing has room for the one that asks the user about the hooks of
	// the project, here or in a session below, and refused are the digests of
	// those they did not allow, for the one that has allowing of the topmost.
	allowing chan struct{}
	refused  []string
	// consented is what the user let start in a worktree of its own, and by
	// which digest.
	consented map[string]string

	// heeds is the session whose word it goes by, nil when it is the user's:
	// for a session of the user in its latest turn, for an agent since it was
	// last told something. Nothing the user allowed holds for it but what was
	// allowed for that peer.
	heeds *agentsapi.Peer
	// exchange counts what sessions tell each other of the latest turn, and
	// exchanges are those of the messages in the queue, by their order.
	exchange  *exchange
	exchanges map[int64]*exchange

	// servers gathers that a server changed.
	servers gathered

	// ageing is of the turn that runs.
	ageing ageing
}

var _ tool.Host = (*live)(nil)

// load is the session id as it runs, read from the store when nothing went
// on in it.
func (s *Service) load(ctx context.Context, id agentsapi.SessionID) (*live, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return nil, agentsapi.ErrClosing
	}
	return s.held(ctx, id)
}

// held is load for a caller that holds s.mu.
func (s *Service) held(ctx context.Context, id agentsapi.SessionID) (*live, error) {
	if l, ok := s.sessions[id]; ok {
		l.asked = s.deps.Now()
		return l, nil
	}
	stored, err := s.deps.Store.Session(ctx, id)
	if err != nil {
		return nil, err
	}
	var parent *live
	if stored.Parent != "" {
		if parent, err = s.held(ctx, stored.Parent); err != nil {
			return nil, err
		}
	}
	workspace, err := s.deps.Store.Workspace(ctx, stored.Workspace)
	if err != nil {
		return nil, err
	}
	queue, err := s.deps.Store.Prompts(ctx, id)
	if err != nil {
		return nil, err
	}
	page, more, err := s.deps.Store.Messages(ctx, agentsapi.ListMessages{Session: id, Limit: store.PageMessages})
	if err != nil {
		return nil, err
	}
	l := &live{
		s: s, id: id, workspace: workspace, unattended: stored.Unattended, topic: newTopic(s.deps.NewID()), asked: s.deps.Now(),
		setup: stored.Setup, waiting: map[agentsapi.AskID]waiting{}, consented: map[string]string{}, exchanges: map[int64]*exchange{}, queue: queue, allowing: make(chan struct{}, 1),
		parent: parent, role: stored.Role, crew: newCrew(), helpers: map[agentsapi.SessionID]*helper{}, off: stored.Off,
	}
	l.servers = gathered{after: serversAfter, flush: func() { l.tell(agentsapi.ServersChanged{}) }}
	l.trusted.Store(workspace.Trusted)
	l.view = agentsapi.View{Cursor: l.topic.cursor(), Session: stored.Session, Messages: told(page), Earlier: more, Queue: l.waits()}
	if len(queue) > 0 {
		l.order = queue[len(queue)-1].Order
	}
	s.letGo()
	s.sessions[id] = l
	return l, nil
}

// letGo closes sessions that nothing goes on in while there are many, those
// first that nothing asked for the longest.
func (s *Service) letGo() {
	if len(s.sessions) < maxIdle {
		return
	}
	held := slices.SortedFunc(maps.Values(s.sessions), func(a, b *live) int {
		return cmp.Or(a.asked.Compare(b.asked), cmp.Compare(a.id, b.id))
	})
	for _, l := range held {
		if len(s.sessions) < maxIdle || s.deps.Now().Sub(l.asked) < idleFor {
			return
		}
		if l.idle() && !s.hasBelow(l) {
			delete(s.sessions, l.id)
			if err := l.close(agentsapi.ErrSnapshotNeeded); err != nil {
				s.deps.Logf("agents: close the session %s: %v", l.id, err)
			}
		}
	}
}

// hasBelow reports that a session is held which l started. The caller holds
// s.mu.
func (s *Service) hasBelow(l *live) bool {
	for _, other := range s.sessions {
		if other.parent == l {
			return true
		}
	}
	return false
}

func (l *live) idle() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	working := slices.ContainsFunc(l.view.Jobs, func(j agentsapi.Job) bool { return j.Ended.IsZero() })
	return l.turn == nil && len(l.notes) == 0 && !working && len(l.working()) == 0 && !l.topic.followed()
}

// close ends what the session's tools left running and its followers, with
// why.
func (l *live) close(why error) error {
	l.topic.close(why)
	l.mu.Lock()
	tools := l.tools
	l.tools = nil
	l.mu.Unlock()
	if tools == nil {
		return nil
	}
	return tools.Close()
}

// retire ends the turn of a session that is to be deleted and the agents it
// started, and takes no other.
func (l *live) retire(ctx context.Context) error {
	l.mu.Lock()
	l.retired = true
	l.queue = nil
	l.tellQueue()
	running := l.turn
	if running != nil {
		running.stop(errCancelled)
	}
	l.cancelAgents()
	var ends []<-chan struct{}
	if running != nil {
		ends = append(ends, running.ended)
	}
	for _, h := range l.working() {
		ends = append(ends, h.ended)
	}
	l.mu.Unlock()
	for _, end := range ends {
		select {
		case <-end:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	return nil
}

// project is the workspace as the library reads it.
func (l *live) project() library.Project {
	return library.Project{Root: l.root(), Trusted: l.trusted.Load()}
}

func (l *live) scratch() string { return l.s.scratchOf(l.id) }

// emit tells the followers what happened, without the data of files. The
// caller holds l.mu and has stored what is to outlast the service.
func (l *live) emit(what agentsapi.What) {
	switch w := what.(type) {
	case agentsapi.MessageAdded:
		w.Message.Parts = w.Message.Parts.Light()
		what = w
	case agentsapi.PartSet:
		w.Part = agentsapi.Light(w.Part)
		what = w
	}
	e := l.topic.publish(l.id, l.s.now(), what)
	if err := l.view.Apply(e); err != nil {
		l.s.deps.Logf("agents: session %s: %v", l.id, err)
	}
	if agentsapi.ForAllSessions(what) {
		l.s.all.publish(l.id, e.Time, what)
	}
}

func (l *live) tell(what agentsapi.What) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emit(what)
}

// trim leaves the view the latest messages. The caller holds l.mu.
func (l *live) trim(most int) {
	if over := len(l.view.Messages) - most; over > 0 && l.turn == nil {
		l.view.Messages, l.view.Earlier = slices.Clone(l.view.Messages[over:]), true
	}
}

// doing is what goes on in it.
func (l *live) doing() agentsapi.Doing {
	l.mu.Lock()
	defer l.mu.Unlock()
	return agentsapi.Doing{Works: l.turn != nil, Asks: slices.Sorted(maps.Keys(l.waiting))}
}

func (l *live) session() agentsapi.Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.view.Session
}

// setSession stores and tells of a session that changed. The caller holds
// l.mu.
func (l *live) setSession(ctx context.Context, next agentsapi.Session) error {
	next.Updated = l.s.now()
	if err := l.s.deps.Store.SetSession(ctx, next); err != nil {
		return err
	}
	l.emit(agentsapi.SessionChanged{Session: next})
	return nil
}

func (l *live) change(ctx context.Context, do func(*agentsapi.Session)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.view.Session
	do(&next)
	return l.setSession(ctx, next)
}

// waits is the queue as a client is shown it.
func (l *live) waits() []agentsapi.Queued {
	shown := make([]agentsapi.Queued, len(l.queue))
	for i, w := range l.queue {
		shown[i] = w.Queued
	}
	return shown
}

func (l *live) tellQueue() { l.emit(agentsapi.QueueChanged{Queue: l.waits()}) }

// clearQueue drops the prompts that wait. The caller holds l.mu.
func (l *live) clearQueue(ctx context.Context) ([]agentsapi.Waiting, error) {
	if len(l.queue) == 0 {
		return nil, nil
	}
	dropped := l.queue
	orders := make([]int64, len(dropped))
	for i, q := range dropped {
		orders[i] = q.Order
	}
	if err := l.s.deps.Store.DropPrompts(ctx, l.id, orders); err != nil {
		return nil, err
	}
	l.queue = nil
	clear(l.exchanges)
	l.tellQueue()
	return dropped, nil
}

// knows reports a run the session has or had, for a prompt that is sent
// again because its answer was lost. The caller holds l.mu.
func (l *live) knows(run agentsapi.RunID) (a agentsapi.Accepted, ok bool) {
	if l.turn != nil && l.turn.run == run {
		return agentsapi.Accepted{Run: run}, true
	}
	if slices.ContainsFunc(l.queue, func(w agentsapi.Waiting) bool { return w.Run == run }) {
		return agentsapi.Accepted{Run: run, Queued: true}, true
	}
	_, ok = l.view.Outcome(run)
	return agentsapi.Accepted{Run: run}, ok
}

// prompt takes a prompt. It is stored before it is accepted. Those that a
// former service left waiting come first, and an empty prompt has them go on.
func (l *live) prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.take(ctx, req)
}

// take is prompt for a caller that holds l.mu.
func (l *live) take(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	if req.Run != "" {
		if a, ok := l.knows(req.Run); ok {
			return a, nil
		}
	}
	left := l.turn == nil && len(l.queue) > 0
	if empty(req) && !left {
		return agentsapi.Accepted{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the prompt is empty")
	}
	if left {
		if err := l.next(); err != nil || empty(req) {
			return agentsapi.Accepted{Run: l.running()}, err
		}
	}
	w := agentsapi.Waiting{Order: l.order + 1, Text: req.Text, Run: req.Run, Files: req.Files}
	return l.accept(ctx, w)
}

// accept stores a prompt and begins its turn, or has it wait. The caller holds
// l.mu.
func (l *live) accept(ctx context.Context, w agentsapi.Waiting) (agentsapi.Accepted, error) {
	if joins(w) && (l.turn == nil || l.turn.stopped()) {
		w.Run = agentsapi.RunID(l.s.deps.NewID())
	}
	if l.turn != nil {
		if err := l.fits(w); err != nil {
			return agentsapi.Accepted{}, err
		}
	}
	if err := l.s.deps.Store.AddPrompt(ctx, l.id, w); err != nil {
		return agentsapi.Accepted{}, err
	}
	l.order++
	if l.turn == nil {
		return agentsapi.Accepted{Run: w.Run}, l.converse(w)
	}
	l.queue = append(l.queue, w)
	l.tellQueue()
	if joins(w) {
		return agentsapi.Accepted{Run: l.turn.run, Queued: true}, nil
	}
	return agentsapi.Accepted{Run: w.Run, Queued: true}, nil
}

// fits refuses a prompt that would have more wait than can be taken back at
// once. The caller holds l.mu.
func (l *live) fits(w agentsapi.Waiting) error {
	total := 0
	for _, one := range append(slices.Clone(l.queue), w) {
		size, err := one.Size()
		if err != nil {
			return err
		}
		total += size
	}
	if total > agentsapi.MaxWaiting {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "the prompts that wait would take %d MiB with this one, more than %d; send it when some of them were answered", (total+1<<20-1)>>20, agentsapi.MaxWaiting>>20)
	}
	return nil
}

// running is the run of the turn there is, "" for none. The caller holds
// l.mu.
func (l *live) running() agentsapi.RunID {
	if l.turn == nil {
		return ""
	}
	return l.turn.run
}

// next begins the turn of the prompt that waits the longest. The caller holds
// l.mu, and no turn runs.
func (l *live) next() error {
	w := l.queue[0]
	if joins(w) {
		w.Run = agentsapi.RunID(l.s.deps.NewID())
	}
	if err := l.converse(w); err != nil {
		return err
	}
	l.queue = l.queue[1:]
	l.tellQueue()
	return nil
}

// joining takes the prompts that are folded into the turn, as one; nil for
// none.
func (t *turn) joining() *agentsapi.Waiting {
	t.mu.Lock()
	defer t.mu.Unlock()
	var one *agentsapi.Waiting
	var rest []agentsapi.Waiting
	for _, w := range t.queue {
		if !joins(w) {
			rest = append(rest, w)
			continue
		}
		t.taken = append(t.taken, w.Order)
		if one == nil {
			one = &w
			continue
		}
		one.Text = strings.TrimSpace(one.Text + "\n\n" + w.Text)
		one.Files = append(one.Files, w.Files...)
	}
	if one != nil {
		t.queue = rest
		t.tellQueue()
	}
	return one
}

// converse begins the turn that answers w. The caller holds l.mu.
func (l *live) converse(w agentsapi.Waiting) error {
	l.begins(w)
	return l.begin(w.Run, func(ctx context.Context, t *turn) error {
		t.taken = []int64{w.Order}
		return t.converse(ctx, w)
	})
}

// begin runs do as a turn of the session. The caller holds l.mu, and no turn
// runs.
func (l *live) begin(run agentsapi.RunID, do func(ctx context.Context, t *turn) error) error {
	if l.retired {
		return l.deleted()
	}
	if !l.s.starts() {
		return agentsapi.ErrClosing
	}
	ctx, stop := context.WithCancelCause(l.s.ctx)
	t := &turn{live: l, run: run, started: l.s.now(), ctx: ctx, stop: stop, ended: make(chan struct{}), outcome: agentsapi.Outcome{Run: run}}
	l.turn = t
	l.emit(agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: run, Started: t.started, Phase: agentsapi.PhaseAnswering}})
	go func() {
		defer l.s.turns.Done()
		t.perform(do)
	}()
	return nil
}

func (l *live) deleted() error {
	return agentsapi.Errorf(agentsapi.CodeNotFound, "the session %q was deleted", l.id)
}

// ended tells how t ended and begins the next turn that waits. What was typed
// for a turn that the end of the service cut off waits for the next one.
func (l *live) ended(t *turn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	closing := l.s.ctx.Err() != nil
	if len(t.taken) > 0 && !closing {
		if err := l.s.deps.Store.DropPrompts(l.s.ctx, l.id, t.taken); err != nil {
			l.s.deps.Logf("agents: session %s: %v", l.id, err)
		}
	}
	l.turn = nil
	if !closing {
		l.conclude(t.outcome)
	}
	l.emit(agentsapi.TurnEnded{Outcome: t.outcome})
	l.trim(2 * store.PageMessages)
	t.stop(nil)
	close(t.ended)
	if len(l.queue) == 0 || closing || l.retired {
		return
	}
	if err := l.next(); err != nil {
		l.s.deps.Logf("agents: session %s: %v", l.id, err)
	}
}

// conclude keeps with the session why its latest turn failed, nil when it did
// not, and has its goal stop with a turn that was cancelled or failed. The
// caller holds l.mu.
func (l *live) conclude(o agentsapi.Outcome) {
	next := l.view.Session
	stops := next.Goal != nil && next.Goal.State == agentsapi.GoalOpen && (o.Cancelled || o.Error != nil)
	if l.retired || o.Error == next.Failed && !stops {
		return
	}
	next.Failed = o.Error
	switch {
	case stops && o.Cancelled:
		next.Goal = next.Goal.Stands(agentsapi.GoalCancelled, next.Goal.Reason)
	case stops:
		next.Goal = next.Goal.Stands(agentsapi.GoalFailed, o.Error.Message)
	}
	if err := l.setSession(l.s.ctx, next); err != nil {
		l.s.deps.Logf("agents: session %s: %v", l.id, err)
	}
}

// errNobodyAnswers is a question in a session that is unattended.
var errNobodyAnswers = errors.New("nobody is there to answer")

// waiting is a question that waits for the user: an approval, a form or a
// secret.
type waiting struct {
	approval *agentsapi.Approval
	form     *agentsapi.Form
	secret   *agentsapi.Secret
	decided  chan agentsapi.Decision
	replied  chan agentsapi.AnswerForm
	typed    chan agentsapi.SecretAnswer
}

// wait puts a question to the user, in their own session.
func (l *live) wait(what agentsapi.What, id agentsapi.AskID, w waiting) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waiting[id] = w
	l.emit(what)
}

// answered takes the question id from those that wait, so that the first
// answer is the one that counts. The caller holds l.mu.
func (l *live) answered(id agentsapi.AskID) {
	delete(l.waiting, id)
	l.emit(agentsapi.AskClosed{Ask: id})
}

// withdraw closes a question nobody answered.
func (l *live) withdraw(id agentsapi.AskID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.waiting[id]; ok {
		l.answered(id)
	}
}

// approve asks the user about a call, as an approval.Ask does. They are asked
// in the session that is theirs, whoever asks.
func (l *live) approve(ctx context.Context, a agentsapi.Approval) (agentsapi.Decision, error) {
	if l.approvesAll() {
		return agentsapi.AllowOnce, nil
	}
	if l.unattended {
		return agentsapi.Deny, errors.New("nobody is there to approve it")
	}
	a.ID, a.By = agentsapi.AskID(l.s.deps.NewID()), l.asker()
	a.Peer = l.heeding()
	if len(a.Always) > 0 {
		a.Extent, a.Covers = l.covers()
	}
	decided, top := make(chan agentsapi.Decision, 1), l.top()
	top.wait(agentsapi.ApprovalAsked{Approval: a}, a.ID, waiting{approval: &a, decided: decided})
	select {
	case <-ctx.Done():
		top.withdraw(a.ID)
		return agentsapi.Deny, context.Cause(ctx)
	case d := <-decided:
		return d, nil
	}
}

func (l *live) answerApproval(req agentsapi.AnswerApproval) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.waiting[req.Ask]
	switch {
	case !ok:
		return agentsapi.ErrAnswered
	case w.approval == nil:
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%s is not an approval", req.Ask)
	case !w.approval.Takes(req.Decision):
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%q is no answer to this approval", req.Decision)
	}
	l.answered(req.Ask)
	w.decided <- req.Decision
	return nil
}

func (l *live) answerForm(req agentsapi.AnswerForm) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.waiting[req.Ask]
	switch {
	case !ok:
		return agentsapi.ErrAnswered
	case w.form == nil:
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%s is not a form", req.Ask)
	case !req.Dismissed:
		if err := w.form.CheckReplies(req.Replies); err != nil {
			return err
		}
	}
	l.answered(req.Ask)
	w.replied <- req
	return nil
}

// Ask implements tool.Host.
func (l *live) Ask(ctx context.Context, questions []agentsapi.Question) (replies []agentsapi.Reply, answered bool, err error) {
	if l.unattended {
		return nil, false, errNobodyAnswers
	}
	if err := agentsapi.CheckQuestions(questions); err != nil {
		return nil, false, err
	}
	call, _ := ctx.Value(callKey{}).(agentsapi.CallID)
	form := agentsapi.Form{ID: agentsapi.AskID(l.s.deps.NewID()), Call: call, Questions: questions, By: l.asker()}
	replied, top := make(chan agentsapi.AnswerForm, 1), l.top()
	top.wait(agentsapi.FormAsked{Form: form}, form.ID, waiting{form: &form, replied: replied})
	select {
	case <-ctx.Done():
		top.withdraw(form.ID)
		return nil, false, context.Cause(ctx)
	case r := <-replied:
		return r.Replies, !r.Dismissed, nil
	}
}

func (l *live) answerSecret(req agentsapi.AnswerSecret) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.waiting[req.Ask]
	switch {
	case !ok:
		return agentsapi.ErrAnswered
	case w.secret == nil:
		return agentsapi.Errorf(agentsapi.CodeInvalid, "%s does not ask for a password", req.Ask)
	}
	if err := req.Answer.Check(*w.secret); err != nil {
		return err
	}
	l.answered(req.Ask)
	w.typed <- req.Answer
	return nil
}

// AskSecret implements tool.Host.
func (l *live) AskSecret(ctx context.Context, secret agentsapi.Secret) (agentsapi.SecretAnswer, error) {
	if l.unattended {
		return agentsapi.SecretAnswer{}, errNobodyAnswers
	}
	secret.ID, secret.By = agentsapi.AskID(l.s.deps.NewID()), l.asker()
	typed, top := make(chan agentsapi.SecretAnswer, 1), l.top()
	top.wait(agentsapi.SecretAsked{Secret: secret}, secret.ID, waiting{secret: &secret, typed: typed})
	select {
	case <-ctx.Done():
		top.withdraw(secret.ID)
		return agentsapi.SecretAnswer{}, context.Cause(ctx)
	case a := <-typed:
		return a, nil
	}
}

// Seen implements tool.Host.
func (l *live) Seen(ctx context.Context, path string) (string, error) {
	return l.s.deps.Store.Seen(ctx, l.id, path)
}

// SetSeen implements tool.Host.
func (l *live) SetSeen(ctx context.Context, path, version string) error {
	return l.s.deps.Store.SetSeen(context.WithoutCancel(ctx), l.id, path, version)
}

// wrote records what a tool wrote, for the sessions above that work in the
// same place too: they had it written. When that fails, the file is taken for
// somebody else's.
func (l *live) wrote(path, digest string) {
	for root := l.root(); l != nil && l.root() == root; l = l.parent {
		if err := l.s.deps.Store.AddWritten(context.WithoutCancel(l.s.ctx), l.id, path, digest); err != nil {
			l.s.deps.Logf("agents: session %s: %v", l.id, err)
		}
	}
}

// SetTodos implements tool.Host.
func (l *live) SetTodos(ctx context.Context, todos []agentsapi.Todo) error {
	return l.change(context.WithoutCancel(ctx), func(s *agentsapi.Session) { s.Todos = todos })
}

// JobChanged implements tool.Host.
func (l *live) JobChanged(job agentsapi.Job) { l.tell(agentsapi.JobChanged{Job: job}) }

// Note implements tool.Host.
func (l *live) Note(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.notes = append(l.notes, text)
}

// consents implements tool.Consents for the workspace of a session. What the
// user lets start in a worktree of an agent they have not let start in their
// own files: it holds there, for as long as the service runs.
type consents struct{ l *live }

func (c consents) Consented(ctx context.Context, to, digest string) (bool, error) {
	for _, at := range c.l.scopes() {
		if at.lets(to, digest) {
			return true, nil
		}
	}
	return c.l.s.deps.Store.Consented(ctx, c.l.workspace.ID, to, digest)
}

// Consent remembers nothing of a session that allows everything unasked: the
// user has not said so of the others.
func (c consents) Consent(ctx context.Context, to, digest string) error {
	if c.l.approvesAll() {
		return nil
	}
	if at := c.l.scope(); at.ownWorktree() != nil {
		at.mu.Lock()
		defer at.mu.Unlock()
		at.consented[to] = digest
		return nil
	}
	return c.l.s.deps.Store.Consent(context.WithoutCancel(ctx), c.l.workspace.ID, to, digest)
}

// lets reports what the user let start in the worktree of l.
func (l *live) lets(to, digest string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	held, ok := l.consented[to]
	return ok && held == digest
}

// Blind implements tool.Host.
func (l *live) Blind() bool {
	info, ok := l.s.told(l.session().Model)
	return ok && info.Blind
}

// say is what the user says by running a command.
func (l *live) say(ctx context.Context, req agentsapi.RunCommand) (tool.Said, error) {
	if !strings.HasPrefix(string(req.Command), agentsapi.CommandOfServer) {
		text, err := l.s.deps.Library.Say(l.project(), req)
		return tool.Said{Text: text}, err
	}
	tools, err := l.equipped(ctx)
	if err != nil {
		return tool.Said{}, err
	}
	return tools.Say(ctx, req)
}

// equipped are the tools of the session, which it makes when there are none
// yet.
func (l *live) equipped(ctx context.Context) (tool.Set, error) {
	l.equipping.Lock()
	defer l.equipping.Unlock()
	l.mu.Lock()
	tools := l.tools
	l.mu.Unlock()
	if tools == nil {
		place := tool.Place{
			Session: l.id, Root: l.root(), Workspace: l.workspace.Root, Scratch: l.scratch(), Environ: l.s.environOf(l.workspace.ID), Trusted: l.trusted.Load, Off: l.isOff, Consents: consents{l}, Wrote: l.wrote, Host: l,
		}
		if l.depth() < maxDepth {
			place.Agents = team{l}
		}
		if l.parent == nil && !l.unattended {
			place.Peers = peers{l}
		}
		made, err := l.s.deps.Kit(ctx, place)
		if err != nil {
			return tool.Set{}, fmt.Errorf("make the tools of the session: %w", err)
		}
		made.Tools = slices.DeleteFunc(made.Tools, func(t tool.Tool) bool {
			return l.unattended && t.Spec().AsksUser || !l.has(t.Spec().Name)
		})
		tools = &made
		l.mu.Lock()
		l.tools = tools
		l.mu.Unlock()
	}
	return *tools, nil
}

// kit makes the tools and the setup of the session when it has none yet.
func (l *live) kit(ctx context.Context) (tool.Set, store.Setup, error) {
	tools, err := l.equipped(ctx)
	if err != nil {
		return tool.Set{}, store.Setup{}, err
	}
	l.mu.Lock()
	setup := l.setup
	l.mu.Unlock()
	if setup != nil {
		return tools, *setup, nil
	}
	system, err := l.s.deps.Instructions(ctx, Where{l.workspace.Root, l.root()}, l.trusted.Load())
	if err != nil {
		return tool.Set{}, store.Setup{}, err
	}
	if l.role != nil {
		system = append(system, prompt.Agent(l.role.Prompt))
	}
	made := store.Setup{System: system}
	for _, t := range tools.Tools {
		spec := t.Spec()
		if !spec.Deferred {
			made.Tools = append(made.Tools, spec.Tool)
		}
		if spec.Repeatable {
			made.Repeatable = append(made.Repeatable, spec.Name)
		}
	}
	return tools, made, l.setSetup(ctx, &made)
}

func (l *live) setSetup(ctx context.Context, setup *store.Setup) error {
	if err := l.s.deps.Store.SetSetup(ctx, l.id, setup); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.setup = setup
	return nil
}

// since is how long ago at was.
func (l *live) since(at time.Time) time.Duration { return l.s.now().Sub(at) }
