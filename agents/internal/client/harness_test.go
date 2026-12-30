package client

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// now is a Tuesday.
var now = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

// events are those of a topic.
type events struct {
	all  []agentsapi.Event
	news chan struct{}
}

// served is a service that holds its sessions in memory, and refuses what it is
// told to.
type served struct {
	mu         sync.Mutex
	workspaces []agentsapi.Workspace
	views      map[agentsapi.SessionID]*agentsapi.View
	// earlier are the messages before those of a view.
	earlier  map[agentsapi.SessionID][]agentsapi.Message
	files    map[agentsapi.FileRef]agentsapi.File
	topics   map[agentsapi.Topic]*events
	activity agentsapi.Activity
	begun    int
	// refused fails every request.
	refused error
	lists   []agentsapi.ListSessions

	models     []agentsapi.Model
	commands   []agentsapi.Command
	allowances []agentsapi.Allowance
	brings     agentsapi.Brings
	past       agentsapi.Past
	// trusts and rewinds are what was asked for, dropped the messages of the
	// last rewind, and folded how often a summary was.
	trusts  []agentsapi.TrustWorkspace
	rewinds []agentsapi.Rewind
	dropped []agentsapi.Message
	folded  int
	// branches, held and brought are what is told of copies, and takenBack what
	// was brought over and undone.
	branches  agentsapi.Branches
	held      agentsapi.Copy
	brought   agentsapi.BroughtOver
	takenBack []agentsapi.TakeBack
	// said, ran, decided and replied are what the window sent.
	said    []agentsapi.Prompt
	ran     []agentsapi.RunCommand
	decided []agentsapi.AnswerApproval
	replied []agentsapi.AnswerForm
	// cleared runs before what waited is given back, nil for nothing.
	cleared func()
}

// firstOrder is that of the first prompt the window sends.
const firstOrder = 1000

func newServed() *served {
	return &served{files: map[agentsapi.FileRef]agentsapi.File{}, earlier: map[agentsapi.SessionID][]agentsapi.Message{}, views: map[agentsapi.SessionID]*agentsapi.View{}, topics: map[agentsapi.Topic]*events{}}
}

const life = "l"

func (s *served) topic(t agentsapi.Topic) *events {
	if s.topics[t] == nil {
		s.topics[t] = &events{news: make(chan struct{})}
	}
	return s.topics[t]
}

func (s *served) refuse(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused = err
	for _, of := range s.topics {
		close(of.news)
		of.news = make(chan struct{})
	}
}

// happens has something happen in a session, new with a SessionChanged.
func (s *served) happens(id agentsapi.SessionID, whats ...agentsapi.What) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, what := range whats {
		if added, ok := what.(agentsapi.MessageAdded); ok {
			for i, p := range added.Message.Parts {
				if f, ok := p.(agentsapi.File); ok {
					s.files[agentsapi.FileRef{Session: id, Message: added.Message.ID, Part: i}] = f
				}
			}
			added.Message.Parts = added.Message.Parts.Light()
			what = added
		}
		if s.views[id] == nil {
			s.views[id] = &agentsapi.View{Cursor: agentsapi.Cursor{Life: life}}
		}
		if err := s.views[id].Apply(s.publish(agentsapi.TopicOf(id), id, what)); err != nil {
			panic(err)
		}
		if agentsapi.ForAllSessions(what) {
			s.activity.Apply(s.publish(agentsapi.AllSessions, id, what))
		}
	}
}

func (s *served) publish(t agentsapi.Topic, id agentsapi.SessionID, what agentsapi.What) agentsapi.Event {
	of := s.topic(t)
	e := agentsapi.Event{Cursor: agentsapi.Cursor{Life: life, Seq: uint64(len(of.all) + 1)}, Session: id, Time: now, What: what}
	of.all = append(of.all, e)
	close(of.news)
	of.news = make(chan struct{})
	return e
}

func (s *served) Follow(ctx context.Context, f agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	at := f.After.Seq
	for {
		s.mu.Lock()
		of, refused := s.topic(f.Topic), s.refused
		news, next := of.news, slices.Clone(of.all[at:])
		s.mu.Unlock()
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

func (s *served) Activity(context.Context, agentsapi.None) (agentsapi.Activity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cursor := agentsapi.Cursor{Life: life, Seq: s.activity.Cursor.Seq}
	return agentsapi.Activity{Cursor: cursor, Sessions: maps.Clone(s.activity.Sessions)}, s.refused
}

func (s *served) Snapshot(_ context.Context, id agentsapi.SessionID) (agentsapi.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.views[id]
	if v == nil || v.Deleted {
		return agentsapi.View{}, cmp.Or[error](s.refused, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no session %q", id))
	}
	view := v.Clone()
	view.Earlier = len(s.earlier[id]) > 0
	return view, s.refused
}

func (s *served) File(_ context.Context, at agentsapi.FileRef) (agentsapi.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[at]
	if !ok {
		return f, cmp.Or[error](s.refused, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no file %+v", at))
	}
	return f, s.refused
}

func (s *served) Messages(_ context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.earlier[req.Session]
	before := slices.IndexFunc(all, func(m agentsapi.Message) bool { return m.ID >= req.Before })
	if before < 0 {
		before = len(all)
	}
	return slices.Clone(all[max(0, before-req.Limit):before]), s.refused
}

func (s *served) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.workspaces), s.refused
}

func (s *served) OpenWorkspace(_ context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasSuffix(req.Root, ".txt") {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeInvalid, "%s is no directory", req.Root)
	}
	return s.opened(req.Root), s.refused
}

// opened is the workspace at root, whose id is the name of its folder.
func (s *served) opened(root string) agentsapi.Workspace {
	i := slices.IndexFunc(s.workspaces, func(w agentsapi.Workspace) bool { return w.Root == root })
	if i < 0 {
		w := agentsapi.Workspace{ID: agentsapi.WorkspaceID(root), Root: root, Opened: now}
		s.workspaces = slices.Insert(s.workspaces, 0, w)
		return w
	}
	return s.workspaces[i]
}

func (s *served) CreateSession(_ context.Context, req agentsapi.NewSession) (agentsapi.Session, error) {
	s.mu.Lock()
	refused := s.refused
	s.begun++
	id := agentsapi.SessionID(fmt.Sprint("new", s.begun))
	s.mu.Unlock()
	if refused != nil {
		return agentsapi.Session{}, refused
	}
	created := agentsapi.Session{ID: id, Workspace: req.Workspace, Created: now, Updated: now}
	s.happens(id, agentsapi.SessionChanged{Session: created})
	return created, nil
}

func (s *served) Sessions(_ context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists = append(s.lists, req)
	var out []agentsapi.Session
	for _, v := range s.views {
		one := v.Session
		if !v.Deleted && one.Parent == "" && (req.Workspace == "" || one.Workspace == req.Workspace) && strings.Contains(strings.ToLower(one.Title), strings.ToLower(req.Title)) {
			out = append(out, one)
		}
	}
	slices.SortFunc(out, func(a, b agentsapi.Session) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return out[:min(len(out), req.Limit)], s.refused
}

func (s *served) FindSession(_ context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, v := range s.views {
		if strings.HasPrefix(string(id), req.Prefix) {
			return v.Session, nil
		}
	}
	return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no session %q", req.Prefix)
}

func (s *served) ChangeSession(_ context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error) {
	s.mu.Lock()
	refused := s.refused
	s.mu.Unlock()
	if refused != nil {
		return agentsapi.Session{}, refused
	}
	var changed agentsapi.Session
	s.session(req.Session, func(one *agentsapi.Session) {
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

func (s *served) DeleteSession(_ context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	s.happens(id, agentsapi.SessionDeleted{})
	return agentsapi.None{}, nil
}

func (s *served) RestoreSession(_ context.Context, id agentsapi.SessionID) (agentsapi.Session, error) {
	s.mu.Lock()
	s.views[id].Deleted = false
	back := s.views[id].Session
	s.mu.Unlock()
	s.happens(id, agentsapi.SessionChanged{Session: back})
	return back, nil
}

func (s *served) DeletedSessions(context.Context, agentsapi.None) ([]agentsapi.DeletedSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []agentsapi.DeletedSession
	for _, id := range slices.Sorted(maps.Keys(s.views)) {
		if s.views[id].Deleted {
			out = append(out, agentsapi.DeletedSession{Session: s.views[id].Session, Deleted: now.Add(-time.Hour)})
		}
	}
	return out, s.refused
}

func (s *served) Brings(context.Context, agentsapi.WorkspaceID) (agentsapi.Brings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.brings
	out.Things = slices.Clone(out.Things)
	return out, s.refused
}

func (s *served) TrustWorkspace(_ context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trusts = append(s.trusts, req)
	if req.Trusted && req.Reviewed != s.brings.Digest {
		return agentsapi.Workspace{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the project changed")
	}
	s.brings.Trusted = req.Trusted
	for i := range s.brings.Things {
		s.brings.Things[i].Trusted = req.Trusted
	}
	w := agentsapi.Workspace{ID: req.Workspace, Root: string(req.Workspace), Opened: now, Trusted: req.Trusted}
	if s.refused == nil {
		s.tellOf(w)
	}
	return w, s.refused
}

// tellOf tells of a workspace that changed, as the service does. The caller
// holds the lock.
func (s *served) tellOf(w agentsapi.Workspace) {
	s.activity.Apply(s.publish(agentsapi.AllSessions, "", agentsapi.WorkspaceChanged{Workspace: w}))
}

func (s *served) Compact(context.Context, agentsapi.Compact) (agentsapi.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.folded++
	return agentsapi.None{}, s.refused
}

func (s *served) LookBack(context.Context, agentsapi.LookBack) (agentsapi.Past, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.past, s.refused
}

func (s *served) Rewind(_ context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	s.mu.Lock()
	s.rewinds = append(s.rewinds, req)
	refused, out := s.refused, agentsapi.Rewound{Undo: 7, Changed: s.past.Count}
	if all := s.views[req.Session].Messages; req.Restore.Conversation() {
		at := slices.IndexFunc(all, func(m agentsapi.Message) bool { return m.ID == req.Prompt })
		s.dropped, out.Text = slices.Clone(all[at:]), all[at].Text()
	}
	s.mu.Unlock()
	if refused == nil && req.Restore.Conversation() {
		s.happens(req.Session, agentsapi.MessagesDropped{From: req.Prompt})
	}
	return out, refused
}

func (s *served) UndoRewind(_ context.Context, req agentsapi.UndoRewind) (agentsapi.Rewound, error) {
	if req.Rewind != 7 {
		return agentsapi.Rewound{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no rewind %d", req.Rewind)
	}
	s.mu.Lock()
	back := s.dropped
	s.mu.Unlock()
	for _, m := range back {
		s.happens(req.Session, agentsapi.MessageAdded{Message: m})
	}
	return agentsapi.Rewound{Returned: len(back)}, nil
}

func (s *served) Branches(context.Context, agentsapi.WorkspaceID) (agentsapi.Branches, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.branches, s.refused
}

func (s *served) LookAtCopy(context.Context, agentsapi.SessionID) (agentsapi.Copy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held, s.refused
}

func (s *served) BringOver(_ context.Context, id agentsapi.SessionID) (agentsapi.BroughtOver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	over := s.brought
	over.Undo = agentsapi.TakeBack{Session: id, After: "after"}
	return over, s.refused
}

func (s *served) TakeBack(_ context.Context, req agentsapi.TakeBack) (agentsapi.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takenBack = append(s.takenBack, req)
	return agentsapi.None{}, s.refused
}

func (s *served) DropCopy(_ context.Context, req agentsapi.DropCopy) (agentsapi.Session, error) {
	s.mu.Lock()
	refused, stale := s.refused, req.Digest != s.held.Digest
	s.mu.Unlock()
	if stale {
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the copy changed since")
	}
	if refused == nil {
		s.session(req.Session, func(one *agentsapi.Session) { one.Worktree, one.Place = nil, agentsapi.Place{} })
	}
	return agentsapi.Session{}, refused
}

func (s *served) Models(context.Context, agentsapi.None) ([]agentsapi.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.models), s.refused
}

func (s *served) Prompt(_ context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	s.mu.Lock()
	refused := s.refused
	if refused != nil {
		s.mu.Unlock()
		return agentsapi.Accepted{}, refused
	}
	s.said = append(s.said, req)
	v := s.views[req.Session]
	runs, queue, id := v.Turn != nil, slices.Clone(v.Queue), agentsapi.MessageID(firstOrder+len(s.said)-1)
	s.mu.Unlock()
	if runs {
		s.happens(req.Session, agentsapi.QueueChanged{Queue: append(queue, agentsapi.Queued{Order: int64(id), Text: req.Text})})
		return agentsapi.Accepted{Queued: true}, nil
	}
	s.happens(req.Session, prompt(id, agentsapi.Text{Text: req.Text}))
	return agentsapi.Accepted{}, nil
}

func (s *served) Cancel(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	queued, err := s.ClearQueue(ctx, id)
	s.happens(id, ends)
	return queued, err
}

func (s *served) ClearQueue(_ context.Context, id agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	s.mu.Lock()
	queued := make([]agentsapi.Waiting, len(s.views[id].Queue))
	for i, q := range s.views[id].Queue {
		queued[i] = agentsapi.Waiting{Queued: q, Files: s.said[q.Order-firstOrder].Files}
	}
	s.mu.Unlock()
	s.happens(id, agentsapi.QueueChanged{})
	if s.cleared != nil {
		s.cleared()
	}
	return queued, nil
}

func (s *served) Commands(context.Context, agentsapi.WorkspaceID) ([]agentsapi.Command, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.commands), s.refused
}

func (*served) Prompts(context.Context, agentsapi.SessionID) ([]agentsapi.Command, error) {
	return nil, nil
}

func (s *served) RunCommand(_ context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ran = append(s.ran, req)
	return agentsapi.Accepted{}, s.refused
}

func (s *served) Allowances(context.Context, agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.allowances), s.refused
}

func (s *served) WithdrawAllowance(_ context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refused != nil {
		return agentsapi.None{}, s.refused
	}
	s.allowances = slices.DeleteFunc(s.allowances, func(a agentsapi.Allowance) bool { return a.ID == req.Allowance })
	s.tellOf(agentsapi.Workspace{ID: req.Workspace, Root: string(req.Workspace), Opened: now})
	return agentsapi.None{}, nil
}

func (s *served) AnswerApproval(_ context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error) {
	s.mu.Lock()
	refused := s.refused
	s.decided = append(s.decided, req)
	s.mu.Unlock()
	if refused == nil {
		s.happens(req.Session, agentsapi.AskClosed{Ask: req.Ask})
	}
	return agentsapi.None{}, refused
}

func (s *served) AnswerForm(_ context.Context, req agentsapi.AnswerForm) (agentsapi.None, error) {
	s.mu.Lock()
	s.replied = append(s.replied, req)
	s.mu.Unlock()
	s.happens(req.Session, agentsapi.AskClosed{Ask: req.Ask})
	return agentsapi.None{}, nil
}

// sent is what was sent, read once the service has had it.
func sent[T any](hs *harness, what string, of func(*served) []T, count int) []T {
	hs.t.Helper()
	var out []T
	hs.until(what, func() bool {
		hs.service.mu.Lock()
		defer hs.service.mu.Unlock()
		out = slices.Clone(of(hs.service))
		return len(out) >= count
	})
	return out
}

// has puts a session there that was worked in some time ago.
func (s *served) has(root string, id agentsapi.SessionID, title string, ago time.Duration, whats ...agentsapi.What) {
	s.mu.Lock()
	in := s.opened(root)
	s.mu.Unlock()
	at := now.Add(-ago)
	s.happens(id, agentsapi.SessionChanged{Session: agentsapi.Session{ID: id, Workspace: in.ID, Title: title, Context: 1, Created: at, Updated: at}})
	s.happens(id, whats...)
}

func (s *served) session(id agentsapi.SessionID, change func(*agentsapi.Session)) {
	s.mu.Lock()
	next := s.views[id].Session
	s.mu.Unlock()
	change(&next)
	s.happens(id, agentsapi.SessionChanged{Session: next})
}

// harness is the client in a window over a service.
type harness struct {
	*windowtest.Host
	t       *testing.T
	c       *Client
	service *served
	surface *windowtest.Surface
	logged  *logtest.Log
	// copied is what was put on the clipboard.
	copied []transfer.Content
	// chosen is the folder that is chosen when one is asked for.
	chosen string
	files  []string
}

func (hs *harness) ChooseFolder(_ string, chose func(string)) {
	hs.Needs("ChooseFolder")
	chose(hs.chosen)
}

func (hs *harness) ChooseFiles(_ string, chose func([]string)) {
	hs.Needs("ChooseFiles")
	chose(hs.files)
}

func (hs *harness) Copy(content transfer.Content) error {
	hs.Needs("Copy")
	hs.copied = append(hs.copied, content)
	return nil
}

type setup struct {
	style  func(*config.StylingConfig)
	memory Remembered
}

func newHarness(t *testing.T, fill func(*served), s setup) *harness {
	t.Helper()
	conf := config.Defaults()
	conf.Animations.Enabled = false
	if s.style != nil {
		s.style(&conf.Styling)
	}
	theme := apptheme.New(conf)
	hs := &harness{t: t, logged: &logtest.Log{}, service: newServed()}
	fill(hs.service)
	hs.Host = windowtest.New(t, theme.Sheet, func() { hs.c.Close() })
	memory := remember.In[Remembered](t.TempDir())
	if err := memory.Keep(s.memory); err != nil {
		t.Fatal(err)
	}
	look := widgets.Metrics{Font: treetest.Font(t), Scale: float64(conf.Styling.Scale)}
	hs.Run(func() {
		hs.c = New(Config{
			Metrics: look, Host: hs, Service: hs.service, Sheet: theme.Sheet, KeySym: treetest.KeySym,
			Zone: time.UTC, Pictures: preview.Sources{MIME: browsertest.MIME(t), Pictures: preview.NewPictures(preview.PictureBudget)}, Home: "/home/user", Now: func() time.Time { return now }, Environ: func() []string { return nil }, Log: log.New(hs.logged, "", 0), Memory: memory,
		})
	})
	hs.surface = hs.Surface(hs.c.Root())
	hs.Open()
	hs.Use()
	hs.Run(hs.c.Start)
	hs.until("the projects are read", func() bool { return hs.c.read || hs.c.lost != nil })
	return hs
}

// until waits for what the service tells beside the loop to have come.
func (hs *harness) until(what string, done func() bool) {
	hs.t.Helper()
	waittest.Until(hs.t, func() (ok bool) {
		hs.Run(func() { ok = done() })
		return ok
	}, what)
}

// lay lays the window out at a size.
func (hs *harness) lay(w, h int) {
	hs.Run(func() { widget.ArrangeOwn(hs.c.Root(), render.Rect{W: w, H: h}) })
}

// key presses sym with the keyboard where the client put it.
func (hs *harness) key(sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.Key(hs.c.Root(), hs.Focused, hs.c.OnKey(), sym, mods)
}

// side is the sidebar in words: a project with its rows, each with what it says
// at its end when that is no time.
func (hs *harness) side() string {
	var out []string
	hs.Run(func() {
		last := agentsapi.WorkspaceID("")
		for _, r := range hs.c.side.Rows() {
			if r.Key.project != last {
				last = r.Key.project
				if r.Heading != "" {
					out = append(out, r.Heading+":")
				}
			}
			row := r.Title
			if r.Why != "" {
				row += " (" + r.Why + ")"
			}
			if hs.c.open() != "" && r.Key.session == hs.c.open() {
				row = "*" + row
			}
			out = append(out, row)
		}
	})
	return strings.Join(out, " | ")
}

func (hs *harness) lists(want string) {
	hs.t.Helper()
	waittest.UntilShowing(hs.t, func() bool { return hs.side() == want }, "the sidebar with "+want, hs.side)
}

func home(name string) string { return filepath.Join("/home/user", name) }

// press clicks the button under root that is called label.
func (hs *harness) press(root widget.Widget, label string) {
	hs.t.Helper()
	hs.Do(func() {
		b := find(root, func(b *widget.Button) bool {
			return widget.IsVisible(b) && widget.IsEnabled(b) && strings.HasPrefix(shownWords(b), label)
		})
		if b == nil {
			hs.t.Fatalf("there is no button %q in %q", label, shownWords(root))
		}
		(*b).ClickAt(widget.Point{})
	})
}

// called is the name that assistive technology has for w.
func (hs *harness) called(w widget.Widget) (name string) {
	hs.Run(func() { name = isolates.Replace(widget.Describe(w).Name) })
	return name
}

// reads are the words on show under root.
func (hs *harness) reads(root widget.Widget) (out string) {
	hs.Run(func() { out = shownWords(root) })
	return out
}

func shownWords(root widget.Widget) string {
	var out []string
	visit(root, func(w widget.Widget) {
		switch w := w.(type) {
		case *widget.Label:
			out = append(out, w.Text())
		case *widget.TextArea:
			out = append(out, w.Text())
		}
	})
	return isolates.Replace(strings.Join(out, " "))
}

func visit(w widget.Widget, do func(widget.Widget)) {
	if !widget.IsVisible(w) {
		return
	}
	do(w)
	if p, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, k := range p.Children() {
			visit(k, do)
		}
	}
}

func find[T widget.Widget](root widget.Widget, is func(T) bool) *T {
	var out *T
	visit(root, func(w widget.Widget) {
		if one, ok := w.(T); ok && out == nil && is(one) {
			out = &one
		}
	})
	return out
}
