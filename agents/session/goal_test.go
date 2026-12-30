package session

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
)

const wanted = "every test passes"

// judging has the small model answer with these verdicts, and with the last one
// from then on.
func (h *harness) judging(answers ...modeltest.Answer) *modeltest.Model {
	m := modeltest.Func(func(n int, _ model.Request) modeltest.Answer { return answers[min(n, len(answers)-1)] })
	h.small = m
	h.Service = h.open(h.t, h.crashed, models{large: h.model, small: m})
	return m
}

func (h *harness) aim(text string) agentsapi.Outcome {
	h.t.Helper()
	a, err := h.SetGoal(h.t.Context(), agentsapi.SetGoal{Session: h.start(), Text: text})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.outcome(a.Run)
}

func (h *harness) goal(want agentsapi.Goal) {
	h.t.Helper()
	if got := h.view().Session.Goal; got == nil || *got != want {
		h.t.Errorf("the goal is %+v, want %+v", got, want)
	}
}

func always(a modeltest.Answer) *modeltest.Model {
	return modeltest.Func(func(int, model.Request) modeltest.Answer { return a })
}

func TestASessionGoesOnUntilItsGoalIsMet(t *testing.T) {
	m := modeltest.New(modeltest.Say("Wrote it."), modeltest.Use(use("a", "echo", "1")), modeltest.Say("All pass."), modeltest.Say("Hello."))
	with(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		open, met := modeltest.Say("unmet\nNobody ran the tests."), modeltest.Say("met\nThe tests ran and passed.")
		open.Usage, met.Usage = agentsapi.Usage{Input: 100, Output: 7}, agentsapi.Usage{Input: 200, Output: 7}
		judge := h.judging(open, met)
		o := h.aim(" " + wanted + "\n")
		if o.Error != nil || o.Text != "All pass." {
			t.Errorf("ended as %+v", o)
		}
		h.goal(agentsapi.Goal{Text: wanted, State: agentsapi.GoalMet, Reason: "The tests ran and passed.", Rounds: 2})
		note := "note:The user set this goal:\n\n" + wanted + "\n\nIt is not reached yet. Nobody ran the tests.\n\nGo on until it is reached. If you need the user for it, say what for and end your turn."
		h.shows("prompt:" + wanted + " | answer:Wrote it. | " + note + " | answer:+a | results:a=ok | answer:All pass.")
		if want := open.Usage.Plus(met.Usage); o.Usage != want || h.view().Session.Usage != want {
			t.Errorf("the turn took %+v and the session %+v, want %+v", o.Usage, h.view().Session.Usage, want)
		}
		requests := judge.Requests()
		if len(requests) != 2 || len(requests[1].Tools) != 0 || !strings.HasSuffix(requests[1].System[1], wanted) {
			t.Fatalf("the judge was asked %+v", requests)
		}
		if seen := requests[1].Messages[0].Parts[0].(agentsapi.Text).Text; !strings.Contains(seen, "echo 1") || !strings.Contains(seen, "All pass.") {
			t.Errorf("the judge saw %q", seen)
		}
		h.ask("hi")
		if n := len(judge.Requests()); n != 2 {
			t.Errorf("a goal that is met was judged again: %d times", n)
		}
	})
}

func TestAGoalStops(t *testing.T) {
	broken := modeltest.Answer{Err: errors.New("no such model")}
	for name, c := range map[string]struct {
		answer modeltest.Answer
		judge  modeltest.Answer
		state  agentsapi.GoalState
		reason string
		rounds int
		judged int
	}{
		"when it needs the user":   {judge: modeltest.Say("blocked\nIt asks which port."), state: agentsapi.GoalAsks, reason: "It asks which port.", rounds: 1, judged: 1},
		"on an unreadable verdict": {judge: modeltest.Say("I think it is met."), state: agentsapi.GoalUnjudged, reason: `the judge of the goal began with "I think it is met.", which is no verdict`, rounds: 1, judged: 1},
		"on a verdict without why": {judge: modeltest.Say("unmet"), state: agentsapi.GoalUnjudged, reason: `the judge of the goal gave no reason for "unmet"`, rounds: 1, judged: 1},
		"after the most rounds":    {judge: modeltest.Say("unmet\nNot yet."), state: agentsapi.GoalSpent, reason: "Not yet.", rounds: agentsapi.MaxGoalRounds, judged: agentsapi.MaxGoalRounds},
		"when the turn fails":      {answer: broken, judge: modeltest.Say("met\nYes."), state: agentsapi.GoalFailed, reason: "no such model"},
	} {
		t.Run(name, func(t *testing.T) {
			answer := c.answer
			if answer.Err == nil {
				answer = modeltest.Say("Done.")
			}
			with(t, always(answer), nil, func(t *testing.T, h *harness) {
				judge := h.judging(c.judge)
				if o := h.aim(wanted); (o.Error != nil) != (c.answer.Err != nil) {
					t.Errorf("ended as %+v", o)
				}
				h.goal(agentsapi.Goal{Text: wanted, State: c.state, Reason: c.reason, Rounds: c.rounds})
				if n := len(judge.Requests()); n != c.judged {
					t.Errorf("judged %d times, want %d", n, c.judged)
				}
				if v := h.view(); v.Turn != nil {
					t.Error("the turn goes on")
				}
			})
		})
	}
}

func TestAGoalThatNobodyCanJudgeStops(t *testing.T) {
	m := modeltest.New(modeltest.Say("Done."), modeltest.Answer{Err: errors.New("away")})
	with(t, m, nil, func(t *testing.T, h *harness) {
		h.judging(modeltest.Answer{Err: errors.New("gone")})
		if o := h.aim(wanted); o.Error != nil || o.Text != "Done." {
			t.Errorf("ended as %+v", o)
		}
		h.goal(agentsapi.Goal{Text: wanted, State: agentsapi.GoalUnjudged, Reason: "p/small: gone\np/large: away", Rounds: 1})
	})
}

func TestTheUserStopsAndClearsAGoal(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(h *harness) error
		want *agentsapi.Goal
	}{
		"stopped": {func(h *harness) error { _, err := h.Cancel(h.t.Context(), h.id); return err }, &agentsapi.Goal{Text: wanted, State: agentsapi.GoalCancelled}},
		"cleared": {func(h *harness) error { _, err := h.ClearGoal(h.t.Context(), h.id); return err }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, always(modeltest.Say("Done.")), nil, func(t *testing.T, h *harness) {
				told, hold := make(chan struct{}), make(chan struct{})
				verdict := modeltest.Say("unmet\nNot yet.")
				verdict.Told, verdict.Hold = told, hold
				judge := h.judging(verdict)
				a, err := h.SetGoal(t.Context(), agentsapi.SetGoal{Session: h.start(), Text: wanted})
				if err != nil {
					t.Fatal(err)
				}
				<-told
				if v := h.view(); v.Turn == nil || v.Turn.Phase != agentsapi.PhaseJudging {
					t.Errorf("while it is judged the turn is %+v", v.Turn)
				}
				if err := c.do(h); err != nil {
					t.Fatal(err)
				}
				close(hold)
				h.outcome(a.Run)
				if got := h.view().Session.Goal; fmt.Sprint(got) != fmt.Sprint(c.want) {
					t.Errorf("the goal is %+v, want %+v", got, c.want)
				}
				if n := len(judge.Requests()); n != 1 {
					t.Errorf("judged %d times", n)
				}
				h.shows("prompt:" + wanted + " | answer:Done.")
			})
		})
	}
}

func TestAGoalThatStoppedIsTakenUpByTheNextPrompt(t *testing.T) {
	with(t, always(modeltest.Say("Which port?")), nil, func(t *testing.T, h *harness) {
		h.judging(modeltest.Say("blocked\nIt asks."), modeltest.Say("met\nYes."))
		h.aim(wanted)
		h.ask("8080")
		h.goal(agentsapi.Goal{Text: wanted, State: agentsapi.GoalMet, Reason: "Yes.", Rounds: 1})
	})
}

func TestAGoalOutlastsTheService(t *testing.T) {
	with(t, always(modeltest.Say("Which port?")), nil, func(t *testing.T, h *harness) {
		h.judging(modeltest.Say("blocked\nIt asks."), modeltest.Say("met\nYes."))
		h.aim(wanted)
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
		judge := h.judging(modeltest.Say("met\nYes."))
		h.goal(agentsapi.Goal{Text: wanted, State: agentsapi.GoalAsks, Reason: "It asks.", Rounds: 1})
		if n := len(judge.Requests()); n != 0 {
			t.Errorf("judged %d times unasked", n)
		}
		h.ask("8080")
		h.goal(agentsapi.Goal{Text: wanted, State: agentsapi.GoalMet, Reason: "Yes.", Rounds: 1})
	})
}

func TestAGoalThatCannotBeSet(t *testing.T) {
	with(t, always(modeltest.Say("Done.")), nil, func(t *testing.T, h *harness) {
		for _, req := range []agentsapi.SetGoal{{Session: h.start()}, {Session: h.id, Text: strings.Repeat("x", agentsapi.MaxGoal+1)}, {Session: "gone", Text: wanted}} {
			if _, err := h.SetGoal(t.Context(), req); !errors.Is(err, agentsapi.ErrInvalid) && !errors.Is(err, agentsapi.ErrNotFound) {
				t.Errorf("%.20q in %s gives %v", req.Text, req.Session, err)
			}
		}
		if v := h.view(); v.Session.Goal != nil || len(v.Messages) != 0 {
			t.Errorf("the session has %+v, %s", v.Session.Goal, shown(v.Messages))
		}
	})
}

func FuzzVerdict(f *testing.F) {
	for _, s := range []string{"met\nYes.", "unmet", "blocked\n\nWhy", "MET\nno", "met yes", "", "\n\nunmet\n x", "met\r\nYes."} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		state, reason, err := verdictOf(answer)
		if err != nil {
			if state != "" || reason != "" {
				t.Errorf("%q is refused and gives %q, %q", answer, state, reason)
			}
			return
		}
		first, _, _ := strings.Cut(strings.TrimSpace(answer), "\n")
		if verdicts[strings.TrimSpace(first)] != state || strings.TrimSpace(reason) == "" {
			t.Errorf("%q gives %q, %q", answer, state, reason)
		}
	})
}
