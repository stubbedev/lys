package agents

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/shell/service/agents/agentstest"
)

// happens tells everybody who follows what happened in a session.
func (r *rig) happens(id agentsapi.SessionID, what agentsapi.What) {
	r.daemon.Tell(id, what)
	synctest.Wait()
}

type rig struct {
	*Agents
	daemon *agentstest.Daemon
	runs   func(bool)
	failed []error
}

func session(id agentsapi.SessionID, minute int) agentsapi.Session {
	return agentstest.Session(id, string(id), minute)
}

// following runs test with the sessions of d, whose service does not run yet.
func following(t *testing.T, used bool, d *agentstest.Daemon, test func(r *rig)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		r := &rig{daemon: d.Start()}
		r.Agents = Follow(Deps{
			Service: d, Home: "/home/x", Used: func() bool { return used }, Failed: func(err error) { r.failed = append(r.failed, err) },
			Runs: func(ctx context.Context, runs func(bool)) error {
				r.runs = func(on bool) { runs(on); synctest.Wait() }
				runs(false)
				<-ctx.Done()
				return nil
			},
		})
		synctest.Wait()
		test(r)
		r.Close()
	})
}

func names(sessions []Session) []agentsapi.SessionID {
	var out []agentsapi.SessionID
	for _, s := range sessions {
		out = append(out, s.ID)
	}
	return out
}

func (r *rig) shows(t *testing.T, waiting, working, recent []agentsapi.SessionID) {
	t.Helper()
	b := r.Board()
	if !slices.Equal(names(b.Waiting), waiting) || !slices.Equal(names(b.Working), working) || !slices.Equal(names(b.Recent), recent) {
		t.Errorf("waiting %q, working %q, recent %q; want %q, %q, %q", names(b.Waiting), names(b.Working), names(b.Recent), waiting, working, recent)
	}
}

type ids = []agentsapi.SessionID

func TestTheServiceIsAskedOnlyWhileItRuns(t *testing.T) {
	d := &agentstest.Daemon{Listed: []agentsapi.Session{session("a", 1)}}
	following(t, true, d, func(r *rig) {
		time.Sleep(24 * time.Hour)
		if n := d.Asked(); n != 0 {
			t.Errorf("a service that does not run was asked %d times", n)
		}
		if b := r.Board(); !b.Used || b.Runs {
			t.Errorf("without the service the board is %+v", b)
		}
		r.runs(true)
		r.shows(t, nil, nil, ids{"a"})
		if got := r.Board().Recent[0].Project; got != "garden" {
			t.Errorf("the project is called %q", got)
		}
		r.runs(false)
		asked := d.Asked()
		time.Sleep(24 * time.Hour)
		if n := d.Asked(); n != asked {
			t.Errorf("once it ended the service was asked %d times", n-asked)
		}
		r.shows(t, nil, nil, nil)
	})
	if len(d.Answers()) != 0 {
		t.Errorf("answered %v", d.Answers())
	}
}

func TestNobodyWhoNeverUsedTheAgentsHasABoard(t *testing.T) {
	following(t, false, &agentstest.Daemon{}, func(r *rig) {
		if r.Board().Used {
			t.Error("the agents were used before they ever ran")
		}
		r.runs(true)
		if !r.Board().Used {
			t.Error("the agents ran and were never used")
		}
	})
}

func TestTheSessionsAreByWhatGoesOnInThem(t *testing.T) {
	child := session("child", 9)
	child.Parent = "works"
	d := &agentstest.Daemon{
		Listed:    []agentsapi.Session{child, session("new", 8), session("old", 2), session("works", 1), session("asks", 0)},
		Doing:     map[agentsapi.SessionID]agentsapi.Doing{"works": {Works: true}, "asks": {Works: true, Asks: []agentsapi.AskID{"1"}}, "child": {Works: true}},
		Approvals: map[agentsapi.SessionID][]agentsapi.Approval{"asks": {{ID: "1", Detail: agentsapi.Detail{Command: "go test", Dir: agentstest.Folder}}}},
	}
	following(t, true, d, func(r *rig) {
		r.runs(true)
		r.shows(t, ids{"asks"}, ids{"works"}, ids{"new", "old"})
		if a := r.Board().Waiting[0].Question; a == nil || a.Asks != "Run this command?" || a.Does != "go test" || a.In != desk.InFolder(agentstest.Folder, "/home/x") {
			t.Errorf("the approval is %+v", a)
		}
		if err := r.Answer(t.Context(), "asks", "1", agentsapi.AllowOnce); err != nil || !slices.Equal(d.Answers(), []agentsapi.AnswerApproval{{Session: "asks", Ask: "1", Decision: agentsapi.AllowOnce}}) {
			t.Errorf("answered %v, %v", d.Answers(), err)
		}
		r.happens("asks", agentsapi.AskClosed{Ask: "1"})
		r.shows(t, nil, ids{"works", "asks"}, ids{"new", "old"})
		r.happens("asks", agentsapi.TurnEnded{})
		r.happens("new", agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: "2"}})
		r.happens("new", agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: "3"}})
		if a := r.Board().Waiting[0].Question; a == nil || a.ID != "2" {
			t.Errorf("of two approvals the first is %+v", a)
		}
		r.happens("old", agentsapi.SessionDeleted{})
		r.happens("newest", agentsapi.SessionChanged{Session: session("newest", 20)})
		r.shows(t, ids{"new"}, ids{"works"}, ids{"newest", "asks"})
		r.happens("works", agentsapi.FormAsked{Form: agentsapi.Form{ID: "4"}})
		r.shows(t, ids{"new", "works"}, nil, ids{"newest", "asks"})
		if a := r.Board().Waiting[1].Question; a != nil {
			t.Errorf("a form is the approval %+v", a)
		}
	})
}

func TestASessionOfAnotherProjectHasItsName(t *testing.T) {
	d := &agentstest.Daemon{}
	following(t, true, d, func(r *rig) {
		r.runs(true)
		d.AddProject("other", "/srv/kitchen")
		s := session("a", 1)
		s.Workspace = "other"
		d.Listed = append(d.Listed, s)
		r.happens("a", agentsapi.SessionChanged{Session: s})
		if got := r.Board().Recent; len(got) != 1 || got[0].Project != "kitchen" {
			t.Errorf("recent are %+v", got)
		}
	})
}

func TestALostServiceIsAskedAgainEverMoreSeldom(t *testing.T) {
	d := &agentstest.Daemon{Listed: []agentsapi.Session{session("a", 1)}}
	following(t, true, d, func(r *rig) {
		r.runs(true)
		d.Cut()
		synctest.Wait()
		r.shows(t, nil, nil, nil)
		if len(r.failed) != 1 || !errors.Is(r.failed[0], agentstest.ErrLost) {
			t.Fatalf("failed with %v", r.failed)
		}
		time.Sleep(retries.Initial)
		synctest.Wait()
		r.shows(t, nil, nil, ids{"a"})
		d.Break(agentstest.ErrLost)
		d.Cut()
		time.Sleep(time.Hour)
		synctest.Wait()
		if n := len(r.failed); n < 5 || n > 70 {
			t.Errorf("in an hour it was asked %d times", n)
		}
		d.Break(nil)
		time.Sleep(retries.Max)
		synctest.Wait()
		r.shows(t, nil, nil, ids{"a"})
	})
}
