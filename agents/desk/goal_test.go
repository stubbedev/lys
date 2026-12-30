package desk

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/i18n"
)

func TestEveryStateOfAGoalIsTold(t *testing.T) {
	const why, resumes = "No test ran.", "Your next message has it go on."
	told := map[string]agentsapi.GoalState{}
	for _, state := range agentsapi.GoalStates() {
		g := agentsapi.Goal{Text: "every\n test  passes", State: state, Reason: why, Rounds: 3}
		says := i18n.Unisolated(GoalStands(g))
		if !strings.Contains(says, "checked 3 times") || !strings.Contains(says, why) {
			t.Errorf("%s: %q", state, says)
		}
		if goesOn := state != agentsapi.GoalOpen && state != agentsapi.GoalMet; strings.HasSuffix(says, resumes) != goesOn {
			t.Errorf("%s: %q", state, says)
		}
		if other, ok := told[says]; ok {
			t.Errorf("%s and %s are told alike: %q", state, other, says)
		}
		told[says] = state
		if line := i18n.Unisolated(GoalLine(g)); line != "Goal: every test passes" {
			t.Errorf("the line is %q", line)
		}
	}
	if says := GoalStands(agentsapi.Goal{Text: "it", State: agentsapi.GoalOpen}); says != "Not reached yet" {
		t.Errorf("before it is judged it says %q", says)
	}
}
