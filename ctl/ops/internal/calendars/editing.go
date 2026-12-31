package calendars

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/editing"
	"github.com/stubbedev/lys/ctl/ops/internal/undoing"
)

// What an event and a todo both have to clear.
const (
	Repeat     = "repeat"
	Location   = "location"
	Categories = "categories"
)

// Part is a part of an event or a todo T that words can say, and that can be
// cleared.
type Part[T any] interface {
	~string
	Meaning() quickadd.Meaning
	Clear(of *T)
}

// Edit is what is to be another of an event or a todo T.
type Edit[T any, P Part[T]] struct {
	Words []string
	Clear []P
}

// Params are the parameters of e, after the one that names what is edited.
func (e *Edit[T, P]) Params(words locale.Key) []op.Param {
	return []op.Param{op.OptionalArg("words", &e.Words, words), editing.Clear(&e.Clear)}
}

func (e Edit[T, P]) words() string { return strings.TrimSpace(strings.Join(e.Words, " ")) }

// Nothing reports an edit that says nothing.
func (e Edit[T, P]) Nothing() bool { return e.words() == "" && len(e.Clear) == 0 }

// Of is was as e has it, whose words change reads.
func (e Edit[T, P]) Of(was T, change func(r quickadd.Reader, words string) (T, []quickadd.Said, error)) (T, error) {
	to, said, err := change(quickadd.For(Language()), e.words())
	if err != nil {
		return was, op.Kinded(op.Misused, err)
	}
	for _, p := range e.Clear {
		if slices.ContainsFunc(said, func(s quickadd.Said) bool { return s.Meaning == p.Meaning() }) {
			return was, editing.Both(p)
		}
		p.Clear(&to)
	}
	return to, nil
}

const timesFlag = "times"

// Times is the parameter of which times of what repeats a change is of.
func Times(times *calendarapi.Scope, help locale.Key) op.Param {
	return op.Flag(timesFlag, times, help)
}

// CheckTimes refuses to have one time of what repeats by the rule from repeat by
// another.
func CheckTimes(times calendarapi.Scope, from, to string) error {
	if times == calendarapi.This && from != "" && from != to {
		return op.Fail(op.Misused, "calendar-error-one-time", locale.Str("flag", "--"+timesFlag))
	}
	return nil
}

// Step changes the event or the todo of a key, which may have another then.
type Step func(context.Context, calendarapi.Key) (calendarapi.Changed, error)

// Make takes the steps with the event or the todo of a key, all or none of them,
// and gives the key that it has then.
func Make(ctx context.Context, k calendarapi.Key, undo func(context.Context, calendarapi.Token) (calendarapi.Token, error), steps ...Step) (calendarapi.Key, Changes, error) {
	changes := make([]func(context.Context) (calendarapi.Token, error), len(steps))
	for i, step := range steps {
		changes[i] = func(ctx context.Context) (calendarapi.Token, error) {
			changed, err := step(ctx, k)
			k = changed.Key
			return changed.Undo, err
		}
	}
	made, err := undoing.All(ctx, undo, changes...)
	return k, made, err
}
