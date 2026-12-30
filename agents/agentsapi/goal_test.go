package agentsapi

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAGoalHasFromOneToTheMostCharacters(t *testing.T) {
	for text, want := range map[string]string{
		" make it pass\n": "make it pass", "": "", " \n\t": "",
		strings.Repeat("ø", MaxGoal): strings.Repeat("ø", MaxGoal), strings.Repeat("ø", MaxGoal+1): "",
	} {
		switch g, err := NewGoal(text); {
		case want == "" && !errors.Is(err, ErrInvalid):
			t.Errorf("a goal of %d bytes gives %v", len(text), err)
		case want != "" && (err != nil || *g != Goal{Text: want, State: GoalOpen}):
			t.Errorf("a goal of %d bytes gives %+v, %v", len(text), g, err)
		}
	}
}

func TestAGoalIsJudgedOnlySoOften(t *testing.T) {
	g := &Goal{Text: "it", State: GoalOpen}
	for range MaxGoalRounds - 1 {
		if g = g.Judged(GoalOpen, "not yet"); g.State != GoalOpen {
			t.Fatalf("after %d rounds it is %s", g.Rounds, g.State)
		}
	}
	if met := g.Judged(GoalMet, "all pass"); met.State != GoalMet || met.TakenUp().State != GoalMet {
		t.Errorf("met in the last round it is %+v", met)
	}
	if g = g.Judged(GoalOpen, "not yet"); g.State != GoalSpent || g.Reason != "not yet" || g.Rounds != MaxGoalRounds {
		t.Errorf("after the last round it is %+v", g)
	}
	if up := g.TakenUp(); *up != (Goal{Text: "it", State: GoalOpen}) {
		t.Errorf("taken up it is %+v", up)
	}
}

func TestAReasonIsKeptShort(t *testing.T) {
	g := Goal{Text: "it", State: GoalOpen}.Stands(GoalAsks, " "+strings.Repeat("ø", MaxGoalReason+1))
	if n := utf8.RuneCountInString(g.Reason); n != MaxGoalReason || !strings.HasSuffix(g.Reason, "ø…") {
		t.Errorf("%d characters are kept: %q", n, g.Reason)
	}
}
