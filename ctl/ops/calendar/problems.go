package calendar

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
)

// Problem is a change that did not go through.
type Problem struct {
	ID       int64                   `json:"id"`
	Name     string                  `json:"name"`
	Kind     calendarapi.ProblemKind `json:"kind"`
	Calendar string                  `json:"calendar,omitempty"`
	// Reason is what the server said.
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"`

	retries bool
}

func (p Problem) called(name string) bool {
	return strings.EqualFold(p.Name, name) || strconv.FormatInt(p.ID, 10) == name
}

// message says what became of the change.
func (p Problem) message() locale.Key {
	switch p.Kind {
	case calendarapi.Refused:
		return "calendar-problem-refused"
	case calendarapi.Unsent:
		return "calendar-problem-unsent"
	case calendarapi.Copied:
		return "calendar-problem-copied"
	case calendarapi.Revived:
		return "calendar-problem-revived"
	default:
		return "calendar-problem-restored"
	}
}

var problemFields = op.Fields[Problem]{
	{Label: "calendar-label-event", Value: func(p Problem) op.Value { return op.Text(p.Name) }},
	{Label: "calendar-label-calendar", Value: func(p Problem) op.Value { return op.Text(p.Calendar).In(op.Muted) }},
	{Label: "calendar-label-problem", Value: func(p Problem) op.Value { return op.Message(p.message()) }},
	{Label: "calendar-label-reason", Value: func(p Problem) op.Value { return op.If(p.Reason != "", op.Text(p.Reason).In(op.Bad)) }},
}

func listProblems(ctx context.Context, a agenda) ([]Problem, error) {
	found, err := a.Problems(ctx)
	if err != nil {
		return nil, err
	}
	all, err := a.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := calendars.Names(all)
	out := make([]Problem, len(found))
	for i, p := range found {
		out[i] = Problem{ID: p.ID, Name: p.Summary, Kind: p.Kind, Calendar: names[p.Calendar], Reason: p.Text, At: p.When(), retries: p.CanRetry()}
	}
	return out, nil
}

func problems(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, op.None, []Problem]{
		Verb: "problems", Effect: op.Read,
		Summary: locale.Key("calendar-problems"),
		Help:    locale.Key("calendar-problems-help"),
		Run:     func(ctx context.Context, a agenda, _ op.None) ([]Problem, error) { return listProblems(ctx, a) },
		View:    problemFields.Table(locale.Key("calendar-problems-empty"), nil),
	})
}

// Settling is what is done about a problem.
type Settling string

const (
	retry  Settling = "retry"
	giveUp Settling = "give-up"
)

func (Settling) Values() []string { return op.Strings([]Settling{retry, giveUp}) }

type settleParams struct {
	Problem string
	How     Settling
}

// Settled is what was done about a problem, with what takes it back where the
// change was given up.
type Settled struct{ *calendars.Change }

// Undoes implements op.Undoer.
func (Settled) Undoes() op.Undoes { return op.Sometimes }

func settled(back calendarapi.Token, err error) (Settled, error) {
	if back == "" {
		return Settled{}, err
	}
	return Settled{&calendars.Change{Undo: back}}, err
}

func (s Settled) view() op.Document {
	if s.Change == nil {
		return nil
	}
	return op.Document{calendars.TakenBack(*s.Change)}
}

func settle(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, settleParams, Settled]{
		Verb: "settle", Effect: op.Destructive,
		Summary: locale.Key("calendar-settle"),
		Help:    locale.Key("calendar-settle-help"),
		Params: func(p *settleParams) []op.Param {
			return []op.Param{
				op.Arg("problem", &p.Problem, locale.Key("calendar-settle-problem")).Completing(named.Completing(on, func(ctx context.Context, a agenda) ([]Problem, error) { return listProblems(ctx, a) }, func(p Problem) op.Candidate {
					return op.Candidate{Value: p.Name, Help: p.message()}
				})),
				op.Arg("how", &p.How, locale.Key("calendar-settle-how")),
			}
		},
		Run: func(ctx context.Context, a agenda, p settleParams) (Settled, error) {
			all, err := listProblems(ctx, a)
			if err != nil {
				return Settled{}, err
			}
			of, err := named.One(named.Kind{NoneCalled: "calendar-error-no-problem", SeveralCalled: "calendar-error-several-problems"}, all, p.Problem, Problem.called)
			switch {
			case err != nil:
				return Settled{}, err
			case p.How == giveUp:
				return settled(a.Settle(ctx, of.ID))
			case !of.retries:
				return Settled{}, op.Fail(op.Failed, "calendar-error-no-retry", named.Quoted(p.Problem))
			}
			return Settled{}, a.Retry(ctx, of.ID)
		},
		View: Settled.view,
	})
}
