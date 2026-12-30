package desk

import (
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// GoalMessages are the words for how a goal stands.
var GoalMessages = map[agentsapi.GoalState]string{
	agentsapi.GoalOpen:      "agents-goal-open",
	agentsapi.GoalMet:       "agents-goal-met",
	agentsapi.GoalAsks:      "agents-goal-asks",
	agentsapi.GoalCancelled: "agents-goal-cancelled",
	agentsapi.GoalFailed:    "agents-goal-failed",
	agentsapi.GoalSpent:     "agents-goal-spent",
	agentsapi.GoalUnjudged:  "agents-goal-unjudged",
}

// GoalMeans tells what it means to set a goal.
func GoalMeans() string {
	return locale.T().Get("agents-goal-means", i18n.Int("count", agentsapi.MaxGoalRounds))
}

// GoalLine is a goal in one line.
func GoalLine(g agentsapi.Goal) string {
	return locale.T().Get("agents-goal-line", i18n.Str("goal", strings.Join(strings.Fields(g.Text), " ")))
}

// GoalStands tells how a goal stands, how often it was judged and why.
func GoalStands(g agentsapi.Goal) string {
	t := locale.T()
	says := t.Get(GoalMessages[g.State])
	if g.Rounds > 0 {
		says += " · " + t.Get("agents-goal-rounds", i18n.Int("count", int64(g.Rounds)))
	}
	if g.Reason != "" {
		says = i18n.Detail(says, g.Reason)
	}
	if g.State != agentsapi.GoalOpen && g.State != agentsapi.GoalMet {
		says += "\n" + t.Get("agents-goal-resumes")
	}
	return says
}
