// Package agents is what goes on in the sessions of lys-agentd as the shell
// shows it. It follows the service while it runs and never starts it: whoever
// opens a session does.
package agents

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/backoff"
)

// retries is how long after losing a service that still runs it is asked again.
var retries = backoff.Exponential{Initial: time.Second, Max: time.Minute}

// Service is what is asked of lys-agentd; an agentsock.Client asks it.
type Service interface {
	agentsapi.Watching
	Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error)
	FindSession(ctx context.Context, req agentsapi.FindSession) (agentsapi.Session, error)
	Snapshot(ctx context.Context, id agentsapi.SessionID) (agentsapi.View, error)
	Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error)
	AnswerApproval(ctx context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error)
}

// Deps is what the sessions are followed through.
type Deps struct {
	Service Service
	// Runs tells whether the service runs, now and as that changes, until ctx
	// ends. It does not start it.
	Runs func(ctx context.Context, runs func(bool)) error
	// Used reports whether the service ever ran for the user.
	Used func() bool
	// Failed is told what could not be read.
	Failed func(error)
	// Home is the folder that paths are told from.
	Home string
}

// Session is a session of the user.
type Session struct {
	ID    agentsapi.SessionID
	State agentsapi.State
	// Title is what it is called, and Project what the folder it works in is.
	Title, Project string
	Updated        time.Time
	// Question is the first that waits in it for allowing something, nil for none.
	Question *Question
}

// Question asks whether a call may run.
type Question struct {
	agentsapi.Approval
	// Asks is the question in words, and By who asks it, none for the session.
	Asks string
	By   []string
	// Does is exactly what the call would do and In where, "" for a change to a
	// file, which only the window shows.
	Does, In string
}

// Board is what goes on.
type Board struct {
	// Used is somebody who has ever used the agents, and Runs a service that
	// runs, without which no session is known.
	Used, Runs bool
	// Waiting are the sessions that wait for the user, Working those with a turn
	// that runs, and Recent the others, each the latest changed first.
	Waiting, Working, Recent []Session
}

// Agents follows the sessions.
type Agents struct {
	d       Deps
	changes *feed.Tick
	runs    chan bool
	stop    context.CancelFunc
	done    sync.WaitGroup

	mu         sync.Mutex
	used, live bool
	projects   desk.Projects
	approvals  map[agentsapi.SessionID][]agentsapi.Approval
}

// Follow follows the sessions until Close.
func Follow(d Deps) *Agents {
	life, stop := context.WithCancel(context.Background())
	a := &Agents{d: d, changes: feed.NewTick(), runs: make(chan bool, 1), stop: stop, used: d.Used()}
	a.done.Go(func() {
		if err := d.Runs(life, a.tell); err != nil && life.Err() == nil {
			d.Failed(err)
		}
	})
	a.done.Go(func() { a.run(life) })
	return a
}

// Close ends the following and every feed of Changes.
func (a *Agents) Close() {
	a.stop()
	a.done.Wait()
	a.changes.Close()
}

// Changes ticks when the board may be another than before, until stop.
func (a *Agents) Changes() (ticks <-chan struct{}, stop func()) { return a.changes.Subscribe() }

// Answer answers an approval of a session.
func (a *Agents) Answer(ctx context.Context, session agentsapi.SessionID, ask agentsapi.AskID, d agentsapi.Decision) error {
	_, err := a.d.Service.AnswerApproval(ctx, agentsapi.AnswerApproval{Session: session, Ask: ask, Decision: d})
	return err
}

// Board is what goes on now, the latest changed first.
func (a *Agents) Board() Board {
	a.mu.Lock()
	defer a.mu.Unlock()
	b := Board{Used: a.used, Runs: a.live}
	for _, in := range a.projects.All {
		for _, s := range in.Sessions {
			if s.Parent != "" {
				continue
			}
			one := Session{ID: s.ID, State: a.projects.StateOf(s), Title: desk.Title(s), Project: a.projects.Name(in), Updated: s.Updated, Question: a.question(s)}
			switch one.State {
			case agentsapi.StateWaits:
				b.Waiting = append(b.Waiting, one)
			case agentsapi.StateWorks:
				b.Working = append(b.Working, one)
			case agentsapi.StateIdle, agentsapi.StateFailed:
				if !desk.Blank(s) {
					b.Recent = append(b.Recent, one)
				}
			}
		}
	}
	for _, some := range [][]Session{b.Waiting, b.Working, b.Recent} {
		slices.SortFunc(some, func(x, y Session) int { return cmp.Or(y.Updated.Compare(x.Updated), cmp.Compare(x.ID, y.ID)) })
	}
	return b
}

// question is the first that waits in s for allowing something.
func (a *Agents) question(s agentsapi.Session) *Question {
	asked := a.approvals[s.ID]
	if len(asked) == 0 {
		return nil
	}
	first := asked[0]
	q := &Question{Approval: first, Asks: a.projects.AskedAbout(s, first, a.d.Home), By: desk.AskedBy(first.By, first.Peer)}
	switch d := first.Detail; {
	case d.Command != "":
		q.Does, q.In = d.Command, desk.InFolder(d.Dir, a.d.Home)
	case d.Path == "":
		q.Does = first.Action
	}
	return q
}

// tell has run know the latest of whether the service runs.
func (a *Agents) tell(runs bool) {
	select {
	case <-a.runs:
	default:
	}
	a.runs <- runs
}

func (a *Agents) run(life context.Context) {
	runs, failures := false, 0
	for {
		for !runs {
			select {
			case <-life.Done():
				return
			case runs = <-a.runs:
				failures = 0
			}
		}
		watching, stop := context.WithCancel(life)
		ended := make(chan error, 1)
		go func() {
			ended <- agentsapi.Watch(watching, a.d.Service, agentsapi.Cursor{}, a.fresh(watching), a.event(watching))
		}()
		var err error
		for lost := false; !lost; {
			select {
			case runs = <-a.runs:
				if !runs {
					stop()
				}
			case err = <-ended:
				lost = true
			}
		}
		stop()
		if life.Err() != nil {
			return
		}
		if a.forget() {
			failures = 0
		}
		if !runs {
			continue
		}
		failures++
		a.d.Failed(err)
		again := time.NewTimer(retries.Delay(failures))
		select {
		case <-life.Done():
		case runs = <-a.runs:
		case <-again.C:
		}
		again.Stop()
	}
}

// forget lets go of what a service told that is lost, and reports whether it had
// told any.
func (a *Agents) forget() bool {
	a.mu.Lock()
	was := a.live
	a.live, a.projects, a.approvals = false, desk.Projects{}, nil
	a.mu.Unlock()
	feed.Notify(a.changes)
	return was
}

// fresh reads the sessions anew: the latest, and any in which something goes on.
func (a *Agents) fresh(ctx context.Context) func(agentsapi.Activity) error {
	return func(now agentsapi.Activity) error {
		workspaces, err := a.d.Service.Workspaces(ctx, agentsapi.None{})
		if err != nil {
			return err
		}
		listed, err := a.d.Service.Sessions(ctx, agentsapi.ListSessions{Limit: desk.ReadSessions})
		if err != nil {
			return err
		}
		projects := desk.Projects{Activity: now}
		projects.Become(workspaces, listed, len(listed) < desk.ReadSessions)
		approvals := map[agentsapi.SessionID][]agentsapi.Approval{}
		for id, doing := range now.Sessions {
			if len(doing.Asks) > 0 {
				view, err := a.d.Service.Snapshot(ctx, id)
				if err != nil {
					return err
				}
				projects.Put(view.Session)
				approvals[id] = view.Approvals
			} else if _, known := projects.Session(id); !known {
				s, err := a.d.Service.FindSession(ctx, agentsapi.FindSession{Prefix: string(id)})
				if err != nil {
					return err
				}
				projects.Put(s)
			}
		}
		a.mu.Lock()
		a.used, a.live, a.projects, a.approvals = true, true, projects, approvals
		a.mu.Unlock()
		feed.Notify(a.changes)
		return nil
	}
}

func (a *Agents) event(ctx context.Context) func(agentsapi.Event) error {
	fresh := a.fresh(ctx)
	return func(e agentsapi.Event) error {
		if now, unknown := a.apply(e); unknown {
			return fresh(now)
		}
		feed.Notify(a.changes)
		return nil
	}
}

// apply follows e. It reports true for one of a project that was not read, with
// what goes on since.
func (a *Agents) apply(e agentsapi.Event) (now agentsapi.Activity, unknown bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch what := e.What.(type) {
	case agentsapi.SessionDeleted:
		delete(a.approvals, e.Session)
	case agentsapi.ApprovalAsked:
		asked := slices.DeleteFunc(slices.Clone(a.approvals[e.Session]), is(what.Approval.ID))
		a.approvals[e.Session] = append(asked, what.Approval)
	case agentsapi.AskClosed:
		a.approvals[e.Session] = slices.DeleteFunc(slices.Clone(a.approvals[e.Session]), is(what.Ask))
	}
	if a.projects.Apply(e) {
		return agentsapi.Activity{}, false
	}
	return agentsapi.Activity{Cursor: a.projects.Activity.Cursor, Sessions: maps.Clone(a.projects.Activity.Sessions)}, true
}

func is(ask agentsapi.AskID) func(agentsapi.Approval) bool {
	return func(a agentsapi.Approval) bool { return a.ID == ask }
}
