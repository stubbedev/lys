// Package agentstest stands in for lys-agentd as the shell follows it.
package agentstest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// ErrLost is what a connection that was Cut ends with.
var ErrLost = errors.New("the connection is lost")

// Project is the workspace that Session begins in, and Folder where it is.
const (
	Project agentsapi.WorkspaceID = "garden"
	Folder  string                = "/home/x/code/garden"
)

const life = "one"

// Session is a session of Project that changed minute minutes into the epoch.
func Session(id agentsapi.SessionID, title string, minute int) agentsapi.Session {
	return agentsapi.Session{ID: id, Workspace: Project, Title: title, Updated: time.Unix(0, 0).Add(time.Duration(minute) * time.Minute)}
}

// Daemon is a lys-agentd that counts how often it is asked anything.
type Daemon struct {
	Listed    []agentsapi.Session
	Doing     map[agentsapi.SessionID]agentsapi.Doing
	Approvals map[agentsapi.SessionID][]agentsapi.Approval

	events  chan agentsapi.Event
	cut     chan struct{}
	seq     uint64
	mu      sync.Mutex
	folders []agentsapi.Workspace
	asked   int
	broken  error
	answers []agentsapi.AnswerApproval
}

// Start has d ready to be followed.
func (d *Daemon) Start() *Daemon {
	d.events, d.cut, d.seq = make(chan agentsapi.Event), make(chan struct{}), 1
	d.AddProject(Project, Folder)
	return d
}

// AddProject has d know the project id in the folder root.
func (d *Daemon) AddProject(id agentsapi.WorkspaceID, root string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.folders = append(d.folders, agentsapi.Workspace{ID: id, Root: root})
}

// Break has every question fail with err, nil for none.
func (d *Daemon) Break(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.broken = err
}

// Cut ends the connection of whoever follows.
func (d *Daemon) Cut() { d.cut <- struct{}{} }

// Tell tells whoever follows what happened in a session.
func (d *Daemon) Tell(id agentsapi.SessionID, what agentsapi.What) {
	d.seq++
	d.events <- agentsapi.Event{Cursor: agentsapi.Cursor{Life: life, Seq: d.seq}, Session: id, What: what}
}

// Asked is how often d was asked anything.
func (d *Daemon) Asked() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.asked
}

// Answers are the answers d was given.
func (d *Daemon) Answers() []agentsapi.AnswerApproval {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.answers)
}

func (d *Daemon) ask() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked++
	return d.broken
}

// Activity implements agentsapi.Watching.
func (d *Daemon) Activity(context.Context, agentsapi.None) (agentsapi.Activity, error) {
	return agentsapi.Activity{Cursor: agentsapi.Cursor{Life: life, Seq: 1}, Sessions: maps.Clone(d.Doing)}, d.ask()
}

// Follow implements agentsapi.Watching.
func (d *Daemon) Follow(ctx context.Context, _ agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-d.cut:
			return ErrLost
		case e := <-d.events:
			if err := deliver(e); err != nil {
				return err
			}
		}
	}
}

// Sessions implements agents.Service.
func (d *Daemon) Sessions(_ context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	return d.Listed[:min(len(d.Listed), req.Limit)], d.ask()
}

func (d *Daemon) find(id agentsapi.SessionID) agentsapi.Session {
	return d.Listed[slices.IndexFunc(d.Listed, func(s agentsapi.Session) bool { return s.ID == id })]
}

// FindSession implements agents.Service.
func (d *Daemon) FindSession(_ context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	return d.find(agentsapi.SessionID(req.Prefix)), d.ask()
}

// Snapshot implements agents.Service.
func (d *Daemon) Snapshot(_ context.Context, id agentsapi.SessionID) (agentsapi.View, error) {
	return agentsapi.View{Session: d.find(id), Approvals: d.Approvals[id]}, d.ask()
}

// Workspaces implements agents.Service.
func (d *Daemon) Workspaces(context.Context, agentsapi.None) ([]agentsapi.Workspace, error) {
	err := d.ask()
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.folders), err
}

// AnswerApproval implements agents.Service.
func (d *Daemon) AnswerApproval(_ context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error) {
	err := d.ask()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.answers = append(d.answers, req)
	return agentsapi.None{}, err
}
