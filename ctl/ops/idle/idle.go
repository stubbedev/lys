// Package idle is the operations on what keeps the desktop awake: the
// person's own switch, and what apps ask for.
package idle

import (
	"context"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

// Noun is `lysctl idle`.
func Noun(c *dial.Connections) op.Noun { return noun(onIdleInhibit1(c)) }

func noun(on op.Service[inhibition]) op.Noun {
	return op.Noun{
		Name:    "idle",
		Area:    op.Shell,
		Summary: locale.Key("idle-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{status(on), turnOn(on), turnOff(on), toggle(on), duration(on), holds(on), watch(on)}
		},
	}
}

// Hold is what an app does to keep the desktop awake.
type Hold struct {
	ID     uint32 `json:"id"`
	App    string `json:"app"`
	Reason string `json:"reason"`
}

func holdsOf(held []idleinhibitipc.AppHold) []Hold {
	holds := make([]Hold, len(held))
	for i, h := range held {
		holds[i] = Hold(h)
	}
	return holds
}

// State is what keeps the desktop awake. It changes when something does, not
// with the time that passes.
type State struct {
	Awake bool `json:"awake"`
	// Ends is left out for an awake desktop that stays so until it is told
	// otherwise.
	Ends time.Time `json:"ends,omitzero"`
	// DurationSeconds is how long it is kept awake unless told, 0 for no
	// end.
	DurationSeconds uint32 `json:"duration_seconds"`
	Holds           []Hold `json:"holds"`
}

func stateOf(now idleinhibitipc.Status) State {
	return State{Awake: now.Active, Ends: now.Ends, DurationSeconds: now.Duration.Seconds(), Holds: holdsOf(now.Holds)}
}

func (s State) apps() op.Value {
	var apps []string
	for _, h := range s.Holds {
		if !slices.Contains(apps, h.App) {
			apps = append(apps, h.App)
		}
	}
	return op.Text(strings.Join(apps, ", "))
}

func (s State) ends() op.Value {
	switch {
	case !s.Awake:
		return op.Value{}
	case s.Ends.IsZero():
		return op.Message(locale.Key("idle-forever"))
	}
	return op.Time(s.Ends)
}

func (s State) view() op.Document {
	return op.Answer(switched.Value(s.Awake), s.ends(), s.apps().In(op.Muted))
}

// Status is the state at one moment.
type Status struct {
	State

	RemainingSeconds int64 `json:"remaining_seconds,omitzero"`
}

var statusFields = op.Fields[Status]{
	{Label: "idle-label-kept-awake", Value: func(s Status) op.Value { return switched.Value(s.Awake) }},
	{Label: "idle-label-ends", Value: func(s Status) op.Value { return s.ends() }},
	{Label: "idle-label-remaining", Value: func(s Status) op.Value {
		return op.If(s.RemainingSeconds > 0, op.Duration(time.Duration(s.RemainingSeconds)*time.Second))
	}},
	{Label: "idle-label-duration", Value: func(s Status) op.Value { return Duration{Seconds: s.DurationSeconds}.value() }},
	{Label: "idle-label-apps", Value: func(s Status) op.Value { return s.apps() }},
}

func status(on op.Service[inhibition]) op.Operation {
	return op.New(on, op.Spec[inhibition, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("idle-status"),
		Run: func(ctx context.Context, i inhibition, _ op.None) (Status, error) {
			now, err := i.Status(ctx)
			if err != nil {
				return Status{}, err
			}
			return Status{State: stateOf(now), RemainingSeconds: int64(now.Remaining(i.Now()) / time.Second)}, nil
		},
		View: statusFields.Record,
	})
}

// Awake is whether the person keeps the desktop awake, and for how long.
type Awake struct {
	Awake bool `json:"awake"`
	// DurationSeconds is left out while it is off, and 0 for no end.
	DurationSeconds *uint32 `json:"duration_seconds,omitempty"`
}

func (a Awake) view() op.Document {
	if a.DurationSeconds == nil {
		return op.Answer(switched.Value(a.Awake))
	}
	return op.Answer(switched.Value(a.Awake), Duration{Seconds: *a.DurationSeconds}.value())
}

type lengthParams struct{ Duration *length }

func (p *lengthParams) params() []op.Param {
	return []op.Param{lengthArg(&p.Duration, locale.Say("idle-param-duration", locale.Str("forever", forever)))}
}

func turnOn(on op.Service[inhibition]) op.Operation {
	return op.New(on, op.Spec[inhibition, lengthParams, Awake]{
		Verb: "on", Effect: op.Write,
		Summary: locale.Key("idle-on"),
		Help:    locale.Key("idle-on-help"),
		Examples: []op.Example{
			{Args: "1h30m", Does: locale.Key("idle-on-example-1")},
			{Args: forever, Does: locale.Key("idle-on-example-2")},
		},
		Params: (*lengthParams).params,
		Run: func(ctx context.Context, i inhibition, p lengthParams) (Awake, error) {
			if p.Duration != nil {
				return enable(ctx, i, p.Duration.Duration)
			}
			now, err := i.Status(ctx)
			if err != nil {
				return Awake{}, err
			}
			return enable(ctx, i, now.Duration)
		},
		View: Awake.view,
	})
}

func enable(ctx context.Context, i inhibition, length inhibitduration.Duration) (Awake, error) {
	seconds := length.Seconds()
	return Awake{Awake: true, DurationSeconds: &seconds}, i.Enable(ctx, length)
}

func turnOff(on op.Service[inhibition]) op.Operation {
	return op.New(on, op.Spec[inhibition, op.None, Awake]{
		Verb: "off", Effect: op.Write,
		Summary: locale.Key("idle-off"),
		Help:    locale.Key("idle-off-help"),
		Run:     func(ctx context.Context, i inhibition, _ op.None) (Awake, error) { return Awake{}, i.Disable(ctx) },
		View:    Awake.view,
	})
}

func toggle(on op.Service[inhibition]) op.Operation {
	return op.New(on, op.Spec[inhibition, lengthParams, Awake]{
		Verb: "toggle", Effect: op.Write,
		Summary: locale.Key("idle-toggle"),
		Params:  (*lengthParams).params,
		Run: func(ctx context.Context, i inhibition, p lengthParams) (Awake, error) {
			now, err := i.Status(ctx)
			if err != nil {
				return Awake{}, err
			}
			switch {
			case now.Active:
				return Awake{}, i.Disable(ctx)
			case p.Duration != nil:
				return enable(ctx, i, p.Duration.Duration)
			}
			return enable(ctx, i, now.Duration)
		},
		View: Awake.view,
	})
}

// Duration is how long the desktop is kept awake unless told.
type Duration struct {
	// Seconds is 0 for no end.
	Seconds uint32 `json:"duration_seconds"`
}

func (d Duration) value() op.Value {
	if d.Seconds == 0 {
		return op.Message(locale.Key("idle-forever"))
	}
	return op.Duration(time.Duration(d.Seconds) * time.Second)
}

func duration(on op.Service[inhibition]) op.Operation {
	return op.New(on, op.Spec[inhibition, lengthParams, Duration]{
		Verb: "duration", Effect: op.Write,
		Summary:  locale.Key("idle-duration"),
		Help:     locale.Key("idle-duration-help"),
		Examples: []op.Example{{Args: "45m", Does: locale.Key("idle-duration-example-1")}},
		Params: func(p *lengthParams) []op.Param {
			return []op.Param{lengthArg(&p.Duration, locale.Say("idle-duration-duration", locale.Str("forever", forever)))}
		},
		Run: func(ctx context.Context, i inhibition, p lengthParams) (Duration, error) {
			if p.Duration != nil {
				return Duration{Seconds: p.Duration.Seconds()}, i.SetDuration(ctx, p.Duration.Duration)
			}
			now, err := i.Status(ctx)
			return Duration{Seconds: now.Duration.Seconds()}, err
		},
		View: func(d Duration) op.Document { return op.Answer(d.value()) },
	})
}

var holdFields = op.Fields[Hold]{
	{Label: "ctl-label-app", Value: func(h Hold) op.Value { return op.Text(h.App) }},
	{Label: "idle-label-reason", Value: func(h Hold) op.Value { return op.Text(h.Reason) }},
	{Label: "ctl-label-id", Value: func(h Hold) op.Value { return op.Count(h.ID).In(op.Muted) }},
}

func holds(on op.Service[inhibition]) op.Operation {
	return op.New(on, op.Spec[inhibition, op.None, []Hold]{
		Verb: "holds", Effect: op.Read,
		Summary: locale.Key("idle-holds"),
		Run: func(ctx context.Context, i inhibition, _ op.None) ([]Hold, error) {
			now, err := i.Status(ctx)
			return holdsOf(now.Holds), err
		},
		View: holdFields.Table(locale.Key("idle-holds-empty"), nil),
	})
}

func watch(on op.Service[inhibition]) op.Operation {
	return op.Watch(on, op.WatchSpec[inhibition, op.None, State]{
		Verb:    "watch",
		Summary: locale.Key("idle-watch"),
		Run: func(ctx context.Context, i inhibition, _ op.None) iter.Seq2[State, error] {
			return func(yield func(State, error) bool) {
				for now, err := range i.Follow(ctx) {
					if !yield(stateOf(now), err) {
						return
					}
				}
			}
		},
		View: State.view,
	})
}
