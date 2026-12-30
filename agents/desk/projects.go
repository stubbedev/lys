// Package desk is what the clients of the agents show alike, without how: the
// projects with their sessions, and what things are called.
package desk

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// ReadSessions is how many sessions of all projects are read at first, and
// ShownSessions how many of them a project shows.
const (
	ReadSessions  = 200
	ShownSessions = 5
)

// Project is a workspace with its latest sessions, the one that something
// began in last first.
type Project struct {
	agentsapi.Workspace
	Sessions []agentsapi.Session
	// Shows is how many are listed, and More that there may be some that were
	// not read.
	Shows int
	More  bool
}

func (p *Project) at(id agentsapi.SessionID) int {
	return slices.IndexFunc(p.Sessions, func(s agentsapi.Session) bool { return s.ID == id })
}

// Unlisted reports sessions that the list leaves out.
func (p *Project) Unlisted() bool { return p.More || len(p.Sessions) > p.Shows }

// Listed are the sessions that the list shows.
func (p *Project) Listed() []agentsapi.Session { return p.Sessions[:min(p.Shows, len(p.Sessions))] }

// raise puts the session at i first.
func (p *Project) raise(i int) {
	s := p.Sessions[i]
	copy(p.Sessions[1:i+1], p.Sessions[:i])
	p.Sessions[0] = s
}

// Projects are all of them, the latest opened first.
type Projects struct {
	All      []*Project
	Activity agentsapi.Activity
	// Away is that the service does not answer, so that nobody knows what goes
	// on.
	Away bool
	// Deleted are the sessions that can be brought back, the latest first.
	Deleted []agentsapi.DeletedSession
}

// Become has the projects be workspaces with the sessions that were read,
// complete when there are no others. A project keeps how many it lists.
func (p *Projects) Become(workspaces []agentsapi.Workspace, sessions []agentsapi.Session, complete bool) {
	all := make([]*Project, len(workspaces))
	for i, w := range workspaces {
		shows := ShownSessions
		if was := p.Of(w.ID); was != nil {
			shows = was.Shows
		}
		all[i] = &Project{Workspace: w, Shows: shows, More: !complete}
	}
	p.All = all
	for _, s := range sessions {
		if in := p.Of(s.Workspace); in != nil {
			in.Sessions = append(in.Sessions, s)
		}
	}
}

// Of is the project of a workspace, nil for one that was not read.
func (p *Projects) Of(id agentsapi.WorkspaceID) *Project {
	i := slices.IndexFunc(p.All, func(p *Project) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return p.All[i]
}

// Session is a session that was read, false for another.
func (p *Projects) Session(id agentsapi.SessionID) (agentsapi.Session, bool) {
	for _, in := range p.All {
		if i := in.at(id); i >= 0 {
			return in.Sessions[i], true
		}
	}
	return agentsapi.Session{}, false
}

// Put has a session listed as it is now, a new one first. It reports false for
// one of a project that was not read.
func (p *Projects) Put(s agentsapi.Session) bool {
	in := p.Of(s.Workspace)
	if in == nil {
		return false
	}
	if i := in.at(s.ID); i >= 0 {
		in.Sessions[i] = s
		return true
	}
	in.Sessions = slices.Insert(in.Sessions, 0, s)
	return true
}

// Apply follows e, and reports false when the projects have to be read anew
// for it.
func (p *Projects) Apply(e agentsapi.Event) bool {
	worked := p.Activity.Sessions[e.Session].Works
	p.Activity.Apply(e)
	switch w := e.What.(type) {
	case agentsapi.SessionChanged:
		return w.Session.Parent != "" || p.Put(w.Session)
	case agentsapi.SessionDeleted:
		for _, in := range p.All {
			if i := in.at(e.Session); i >= 0 {
				in.Sessions = slices.Delete(in.Sessions, i, i+1)
			}
		}
	case agentsapi.WorkspaceChanged:
		in := p.Of(w.Workspace.ID)
		if in == nil {
			return false
		}
		in.Workspace = w.Workspace
	case agentsapi.TurnChanged:
		for _, in := range p.All {
			if i := in.at(e.Session); i > 0 && !worked {
				in.raise(i)
			}
		}
	}
	return true
}

// Moves reports whether e deletes a session or brings one back.
func (p *Projects) Moves(e agentsapi.Event) bool {
	switch e.What.(type) {
	case agentsapi.SessionDeleted:
		return true
	case agentsapi.SessionChanged:
		return slices.ContainsFunc(p.Deleted, func(d agentsapi.DeletedSession) bool { return d.Session.ID == e.Session })
	}
	return false
}

// Name is what the project is called: its folder, with the one around it when
// another project's folder has the same name, or the whole path.
func (p *Projects) Name(of *Project) string {
	parent, name := filepath.Split(of.Root)
	for _, long := range []string{name, filepath.Join(filepath.Base(parent), name)} {
		if !slices.ContainsFunc(p.All, func(o *Project) bool { return o != of && strings.HasSuffix(o.Root, string(filepath.Separator)+long) }) {
			return long
		}
	}
	return of.Root
}

// Latest is the project that was worked in last, nil without any.
func (p *Projects) Latest() *Project {
	if all := p.LatestFirst(1); len(all) > 0 {
		return all[0]
	}
	return nil
}

// LatestFirst are the projects worked in last, no more than most.
func (p *Projects) LatestFirst(most int) []*Project {
	all := slices.Clone(p.All)
	slices.SortStableFunc(all, func(a, b *Project) int { return cmp.Compare(b.last(), a.last()) })
	return all[:min(most, len(all))]
}

// Recent are the latest sessions of all projects in which something was said,
// no more than most and without one.
func (p *Projects) Recent(without agentsapi.SessionID, most int) []agentsapi.Session {
	var all []agentsapi.Session
	for _, in := range p.All {
		for _, s := range in.Sessions {
			if s.ID != without && !Blank(s) {
				all = append(all, s)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b agentsapi.Session) int { return b.Updated.Compare(a.Updated) })
	return all[:min(most, len(all))]
}

// urgency is how much a state asks to be looked at.
var urgency = map[agentsapi.State]int{agentsapi.StateWorks: 1, agentsapi.StateFailed: 2, agentsapi.StateWaits: 3}

// StateOf is what a session is at, as far as is known.
func (p *Projects) StateOf(s agentsapi.Session) agentsapi.State {
	state := p.Activity.Of(s)
	if p.Away && state != agentsapi.StateFailed {
		return agentsapi.StateIdle
	}
	return state
}

// State is the one of the project's sessions that asks most to be looked at.
func (p *Projects) State(in *Project) agentsapi.State {
	most := agentsapi.StateIdle
	for _, s := range in.Sessions {
		if now := p.StateOf(s); urgency[now] > urgency[most] {
			most = now
		}
	}
	return most
}

func (p *Project) last() int64 {
	last := p.Opened.UnixNano()
	for _, s := range p.Sessions {
		last = max(last, s.Updated.UnixNano())
	}
	return last
}

// Untouched reports a session that shows nothing yet.
func Untouched(v *agentsapi.View) bool {
	return len(v.Messages) == 0 && !v.Earlier && v.Turn == nil && len(v.Queue) == 0 && v.Session.Failed == nil
}

// Blank reports a session that nothing was said in yet.
func Blank(s agentsapi.Session) bool {
	return s.Title == "" && s.Context == 0 && s.Usage == (agentsapi.Usage{}) && s.Failed == nil
}
