package source_test

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/gtasks"
	"github.com/stubbedev/lys/lib/gtasks/gtaskstest"
	"github.com/stubbedev/lys/lib/ical"
)

func TestTheTaskListsOfGoogleAreCalendarsOfTodos(t *testing.T) {
	ctx := t.Context()
	server := gtaskstest.Start(t, gtaskstest.Behaviour{})
	server.Add("a b")
	http, err := dav.New(dav.Config{URL: server.Root(), HTTP: server.Client(), Limits: dav.DefaultLimits})
	if err != nil {
		t.Fatal(err)
	}
	var missing error
	g := source.NewGoogleTasks(server.Root(), func() (*gtasks.Client, error) {
		return gtasks.New(gtasks.Config{HTTP: http, Root: server.Root(), Reader: time.UTC, Now: time.Now}), missing
	})
	all, err := g.Collections(ctx)
	if err != nil || len(all) != 1 || all[0].Name != "a b" || all[0].Holds != (calendarapi.Holds{Todos: true}) {
		t.Fatalf("the lists are %+v, %v", all, err)
	}
	place := all[0].Place
	if !g.Has(place) || g.Has("https://calendars.example/lists/x") {
		t.Errorf("it has %q: %v", place, g.Has(place))
	}
	if _, err := g.Remote(place).Changes(ctx, ""); err != nil {
		t.Errorf("read %q: %v", place, err)
	}
	if err := g.Restyle(ctx, place, "Home", "#ffffff"); err != nil {
		t.Fatal(err)
	}
	made, err := g.Make(ctx, "New", "", calendarapi.Holds{Todos: true})
	if err != nil || made.Name != "New" || !g.Has(made.Place) {
		t.Fatalf("it made %+v, %v", made, err)
	}
	if got := slices.Sorted(maps.Values(server.Names())); !slices.Equal(got, []string{"Home", "New"}) {
		t.Errorf("the lists are called %q", got)
	}
	for range 2 {
		if err := g.Remove(ctx, made.Place); err != nil {
			t.Errorf("removed: %v", err)
		}
	}
	if got := len(server.Names()); got != 1 {
		t.Errorf("%d lists are left", got)
	}

	missing = errors.New("no zone")
	if _, err := g.Remote(place).Changes(ctx, ""); !errors.Is(err, missing) {
		t.Errorf("without a client it reads: %v", err)
	}
	if _, err := g.Collections(ctx); !errors.Is(err, missing) {
		t.Errorf("without a client it lists: %v", err)
	}
}

func TestADetailIsSaidByTheTodosThatHaveIt(t *testing.T) {
	all := []source.Detail{
		source.TimeOfDay, source.Reminders, source.Priority, source.Repeating, source.Planned,
		source.Categories, source.Location, source.Link, source.Parts,
	}
	for lines, want := range map[string][]source.Detail{
		"DUE;VALUE=DATE:20260605\r\nDESCRIPTION:x": nil,
		"DUE:20260605T180000Z":                     {source.TimeOfDay},
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:-PT5M\r\nEND:VALARM": {source.Reminders},
		"PRIORITY:1": {source.Priority},
		"DUE;VALUE=DATE:20260605\r\nRRULE:FREQ=DAILY": {source.Repeating},
		"DTSTART;VALUE=DATE:20260605":                 {source.Planned},
		"CATEGORIES:home":                             {source.Categories},
		"LOCATION:here":                               {source.Location},
		"URL:https://example.org/":                    {source.Link},
		"RELATED-TO:other":                            {source.Parts},
	} {
		c, err := ical.Read([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:x\r\nDTSTAMP:20260101T000000Z\r\n"+lines+"\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		var got []source.Detail
		for _, d := range all {
			if source.Says(c.Todos()[0], []source.Detail{d}) {
				got = append(got, d)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q says %v, want %v", lines, got, want)
		}
	}
}
