// Package focus is the operations on Focus sessions.
package focus

import (
	"context"
	"errors"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/shell/service/focusipc"
)

// Noun is `lysctl focus`.
func Noun(c *dial.Connections) op.Noun { return noun(onFocus1(c)) }

func noun(on op.Service[sessions]) op.Noun {
	return op.Noun{
		Name:    "focus",
		Area:    op.Shell,
		Summary: locale.Key("focus-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{status(on), list(on), start(on), stop(on), watch(on)}
		},
	}
}

// Session is the Focus session that runs. It changes when one starts or
// ends, not with the time that passes.
type Session struct {
	Running bool `json:"running"`
	// Profile is left out for a session of no profile.
	Profile string    `json:"profile,omitzero"`
	Started time.Time `json:"started,omitzero"`
	Ends    time.Time `json:"ends,omitzero"`
}

func (s Session) ends() op.Value { return op.If(s.Running, op.Time(s.Ends)) }

func (s Session) view() op.Document {
	return op.Answer(switched.Value(s.Running), op.Text(s.Profile), s.ends())
}

// Status is the session at one moment.
type Status struct {
	Session

	// RemainingMinutes is rounded up, as the bar shows it.
	RemainingMinutes int64 `json:"remaining_minutes,omitzero"`
}

var statusFields = op.Fields[Status]{
	{Label: "focus-label-focus", Value: func(s Status) op.Value { return switched.Value(s.Running) }},
	{Label: "ctl-label-profile", Value: func(s Status) op.Value { return op.Text(s.Profile) }},
	{Label: "focus-label-started", Value: func(s Status) op.Value { return op.If(s.Running, op.Time(s.Started)) }},
	{Label: "focus-label-ends", Value: func(s Status) op.Value { return s.ends() }},
	{Label: "focus-label-remaining", Value: func(s Status) op.Value {
		return op.If(s.Running, op.Duration(time.Duration(s.RemainingMinutes)*time.Minute))
	}},
}

func status(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("focus-status"),
		Run: func(ctx context.Context, f sessions, _ op.None) (Status, error) {
			now, err := f.Session(ctx)
			if err != nil || !now.Running {
				return Status{}, err
			}
			return Status{Session: Session(now), RemainingMinutes: int64(wallclock.Left(now.Ends, f.Now(), time.Minute) / time.Minute)}, nil
		},
		View: statusFields.Record,
	})
}

// Profile is a profile a session can be started with.
type Profile struct {
	Name string `json:"name"`
	// Default is whether a session has it unless told.
	Default bool `json:"default"`
}

var profileFields = op.Fields[Profile]{
	{Label: "ctl-label-profile", Value: func(p Profile) op.Value { return op.Text(p.Name) }},
}

func list(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, op.None, []Profile]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("focus-list"),
		Run: func(ctx context.Context, f sessions, _ op.None) ([]Profile, error) {
			names, err := f.Profiles(ctx)
			profiles := make([]Profile, len(names))
			for i, name := range names {
				profiles[i] = Profile{Name: name, Default: i == 0}
			}
			return profiles, err
		},
		View: profileFields.Table(locale.Key("focus-list-empty"), func(p Profile) bool { return p.Default }),
	})
}

type startParams struct {
	Profile string
	For     *time.Duration
	Until   *daytime.Time
}

// ends is when a session that starts now is to end.
func (p startParams) ends(now time.Time) time.Time {
	switch {
	case p.Until != nil:
		return p.Until.Next(now)
	case p.For != nil:
		return now.Add(*p.For)
	}
	return now.Add(focusipc.Lengths[0])
}

func start(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, startParams, Session]{
		Verb: "start", Effect: op.Write,
		Summary: locale.Key("focus-start"),
		Help:    locale.Key("focus-start-help"),
		Examples: []op.Example{
			{Args: "", Does: locale.Say("focus-start-example-1", locale.Str("duration", wallclock.FormatDuration(focusipc.Lengths[0])))},
			{Args: "'Deep Work' --for 1h30m", Does: locale.Key("focus-start-example-2")},
			{Args: "--until 12:00", Does: locale.Key("focus-start-example-3")},
		},
		Params: func(p *startParams) []op.Param {
			return []op.Param{
				op.OptionalArg("profile", &p.Profile, locale.Key("focus-start-profile")).Completing(op.CompletingFrom(on, profileNames)),
				op.Flag("for", &p.For, locale.Say("focus-start-for", locale.Str("duration", wallclock.FormatDuration(focusipc.Lengths[0])))).Short('f').Completing(lengths),
				op.Flag("until", &p.Until, locale.Key("focus-start-until")).Short('u'),
			}
		},
		Run: func(ctx context.Context, f sessions, p startParams) (Session, error) {
			if p.For != nil && p.Until != nil {
				return Session{}, op.Fail(op.Misused, "focus-error-length-and-end")
			}
			if err := f.Start(ctx, p.Profile, p.ends(f.Now())); err != nil {
				return Session{}, err
			}
			now, err := f.Session(ctx)
			return Session(now), err
		},
		View: Session.view,
	})
}

func profileNames(ctx context.Context, f sessions) ([]op.Candidate, error) {
	names, err := f.Profiles(ctx)
	candidates := make([]op.Candidate, len(names))
	for i, name := range names {
		candidates[i] = op.Candidate{Value: name}
	}
	return candidates, err
}

func lengths(context.Context) ([]op.Candidate, error) {
	candidates := make([]op.Candidate, len(focusipc.Lengths))
	for i, length := range focusipc.Lengths {
		candidates[i] = op.Candidate{Value: wallclock.FormatDuration(length)}
	}
	return candidates, nil
}

// Stopped is whether a session ran to be stopped.
type Stopped struct {
	Stopped bool `json:"stopped"`
}

func (s Stopped) view() op.Document {
	if !s.Stopped {
		return op.Answer(op.Message(locale.Key("focus-none-running")))
	}
	return op.Answer(switched.Value(false))
}

func stop(on op.Service[sessions]) op.Operation {
	return op.New(on, op.Spec[sessions, op.None, Stopped]{
		Verb: "stop", Effect: op.Write,
		Summary: locale.Key("focus-stop"),
		Help:    locale.Key("focus-stop-help"),
		Run: func(ctx context.Context, f sessions, _ op.None) (Stopped, error) {
			err := f.End(ctx)
			if errors.Is(err, dbusx.ErrNotFound) {
				return Stopped{}, nil
			}
			return Stopped{Stopped: err == nil}, err
		},
		View: Stopped.view,
	})
}

func watch(on op.Service[sessions]) op.Operation {
	return op.Watch(on, op.WatchSpec[sessions, op.None, Session]{
		Verb:    "watch",
		Summary: locale.Key("focus-watch"),
		Run: func(ctx context.Context, f sessions, _ op.None) iter.Seq2[Session, error] {
			return func(yield func(Session, error) bool) {
				for now, err := range f.Follow(ctx) {
					if !yield(Session(now), err) {
						return
					}
				}
			}
		},
		View: Session.view,
	})
}
