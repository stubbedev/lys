package calendar

import (
	"context"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/ctl/ops/internal/editing"
)

// part is a part of an event that can be cleared.
type part string

const (
	repeat     part = calendars.Repeat
	location   part = calendars.Location
	categories part = calendars.Categories
)

// Values are the parts.
func (part) Values() []string { return op.Strings([]part{repeat, location, categories}) }

// Meaning implements calendars.Part.
func (p part) Meaning() quickadd.Meaning {
	switch p {
	case repeat:
		return quickadd.OfRepeat
	case location:
		return quickadd.OfPlace
	default:
		return quickadd.OfCategory
	}
}

// Clear implements calendars.Part.
func (p part) Clear(of *calendarapi.Event) {
	switch p {
	case repeat:
		of.Rule = ""
	case location:
		of.Location = ""
	case categories:
		of.Categories = nil
	}
}

type editParams struct {
	Event    string
	Edit     calendars.Edit[calendarapi.Event, part]
	Calendar string
	Times    calendarapi.Scope
	Guests   calendarapi.Tell
}

// Edited is an event that is another than before.
type Edited struct {
	Event
	calendars.Changes
}

func edit(on op.Service[agenda]) op.Operation {
	return op.New(on, op.Spec[agenda, editParams, Edited]{
		Verb: "edit", Effect: op.Destructive,
		Summary: locale.Say("calendar-edit", locale.Int("days", daysAhead)),
		Help:    locale.Key("calendar-edit-help"),
		Examples: []op.Example{
			{Args: `lunch friday 13:00 --times later`, Does: locale.Key("calendar-edit-example-1")},
			{Args: `standup --clear location --calendar Work`, Does: locale.Key("calendar-edit-example-2")},
		},
		Params: func(p *editParams) []op.Param {
			p.Times, p.Guests = calendarapi.This, calendarapi.TellGuests
			return slices.Concat(
				[]op.Param{eventParam(on, op.Arg("event", &p.Event, eventHelp), func(Event) bool { return true })},
				p.Edit.Params("calendar-edit-words"),
				[]op.Param{calendarParam(on, &p.Calendar, "calendar-edit-calendar"), timesParam(&p.Times), tellParam(&p.Guests, "calendar-edit-tell")},
			)
		},
		Run: func(ctx context.Context, a agenda, p editParams) (Edited, error) {
			if p.Edit.Nothing() && p.Calendar == "" {
				return Edited{}, editing.Nothing()
			}
			e, err := eventCalled(ctx, a, p.Event)
			if err != nil {
				return Edited{}, err
			}
			steps, err := p.steps(ctx, a, e)
			if err != nil {
				return Edited{}, err
			}
			key, changes, err := calendars.Make(ctx, e.key, a.Undo, steps...)
			if err != nil {
				return Edited{}, err
			}
			is, err := a.Of(ctx, key)
			return Edited{is, changes}, err
		},
		View: func(e Edited) op.Document { return calendars.AllTakenBack(e.details(), e.Changes) },
	})
}

func (p editParams) steps(ctx context.Context, a agenda, e Event) ([]calendars.Step, error) {
	var steps []calendars.Step
	if !p.Edit.Nothing() {
		was, err := a.Kept(ctx, e)
		if err != nil {
			return nil, err
		}
		to, err := p.Edit.Of(was, func(r quickadd.Reader, words string) (calendarapi.Event, []quickadd.Said, error) {
			return r.ChangeEvent(words, a.Now(), was)
		})
		if err != nil {
			return nil, err
		}
		if err := calendars.CheckTimes(p.Times, was.Rule, to.Rule); err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(was, to) {
			steps = append(steps, func(ctx context.Context, _ calendarapi.Key) (calendarapi.Changed, error) {
				return a.Change(ctx, e, p.Times, was, to, p.Guests)
			})
		}
	}
	if p.Calendar != "" {
		in, err := calendarCalled(ctx, a, p.Calendar)
		if err != nil {
			return nil, err
		}
		if in.ID != e.in {
			steps = append(steps, func(ctx context.Context, key calendarapi.Key) (calendarapi.Changed, error) {
				return a.Move(ctx, key, in.ID)
			})
		}
	}
	return steps, nil
}
