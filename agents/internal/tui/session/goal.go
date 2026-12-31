package session

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// GoalStatus is where a session goal stands.
type (
	GoalStatus string
)

const (
	// GoalActive is a goal the agent keeps working toward: every turn
	// that ends without it met is followed by another.
	GoalActive GoalStatus = "active"
)

// MaxGoalConditionLength bounds a goal's condition, in runes.
const (
	MaxGoalConditionLength = 4000
)

// ErrInvalidGoal means a goal condition was refused by NewGoal.
var (
	ErrInvalidGoal = errors.New("invalid goal condition")
)

// Goal is a completion condition the agent works toward across turns.
// It lives on the session row rather than in the conversation, so
// compaction, a restart or a resumed session never loses it.
type (
	Goal struct {
		Condition string     `json:"condition"`
		Status    GoalStatus `json:"status"`
		// Reason is the judge's latest verdict reason: what is still
		// missing while active, why it ended once met or impossible.
		Reason string `json:"reason,omitempty"`
		// Turns counts the turns judged against this goal.
		Turns     int   `json:"turns"`
		CreatedAt int64 `json:"created_at"`
		UpdatedAt int64 `json:"updated_at"`
	}
)

// Active reports whether g is set and still being worked toward.
func (g *Goal) Active() bool {
	return g != nil && g.Status == GoalActive
}

// NewGoal returns an active goal for condition, validated: it must not
// be empty or longer than MaxGoalConditionLength.
func NewGoal(condition string, now time.Time) (*Goal, error) {
	condition = strings.TrimSpace(condition)
	if condition == "" {
		return nil, fmt.Errorf("%w: it is empty", ErrInvalidGoal)
	}
	if n := utf8.RuneCountInString(condition); n > MaxGoalConditionLength {
		return nil, fmt.Errorf("%w: it is %d characters; the limit is %d", ErrInvalidGoal, n, MaxGoalConditionLength)
	}
	return &Goal{
		Condition: condition,
		Status:    GoalActive,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	}, nil
}
