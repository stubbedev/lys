package bar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/service/agents/agentstest"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// busyAgents has sessions of every state, the first of those that wait with a
// command to answer.
func busyAgents() *agentstest.Daemon {
	kitchen := agentstest.Session("menu", "Plan the menu of the week", 7)
	kitchen.Workspace = "kitchen"
	failed := agentstest.Session("seeds", "Sort the seeds by month", 3)
	failed.Failed = &agentsapi.Error{}
	d := &agentstest.Daemon{
		Listed: []agentsapi.Session{
			agentstest.Session("beds", "Water the beds only when it is dry", 9), kitchen,
			agentstest.Session("path", "Draw the path to the shed", 6), agentstest.Session("fence", "Count the posts of the fence", 5), failed,
		},
		Doing: map[agentsapi.SessionID]agentsapi.Doing{
			"beds": {Works: true, Asks: []agentsapi.AskID{"1"}}, "menu": {Works: true}, "path": {Works: true},
		},
		Approvals: map[agentsapi.SessionID][]agentsapi.Approval{
			"beds": {{ID: "1", Tool: "bash", Action: "go test ./watering", Detail: agentsapi.Detail{Command: "go test ./watering -run Dry", Dir: agentstest.Folder}}},
		},
	}
	d.Start()
	d.AddProject("kitchen", "/home/x/code/kitchen")
	return d
}

// followed follows d, for somebody who used the agents before.
func followed(t *testing.T, d *agentstest.Daemon, used, runs bool) *agents.Agents {
	t.Helper()
	a := agents.Follow(agents.Deps{
		Service: d, Used: func() bool { return used }, Failed: func(err error) { t.Error(err) },
		Runs: func(ctx context.Context, tell func(bool)) error {
			tell(runs)
			<-ctx.Done()
			return nil
		},
	})
	t.Cleanup(a.Close)
	if runs {
		changes, stop := a.Changes()
		defer stop()
		for !a.Board().Runs {
			<-changes
		}
	}
	return a
}

// fakeAgentsWindow records what the window of Agents was asked to show, "" for a
// new session.
type fakeAgentsWindow struct {
	asked chan agentsapi.SessionID
	err   error
}

func (w fakeAgentsWindow) Open(_ context.Context, id agentsapi.SessionID, _ string) error {
	w.asked <- id
	return w.err
}

func (w fakeAgentsWindow) Begin(ctx context.Context, token string) error {
	return w.Open(ctx, "", token)
}

// agentsRig is the dropdown over the sessions of a service.
type agentsRig struct {
	*agentsView
	t      *testing.T
	daemon *agentstest.Daemon
	clock  fakeWall
	window fakeAgentsWindow
	toasts *toasts
}

func openAgents(t *testing.T, d *agentstest.Daemon, runs bool) *agentsRig {
	t.Helper()
	r := &agentsRig{t: t, daemon: d, clock: fakeWallAt(march10), window: fakeAgentsWindow{asked: make(chan agentsapi.SessionID, 1)}, toasts: &toasts{}}
	ctx := newTestContext(t, config.Defaults())
	ctx.Clock, ctx.AgentsWindow, ctx.Toast = r.clock, &r.window, r.toasts.record
	ctx.Agents = followed(t, d, true, runs)
	r.agentsView = openView(t, ctx, agentsDropdown).(*agentsView)
	return r
}

func (r *agentsRig) do(fn func()) { doOnLoopOf(r.ctx, fn) }

func (r *agentsRig) until(what string, cond func() bool) {
	r.t.Helper()
	waitHeadless(r.t, r.ctx.loop, what, func() bool { r.refresh(); return cond() })
}

// asks is the question that can be answered here, "" for none.
func (r *agentsRig) asks() agentsapi.AskID {
	if r.asked == nil {
		return ""
	}
	return r.asked.ask
}

func (r *agentsRig) takesAnswers() bool {
	return r.asked != nil && !slices.ContainsFunc(r.asked.answers, func(b *widget.Button) bool { return !b.Enabled() })
}

// settles lets the time pass in which a question that has just come cannot be
// answered.
func (r *agentsRig) settles() {
	r.t.Helper()
	r.clock.Advance(desk.SettleTime)
	r.until("the question to take an answer", r.takesAnswers)
}

func command(id agentsapi.AskID, does string) agentsapi.Approval {
	return agentsapi.Approval{ID: id, Tool: "bash", Action: does, Detail: agentsapi.Detail{Command: does, Dir: agentstest.Folder}}
}

func TestAQuestionIsAnsweredInTheAgentsDropdown(t *testing.T) {
	for _, c := range []struct {
		button string
		want   agentsapi.Decision
	}{{"Allow Once", agentsapi.AllowOnce}, {"Deny", agentsapi.Deny}} {
		t.Run(c.button, func(t *testing.T) {
			r := openAgents(t, busyAgents(), true)
			r.settles()
			r.do(func() {
				if got := words(r.groups); !strings.Contains(got, "Run this command?|go test ./watering -run Dry|"+desk.InFolder(agentstest.Folder, "")) {
					t.Errorf("it asks %q", got)
				}
				i := slices.IndexFunc(r.asked.answers, func(b *widget.Button) bool { return strings.Contains(words(b), c.button) })
				if i < 0 {
					t.Fatalf("no button says %q: %q", c.button, words(r.asked.root))
				}
				r.asked.answers[i].OnClick()
				if r.takesAnswers() {
					t.Error("it can be answered twice")
				}
			})
			want := []agentsapi.AnswerApproval{{Session: "beds", Ask: "1", Decision: c.want}}
			r.until("the answer", func() bool { return len(r.daemon.Answers()) > 0 })
			if got := r.daemon.Answers(); !slices.Equal(got, want) {
				t.Errorf("answered %+v, want %+v", got, want)
			}
		})
	}
}

func TestAQuestionThatHasJustComeCannotBeAnswered(t *testing.T) {
	r := openAgents(t, busyAgents(), true)
	takes := func(when string, want bool) {
		t.Helper()
		r.do(func() {
			if got := r.takesAnswers(); got != want {
				t.Errorf("%s the question takes an answer: %v, want %v", when, got, want)
			}
		})
	}
	takes("as it opens", false)
	r.clock.Advance(desk.SettleTime - 1)
	takes("a moment too early", false)
	r.settles()
	r.daemon.Tell("menu", agentsapi.ApprovalAsked{Approval: command("2", "ls")})
	r.until("the second session to wait", func() bool { return len(r.shown.Waiting) == 2 })
	r.do(func() {
		if r.asks() != "1" {
			t.Errorf("a later question took the place of the first: %q", r.asks())
		}
	})
	r.daemon.Tell("beds", agentsapi.AskClosed{Ask: "1"})
	r.until("the next question", func() bool { return r.asks() == "2" })
	takes("in the place of the first", false)
	r.settles()
}

func TestAnAnswerThatDidNotArriveCanBeGivenAgain(t *testing.T) {
	r := openAgents(t, busyAgents(), true)
	r.settles()
	r.daemon.Break(errors.New("lost"))
	r.do(func() { r.asked.answers[0].OnClick() })
	r.until("the answer to be possible again", r.takesAnswers)
	if got, want := r.toasts.list(), []string{shelllocale.T("dropdown-agents-answer-failed")}; !slices.Equal(got, want) {
		t.Errorf("it said %q, want %q", got, want)
	}
}

func TestWhatShowsAChangeOrAFormIsLeftToTheWindow(t *testing.T) {
	d := busyAgents()
	d.Approvals["beds"] = []agentsapi.Approval{{ID: "1", Tool: "edit", Detail: agentsapi.Detail{Path: agentstest.Folder + "/beds.go"}}}
	r := openAgents(t, d, true)
	r.do(func() {
		if r.asked != nil || len(treetest.WithClass(r.groups, "agents-question")) != 0 {
			t.Errorf("a change can be answered: %q", words(r.groups))
		}
		if len(r.shown.Waiting) != 1 {
			t.Errorf("%d sessions wait, want 1", len(r.shown.Waiting))
		}
	})
	d.Tell("menu", agentsapi.FormAsked{Form: agentsapi.Form{ID: "2"}})
	d.Tell("path", agentsapi.ApprovalAsked{Approval: command("3", "ls")})
	r.until("the one that can be answered", func() bool { return r.asks() == "3" })
}

func TestTheAgentsDropdownOpensTheWindow(t *testing.T) {
	for name, c := range map[string]struct {
		button string
		want   agentsapi.SessionID
	}{
		"a session":     {"Draw the path to the shed", "path"},
		"a new session": {"New Session", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := openAgents(t, busyAgents(), true)
			r.window.err = errors.New("no window")
			r.do(func() {
				all := treetest.All[*widget.Button](r)
				all[slices.IndexFunc(all, func(b *widget.Button) bool { return strings.Contains(words(b), c.button) })].OnClick()
			})
			if got := <-r.window.asked; got != c.want {
				t.Errorf("it opened %q, want %q", got, c.want)
			}
			r.until("the failure", func() bool {
				return slices.Equal(r.toasts.list(), []string{shelllocale.T("dropdown-agents-window-failed")})
			})
		})
	}
}

func TestTheAgentsDropdownListsWhatWaitsWorksAndWasLast(t *testing.T) {
	d := busyAgents()
	for i := range maxRecentSessions {
		d.Listed = append(d.Listed, agentstest.Session(agentsapi.SessionID("old"+string(rune('a'+i))), "Old", 1))
	}
	r := openAgents(t, d, true)
	r.do(func() {
		var groups []string
		for _, g := range r.groups.Children() {
			groups = append(groups, treetest.Labels(g)[0])
		}
		if want := []string{"Waiting for you", "Working", "Recent"}; !slices.Equal(groups, want) {
			t.Errorf("the groups are %q, want %q", groups, want)
		}
		if got := len(r.shown.Recent); got != maxRecentSessions {
			t.Errorf("%d recent sessions, want %d", got, maxRecentSessions)
		}
		if got := len(treetest.WithClass(r.groups, css.Error)); got != 1 {
			t.Errorf("%d sessions show a failure, want 1", got)
		}
	})
}

func TestWithoutSessionsTheAgentsDropdownSaysSo(t *testing.T) {
	r := openAgents(t, busyAgents(), false)
	r.do(func() {
		if got := r.pages.Visible(); got != noAgentsPage || !strings.Contains(words(r), shelllocale.T("dropdown-agents-empty-title")) {
			t.Errorf("it shows %q: %q", got, words(r))
		}
	})
	if n := r.daemon.Asked(); n != 0 {
		t.Errorf("a service that does not run was asked %d times", n)
	}
}

// workingAgents has sessions that work and none that waits.
func workingAgents() *agentstest.Daemon {
	d := busyAgents()
	d.Doing["beds"] = agentsapi.Doing{Works: true}
	return d
}

func TestTheAgentsModuleSaysWhatGoesOn(t *testing.T) {
	for name, c := range map[string]struct {
		daemon       *agentstest.Daemon
		used, runs   bool
		label, about string
		visible      bool
		class        string
	}{
		"one waits":        {busyAgents(), true, true, "1", "One waits for you · 2 are working", true, agentsWaitingClass},
		"some work":        {workingAgents(), true, true, "3", "3 are working", true, ""},
		"nothing goes on":  {busyAgents(), true, false, "", "Nothing is going on", true, agentsIdleClass},
		"never used":       {busyAgents(), false, false, "", "Nothing is going on", false, agentsIdleClass},
		"used just before": {workingAgents(), false, true, "3", "3 are working", true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := newTestContext(t, config.Defaults())
			ctx.Agents = followed(t, c.daemon, c.used, c.runs)
			module, err := createOnHeadlessLoop(config.ModuleAgents, ctx)
			if err != nil {
				t.Fatal(err)
			}
			m := module.(*agentsModule)
			row := widget.NewBox(widget.Row, 0, 0)
			doOnLoopOf(ctx, func() {
				m.setChrome(row)
				if m.btn.Text() != c.label || m.btn.Detail() != c.about || row.Visible() != c.visible {
					t.Errorf("it shows %q, says %q and is there: %v; want %q, %q, %v", m.btn.Text(), m.btn.Detail(), row.Visible(), c.label, c.about, c.visible)
				}
				for _, class := range []string{agentsWaitingClass, agentsIdleClass} {
					if got := row.HasClass(class); got != (class == c.class) {
						t.Errorf("it has %s: %v", class, got)
					}
				}
			})
		})
	}
}

func TestTheAgentsModuleNeedsTheirService(t *testing.T) {
	if _, err := newAgents(newTestContext(t, config.Defaults())); !errors.Is(err, errAgentsNoService) {
		t.Errorf("without a session bus the module fails with %v", err)
	}
}

func TestTheLauncherHasTheSessionsOfWhoUsedAgents(t *testing.T) {
	window := fakeAgentsWindow{asked: make(chan agentsapi.SessionID, 1)}
	refused := errors.New("refused")
	for name, c := range map[string]struct {
		used, listed bool
		token        error
	}{
		"used": {true, true, nil}, "never used": {false, false, nil}, "no token": {true, true, refused},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := ModuleContext{Agents: followed(t, busyAgents(), c.used, false), AgentsWindow: window}
			d := launcherAgents(ctx, "", func(context.Context) (string, error) { return "", c.token })
			if (d != nil) != c.listed {
				t.Fatalf("the launcher has them: %v, want %v", d != nil, c.listed)
			}
			if d == nil {
				return
			}
			if err := d.Windows.ShowSession(t.Context(), "beds"); !errors.Is(err, c.token) {
				t.Fatalf("it ended with %v, want %v", err, c.token)
			}
			if c.token == nil {
				if got := <-window.asked; got != "beds" {
					t.Errorf("it opened %q", got)
				}
			}
		})
	}
	if launcherAgents(ModuleContext{}, "", nil) != nil {
		t.Error("without a session bus the launcher has sessions")
	}
}

func TestTheAgentsModuleInItsStates(t *testing.T) {
	const width = 320
	ctx := pictured(t, config.AppearanceDark)
	bar := buildRootOnHeadlessLoop(ctx, config.BarLayout{Monitor: "*"}, "DP-1")
	d := treetest.NewFrames(treetest.DrawRaster)
	var modules []*agentsModule
	for _, sessions := range []*agents.Agents{followed(t, busyAgents(), true, false), followed(t, workingAgents(), true, true), followed(t, busyAgents(), true, true)} {
		one := ctx
		one.Agents = sessions
		module, err := createOnHeadlessLoop(config.ModuleAgents, one)
		if err != nil {
			t.Fatal(err)
		}
		modules = append(modules, module.(*agentsModule))
		doOnLoopOf(ctx, func() {
			row := widget.NewBox(widget.Row, 0, 0)
			if err := mountModule(row, config.BarItem{Module: config.ModuleAgents}, module, one); err != nil {
				t.Error(err)
			}
			bar.Center().Append(row, false)
		})
	}
	doOnLoopOf(ctx, func() {
		d.Start(t, bar, width, barThickness(bar, widget.Size{W: width, H: 400}), 2*render.FractionalDenom, render.Color(0))
		for range 8 {
			d.Frame(t)
		}
		for _, m := range modules {
			if m.btn.Bounds().Empty() {
				t.Error("a state shows nothing")
			}
		}
		windowtest.Goldens{}.Keep(t, windowtest.Shown(t, d, bar.Bounds()), "shell-agents-bar")
	})
}

func TestTheAgentsDropdownLaysOut(t *testing.T) {
	for name, appearance := range map[string]config.Appearance{"dark": config.AppearanceDark, "light": config.AppearanceLight} {
		t.Run(name, func(t *testing.T) {
			ctx := pictured(t, appearance)
			ctx.Agents = followed(t, busyAgents(), true, true)
			f := buildFrameDropdown(t, ctx, treetest.DrawRaster, render.FractionalDenom, config.DropdownAgents, agentsDropdown)
			f.openUntil(t, func() {})
			f.settle(t, 8)
			doOnLoopOf(ctx, func() {
				size := widget.SizeWithinAsChild(f.host, widget.Size{W: 1920, H: 1000})
				f.d.Resize(size.W+2*widget.PopoverGap(), size.H+2*widget.PopoverGap())
			})
			f.settle(t, 8)
			doOnLoopOf(ctx, func() {
				windowtest.Goldens{}.Keep(t, windowtest.Shown(t, f.d, f.host.Bounds()), "shell-agents-"+name)
			})
		})
	}
}
