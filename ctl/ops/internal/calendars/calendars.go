// Package calendars finds the calendars that the operations on events and
// todos are told of, and says when something is.
package calendars

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/undoing"
	"github.com/stubbedev/lys/desktop/i18n"
)

// noun has the operation that takes back what was changed of events and todos.
const noun = "calendar"

// Change is what takes a change of a calendar, an event or a todo back.
type Change = undoing.Change[calendarapi.Token]

// TakenBack says how c is, a todo's too.
func TakenBack(c Change) op.Line { return c.By(noun) }

// Changes is what takes back all that one operation changed.
type Changes = undoing.Changes[calendarapi.Token]

// AllTakenBack is d, which then says how c are.
func AllTakenBack(d op.Document, c Changes) op.Document { return c.After(d, noun) }

// Service is lys-calendar, as a message names it.
func Service() dial.Identity {
	return dial.Identity{Name: locale.Key("calendar-service"), Provider: calendarapi.Program}
}

// Where is the account, the folder or the address that c is of, "" for none.
func Where(c calendarapi.Calendar) string {
	if c.Account != "" {
		return c.Account
	}
	return c.Place
}

func called(c calendarapi.Calendar, name string) bool {
	return strings.EqualFold(c.Look.Name, name) || string(c.ID) == name || c.Place == name
}

// Called is the one of all that goes by name.
func Called(all []calendarapi.Calendar, name string) (calendarapi.Calendar, error) {
	return named.One(named.Kind{NoneCalled: "calendar-error-no-calendar", SeveralCalled: "calendar-error-several-calendars"}, all, name, called)
}

// Target is where something new goes: to the one of all that goes by name, or
// for "" to the usual one.
func Target(all []calendarapi.Calendar, name string, usual func(calendarapi.Calendar) bool) (calendarapi.Calendar, error) {
	if name != "" {
		return Called(all, name)
	}
	if at := slices.IndexFunc(all, usual); at >= 0 {
		return all[at], nil
	}
	return calendarapi.Calendar{}, op.Fail(op.Failed, "calendar-error-no-usual")
}

// Candidate completes c.
func Candidate(c calendarapi.Calendar) op.Candidate {
	return op.Candidate{Value: c.Look.Name, Help: locale.Verbatim(Where(c))}
}

// Within are those of all that the limits leave: neither of an account nor in
// a folder past them.
func Within(all []calendarapi.Calendar, limits op.Limits) []calendarapi.Calendar {
	return slices.DeleteFunc(slices.Clone(all), func(c calendarapi.Calendar) bool {
		return c.Account != "" && !limits(op.Account, c.Account) || c.Kind == calendarapi.Folder && !limits(op.Path, c.Place)
	})
}

// Names are the names of all by their ids.
func Names(all []calendarapi.Calendar) map[calendarapi.CalendarID]string {
	names := make(map[calendarapi.CalendarID]string, len(all))
	for _, c := range all {
		names[c.ID] = c.Look.Name
	}
	return names
}

// When is a day, or with minutes the minute, that at is on.
func When(at time.Time, wholeDay bool) string {
	if wholeDay {
		return at.Format(time.DateOnly)
	}
	return at.Format(time.DateOnly + " 15:04")
}

// Language is the one that the words of a person are in.
func Language() string {
	if asked := i18n.RequestedLanguages(); len(asked) > 0 {
		return asked[0].String()
	}
	return i18n.Fallback.String()
}
