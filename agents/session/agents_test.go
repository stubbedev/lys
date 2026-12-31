package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mcp"
)

// plays has each session answer from a script of its own, by the first words
// it is told.
func plays(scripts map[string][]modeltest.Answer) *modeltest.Model {
	at := map[string]int{}
	return modeltest.Func(func(_ int, r model.Request) modeltest.Answer {
		first := r.Messages[0].Parts[0].(agentsapi.Text).Text
		n := at[first]
		at[first]++
		if n >= len(scripts[first]) {
			return modeltest.Answer{Err: fmt.Errorf("%q is past its script", first)}
		}
		return scripts[first][n]
	})
}

func agent(id, does, more string) agentsapi.Call {
	return use(id, "agent", fmt.Sprintf(`{"title":%q,"prompt":%q%s}`, "Title of "+does, does, more))
}

func leads(id, action, agent, more string) agentsapi.Call {
	return use(id, "agents", fmt.Sprintf(`{"action":%q,"id":%q%s}`, action, agent, more))
}

func slow(name string) tool.Tool {
	return does(name, true, 0, func(string) run { return waits(time.Hour, "slowly") })
}

func acts() tool.Tool { return does("act", true, 1, func(string) run { return says("acted") }) }

// leading runs a test in which the sessions may start others.
func leading(t *testing.T, m *modeltest.Model, tools []tool.Tool, test func(t *testing.T, h *harness)) {
	t.Helper()
	with(t, m, tools, func(t *testing.T, h *harness) {
		h.leads = true
		test(t, h)
	})
}

func (h *harness) agents(of agentsapi.SessionID) []agentsapi.Session {
	h.t.Helper()
	all, err := h.Sessions(h.t.Context(), agentsapi.ListSessions{Parent: of})
	if err != nil {
		h.t.Fatal(err)
	}
	return all
}

func (h *harness) viewOf(id agentsapi.SessionID) agentsapi.View {
	h.t.Helper()
	v, err := h.Snapshot(h.t.Context(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

func (h *harness) answers(d agentsapi.Decision) {
	h.t.Helper()
	for _, a := range h.view().Approvals {
		if _, err := h.AnswerApproval(h.t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: a.ID, Decision: d}); err != nil {
			h.t.Fatal(err)
		}
	}
	synctest.Wait()
}

func (h *harness) result(message, part int) agentsapi.Result {
	h.t.Helper()
	return h.view().Messages[message].Parts[part].(agentsapi.Result)
}

func TestAnAgentAnswersTheSessionThatStartedIt(t *testing.T) {
	usage := agentsapi.Usage{Input: 10, Output: 5}
	found := modeltest.Say("It is in a.go:3.")
	found.Usage = usage
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(agent("a", "look", "")), modeltest.Say("ok")}, "look": {found},
	})
	m.Tells.Price = &agentsapi.Price{Input: agentsapi.Dollar}
	leading(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		if o := h.ask("go"); o.Error != nil || o.Usage != (agentsapi.Usage{}) {
			t.Errorf("it ends as %+v", o)
		}
		all := h.agents(h.id)
		if len(all) != 1 || all[0].Parent != h.id || all[0].Kind != "general" || all[0].Title != "Title of look" || all[0].Model != large || all[0].Cost == 0 {
			t.Fatalf("it started %+v", all)
		}
		r := h.result(2, 0)
		if r.Status != agentsapi.StatusOK || r.Detail.Agent != all[0].ID || !strings.HasSuffix(r.Text, "answers:\n\nIt is in a.go:3.") {
			t.Errorf("the call gave %+v", r)
		}
		if s := h.view().Session; s.Usage != usage || s.Cost != all[0].Cost {
			t.Errorf("the session took %+v, %v", s.Usage, s.Cost)
		}
		if listed, err := h.Sessions(t.Context(), agentsapi.ListSessions{}); err != nil || len(listed) != 1 {
			t.Errorf("the user is listed %+v, %v", listed, err)
		}
		if system := m.Requests()[1].System; !strings.HasPrefix(system[len(system)-1], prompt.Agent("")) {
			t.Errorf("it is told %q", system)
		}
	})
}

func TestTheUserIsAskedInTheirOwnSessionWhoeverAsks(t *testing.T) {
	for decision, want := range map[agentsapi.Decision]agentsapi.Status{agentsapi.AllowOnce: agentsapi.StatusOK, agentsapi.Deny: agentsapi.StatusDenied} {
		m := plays(map[string][]modeltest.Answer{
			"go": {modeltest.Use(agent("a", "lead", "")), modeltest.Say("ok")}, "lead": {modeltest.Use(agent("b", "work", "")), modeltest.Say("ok")},
			"work": {modeltest.Use(use("c", "act", "")), modeltest.Say("ok")},
		})
		leading(t, m, []tool.Tool{acts()}, func(t *testing.T, h *harness) {
			run := h.prompt("go")
			synctest.Wait()
			below := h.agents(h.id)[0].ID
			worker := h.agents(below)[0]
			asked := h.view().Approvals
			if len(asked) != 1 || asked[0].By == nil || *asked[0].By != (agentsapi.Asker{Session: worker.ID, Title: "Title of work", Kind: "general"}) {
				t.Fatalf("the user is asked %+v", asked)
			}
			for _, id := range []agentsapi.SessionID{below, worker.ID} {
				if v := h.viewOf(id); len(v.Approvals) > 0 {
					t.Errorf("%s asks %+v too", id, v.Approvals)
				}
			}
			h.answers(decision)
			h.outcome(run)
			if r := h.viewOf(worker.ID).Messages[2].Parts[0].(agentsapi.Result); r.Status != want {
				t.Errorf("after %s the call gave %+v", decision, r)
			}
		})
	}
}

func TestAnAgentIsApprovedNoMoreThanItsSession(t *testing.T) {
	everything := agentsapi.ApproveAll
	for name, tc := range map[string]struct {
		session agentsapi.Approvals
		change  bool
		asked   int
	}{
		"rules": {agentsapi.ApproveByRules, false, 1}, "rules, and all for the agent": {agentsapi.ApproveByRules, true, 1}, "all": {agentsapi.ApproveAll, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			m := plays(map[string][]modeltest.Answer{
				"go": {modeltest.Use(agent("a", "work", "")), modeltest.Say("ok")}, "work": {modeltest.Use(use("s", "short", "")), modeltest.Use(use("c", "act", "")), modeltest.Say("ok")},
			})
			short := does("short", true, 0, func(string) run { return waits(time.Second, "") })
			leading(t, m, []tool.Tool{acts(), short}, func(t *testing.T, h *harness) {
				h.session.Approvals = tc.session
				run := h.prompt("go")
				synctest.Wait()
				if tc.change {
					if _, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.agents(h.id)[0].ID, Approvals: &everything}); err != nil {
						t.Fatal(err)
					}
				}
				time.Sleep(2 * time.Second)
				synctest.Wait()
				if got := h.view().Approvals; len(got) != tc.asked {
					t.Errorf("the user is asked %+v", got)
				}
				h.answers(agentsapi.AllowOnce)
				h.outcome(run)
			})
		})
	}
}

func (h *harness) kind(name, text string) {
	h.t.Helper()
	path := filepath.Join(h.dir, "home/.agents/agents", name+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func TestAnAgentHasNoToolThatOneAboveItHasNot(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(agent("a", "narrow", `,"kind":"narrow"`)), modeltest.Say("ok")}, "narrow": {modeltest.Use(agent("b", "wide", "")), modeltest.Say("ok")},
		"wide": {modeltest.Use(use("c", "act", "")), modeltest.Say("ok")},
	})
	leading(t, m, []tool.Tool{acts(), echo()}, func(t *testing.T, h *harness) {
		h.kind("narrow", "---\ndescription: x\ntools: echo, agent\nmodel: other/one\n---\nMind the gap.")
		h.ask("go")
		var offered [][]string
		for _, r := range m.Requests() {
			var names []string
			for _, o := range r.Tools {
				names = append(names, o.Name)
			}
			offered = append(offered, names)
		}
		if !slices.Equal(offered[0], []string{"act", "echo", "agent", "agents"}) || !slices.Equal(offered[1], []string{"echo", "agent"}) || !slices.Equal(offered[2], []string{"echo"}) {
			t.Errorf("they are offered %v", offered)
		}
		if system := m.Requests()[1].System; !strings.HasSuffix(system[len(system)-1], "Mind the gap.") {
			t.Errorf("it is told %q", system)
		}
		narrow := h.agents(h.id)[0]
		if r := h.viewOf(h.agents(narrow.ID)[0].ID).Messages[2].Parts[0].(agentsapi.Result); r.Status != agentsapi.StatusFailed || !strings.Contains(r.Text, `no tool "act"`) {
			t.Errorf("the call gave %+v", r)
		}
		if r := h.result(2, 0); narrow.Model != large || !strings.Contains(r.Text, `no model "other/one"`) {
			t.Errorf("on %s it gave %+v", narrow.Model, r)
		}
	})
}

func TestAnAgentIsIntroducedToNoToolItIsWithout(t *testing.T) {
	finds := does("find", true, 0, func(string) run {
		return func(context.Context, func(string)) (tool.Output, error) {
			return tool.Output{Text: "found", Introduces: []string{"hidden"}}, nil
		}
	})
	hidden := fake{tool.Spec{Name: "hidden", Deferred: true}, nil}
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(agent("a", "narrow", `,"kind":"narrow"`)), modeltest.Say("ok")}, "narrow": {modeltest.Use(use("f", "find", "")), modeltest.Say("done")},
	})
	leading(t, m, []tool.Tool{finds, hidden}, func(t *testing.T, h *harness) {
		h.kind("narrow", "---\ndescription: x\ndisallowedTools: hidden\n---\n")
		h.ask("go")
		if r := h.result(2, 0); !strings.HasSuffix(r.Text, "done") {
			t.Errorf("the agent gave %+v", r)
		}
		last := m.Requests()[2]
		if told := last.Messages[len(last.Messages)-1].Introduced; len(last.Tools) != 3 || len(told) > 0 {
			t.Errorf("it is offered %+v and told of %v", last.Tools, told)
		}
	})
}

// TestAgentsAtOnce starts more than may work at the same time, and has those
// that work start others.
func TestAgentsAtOnce(t *testing.T) {
	const started = maxAtOnce + 4
	var running, most atomic.Int32
	counts := does("count", true, 0, func(string) run {
		return func(ctx context.Context, live func(string)) (tool.Output, error) {
			most.Store(max(most.Load(), running.Add(1)))
			defer running.Add(-1)
			return waits(time.Second, "ok")(ctx, live)
		}
	})
	scripts := map[string][]modeltest.Answer{}
	var calls []agentsapi.Call
	for i := range started {
		lead, work := fmt.Sprint("lead", i), fmt.Sprint("work", i)
		calls = append(calls, agent(lead, lead, ""))
		scripts[lead] = []modeltest.Answer{modeltest.Use(agent("w", work, "")), modeltest.Say("ok")}
		scripts[work] = []modeltest.Answer{modeltest.Use(use("c", "count", "")), modeltest.Say("ok")}
	}
	scripts["go"] = []modeltest.Answer{modeltest.Use(calls...), modeltest.Say("ok")}
	leading(t, plays(scripts), []tool.Tool{counts}, func(t *testing.T, h *harness) {
		began := time.Now()
		h.ask("go")
		if took := time.Since(began); most.Load() != maxAtOnce || took < 2*time.Second || took >= 3*time.Second {
			t.Errorf("%d worked at once, for %v", most.Load(), took)
		}
		for i := range started {
			if r := h.result(2, i); r.Status != agentsapi.StatusOK {
				t.Errorf("an agent gave %+v", r)
			}
		}
	})
}

func TestASessionStartsOnlySoManyAgents(t *testing.T) {
	scripts := map[string][]modeltest.Answer{"wait": slices.Repeat([]modeltest.Answer{modeltest.Use(use("s", "slow", ""))}, maxStarted)}
	var calls []agentsapi.Call
	for i := range maxStarted + 1 {
		calls = append(calls, agent(fmt.Sprint("a", i), "wait", `,"run_in_background":true`))
	}
	scripts["go"] = []modeltest.Answer{modeltest.Use(calls...), modeltest.Say("ok")}
	leading(t, plays(scripts), []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.ask("go")
		failed := 0
		for i := range calls {
			if r := h.result(2, i); r.Status == agentsapi.StatusFailed {
				failed++
			}
		}
		if all := h.agents(h.id); failed != 1 || len(all) != maxStarted {
			t.Errorf("%d failed and there are %d", failed, len(all))
		}
		if _, err := h.Cancel(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
	})
}

func TestCancellingASessionEndsAllBelowIt(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go":     {modeltest.Use(agent("a", "lead", ""), agent("b", "behind", `,"run_in_background":true`))},
		"lead":   {modeltest.Use(agent("c", "work", ""))},
		"work":   {modeltest.Use(use("s", "slow", ""))},
		"behind": {modeltest.Use(use("s", "slow", ""))},
		"next":   {},
	})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		synctest.Wait()
		below := h.agents(h.id)
		all := []agentsapi.SessionID{below[0].ID, below[1].ID}
		for _, s := range below {
			for _, deeper := range h.agents(s.ID) {
				all = append(all, deeper.ID)
			}
		}
		if len(all) != 3 {
			t.Fatalf("there are %v", all)
		}
		for _, id := range all {
			if h.viewOf(id).Turn == nil {
				t.Errorf("%s does not work", id)
			}
		}
		if _, err := h.Cancel(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		if o := h.outcome(run); !o.Cancelled {
			t.Errorf("it ends as %+v", o)
		}
		synctest.Wait()
		for _, id := range all {
			if v := h.viewOf(id); v.Turn != nil || len(v.Outcomes) != 1 || !v.Outcomes[0].Cancelled {
				t.Errorf("%s ends as %+v", id, v.Outcomes)
			}
		}
	})
}

func TestAnAgentInTheBackgroundIsToldOf(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go": {
			modeltest.Use(agent("a", "work", `,"run_in_background":true`)), modeltest.Use(use("s", "slow", "")), modeltest.Say("ok"),
			modeltest.Use(agent("b", "fail", "")), modeltest.Say("ok"),
		},
		"work": {modeltest.Use(use("n", "nap", "")), modeltest.Say("done")},
	})
	nap := does("nap", true, 0, func(string) run { return waits(time.Minute, "ok") })
	leading(t, m, []tool.Tool{slow("slow"), nap}, func(t *testing.T, h *harness) {
		h.ask("go")
		id := h.agents(h.id)[0].ID
		if r := h.result(2, 0); !strings.HasPrefix(r.Text, fmt.Sprintf("The agent %s is ", id)) || r.Detail.Agent != id {
			t.Errorf("the call gave %+v", r)
		}
		h.shows(fmt.Sprintf("prompt:go | answer:+a | results:a=ok | answer:+s | results:s=ok | note:The agent %s (Title of work) answers:\n\ndone | answer:ok", id))
		h.ask("again")
		if r := h.result(9, 0); r.Status != agentsapi.StatusFailed || !strings.Contains(r.Text, "failed") || !strings.Contains(r.Text, "past its script") {
			t.Errorf("an agent that failed gave %+v", r)
		}
	})
}

func TestAgentsAreLed(t *testing.T) {
	var id string
	m := modeltest.Func(func(_ int, r model.Request) modeltest.Answer {
		var texts []string
		for _, m := range r.Messages {
			for _, p := range m.Parts {
				if text, ok := p.(agentsapi.Text); ok {
					texts = append(texts, text.Text)
				}
			}
		}
		_, answered := r.Messages[len(r.Messages)-1].Parts[0].(agentsapi.Result)
		last := texts[len(texts)-1]
		switch {
		case texts[0] == "work" && len(texts) == 1 && !answered:
			return modeltest.Use(use("s", "slow", ""))
		case texts[0] == "work":
			return modeltest.Say("heard " + last)
		}
		calls := map[string][]agentsapi.Call{
			"start":  {agent("a", "work", `,"run_in_background":true`)},
			"list":   {leads("l", "list", "", ""), leads("n", "wait", "none", ""), leads("m", "tell", id, "")},
			"tell":   {leads("t", "tell", id, `,"text":"hurry"`)},
			"wait":   {leads("w", "wait", id, ""), leads("c", "cancel", "none", "")},
			"cancel": {leads("c", "cancel", id, "")},
		}[last]
		if answered || len(calls) == 0 {
			return modeltest.Say("ok")
		}
		return modeltest.Use(calls...)
	})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.ask("start")
		synctest.Wait()
		id = string(h.agents(h.id)[0].ID)
		// An agent that is woken may not have its place yet when that is told.
		same := strings.NewReplacer(id, "ID", "It is queued.", "It is running.")
		for _, tc := range []struct{ text, want string }{
			{"list", `ID: Title of work (general), running | You started no agent "none" | There is nothing to tell it`},
			{"tell", "It is told. It is running."},
			{"wait", "The agent ID (Title of work) answers:\n\nheard hurry | You started no agent \"none\""},
			{"tell", "It is told. It is running."},
			{"wait", "heard hurry"},
			{"cancel", "is completed already"},
		} {
			h.ask(tc.text)
			var calls []agentsapi.Call
			results := map[agentsapi.CallID]string{}
			for _, m := range h.view().Messages {
				if m.Kind == agentsapi.KindResults {
					for _, p := range m.Parts {
						r := p.(agentsapi.Result)
						results[r.Call] = r.Text
					}
				} else if more := m.Calls(); len(more) > 0 {
					calls = more
				}
			}
			var got []string
			for _, c := range calls {
				got = append(got, same.Replace(results[c.ID]))
			}
			if all := strings.Join(got, " | "); !strings.Contains(all, tc.want) {
				t.Errorf("%s gives %q, want %q", tc.text, all, tc.want)
			}
		}
	})
}

func TestOnlyItsSessionLeadsAnAgent(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{"go": {modeltest.Use(agent("a", "work", "")), modeltest.Say("ok")}, "work": {modeltest.Use(use("s", "slow", "")), modeltest.Say("ok")}})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		synctest.Wait()
		id := h.agents(h.id)[0].ID
		_, aimed := h.SetGoal(t.Context(), agentsapi.SetGoal{Session: id, Text: "x"})
		_, compacted := h.Compact(t.Context(), agentsapi.Compact{Session: id})
		_, rewound := h.Rewind(t.Context(), agentsapi.Rewind{Session: id, Prompt: 1, Restore: agentsapi.RestoreBoth})
		for _, err := range []error{aimed, compacted, rewound} {
			if !errors.Is(err, agentsapi.ErrInvalid) {
				t.Errorf("it is led by a client: %v", err)
			}
		}
		if _, err := h.Cancel(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		h.outcome(run)
		if r := h.result(2, 0); !strings.Contains(r.Text, "cancelled") {
			t.Errorf("one that the user cancelled gives %+v", r)
		}
	})
}

// hears has each session say what it was last told, once it has made the calls
// that scripts gives by that.
func hears(scripts map[string][]agentsapi.Call) *modeltest.Model {
	return modeltest.Func(func(_ int, r model.Request) modeltest.Answer {
		last, answered := "", false
		for _, m := range r.Messages {
			for _, p := range m.Parts {
				switch p := p.(type) {
				case agentsapi.Text:
					if m.Role == model.RoleUser {
						last, answered = p.Text, false
					}
				case agentsapi.Result:
					answered = true
				}
			}
		}
		if calls := scripts[last]; !answered && len(calls) > 0 {
			return modeltest.Use(calls...)
		}
		return modeltest.Say("heard " + last)
	})
}

func (h *harness) addresses(id agentsapi.SessionID, text string) agentsapi.Accepted {
	h.t.Helper()
	a, err := h.Prompt(h.t.Context(), agentsapi.Prompt{Session: id, Text: text})
	if err != nil {
		h.t.Fatal(err)
	}
	return a
}

func TestTheUserTellsAnAgentSomething(t *testing.T) {
	m := hears(map[string][]agentsapi.Call{"go": {agent("a", "work", "")}, "work": {use("s", "slow", "")}, "more": {use("e", "echo", "")}})
	leading(t, m, []tool.Tool{slow("slow"), echo()}, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		synctest.Wait()
		id := h.agents(h.id)[0].ID
		if a := h.addresses(id, "hurry"); !a.Queued || a.Run != h.viewOf(id).Turn.Run {
			t.Errorf("one that works takes it as %+v", a)
		}
		h.outcome(run)
		if r := h.result(2, 0); !strings.HasSuffix(r.Text, "heard hurry") {
			t.Errorf("its session hears %+v", r)
		}
		for _, bad := range []struct {
			req  agentsapi.Prompt
			want error
		}{{agentsapi.Prompt{Session: id}, agentsapi.ErrInvalid}, {agentsapi.Prompt{Session: id, Text: "x", Files: []agentsapi.File{{MIME: "video/x"}}}, agentsapi.ErrInvalid}} {
			if _, err := h.Prompt(t.Context(), bad.req); !errors.Is(err, bad.want) {
				t.Errorf("%+v gives %v", bad.req, err)
			}
		}
		again := agentsapi.Prompt{Session: id, Text: "more", Run: "mine", Files: []agentsapi.File{{Name: "a.txt", MIME: mediatype.Text, Data: []byte("x")}}}
		for range 2 {
			if a, err := h.Prompt(t.Context(), again); err != nil || a.Run != "mine" {
				t.Fatalf("one that has ended takes it as %+v, %v", a, err)
			}
		}
		synctest.Wait()
		if a, err := h.Prompt(t.Context(), again); err != nil || a != (agentsapi.Accepted{Run: "mine"}) {
			t.Errorf("the same once more is %+v, %v", a, err)
		}
		v := h.viewOf(id)
		if got := shown(v.Messages); !strings.HasSuffix(got, "prompt:a.txt,more | answer:+e | results:e=ok | answer:heard more") || strings.Count(got, "more") != 2 {
			t.Errorf("it went on as %s", got)
		}
		if o, ok := v.Outcome("mine"); !ok || o.Text != "heard more" {
			t.Errorf("it ends as %+v", o)
		}
		h.ask("next")
		if got := shown(h.view().Messages); !strings.Contains(got, "answers:\n\nheard more") {
			t.Errorf("its session is not told: %s", got)
		}
	})
}

func TestAnAgentThatWaitsForItsPlaceTakesNothing(t *testing.T) {
	calls := make([]agentsapi.Call, maxAtOnce+1)
	for i := range calls {
		calls[i] = agent(fmt.Sprint("a", i), "work", `,"run_in_background":true`)
	}
	m := hears(map[string][]agentsapi.Call{"go": calls, "work": {use("s", "slow", "")}})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.ask("go")
		synctest.Wait()
		all := h.agents(h.id)
		i := slices.IndexFunc(all, func(s agentsapi.Session) bool { return h.viewOf(s.ID).Turn == nil })
		waits := all[i].ID
		if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: waits, Text: "x"}); !errors.Is(err, agentsapi.ErrBusy) {
			t.Errorf("it is told: %v", err)
		}
		if _, err := h.Cancel(t.Context(), waits); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Hour)
		if v := h.viewOf(waits); len(v.Messages) > 0 {
			t.Errorf("one that was cancelled before began: %s", shown(v.Messages))
		}
		h.ask("next")
		if got := shown(h.view().Messages); strings.Count(got, "(Title of work) cancelled.") != 1 {
			t.Errorf("its session is told %s", got)
		}
	})
}

func TestCancellingAnAgentLeavesTheOthersBe(t *testing.T) {
	m := hears(map[string][]agentsapi.Call{
		"go": {agent("a", "lead", ""), agent("b", "work", "")}, "lead": {agent("c", "deep", "")},
		"deep": {use("s", "slow", "")}, "work": {use("s", "slow", "")},
	})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		run := h.prompt("go")
		synctest.Wait()
		lead, work := h.agents(h.id)[0], h.agents(h.id)[1]
		if lead.Title != "Title of lead" {
			lead, work = work, lead
		}
		deep := h.agents(lead.ID)[0].ID
		if _, err := h.Cancel(t.Context(), lead.ID); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if h.viewOf(lead.ID).Turn != nil || h.viewOf(deep).Turn != nil || h.viewOf(work.ID).Turn == nil || h.view().Turn == nil {
			t.Error("not it and those below it ended")
		}
		if o := h.outcome(run); o.Cancelled || o.Error != nil {
			t.Errorf("its session ends as %+v", o)
		}
		h.addresses(deep, "work")
		synctest.Wait()
		if h.viewOf(deep).Turn == nil {
			t.Fatal("an agent under one that ended does not go on")
		}
		if _, err := h.Cancel(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if h.viewOf(deep).Turn != nil {
			t.Error("it outlasts that all was cancelled")
		}
	})
}

func TestASessionIsNotRewoundWhileItsAgentsWork(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{"go": {modeltest.Use(agent("a", "work", `,"run_in_background":true`)), modeltest.Say("ok")}, "work": {modeltest.Use(use("s", "slow", "")), modeltest.Say("ok")}})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.ask("go")
		rewind := agentsapi.Rewind{Session: h.id, Prompt: h.view().Messages[0].ID, Restore: agentsapi.RestoreConversation}
		if _, err := h.Rewind(t.Context(), rewind); !errors.Is(err, agentsapi.ErrBusy) {
			t.Errorf("it is rewound: %v", err)
		}
		time.Sleep(2 * time.Hour)
		if _, err := h.Rewind(t.Context(), rewind); err != nil {
			t.Error(err)
		}
	})
}

func TestDeletingASessionEndsItsAgents(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{"go": {modeltest.Use(agent("a", "work", ""))}, "work": {modeltest.Use(use("s", "slow", ""))}})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.prompt("go")
		synctest.Wait()
		id := h.agents(h.id)[0].ID
		if _, err := h.DeleteSession(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Snapshot(t.Context(), id); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("the agent stays: %v", err)
		}
	})
}

func TestAnAgentThatTheServiceEndedDuringIsToldOf(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go":   {modeltest.Use(agent("a", "work", "")), modeltest.Use(leads("l", "list", "", "")), modeltest.Say("ok")},
		"work": {modeltest.Use(use("s", "slow", ""))},
	})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.prompt("go")
		synctest.Wait()
		if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
			t.Fatal(err)
		}
		other := &harness{t: t, dir: h.crashed, id: h.id, model: m, leads: true, runs: 10}
		other.Service = other.open(t, h.crashed, models{large: m, small: m})
		other.ask("again")
		if r := other.result(len(other.view().Messages)-2, 0); !strings.HasSuffix(r.Text, "Title of work (general), interrupted") {
			t.Errorf("it is listed as %+v", r)
		}
	})
}

func TestAnAgentIsDoneWhenThoseItStartedAre(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(agent("a", "lead", "")), modeltest.Say("ok")}, "lead": {modeltest.Use(agent("b", "work", `,"run_in_background":true`)), modeltest.Say("early"), modeltest.Say("late")},
		"work": {modeltest.Use(use("s", "slow", "")), modeltest.Say("ok")},
	})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.ask("go")
		if r := h.result(2, 0); !strings.HasSuffix(r.Text, "answers:\n\nlate") {
			t.Errorf("the call gave %+v", r)
		}
	})
}

func TestTheHooksOfAnAgent(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(agent("a", "work", "")), modeltest.Say("ok")}, "work": {modeltest.Use(use("e", "echo", "")), modeltest.Say("early"), modeltest.Say("late")},
	})
	leading(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		seen := filepath.Join(h.dir, "seen")
		h.hooks(map[config.AgentHookEvent]string{
			config.AgentHookPreToolUse:       `grep -q '"tool_name":"echo".*"agent_type":"general"\|"agent_type":"general".*"tool_name":"echo"' && { echo no >&2; exit 2; }; exit 0`,
			config.AgentHookUserPromptSubmit: "echo prompt >> " + seen,
			config.AgentHookStop:             "echo stop >> " + seen,
			config.AgentHookSubagentStop:     "if [ -e " + seen + ".once ]; then exit 0; fi; echo > " + seen + ".once; echo go on >&2; exit 2",
		})
		h.ask("go")
		if r := h.viewOf(h.agents(h.id)[0].ID).Messages[2].Parts[0].(agentsapi.Result); r.Status != agentsapi.StatusDenied {
			t.Errorf("its call gave %+v", r)
		}
		if r := h.result(2, 0); !strings.HasSuffix(r.Text, "late") {
			t.Errorf("the agent gave %+v", r)
		}
		if got, err := os.ReadFile(seen); err != nil || string(got) != "prompt\nstop\n" {
			t.Errorf("the hooks of the user's session saw %q, %v", got, err)
		}
	})
}

// repository makes the project one of git with a file that is committed and
// one that is not.
func (h *harness) repository() {
	h.t.Helper()
	root := filepath.Join(h.dir, "work")
	for _, args := range [][]string{{"init", "--quiet", "--initial-branch=main"}, {"add", "."}, {"-c", "user.name=a", "-c", "user.email=a@example.org", "commit", "--quiet", "--message=first"}} {
		if err := os.WriteFile(filepath.Join(root, "a"), []byte("1"), 0o600); err != nil {
			h.t.Fatal(err)
		}
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = root, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + h.dir, "GIT_CONFIG_NOSYSTEM=1"}
		if out, err := cmd.CombinedOutput(); err != nil {
			h.t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "new"), []byte("1"), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func TestAnAgentInAWorktree(t *testing.T) {
	for name, tc := range map[string]struct {
		trusted, writes bool
		want            string
	}{
		"nobody trusts it": {false, false, "has not trusted this project"},
		"it does nothing":  {true, false, "so its worktree is gone"},
		"it writes":        {true, true, "\nA made\n"},
	} {
		t.Run(name, func(t *testing.T) {
			steps := []modeltest.Answer{modeltest.Say("done")}
			if tc.writes {
				steps = append([]modeltest.Answer{modeltest.Use(use("w", "make", ""))}, steps...)
			}
			m := plays(map[string][]modeltest.Answer{"go": {modeltest.Use(agent("a", "work", `,"worktree":true`)), modeltest.Say("ok")}, "work": steps})
			leading(t, m, nil, func(t *testing.T, h *harness) {
				h.makes = true
				h.repository()
				h.start()
				if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: h.view().Session.Workspace, Trusted: tc.trusted}); err != nil {
					t.Fatal(err)
				}
				run := h.prompt("go")
				for len(h.view().Approvals) == 0 && h.view().Turn != nil {
					synctest.Wait()
				}
				h.answers(agentsapi.AllowOnce)
				h.outcome(run)
				r := h.result(2, 0)
				if !strings.Contains(r.Text+"\n", tc.want) {
					t.Errorf("the call gave %+v", r)
				}
				if _, err := os.Stat(filepath.Join(h.dir, "work", "made")); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("it wrote in the project itself: %v", err)
				}
				if !tc.writes {
					return
				}
				w := h.agents(h.id)[0].Worktree
				if w == nil || !strings.HasPrefix(w.Path, filepath.Join(h.dir, "work", ".worktrees")+"/") {
					t.Fatalf("it worked in %+v", w)
				}
				for _, name := range []string{"made", "a", "new"} {
					if _, err := os.Stat(filepath.Join(w.Path, name)); err != nil {
						t.Error(err)
					}
				}
			})
		})
	}
}

// follow asks text, and has answer decide all that the user is asked until the
// turn ends.
func (h *harness) follow(text string, answer func(agentsapi.Approval) agentsapi.Decision) {
	h.t.Helper()
	run := h.prompt(text)
	for {
		synctest.Wait()
		v := h.view()
		if v.Turn == nil {
			break
		}
		if len(v.Approvals) == 0 {
			continue
		}
		a := v.Approvals[0]
		if _, err := h.AnswerApproval(h.t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: a.ID, Decision: answer(a)}); err != nil {
			h.t.Fatal(err)
		}
	}
	if o := h.outcome(run); o.Error != nil {
		h.t.Errorf("it ends as %+v", o)
	}
}

// asks is the title of the agent that asks, "" for the session.
func asks(a agentsapi.Approval) string {
	if a.By == nil {
		return ""
	}
	return a.By.Title
}

// TestAnAnswerAboutHooksInAWorktreeStaysThere has an agent and then its
// session meet the same hook of the project.
func TestAnAnswerAboutHooksInAWorktreeStaysThere(t *testing.T) {
	const lead = "Title of lead"
	for _, tc := range []struct {
		more     string
		decision agentsapi.Decision
		asks     []string
		// restarted is how often the user is asked after a restart.
		restarted int
	}{
		{"", agentsapi.AllowOnce, []string{lead}, 0},
		{"", agentsapi.Deny, []string{lead}, 1},
		{`,"worktree":true`, agentsapi.AllowOnce, []string{lead, ""}, 0},
		{`,"worktree":true`, agentsapi.Deny, []string{lead, ""}, 1},
	} {
		t.Run(fmt.Sprint(tc.decision, tc.more), func(t *testing.T) {
			echoes := func(id string) modeltest.Answer { return modeltest.Use(use(id, "echo", "")) }
			m := plays(map[string][]modeltest.Answer{
				"go":   {modeltest.Use(agent("a", "lead", tc.more)), echoes("b"), modeltest.Say("ok"), echoes("c"), modeltest.Say("ok")},
				"lead": {echoes("l1"), echoes("l2"), modeltest.Say("ok")},
			})
			leading(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
				h.projectsHooks(map[config.AgentHookEvent]string{config.AgentHookPostToolUse: "exit 0"})
				h.repository()
				h.start()
				if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: h.view().Session.Workspace, Trusted: true}); err != nil {
					t.Fatal(err)
				}
				var asked []string
				answer := func(a agentsapi.Approval) agentsapi.Decision {
					if a.Tool != hook.Tool {
						return agentsapi.AllowOnce
					}
					asked = append(asked, asks(a))
					return tc.decision
				}
				h.follow("go", answer)
				if !slices.Equal(asked, tc.asks) {
					t.Errorf("there ask %q, want %q", asked, tc.asks)
				}
				if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
					t.Fatal(err)
				}
				asked = nil
				other := &harness{t: t, dir: h.crashed, id: h.id, model: m, tools: h.tools, leads: true, runs: 10}
				other.Service = other.open(t, h.crashed, models{large: m, small: m})
				other.follow("more", answer)
				if len(asked) != tc.restarted {
					t.Errorf("after a restart there ask %q", asked)
				}
			})
		})
	}
}

// keptBy is what is allowed in the projects of a service that opens later.
type keptBy struct{ h *harness }

func (k keptBy) Allowances(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	return k.h.deps.Store.Allowances(ctx, id)
}

func (k keptBy) AddAllowances(ctx context.Context, id agentsapi.WorkspaceID, allowed []agentsapi.Allowance) error {
	return k.h.deps.Store.AddAllowances(ctx, id, allowed)
}

// TestWhatIsAlwaysAllowedHoldsFor has an agent and then its session do the
// same thing, with the judge that the service has.
func TestWhatIsAlwaysAllowedHoldsFor(t *testing.T) {
	makes := func(id string) modeltest.Answer { return modeltest.Use(use(id, "compile", "")) }
	compile := fake{tool.Spec{Name: "compile"}, func(context.Context, string) (tool.Plan, error) {
		return tool.Plan{Action: "compile", Claims: []tool.Claim{{Rule: "shell_make", Effect: op.Destructive}}, Run: says("ok")}, nil
	}}
	for name, tc := range map[string]struct {
		worktree bool
		// first has the session be allowed it before the agent asks.
		first bool
		// asks are the titles of those that ask, "" for the session.
		asks []string
	}{
		"an agent in the workspace":         {false, false, []string{"Title of lead"}},
		"an agent in a worktree of its own": {true, false, []string{"Title of lead", ""}},
		"the session, before such an agent": {true, true, []string{""}},
	} {
		t.Run(name, func(t *testing.T) {
			more := ""
			if tc.worktree {
				more = `,"worktree":true`
			}
			var steps []modeltest.Answer
			if tc.first {
				steps = append(steps, makes("before"))
			}
			steps = append(steps, modeltest.Use(agent("a", "lead", more)), makes("after"), modeltest.Say("ok"), makes("restarted"), modeltest.Say("ok"), makes("withdrawn"), modeltest.Say("ok"))
			m := plays(map[string][]modeltest.Answer{
				"go": steps, "lead": {makes("l1"), modeltest.Use(agent("b", "work", "")), makes("l2"), modeltest.Say("ok")}, "work": {makes("w"), modeltest.Say("ok")},
			})
			leading(t, m, []tool.Tool{compile}, func(t *testing.T, h *harness) {
				judges := func(of *harness) Judge {
					return approval.NewJudge(approval.Deps{Settings: mcp.DefaultSettings, Env: homeIn(h.dir), Logger: logger(t.Logf), Kept: keptBy{of}, NewID: h.newID})
				}
				h.judge = judges(h)
				h.repository()
				h.start()
				if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: h.view().Session.Workspace, Trusted: true}); err != nil {
					t.Fatal(err)
				}
				root := filepath.Join(h.dir, "work")
				var asked []string
				follow := func(h *harness, text string) {
					t.Helper()
					h.follow(text, func(a agentsapi.Approval) agentsapi.Decision {
						if a.Tool != "compile" {
							return agentsapi.AllowOnce
						}
						covers := "In every session of the project " + root
						if a.By != nil && tc.worktree {
							covers = "Only for the agent “Title of lead” in its worktree " + filepath.Join(root, ".worktrees")
						}
						if !strings.Contains(a.Covers, covers) {
							t.Errorf("the question covers %q, want %q", a.Covers, covers)
						}
						asked = append(asked, asks(a))
						return agentsapi.AllowAlways
					})
				}
				follow(h, "go")
				if !slices.Equal(asked, tc.asks) {
					t.Errorf("there ask %q, want %q", asked, tc.asks)
				}
				if err := os.CopyFS(h.crashed, os.DirFS(h.dir)); err != nil {
					t.Fatal(err)
				}
				asked = nil
				other := &harness{t: t, dir: h.crashed, id: h.id, model: m, tools: h.tools, leads: true, runs: 10}
				other.judge = judges(other)
				other.Service = other.open(t, h.crashed, models{large: m, small: m})
				follow(other, "more")
				if len(asked) != 0 {
					t.Errorf("after a restart there ask %q", asked)
				}
				kept, err := other.Allowances(t.Context(), other.view().Session.Workspace)
				if err != nil || len(kept) != 1 || kept[0].Rule != "agent_shell_make" || kept[0].Says == "" {
					t.Fatalf("the project is allowed %+v, %v", kept, err)
				}
				if _, err := other.WithdrawAllowance(t.Context(), agentsapi.WithdrawAllowance{Workspace: other.view().Session.Workspace, Allowance: kept[0].ID}); err != nil {
					t.Fatal(err)
				}
				follow(other, "again")
				if len(asked) != 1 {
					t.Errorf("after it is taken back there ask %q", asked)
				}
			})
		})
	}
}

type logger func(format string, args ...any)

func (l logger) Logf(format string, args ...any) { l(format, args...) }

// noting notes what stands for each call, by the approvals of its session.
type noting struct {
	judge
	mu       sync.Mutex
	standing [][]approval.Standing
}

func (n *noting) Allow(_ context.Context, call approval.Call, _ approval.Ask) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.standing = append(n.standing, call.Standing)
	return nil
}

// A session that edits freely may write where it works, and an agent of it no
// more than both of them.
func TestASessionThatEditsFreelyMayWriteWhereItWorks(t *testing.T) {
	for name, tc := range map[string]struct {
		session, agent agentsapi.Approvals
		stands         [2]bool
	}{
		"rules":               {agentsapi.ApproveByRules, agentsapi.ApproveEdits, [2]bool{false, false}},
		"edits":               {agentsapi.ApproveEdits, agentsapi.ApproveEdits, [2]bool{true, true}},
		"edits, a wild agent": {agentsapi.ApproveEdits, agentsapi.ApproveAll, [2]bool{true, true}},
		"edits, by the rules": {agentsapi.ApproveEdits, agentsapi.ApproveByRules, [2]bool{true, false}},
	} {
		t.Run(name, func(t *testing.T) {
			m := plays(map[string][]modeltest.Answer{
				"go":   {modeltest.Use(use("o", "act", "")), modeltest.Use(agent("a", "work", "")), modeltest.Say("ok")},
				"work": {modeltest.Use(use("s", "short", "")), modeltest.Use(use("c", "act", "")), modeltest.Say("ok")},
			})
			short := does("short", true, 0, func(string) run { return waits(time.Second, "") })
			leading(t, m, []tool.Tool{acts(), short}, func(t *testing.T, h *harness) {
				notes := &noting{}
				h.judge, h.session.Approvals = notes, tc.session
				run := h.prompt("go")
				synctest.Wait()
				if _, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.agents(h.id)[0].ID, Approvals: &tc.agent}); err != nil {
					t.Fatal(err)
				}
				h.outcome(run)
				last := len(notes.standing) - 1
				want := []approval.Standing{{Rule: files.RuleWrite, Folders: []string{filepath.Join(h.dir, "work")}}}
				for i, got := range [][]approval.Standing{notes.standing[0], notes.standing[last]} {
					if stands := reflect.DeepEqual(got, want); stands != tc.stands[i] || !stands && got != nil {
						t.Errorf("for call %d stands %+v", i, got)
					}
				}
			})
		})
	}
}
