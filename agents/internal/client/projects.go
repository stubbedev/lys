package client

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	// readSessions is how many sessions of all projects are read, and
	// foundSessions how many a search shows.
	readSessions  = 200
	foundSessions = 100
	// shownSessions is how many a project shows at first, and moreSessions how
	// many more each time it is asked to.
	shownSessions = 5
	moreSessions  = 20
)

// project is a workspace with its latest sessions, the one that something
// began in last first.
type project struct {
	agentsapi.Workspace
	sessions []agentsapi.Session
	// shows is how many are listed, and more that there may be some that were
	// not read.
	shows int
	more  bool
}

func (p *project) at(id agentsapi.SessionID) int {
	return slices.IndexFunc(p.sessions, func(s agentsapi.Session) bool { return s.ID == id })
}

// unlisted reports sessions that the list leaves out.
func (p *project) unlisted() bool { return p.more || len(p.sessions) > p.shows }

func (p *project) listed() []agentsapi.Session { return p.sessions[:min(p.shows, len(p.sessions))] }

// raise puts the session at i first.
func (p *project) raise(i int) {
	s := p.sessions[i]
	copy(p.sessions[1:i+1], p.sessions[:i])
	p.sessions[0] = s
}

// projects are all of them, the latest opened first.
type projects struct {
	all      []*project
	activity agentsapi.Activity
	// deleted are the sessions that can be brought back, the latest first.
	deleted []agentsapi.DeletedSession
}

// become has the projects be workspaces with the sessions that were read,
// complete when there are no others. A project keeps how many it lists.
func (p *projects) become(workspaces []agentsapi.Workspace, sessions []agentsapi.Session, complete bool) {
	all := make([]*project, len(workspaces))
	for i, w := range workspaces {
		shows := shownSessions
		if was := p.of(w.ID); was != nil {
			shows = was.shows
		}
		all[i] = &project{Workspace: w, shows: shows, more: !complete}
	}
	p.all = all
	for _, s := range sessions {
		if in := p.of(s.Workspace); in != nil {
			in.sessions = append(in.sessions, s)
		}
	}
}

// of is the project of a workspace, nil for one that was not read.
func (p *projects) of(id agentsapi.WorkspaceID) *project {
	i := slices.IndexFunc(p.all, func(p *project) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return p.all[i]
}

// session is a session that was read, false for another.
func (p *projects) session(id agentsapi.SessionID) (agentsapi.Session, bool) {
	for _, in := range p.all {
		if i := in.at(id); i >= 0 {
			return in.sessions[i], true
		}
	}
	return agentsapi.Session{}, false
}

// put has a session listed as it is now, a new one first. It reports false for
// one of a project that was not read.
func (p *projects) put(s agentsapi.Session) bool {
	in := p.of(s.Workspace)
	if in == nil {
		return false
	}
	if i := in.at(s.ID); i >= 0 {
		in.sessions[i] = s
		return true
	}
	in.sessions = slices.Insert(in.sessions, 0, s)
	return true
}

// apply follows e, and reports false when the projects have to be read anew
// for it.
func (p *projects) apply(e agentsapi.Event) bool {
	worked := p.activity.Sessions[e.Session].Works
	p.activity.Apply(e)
	switch w := e.What.(type) {
	case agentsapi.SessionChanged:
		return w.Session.Parent != "" || p.put(w.Session)
	case agentsapi.SessionDeleted:
		for _, in := range p.all {
			if i := in.at(e.Session); i >= 0 {
				in.sessions = slices.Delete(in.sessions, i, i+1)
			}
		}
	case agentsapi.TurnChanged:
		for _, in := range p.all {
			if i := in.at(e.Session); i > 0 && !worked {
				in.raise(i)
			}
		}
	}
	return true
}

// moves reports whether e deletes a session or brings one back.
func (p *projects) moves(e agentsapi.Event) bool {
	switch e.What.(type) {
	case agentsapi.SessionDeleted:
		return true
	case agentsapi.SessionChanged:
		return slices.ContainsFunc(p.deleted, func(d agentsapi.DeletedSession) bool { return d.Session.ID == e.Session })
	}
	return false
}

// name is what the project is called: its folder, with the one around it when
// another project's folder has the same name, or the whole path.
func (p *projects) name(of *project) string {
	parent, name := filepath.Split(of.Root)
	for _, long := range []string{name, filepath.Join(filepath.Base(parent), name)} {
		if !slices.ContainsFunc(p.all, func(o *project) bool { return o != of && strings.HasSuffix(o.Root, string(filepath.Separator)+long) }) {
			return long
		}
	}
	return of.Root
}

// latest is the project that was worked in last, nil without any.
func (p *projects) latest() *project {
	if len(p.all) == 0 {
		return nil
	}
	return slices.MaxFunc(p.all, func(a, b *project) int { return cmp.Compare(a.last(), b.last()) })
}

func (p *project) last() int64 {
	last := p.Opened.UnixNano()
	for _, s := range p.sessions {
		last = max(last, s.Updated.UnixNano())
	}
	return last
}

// blank reports a session that nothing was said in yet.
func blank(s agentsapi.Session) bool {
	return s.Title == "" && s.Context == 0 && s.Usage == (agentsapi.Usage{}) && s.Failed == nil
}
