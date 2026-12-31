// Package servicetest is a service of the agents that holds its sessions in
// memory, for the tests of its clients.
package servicetest

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Now is a Tuesday.
var Now = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

// events are those of a topic.
type events struct {
	all  []agentsapi.Event
	news chan struct{}
}

var _ agentsapi.Service = (*Service)(nil)

// Service is a service that holds its sessions in memory, and refuses what it is
// told to.
type Service struct {
	Mu       sync.Mutex
	Projects []agentsapi.Workspace
	Views    map[agentsapi.SessionID]*agentsapi.View
	// Earlier are the messages before those of a view.
	Earlier map[agentsapi.SessionID][]agentsapi.Message
	Files   map[agentsapi.FileRef]agentsapi.File
	topics  map[agentsapi.Topic]*events
	Doing   agentsapi.Activity
	Begun   int
	// Refused fails every request.
	Refused error
	Listed  []agentsapi.ListSessions
	// Meant has what is searched for instead of words.
	Meant map[string]string

	// Approvals are those of a session that asks for none.
	Approvals agentsapi.Approvals

	Offers  []agentsapi.Model
	Known   []agentsapi.Command
	Allowed []agentsapi.Allowance
	Brought agentsapi.Brings
	Past    agentsapi.Past
	// Trusts and Rewinds are what was asked for, Dropped the messages of the
	// last rewind, and Folded how often a summary was.
	Trusts  []agentsapi.TrustWorkspace
	Rewinds []agentsapi.Rewind
	Dropped []agentsapi.Message
	Folded  int
	// Forks, Copy and Over are what is told of copies, and TakenBack what
	// was brought over and undone.
	Forks     agentsapi.Branches
	Copy      agentsapi.Copy
	Over      agentsapi.BroughtOver
	TakenBack []agentsapi.TakeBack
	// Said, Ran, Decided and Replied are what the client sent.
	Said    []agentsapi.Prompt
	Ran     []agentsapi.RunCommand
	Decided []agentsapi.AnswerApproval
	Replied []agentsapi.AnswerForm
	Typed   []agentsapi.AnswerSecret
	// Inspected is what Inspections tells and was asked for.
	Inspected Inspected
	// Providing is what Providers tells and was asked for.
	Providing Providing
	// Cleared runs before what waited is given back, nil for nothing.
	Cleared func()
}

// FirstOrder is that of the first prompt the client sends.
const FirstOrder = 1000

// New is a service without projects.
func New() *Service {
	return &Service{Approvals: agentsapi.ApproveByRules, Files: map[agentsapi.FileRef]agentsapi.File{}, Earlier: map[agentsapi.SessionID][]agentsapi.Message{}, Views: map[agentsapi.SessionID]*agentsapi.View{}, topics: map[agentsapi.Topic]*events{}}
}

const life = "l"

func (s *Service) topic(t agentsapi.Topic) *events {
	if s.topics[t] == nil {
		s.topics[t] = &events{news: make(chan struct{})}
	}
	return s.topics[t]
}

// Refuse fails every request with err, nil for none, and ends those that go on.
func (s *Service) Refuse(err error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Refused = err
	for _, of := range s.topics {
		close(of.news)
		of.news = make(chan struct{})
	}
}

// Happens has something happen in a session, new with a SessionChanged.
func (s *Service) Happens(id agentsapi.SessionID, whats ...agentsapi.What) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, what := range whats {
		if added, ok := what.(agentsapi.MessageAdded); ok {
			for i, p := range added.Message.Parts {
				if f, ok := p.(agentsapi.File); ok {
					s.Files[agentsapi.FileRef{Session: id, Message: added.Message.ID, Part: i}] = f
				}
			}
			added.Message.Parts = added.Message.Parts.Light()
			what = added
		}
		if s.Views[id] == nil {
			s.Views[id] = &agentsapi.View{Cursor: agentsapi.Cursor{Life: life}}
		}
		if err := s.Views[id].Apply(s.publish(agentsapi.TopicOf(id), id, what)); err != nil {
			panic(err)
		}
		if agentsapi.ForAllSessions(what) {
			s.Doing.Apply(s.publish(agentsapi.AllSessions, id, what))
		}
	}
}

func (s *Service) publish(t agentsapi.Topic, id agentsapi.SessionID, what agentsapi.What) agentsapi.Event {
	of := s.topic(t)
	e := agentsapi.Event{Cursor: agentsapi.Cursor{Life: life, Seq: uint64(len(of.all) + 1)}, Session: id, Time: Now, What: what}
	of.all = append(of.all, e)
	close(of.news)
	of.news = make(chan struct{})
	return e
}

func (s *Service) Follow(ctx context.Context, f agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	at := f.After.Seq
	for {
		s.Mu.Lock()
		of, refused := s.topic(f.Topic), s.Refused
		news, next := of.news, slices.Clone(of.all[at:])
		s.Mu.Unlock()
		if refused != nil {
			return refused
		}
		for _, e := range next {
			if err := deliver(e); err != nil {
				return err
			}
			at = e.Cursor.Seq
		}
		if len(next) > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-news:
		}
	}
}

func (s *Service) Activity(context.Context, agentsapi.None) (agentsapi.Activity, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	cursor := agentsapi.Cursor{Life: life, Seq: s.Doing.Cursor.Seq}
	return agentsapi.Activity{Cursor: cursor, Sessions: maps.Clone(s.Doing.Sessions)}, s.Refused
}

func (s *Service) Snapshot(_ context.Context, id agentsapi.SessionID) (agentsapi.View, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	v := s.Views[id]
	if v == nil || v.Deleted {
		return agentsapi.View{}, cmp.Or[error](s.Refused, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no session %q", id))
	}
	view := v.Clone()
	view.Earlier = len(s.Earlier[id]) > 0
	return view, s.Refused
}

func (s *Service) File(_ context.Context, at agentsapi.FileRef) (agentsapi.File, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	f, ok := s.Files[at]
	if !ok {
		return f, cmp.Or[error](s.Refused, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no file %+v", at))
	}
	return f, s.Refused
}

func (s *Service) Messages(_ context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	all := s.Earlier[req.Session]
	if v := s.Views[req.Session]; v != nil {
		all = slices.Concat(all, v.Clone().Messages)
	}
	before := slices.IndexFunc(all, func(m agentsapi.Message) bool { return m.ID >= req.Before })
	if before < 0 || req.Before == 0 {
		before = len(all)
	}
	return slices.Clone(all[max(0, before-req.Limit):before]), s.Refused
}

func (s *Service) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Projects), s.Refused
}

func (s *Service) OpenWorkspace(_ context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if strings.HasSuffix(req.Root, ".txt") {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeInvalid, "%s is no directory", req.Root)
	}
	return s.opened(req.Root), s.Refused
}

// opened is the workspace at root, whose id is the name of its folder.
func (s *Service) opened(root string) agentsapi.Workspace {
	i := slices.IndexFunc(s.Projects, func(w agentsapi.Workspace) bool { return w.Root == root })
	if i < 0 {
		w := agentsapi.Workspace{ID: agentsapi.WorkspaceID(root), Root: root, Opened: Now}
		s.Projects = slices.Insert(s.Projects, 0, w)
		return w
	}
	return s.Projects[i]
}

func (s *Service) CreateSession(_ context.Context, req agentsapi.NewSession) (agentsapi.Session, error) {
	s.Mu.Lock()
	refused := s.Refused
	id := req.Blank
	if id == "" {
		s.Begun++
		id = agentsapi.SessionID(fmt.Sprint("new", s.Begun))
	}
	s.Mu.Unlock()
	if refused != nil {
		return agentsapi.Session{}, refused
	}
	created := agentsapi.Session{ID: id, Workspace: req.Workspace, Approvals: cmp.Or(req.Approvals, s.Approvals), Created: Now, Updated: Now}
	s.Happens(id, agentsapi.SessionChanged{Session: created})
	return created, nil
}

func (s *Service) SearchSessions(_ context.Context, req agentsapi.SearchSessions) (agentsapi.FoundSessions, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	out := agentsapi.FoundSessions{Instead: s.Meant[req.Words]}
	for _, v := range s.Views {
		if !v.Deleted && v.Session.Parent == "" && strings.Contains(strings.ToLower(v.Session.Title), strings.ToLower(cmp.Or(out.Instead, req.Words))) {
			out.Sessions = append(out.Sessions, v.Session)
		}
	}
	slices.SortFunc(out.Sessions, func(a, b agentsapi.Session) int { return strings.Compare(string(a.ID), string(b.ID)) })
	out.Sessions = out.Sessions[:min(len(out.Sessions), req.Limit)]
	return out, s.Refused
}

func (s *Service) Sessions(_ context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Listed = append(s.Listed, req)
	var out []agentsapi.Session
	for _, v := range s.Views {
		one := v.Session
		if !v.Deleted && one.Parent == "" && (req.Workspace == "" || one.Workspace == req.Workspace) {
			out = append(out, one)
		}
	}
	slices.SortFunc(out, func(a, b agentsapi.Session) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return out[:min(len(out), req.Limit)], s.Refused
}

func (s *Service) FindSession(_ context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for id, v := range s.Views {
		if strings.HasPrefix(string(id), req.Prefix) {
			return v.Session, nil
		}
	}
	return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no session %q", req.Prefix)
}

func (s *Service) ChangeSession(_ context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error) {
	s.Mu.Lock()
	refused := s.Refused
	s.Mu.Unlock()
	if refused != nil {
		return agentsapi.Session{}, refused
	}
	var changed agentsapi.Session
	s.Change(req.Session, func(one *agentsapi.Session) {
		if req.Title != nil {
			one.Title = *req.Title
		}
		if req.Model != nil {
			one.Model = *req.Model
		}
		if req.Effort != nil {
			one.Effort = *req.Effort
		}
		if req.Approvals != nil {
			one.Approvals = *req.Approvals
		}
		if req.Place != nil {
			one.Place = *req.Place
		}
		changed = *one
	})
	return changed, nil
}

func (s *Service) DeleteSession(_ context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	s.Happens(id, agentsapi.SessionDeleted{})
	return agentsapi.None{}, nil
}

func (s *Service) RestoreSession(_ context.Context, id agentsapi.SessionID) (agentsapi.Session, error) {
	s.Mu.Lock()
	s.Views[id].Deleted = false
	back := s.Views[id].Session
	s.Mu.Unlock()
	s.Happens(id, agentsapi.SessionChanged{Session: back})
	return back, nil
}

func (s *Service) DeletedSessions(context.Context, agentsapi.None) ([]agentsapi.DeletedSession, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	var out []agentsapi.DeletedSession
	for _, id := range slices.Sorted(maps.Keys(s.Views)) {
		if s.Views[id].Deleted {
			out = append(out, agentsapi.DeletedSession{Session: s.Views[id].Session, Deleted: Now.Add(-time.Hour)})
		}
	}
	return out, s.Refused
}

func (s *Service) Brings(context.Context, agentsapi.WorkspaceID) (agentsapi.Brings, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	out := s.Brought
	out.Things = slices.Clone(out.Things)
	return out, s.Refused
}

func (s *Service) TrustWorkspace(_ context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Trusts = append(s.Trusts, req)
	if req.Trusted && req.Reviewed != s.Brought.Digest {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the project changed")
	}
	s.Brought.Trusted = req.Trusted
	for i := range s.Brought.Things {
		s.Brought.Things[i].Trusted = req.Trusted
	}
	w := agentsapi.Workspace{ID: req.Workspace, Root: string(req.Workspace), Opened: Now, Trusted: req.Trusted}
	if s.Refused == nil {
		s.TellOf(w)
	}
	return w, s.Refused
}

// TellOf tells of a workspace that changed, as the service does. The caller
// holds Mu.
func (s *Service) TellOf(w agentsapi.Workspace) {
	s.Doing.Apply(s.publish(agentsapi.AllSessions, "", agentsapi.WorkspaceChanged{Workspace: w}))
}

func (s *Service) Compact(context.Context, agentsapi.Compact) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Folded++
	return agentsapi.None{}, s.Refused
}

// SetGoal implements agentsapi.Service. The goal is not said as a prompt.
func (s *Service) SetGoal(_ context.Context, req agentsapi.SetGoal) (agentsapi.Accepted, error) {
	goal, err := agentsapi.NewGoal(req.Text)
	if err != nil {
		return agentsapi.Accepted{}, err
	}
	return agentsapi.Accepted{}, s.aim(req.Session, goal)
}

// ClearGoal implements agentsapi.Service.
func (s *Service) ClearGoal(_ context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	return agentsapi.None{}, s.aim(id, nil)
}

func (s *Service) aim(id agentsapi.SessionID, goal *agentsapi.Goal) error {
	s.Mu.Lock()
	refused := s.Refused
	s.Mu.Unlock()
	if refused == nil {
		s.Change(id, func(one *agentsapi.Session) { one.Goal = goal })
	}
	return refused
}

func (s *Service) LookBack(context.Context, agentsapi.LookBack) (agentsapi.Past, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.Past, s.Refused
}

func (s *Service) Rewind(_ context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	s.Mu.Lock()
	s.Rewinds = append(s.Rewinds, req)
	refused, out := s.Refused, agentsapi.Rewound{Undo: 7, Changed: s.Past.Count}
	if all := s.Views[req.Session].Messages; req.Restore.Conversation() {
		at := slices.IndexFunc(all, func(m agentsapi.Message) bool { return m.ID == req.Prompt })
		s.Dropped, out.Text = slices.Clone(all[at:]), all[at].Text()
	}
	s.Mu.Unlock()
	if refused == nil && req.Restore.Conversation() {
		s.Happens(req.Session, agentsapi.MessagesDropped{From: req.Prompt})
	}
	return out, refused
}

func (s *Service) UndoRewind(_ context.Context, req agentsapi.UndoRewind) (agentsapi.Rewound, error) {
	if req.Rewind != 7 {
		return agentsapi.Rewound{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no rewind %d", req.Rewind)
	}
	s.Mu.Lock()
	back := s.Dropped
	s.Mu.Unlock()
	for _, m := range back {
		s.Happens(req.Session, agentsapi.MessageAdded{Message: m})
	}
	return agentsapi.Rewound{Returned: len(back)}, nil
}

func (s *Service) Branches(context.Context, agentsapi.WorkspaceID) (agentsapi.Branches, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.Forks, s.Refused
}

func (s *Service) LookAtCopy(context.Context, agentsapi.SessionID) (agentsapi.Copy, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.Copy, s.Refused
}

func (s *Service) BringOver(_ context.Context, id agentsapi.SessionID) (agentsapi.BroughtOver, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	over := s.Over
	over.Undo = agentsapi.TakeBack{Session: id, After: "after"}
	return over, s.Refused
}

func (s *Service) TakeBack(_ context.Context, req agentsapi.TakeBack) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.TakenBack = append(s.TakenBack, req)
	return agentsapi.None{}, s.Refused
}

func (s *Service) DropCopy(_ context.Context, req agentsapi.DropCopy) (agentsapi.Session, error) {
	s.Mu.Lock()
	refused, stale := s.Refused, req.Digest != s.Copy.Digest
	s.Mu.Unlock()
	if stale {
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the copy changed since")
	}
	if refused == nil {
		s.Change(req.Session, func(one *agentsapi.Session) { one.Worktree, one.Place = nil, agentsapi.Place{} })
	}
	return agentsapi.Session{}, refused
}

func (s *Service) Models(context.Context, agentsapi.None) ([]agentsapi.Model, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Offers), s.Refused
}

func (s *Service) Prompt(_ context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	s.Mu.Lock()
	refused := s.Refused
	if refused != nil {
		s.Mu.Unlock()
		return agentsapi.Accepted{}, refused
	}
	s.Said = append(s.Said, req)
	v := s.Views[req.Session]
	runs, queue, id := v.Turn != nil, slices.Clone(v.Queue), agentsapi.MessageID(FirstOrder+len(s.Said)-1)
	s.Mu.Unlock()
	if runs {
		s.Happens(req.Session, agentsapi.QueueChanged{Queue: append(queue, agentsapi.Queued{Order: int64(id), Text: req.Text})})
		return agentsapi.Accepted{Queued: true}, nil
	}
	s.Happens(req.Session, Prompted(id, agentsapi.Text{Text: req.Text}))
	return agentsapi.Accepted{}, nil
}

func (s *Service) Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	queued, err := s.ClearQueue(ctx, id)
	s.Happens(id, Ends)
	return queued, err
}

func (s *Service) ClearQueue(_ context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	s.Mu.Lock()
	queued := make([]agentsapi.Waiting, len(s.Views[id].Queue))
	for i, q := range s.Views[id].Queue {
		queued[i] = agentsapi.Waiting{Queued: q, Files: s.Said[q.Order-FirstOrder].Files}
	}
	s.Mu.Unlock()
	s.Happens(id, agentsapi.QueueChanged{})
	if s.Cleared != nil {
		s.Cleared()
	}
	return queued, nil
}

// StopJob implements agentsapi.Service. The job ends at once.
func (s *Service) StopJob(_ context.Context, req agentsapi.StopJob) (agentsapi.None, error) {
	s.Mu.Lock()
	refused, v := s.Refused, s.Views[req.Session]
	var job agentsapi.Job
	if refused == nil && v != nil {
		if i := slices.IndexFunc(v.Jobs, func(j agentsapi.Job) bool { return j.ID == req.Job && j.Ended.IsZero() }); i >= 0 {
			job = v.Jobs[i]
		}
	}
	s.Mu.Unlock()
	switch {
	case refused != nil:
		return agentsapi.None{}, refused
	case job.ID == "":
		return agentsapi.None{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no job %q", req.Job)
	}
	job.Ended = Now
	s.Happens(req.Session, agentsapi.JobChanged{Job: job})
	return agentsapi.None{}, nil
}

func (s *Service) Commands(context.Context, agentsapi.WorkspaceID) ([]agentsapi.Command, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Known), s.Refused
}

// ReadCommand implements agentsapi.Service.
func (s *Service) ReadCommand(_ context.Context, req agentsapi.ReadCommand) (agentsapi.Command, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.Refused != nil {
		return agentsapi.Command{}, s.Refused
	}
	i := slices.IndexFunc(s.Known, func(c agentsapi.Command) bool { return c.ID == req.Command })
	if i < 0 {
		return agentsapi.Command{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no command %q", req.Command)
	}
	return s.Known[i], nil
}

func (*Service) Prompts(context.Context, agentsapi.SessionID) ([]agentsapi.Command, error) {
	return nil, nil
}

func (*Service) ServerTools(context.Context, string) ([]agentsapi.ServerTool, error) {
	return nil, nil
}

func (s *Service) RunCommand(_ context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Ran = append(s.Ran, req)
	return agentsapi.Accepted{}, s.Refused
}

func (s *Service) Allowances(context.Context, agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return slices.Clone(s.Allowed), s.Refused
}

func (s *Service) WithdrawAllowance(_ context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.Refused != nil {
		return agentsapi.None{}, s.Refused
	}
	s.Allowed = slices.DeleteFunc(s.Allowed, func(a agentsapi.Allowance) bool { return a.ID == req.Allowance })
	s.TellOf(agentsapi.Workspace{ID: req.Workspace, Root: string(req.Workspace), Opened: Now})
	return agentsapi.None{}, nil
}

func (s *Service) AnswerApproval(_ context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error) {
	s.Mu.Lock()
	refused := s.Refused
	s.Decided = append(s.Decided, req)
	s.Mu.Unlock()
	if refused == nil {
		s.Happens(req.Session, agentsapi.AskClosed{Ask: req.Ask})
	}
	return agentsapi.None{}, refused
}

// Attend implements agentsapi.Service.
func (s *Service) Attend(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	s.attention(id, true)
	defer s.attention(id, false)
	<-ctx.Done()
	return agentsapi.None{}, ctx.Err()
}

func (s *Service) attention(id agentsapi.SessionID, on bool) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Doing.Apply(s.publish(agentsapi.AllSessions, id, agentsapi.AttentionChanged{Attended: on}))
}

func (s *Service) AnswerForm(_ context.Context, req agentsapi.AnswerForm) (agentsapi.None, error) {
	s.Mu.Lock()
	s.Replied = append(s.Replied, req)
	s.Mu.Unlock()
	s.Happens(req.Session, agentsapi.AskClosed{Ask: req.Ask})
	return agentsapi.None{}, nil
}

// AnswerSecret implements agentsapi.Service.
func (s *Service) AnswerSecret(_ context.Context, req agentsapi.AnswerSecret) (agentsapi.None, error) {
	s.Mu.Lock()
	s.Typed = append(s.Typed, req)
	s.Mu.Unlock()
	s.Happens(req.Session, agentsapi.AskClosed{Ask: req.Ask})
	return agentsapi.None{}, nil
}

// Has puts a session there that was worked in some time ago.
func (s *Service) Has(root string, id agentsapi.SessionID, title string, ago time.Duration, whats ...agentsapi.What) {
	s.Mu.Lock()
	in := s.opened(root)
	s.Mu.Unlock()
	at := Now.Add(-ago)
	s.Happens(id, agentsapi.SessionChanged{Session: agentsapi.Session{ID: id, Workspace: in.ID, Title: title, Approvals: agentsapi.ApproveByRules, Context: 1, Created: at, Updated: at}})
	s.Happens(id, whats...)
}

func (s *Service) Change(id agentsapi.SessionID, change func(*agentsapi.Session)) {
	s.Mu.Lock()
	next := s.Views[id].Session
	s.Mu.Unlock()
	change(&next)
	s.Happens(id, agentsapi.SessionChanged{Session: next})
}

// Ends is that the turn is over.
var Ends = agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r"}}

// Prompted is that the user sent a prompt.
func Prompted(id agentsapi.MessageID, parts ...agentsapi.Part) agentsapi.What {
	return added(agentsapi.Message{ID: id, Kind: agentsapi.KindPrompt, Parts: parts, Created: Now})
}

// Answered is that the model answered.
func Answered(id agentsapi.MessageID, parts ...agentsapi.Part) agentsapi.What {
	return added(agentsapi.Message{ID: id, Kind: agentsapi.KindAnswer, Parts: parts})
}

// Finished is an answer that the model is done with, for its calls to be made
// when it has any.
func Finished(id agentsapi.MessageID, parts ...agentsapi.Part) agentsapi.What {
	m := agentsapi.Message{
		ID: id, Kind: agentsapi.KindAnswer, Model: agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}, Parts: parts, Created: Now,
		Finish: &agentsapi.Finish{Reason: agentsapi.StopDone, Took: 4 * time.Second},
	}
	if len(m.Calls()) > 0 {
		m.Finish.Reason = agentsapi.StopTools
	}
	return added(m)
}

// Resulted is that calls of tools have their results.
func Resulted(id agentsapi.MessageID, parts ...agentsapi.Part) agentsapi.What {
	return added(agentsapi.Message{ID: id, Kind: agentsapi.KindResults, Parts: parts})
}

func added(m agentsapi.Message) agentsapi.What { return agentsapi.MessageAdded{Message: m} }
