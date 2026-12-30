package session

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/store"
)

// maxEvidence is how many bytes of what was said and done last a goal is judged
// by.
const maxEvidence = 24 << 10

// verdicts are the states of a goal by the words a judge has for them.
var verdicts = map[string]agentsapi.GoalState{
	prompt.JudgeMet: agentsapi.GoalMet, prompt.JudgeOpen: agentsapi.GoalOpen, prompt.JudgeUser: agentsapi.GoalAsks,
}

// verdictOf reads what a judge answered: one of its words alone on the first
// line, and why on those after it.
func verdictOf(answer string) (state agentsapi.GoalState, reason string, err error) {
	word, reason, _ := strings.Cut(strings.TrimSpace(answer), "\n")
	state, ok := verdicts[strings.TrimSpace(word)]
	if !ok {
		return "", "", fmt.Errorf("the judge of the goal began with %q, which is no verdict", beginning(word, 80))
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return "", "", fmt.Errorf("the judge of the goal gave no reason for %q", strings.TrimSpace(word))
	}
	return state, reason, nil
}

// evidence is the end of history as the judge of a goal reads it.
func evidence(history []store.Message) string {
	var said []string
	size := 0
	for i := range slices.Backward(history) {
		one := transcript(history[i : i+1])
		if size += len(one); size > maxEvidence && len(said) > 0 {
			break
		}
		said = append(said, one)
	}
	slices.Reverse(said)
	return strings.Join(said, "")
}

// aims is the goal that the turn works for, nil for none. A turn that another
// session asked for works for that.
func (t *turn) aims() *agentsapi.Goal {
	if goal := t.session().Goal; goal != nil && goal.State == agentsapi.GoalOpen && t.heeding() == nil {
		return goal
	}
	return nil
}

// takeUpGoal has the goal go on, as the user said something.
func (t *turn) takeUpGoal(ctx context.Context) error {
	if t.session().Goal == nil {
		return nil
	}
	return t.change(ctx, func(s *agentsapi.Session) {
		if s.Goal != nil {
			s.Goal = s.Goal.TakenUp()
		}
	})
}

// shortOfGoal reports that the model goes on though it was done, as its goal is
// not met.
func (t *turn) shortOfGoal(ctx context.Context) (bool, error) {
	goal := t.aims()
	if goal == nil {
		return false, nil
	}
	if err := t.judge(ctx, goal); err != nil {
		return false, err
	}
	now := t.aims()
	if now == nil {
		return false, nil
	}
	why := "It is not reached yet."
	if now.Reason != "" {
		why += " " + now.Reason
	}
	return true, t.note(fmt.Sprintf("The user set this goal:\n\n%s\n\n%s\n\nGo on until it is reached. If you need the user for it, say what for and end your turn.", now.Text, why))
}

// judge has a model say how goal stands. What it says of a goal that the user
// changed meanwhile only counts as spent.
func (t *turn) judge(ctx context.Context, goal *agentsapi.Goal) error {
	t.phase(agentsapi.PhaseJudging, nil)
	began := t.s.now()
	reply, ref, info, err := t.consult(ctx, []string{prompt.Judge, "The goal:\n\n" + goal.Text}, evidence(t.history))
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	found := func(next *agentsapi.Goal) func(*agentsapi.Session) {
		return func(s *agentsapi.Session) {
			if s.Goal == goal {
				s.Goal = next
			}
		}
	}
	stored := context.WithoutCancel(ctx)
	if err != nil {
		return t.change(stored, found(goal.Judged(agentsapi.GoalUnjudged, err.Error())))
	}
	state, reason, err := verdictOf(agentsapi.Message{Parts: reply.Parts}.Text())
	if err != nil {
		state, reason = agentsapi.GoalUnjudged, err.Error()
	}
	spent := info.Price.Of(reply.Usage)
	if err := t.count(stored, ref, spent, began, found(goal.Judged(state, reason))); err != nil {
		return err
	}
	t.outcome.Spending = t.outcome.Plus(spent)
	return nil
}
