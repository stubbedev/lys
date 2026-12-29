package client

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

var (
	begins   = agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "r", Started: now, Phase: agentsapi.PhaseAnswering}}
	ends     = agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r"}}
	approval = agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: "a"}}
)

// two are two projects with some sessions.
func two(s *served) {
	s.has(home("lys"), "s1", "Fix the build", time.Hour)
	s.has(home("lys"), "s2", "Read the docs", 2*time.Hour)
	s.has(home("site"), "s3", "New colors", 30*time.Minute)
}

func TestTheSidebarSaysWhatGoesOn(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		two(s)
		s.happens("s2", begins, approval)
	}, setup{})
	hs.lists("site: | New colors | lys: | Fix the build | Read the docs (Waits for you)")
	hs.service.happens("s2", agentsapi.AskClosed{Ask: "a"})
	hs.lists("site: | New colors | lys: | Fix the build | Read the docs (Working)")
	hs.service.happens("s1", begins)
	hs.service.session("s3", func(s *agentsapi.Session) { s.Failed = agentsapi.Errorf(agentsapi.CodeModel, "no") })
	hs.service.happens("s2", ends)
	hs.lists("site: | New colors (Failed) | lys: | Fix the build (Working) | Read the docs")
}

// A session goes to the top as something begins in it, and not each time it
// changes.
func TestTheLatestBegunIsFirst(t *testing.T) {
	hs := newHarness(t, two, setup{})
	hs.service.session("s2", func(s *agentsapi.Session) { s.Title, s.Updated = "Read all docs", now })
	hs.lists("site: | New colors | lys: | Fix the build | Read all docs")
	hs.service.happens("s2", begins)
	hs.lists("site: | New colors | lys: | Read all docs (Working) | Fix the build")
	hs.service.happens("s1", agentsapi.SessionDeleted{})
	hs.lists("site: | New colors | lys: | Read all docs (Working)")
}

func TestWhatOthersBeginIsListed(t *testing.T) {
	hs := newHarness(t, two, setup{})
	hs.service.has(home("lys"), "s4", "From a terminal", 0)
	hs.service.happens("s5", agentsapi.SessionChanged{Session: agentsapi.Session{ID: "s5", Parent: "s4", Workspace: agentsapi.WorkspaceID(home("lys")), Title: "A helper"}})
	hs.service.has(home("other/site"), "s6", "Another site", 0)
	hs.lists("other/site: | Another site | user/site: | New colors | lys: | From a terminal | Fix the build | Read the docs")
}

func TestOnlyTheLatestSessionsOfAProjectShowAtFirst(t *testing.T) {
	const sessions = 30
	hs := newHarness(t, func(s *served) {
		for i := range sessions {
			s.has(home("lys"), agentsapi.SessionID(fmt.Sprintf("s%02d", i)), fmt.Sprint("Task ", i), time.Duration(i)*time.Hour)
		}
	}, setup{})
	hs.lists("lys: | Task 0 | Task 1 | Task 2 | Task 3 | Task 4 | Show more")
	for _, want := range []int{shownSessions + moreSessions + 1, sessions} {
		hs.Do(func() { hs.c.side.activate(len(hs.c.side.rows) - 1) })
		if got := strings.Count(hs.side(), "|"); got != want {
			t.Errorf("%d rows, want %d", got, want)
		}
	}
}

func TestASessionIsFoundByItsTitle(t *testing.T) {
	hs := newHarness(t, func(s *served) {
		two(s)
		s.happens("s1", begins)
	}, setup{})
	search := func(words string) {
		hs.Do(func() {
			hs.c.side.search.SetText(words)
			hs.c.side.search.OnSearchChanged(words)
		})
	}
	hs.key('f', app.ModCtrl|app.ModShift)
	if hs.Focused != widget.Widget(hs.c.side.search) {
		t.Errorf("the keyboard is in %T", hs.Focused)
	}
	search(" build ")
	hs.lists("lys: | Fix the build (Working)")
	hs.Do(func() {
		(&searchField{s: hs.c.side}).InterceptKey(nil, widget.KeyDown, 0)
	})
	hs.lists("lys: | *Fix the build (Working)")
	search("nowhere")
	hs.lists("")
	hs.Run(func() {
		if hs.c.side.says != saysNothingFound {
			t.Errorf("it says %d", hs.c.side.says)
		}
	})
	search("")
	hs.lists("site: | New colors | lys: | *Fix the build (Working) | Read the docs")
}

func TestASessionIsBegunInTheProjectThatIsWorkedIn(t *testing.T) {
	hs := newHarness(t, two, setup{})
	hs.key('n', app.ModCtrl)
	hs.lists("site: | *New session | New colors | lys: | Fix the build | Read the docs")
	hs.key('n', app.ModCtrl)
	hs.lists("site: | *New session | New colors | lys: | Fix the build | Read the docs")
	hs.Do(func() { hs.c.Open("s2") })
	hs.key('n', app.ModCtrl)
	hs.lists("site: | New session | New colors | lys: | *New session | Fix the build | Read the docs")

	refused := errors.New("the disk is full")
	hs.Do(func() { hs.c.Open("s3") })
	hs.service.session("new1", func(s *agentsapi.Session) { s.Title = "Taken" })
	hs.lists("site: | Taken | *New colors | lys: | New session | Fix the build | Read the docs")
	hs.Hold()
	hs.service.refuse(refused)
	hs.key('n', app.ModCtrl)
	if said := hs.Said(); said.Text != "The session could not be begun" || said.Do == nil {
		t.Errorf("said %+v", said)
	}
}

func TestTheFirstProjectIsAFolderThatIsChosen(t *testing.T) {
	hs := newHarness(t, func(*served) {}, setup{})
	hs.Run(func() {
		if hs.c.page.says != pageSaysNoProjects || hs.c.side.says != saysNoProjects {
			t.Errorf("the page says %d and the sidebar %d", hs.c.page.says, hs.c.side.says)
		}
	})
	hs.chosen = home("notes.txt")
	hs.key('n', app.ModCtrl)
	if said := hs.Said(); said.Text != "This is not a folder" {
		t.Errorf("said %+v", said)
	}
	hs.chosen = home("lys")
	hs.key('n', app.ModCtrl)
	hs.lists("lys: | *New session")
	hs.Do(func() { hs.c.OpenProject(home("lys")) })
	hs.lists("lys: | *New session")
}

func TestTheWindowReopensWhatItShowed(t *testing.T) {
	hs := newHarness(t, two, setup{memory: Remembered{Session: "s2"}})
	hs.lists("site: | New colors | lys: | Fix the build | *Read the docs")
	hs.until("the title", func() bool { return hs.Title == "Read the docs – Agents" })
	hs.lay(windowWidth, windowHeight)
	hs.Do(func() { hs.c.focus(hs.c.side.list) })
	hs.key(xkb.KeyUp, app.ModAlt)
	hs.lists("site: | New colors | lys: | *Fix the build | Read the docs")
	hs.Do(func() { hs.c.Find("s3") })
	hs.lists("site: | *New colors | lys: | Fix the build | Read the docs")
	hs.Do(func() { hs.c.Find("gone") })
	if said := hs.Said(); said.Text != "There is no such session" {
		t.Errorf("said %+v", said)
	}
}

func TestAServiceThatIsLostIsAskedAgain(t *testing.T) {
	hs := newHarness(t, two, setup{})
	hs.Hold()
	hs.service.refuse(errors.New("not running"))
	hs.until("the loss", func() bool { return hs.c.lost != nil && hs.c.side.lost.Visible() })
	hs.lists("site: | New colors | lys: | Fix the build | Read the docs")
	hs.service.refuse(nil)
	hs.service.happens("s1", begins)
	hs.Elapse()
	hs.lists("site: | New colors | lys: | Fix the build (Working) | Read the docs")
	if lines := strings.Count(hs.logged.String(), "not running"); lines != 1 {
		t.Errorf("logged %d times:\n%s", lines, hs.logged)
	}
}

func TestTheSidebarGivesWay(t *testing.T) {
	hs := newHarness(t, two, setup{memory: Remembered{Session: "s1"}})
	shows := func() (out bool) {
		hs.Run(func() { out = hs.c.panes.sidebarShows() })
		return out
	}
	hs.lay(windowWidth, windowHeight)
	if !shows() {
		t.Error("a wide window hides the sidebar")
	}
	hs.key(xkb.KeyF9, 0)
	if shows() {
		t.Error("F9 leaves the sidebar")
	}
	hs.key(xkb.KeyF9, 0)
	hs.lay(480, windowHeight)
	if shows() {
		t.Error("a narrow window has the sidebar over the session")
	}
	hs.key(xkb.KeyF9, 0)
	if !shows() {
		t.Error("F9 does not open the sidebar in a narrow window")
	}
	hs.key(xkb.KeyEscape, 0)
	if shows() {
		t.Error("Escape leaves the sidebar open")
	}
}

func TestStartsGoToTheRunningInstance(t *testing.T) {
	for _, s := range []Start{{}, {Wait: true}, {New: true}, {Session: "ab"}, {Folder: "/lys"}, {Folder: SessionArg}} {
		if got := startOf(s.args()); got != s {
			t.Errorf("%+v arrives as %+v", s, got)
		}
	}
}

func TestEveryKeyIsOnTheSheetOnce(t *testing.T) {
	hs := newHarness(t, two, setup{})
	hs.key(xkb.KeyF1, 0)
	var keys []string
	for _, s := range hs.Sheets[0] {
		for _, i := range s.Items {
			if slices.Contains(keys, i.Keys) || strings.HasPrefix(i.Title, "agents-") {
				t.Errorf("%s is %s again, or has no name", i.Keys, i.Title)
			}
			keys = append(keys, i.Keys)
		}
	}
}
