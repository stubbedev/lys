package agentsapi

import (
	"strings"
	"unicode/utf8"
)

const (
	// MaxGoal is how many characters a goal may have, and MaxGoalReason how
	// many of why it stands as it does are kept.
	MaxGoal       = 4000
	MaxGoalReason = 500
	// MaxGoalRounds is how often a goal is judged after the user last said
	// something. One that is not met then stops.
	MaxGoalRounds = 20
)

// Goal is what a session is to reach. It is judged whenever the model is done,
// which goes on until it is met or stops. One that stopped is taken up again by
// the next prompt of the user. A Goal is not changed but replaced.
type Goal struct {
	Text  string    `json:"text"`
	State GoalState `json:"state"`
	// Reason is why the State is what it is, "" for one that is not judged yet.
	Reason string `json:"reason,omitempty"`
	// Rounds is how often it was judged since the user last said something.
	Rounds int `json:"rounds,omitempty"`
}

// GoalState is how a goal stands.
type GoalState string

// The states of a goal. All but the first two are those of one that stopped.
const (
	GoalOpen GoalState = "open"
	GoalMet  GoalState = "met"
	// GoalAsks is that it needs something of the user.
	GoalAsks GoalState = "asks"
	// GoalCancelled is that the user stopped the turn, GoalFailed that the turn
	// failed.
	GoalCancelled GoalState = "cancelled"
	GoalFailed    GoalState = "failed"
	// GoalSpent is that it was judged MaxGoalRounds times.
	GoalSpent GoalState = "spent"
	// GoalUnjudged is that no model could be had to say how it stands.
	GoalUnjudged GoalState = "unjudged"
)

// GoalStates are every state, in order.
func GoalStates() []GoalState {
	return []GoalState{GoalOpen, GoalMet, GoalAsks, GoalCancelled, GoalFailed, GoalSpent, GoalUnjudged}
}

// SetGoal gives a session its goal, which is also said to it as a prompt.
type SetGoal struct {
	Session SessionID `json:"session"`
	Text    string    `json:"text"`
}

// NewGoal is a goal that nothing judged yet.
func NewGoal(text string) (*Goal, error) {
	text = strings.TrimSpace(text)
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		return nil, Errorf(CodeInvalid, "a goal cannot be empty")
	case n > MaxGoal:
		return nil, Errorf(CodeInvalid, "a goal of %d characters is longer than %d", n, MaxGoal)
	}
	return &Goal{Text: text, State: GoalOpen}, nil
}

// Judged is g after one more round, in which it was found to be in state.
func (g Goal) Judged(state GoalState, reason string) *Goal {
	g.Rounds++
	if state == GoalOpen && g.Rounds >= MaxGoalRounds {
		state = GoalSpent
	}
	return g.Stands(state, reason)
}

// Stands is g in state.
func (g Goal) Stands(state GoalState, reason string) *Goal {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > MaxGoalReason {
		reason = string([]rune(reason)[:MaxGoalReason-1]) + "…"
	}
	g.State, g.Reason = state, reason
	return &g
}

// TakenUp is g once the user said something: its rounds count anew, and it goes
// on unless it is met.
func (g Goal) TakenUp() *Goal {
	if g.State == GoalMet {
		return &g
	}
	return &Goal{Text: g.Text, State: GoalOpen}
}
